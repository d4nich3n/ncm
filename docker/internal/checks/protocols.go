package checks

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"ncm/internal/database"
)

func makeTLSConfig(o options, host string) (*tls.Config, error) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: host}
	if o.ServerName != "" {
		cfg.ServerName = o.ServerName
	}
	if o.CAFile != "" {
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		pem, err := os.ReadFile(o.CAFile)
		if err != nil {
			return nil, fmt.Errorf("CA file: %w", err)
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("CA file contains no valid certificates")
		}
		cfg.RootCAs = pool
	}
	return cfg, nil
}

func checkTLS(ctx context.Context, m database.Monitor, o options) error {
	cfg, err := makeTLSConfig(o, m.Host)
	if err != nil {
		return fmt.Errorf("CONFIG: %w", err)
	}
	raw, closeConn, err := dial(ctx, "tcp", endpoint(m))
	if err != nil {
		return fmt.Errorf("CONNECT_FAILED: %w", err)
	}
	defer closeConn()
	c := tls.Client(raw, cfg)
	if err := c.HandshakeContext(ctx); err != nil {
		return fmt.Errorf("TLS_HANDSHAKE_FAILED: %w", err)
	}
	certs := c.ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return fmt.Errorf("TLS_CERTIFICATE_MISSING")
	}
	remaining := time.Until(certs[0].NotAfter)
	if remaining < time.Duration(o.TLSMinDays)*24*time.Hour {
		return fmt.Errorf("TLS_CERTIFICATE_EXPIRING: %.1f days remain; threshold %d", remaining.Hours()/24, o.TLSMinDays)
	}
	return nil
}

func checkHTTP(ctx context.Context, m database.Monitor, o options) error {
	var match matcher
	var err error
	needsMatch := m.Type == "http_content" || o.Match != ""
	if needsMatch {
		match, err = newMatcher(o, true)
		if err != nil {
			return fmt.Errorf("CONFIG: %w", err)
		}
	}
	body, err := buildPayload(o)
	if err != nil {
		return fmt.Errorf("CONFIG: invalid request body")
	}
	req, err := http.NewRequestWithContext(ctx, o.Method, m.Host, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("CONFIG: invalid HTTP request")
	}
	for key, value := range o.Headers {
		if strings.EqualFold(key, "Host") {
			req.Host = value
		} else {
			req.Header.Set(key, value)
		}
	}
	tlsConfig, err := makeTLSConfig(o, "")
	if err != nil {
		return fmt.Errorf("CONFIG: %w", err)
	}
	transport := &http.Transport{
		DialContext: (&net.Dialer{}).DialContext,
		TLSClientConfig: tlsConfig,
		DisableKeepAlives: true,
		MaxResponseHeaderBytes: 1 << 20,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if !o.FollowRedirects {
				return http.ErrUseLastResponse
			}
			if len(via) >= 5 || next.URL.Scheme != via[0].URL.Scheme || next.URL.Host != via[0].URL.Host {
				return fmt.Errorf("redirect limit or cross-origin redirect")
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("HTTP_TIMEOUT: %w", ctx.Err())
		}
		return fmt.Errorf("HTTP_REQUEST_FAILED: %w", err)
	}
	defer resp.Body.Close()
	valid := resp.StatusCode >= 200 && resp.StatusCode < 300
	if len(o.StatusCodes) != 0 {
		valid = false
		for _, code := range o.StatusCodes {
			if resp.StatusCode == code {
				valid = true
				break
			}
		}
	}
	if !valid {
		return fmt.Errorf("HTTP_STATUS: %d", resp.StatusCode)
	}
	if !needsMatch {
		return nil
	}
	response, err := io.ReadAll(io.LimitReader(resp.Body, int64(o.MaxResponseBytes)+1))
	if err != nil {
		return responseError(ctx, err)
	}
	if len(response) > o.MaxResponseBytes {
		return fmt.Errorf("RESPONSE_TOO_LARGE")
	}
	if !match.matches(response) {
		return fmt.Errorf("RESPONSE_MISMATCH (received %d bytes)", len(response))
	}
	return nil
}

func checkDNS(ctx context.Context, m database.Monitor, o options) error {
	// dig performs a real DNS request to the configured resolver instead of
	// answering from the monitoring server's /etc/hosts.
	name := strings.TrimSuffix(o.DNSName, ".") + "."
	cmd := exec.CommandContext(ctx, "dig", "-r", "@"+m.Host, "-p", strconv.Itoa(m.Port),
		name, o.DNSType, "+time="+strconv.Itoa(m.TimeoutSeconds), "+tries=1",
		"+noall", "+comments", "+answer")
	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("DNS_QUERY_FAILED: %w", err)
	}
	answers, err := parseDNSAnswers(string(output), o.DNSType)
	if err != nil {
		return err
	}
	if o.DNSExpected == "" {
		return nil
	}
	for _, answer := range answers {
		switch o.DNSType {
		case "A", "AAAA":
			ip := net.ParseIP(o.DNSExpected)
			if ip != nil && net.ParseIP(answer).Equal(ip) {
				return nil
			}
		case "CNAME", "MX", "NS":
			if strings.EqualFold(strings.TrimSuffix(answer, "."), strings.TrimSuffix(o.DNSExpected, ".")) {
				return nil
			}
		default:
			if answer == o.DNSExpected {
				return nil
			}
		}
	}
	return fmt.Errorf("DNS_RESPONSE_MISMATCH")
}

func parseDNSAnswers(output, recordType string) ([]string, error) {
	var answers []string
	foundStatus := false
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "->>HEADER<<-") {
			foundStatus = true
			if !strings.Contains(line, "status: NOERROR,") {
				return nil, fmt.Errorf("DNS_RESPONSE_ERROR")
			}
		}
		if line == "" || strings.HasPrefix(line, ";") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[2] != "IN" || fields[3] != recordType {
			continue
		}
		switch recordType {
		case "MX":
			if len(fields) == 6 {
				answers = append(answers, fields[5])
			}
		case "TXT":
			// Extract text preserving spaces inside quoted character strings.
			idx := 0
			for i := 0; i < 4; i++ {
				for idx < len(line) && (line[idx] == ' ' || line[idx] == '\t') { idx++ }
				for idx < len(line) && line[idx] != ' ' && line[idx] != '\t' { idx++ }
			}
			txt, err := parseTXT(line[idx:])
			if err != nil { return nil, err }
			answers = append(answers, txt)
		default:
			answers = append(answers, fields[4])
		}
	}
	if !foundStatus || len(answers) == 0 {
		return nil, fmt.Errorf("DNS_NO_ANSWER")
	}
	return answers, nil
}

// dig renders TXT character strings in quotes and uses decimal byte escapes.
func parseTXT(s string) (string, error) {
	var out strings.Builder
	for len(strings.TrimSpace(s)) > 0 {
		s = strings.TrimSpace(s)
		if s[0] != '"' {
			return "", fmt.Errorf("DNS_INVALID_TXT")
		}
		s = s[1:]
		closed := false
		for len(s) > 0 {
			b := s[0]
			s = s[1:]
			if b == '"' {
				closed = true
				break
			}
			if b == '\\' {
				if len(s) == 0 { return "", fmt.Errorf("DNS_INVALID_TXT") }
				if len(s) >= 3 && s[0] >= '0' && s[0] <= '9' && s[1] >= '0' && s[1] <= '9' && s[2] >= '0' && s[2] <= '9' {
					n, _ := strconv.Atoi(s[:3])
					if n > 255 { return "", fmt.Errorf("DNS_INVALID_TXT") }
					b = byte(n)
					s = s[3:]
				} else {
					b = s[0]
					s = s[1:]
				}
			}
			out.WriteByte(b)
		}
		if !closed { return "", fmt.Errorf("DNS_INVALID_TXT") }
	}
	return out.String(), nil
}
