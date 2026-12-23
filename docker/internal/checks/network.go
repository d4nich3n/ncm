package checks

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os/exec"
	"strconv"
	"strings"

	"ncm/internal/database"
)

func checkICMP(ctx context.Context, m database.Monitor) error {
	// No shell execution; validate host and pass each argument separately.
	if !validHost(m.Host) {
		return fmt.Errorf("CONFIG: invalid ICMP host")
	}
	cmd := exec.CommandContext(ctx, "ping", "-n", "-c", "1", "-W", strconv.Itoa(m.TimeoutSeconds), "--", m.Host)
	if output, err := cmd.CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("PING_TIMEOUT: %w", ctx.Err())
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return fmt.Errorf("PING_NO_REPLY")
		}
		detail := strings.TrimSpace(string(output))
		if len(detail) > 256 { detail = detail[:256] }
		return fmt.Errorf("PING_EXEC_ERROR: %w: %s", err, detail)
	}
	return nil
}

func framing(o options, m matcher) (string, int, error) {
	mode := o.ResponseMode
	n := o.ResponseBytes
	if mode == "" {
		switch m.mode {
		case "exact":
			mode = "length"
		case "any":
			mode = "first_byte"
		default:
			return "", 0, fmt.Errorf("contains/regex require explicit TCP response_mode")
		}
	}
	switch mode {
	case "length":
		if n == 0 && m.mode == "exact" {
			n = len(m.want)
		}
		if n < 1 || n > o.MaxResponseBytes {
			return "", 0, fmt.Errorf("response_bytes must be 1..max_response_bytes")
		}
		if m.mode == "exact" && n != len(m.want) {
			return "", 0, fmt.Errorf("response_bytes must equal exact expected byte length")
		}
	case "delimiter":
		if len(o.ResponseDelimiter) == 0 || len(o.ResponseDelimiter) > 64 ||
			len(o.ResponseDelimiter) >= o.MaxResponseBytes {
			return "", 0, fmt.Errorf("response_delimiter must be 1..64 bytes and smaller than response limit")
		}
		if m.mode == "exact" && len(m.want)+len(o.ResponseDelimiter) > o.MaxResponseBytes {
			return "", 0, fmt.Errorf("expected frame and delimiter exceed response limit")
		}
	case "eof":
	case "first_byte":
		if m.mode != "any" {
			return "", 0, fmt.Errorf("first_byte supports only match:any")
		}
	default:
		return "", 0, fmt.Errorf("response_mode must be length, delimiter, eof or first_byte")
	}
	return mode, n, nil
}

func (m matcher) matches(b []byte) bool {
	switch m.mode {
	case "exact":
		return bytes.Equal(b, m.want)
	case "contains":
		return bytes.Contains(b, m.want)
	case "regex":
		return m.re.Match(b)
	case "any":
		return len(b) > 0
	}
	return false
}

func dial(ctx context.Context, network, addr string) (net.Conn, func(), error) {
	dialer := net.Dialer{}
	c, err := dialer.DialContext(ctx, network, addr)
	if err != nil {
		return nil, nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		if err := c.SetDeadline(deadline); err != nil {
			c.Close()
			return nil, nil, err
		}
	}
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	return c, func() { stop(); _ = c.Close() }, nil
}

func responseError(ctx context.Context, err error) error {
	var ne net.Error
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
		return fmt.Errorf("RESPONSE_TIMEOUT")
	}
	return fmt.Errorf("RESPONSE_FAILED: %w", err)
}

func writePacket(w io.Writer, b []byte) error {
	n, err := w.Write(b)
	if err != nil {
		return err
	}
	if n != len(b) {
		return io.ErrShortWrite
	}
	return nil
}

func readFrame(r io.Reader, mode string, n int, o options) ([]byte, error) {
	switch mode {
	case "length":
		b := make([]byte, n)
		_, err := io.ReadFull(r, b)
		return b, err
	case "first_byte":
		b := make([]byte, 1)
		_, err := io.ReadFull(r, b)
		return b, err
	case "eof":
		b, err := io.ReadAll(io.LimitReader(r, int64(o.MaxResponseBytes)+1))
		if err == nil && len(b) > o.MaxResponseBytes {
			err = fmt.Errorf("response exceeds max_response_bytes")
		}
		return b, err
	case "delimiter":
		br := bufio.NewReader(r)
		delim := []byte(o.ResponseDelimiter)
		out := make([]byte, 0, 256)
		for len(out) < o.MaxResponseBytes {
			b, err := br.ReadByte()
			if err != nil {
				return nil, err
			}
			out = append(out, b)
			if bytes.HasSuffix(out, delim) {
				// Delimiter is framing, not part of the content to match.
				return out[:len(out)-len(delim)], nil
			}
		}
		return nil, fmt.Errorf("delimiter not found within max_response_bytes")
	default:
		return nil, fmt.Errorf("invalid frame mode")
	}
}

func checkRequest(ctx context.Context, m database.Monitor, o options) error {
	payload, err := buildPayload(o)
	if err != nil || len(payload) == 0 {
		return fmt.Errorf("CONFIG: invalid or empty payload")
	}
	matcher, err := newMatcher(o, true)
	if err != nil {
		return fmt.Errorf("CONFIG: %w", err)
	}
	network := "tcp"
	if m.Type == "udp_request" {
		network = "udp"
	}
	mode, n := "", 0
	if network == "tcp" {
		mode, n, err = framing(o, matcher)
		if err != nil {
			return fmt.Errorf("CONFIG: %w", err)
		}
	}
	c, closeConn, err := dial(ctx, network, endpoint(m))
	if err != nil {
		return fmt.Errorf("CONNECT_FAILED: %w", err)
	}
	defer closeConn()
	if err := writePacket(c, payload); err != nil {
		return fmt.Errorf("SEND_FAILED: %w", err)
	}
	var response []byte
	if network == "tcp" {
		response, err = readFrame(c, mode, n, o)
	} else {
		b := make([]byte, o.MaxResponseBytes+1)
		var count int
		count, err = c.Read(b)
		if count > o.MaxResponseBytes {
			return fmt.Errorf("RESPONSE_TOO_LARGE")
		}
		response = b[:count]
	}
	if err != nil {
		return responseError(ctx, err)
	}
	if !matcher.matches(response) {
		return fmt.Errorf("RESPONSE_MISMATCH (received %d bytes)", len(response))
	}
	return nil
}

