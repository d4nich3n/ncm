package checks

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"ncm/internal/database"
	"ncm/internal/monitor"
)

type options struct {
	Payload           string            `json:"payload"`
	PayloadFormat     string            `json:"payload_format"`
	SendTerminator    string            `json:"send_terminator"`
	Expected          string            `json:"expected"`
	ExpectedFormat    string            `json:"expected_format"`
	Match             string            `json:"match"`
	ResponseMode      string            `json:"response_mode"`
	ResponseBytes     int               `json:"response_bytes"`
	ResponseDelimiter string            `json:"response_delimiter"`
	MaxResponseBytes  int               `json:"max_response_bytes"`

	Method          string            `json:"method"`
	StatusCodes     []int             `json:"status_codes"`
	Headers         map[string]string `json:"headers"`
	FollowRedirects bool              `json:"follow_redirects"`

	DNSName     string `json:"dns_name"`
	DNSType     string `json:"dns_type"`
	DNSExpected string `json:"dns_expected"`

	TLSMinDays int    `json:"tls_min_days"`
	CAFile     string `json:"ca_file"`
	ServerName string `json:"server_name"`

	MQTTTLS         bool   `json:"mqtt_tls"`
	MQTTTopicPrefix string `json:"mqtt_topic_prefix"`
	MQTTUsername    string `json:"mqtt_username"`
	MQTTPasswordEnv string `json:"mqtt_password_env"`
}

func parseOptions(m database.Monitor) (options, error) {
	o := options{
		PayloadFormat: "ascii", ExpectedFormat: "ascii", SendTerminator: "none",
		MaxResponseBytes: 65536, Method: "GET", DNSType: "A", TLSMinDays: 14,
	}
	raw := strings.TrimSpace(m.OptionsJSON)
	if raw == "" {
		raw = "{}"
	}
	if !strings.HasPrefix(raw, "{") || len(raw) > 2<<20 {
		return o, fmt.Errorf("options_json must be a JSON object up to 2 MiB")
	}
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&o); err != nil {
		return o, fmt.Errorf("invalid options_json: %w", err)
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return o, fmt.Errorf("options_json must contain a single object")
	}
	if o.MaxResponseBytes < 1 || o.MaxResponseBytes > 1<<20 {
		return o, fmt.Errorf("max_response_bytes must be 1..1048576")
	}
	return o, nil
}

func Registry() map[string]monitor.Checker {
	r := map[string]monitor.Checker{}
	for _, t := range []string{"icmp", "tcp", "tcp_request", "udp_request", "http", "http_content", "http_request", "dns", "tls", "mqtt"} {
		r[t] = Check
	}
	return r
}

func Validate(m database.Monitor) error {
	o, err := parseOptions(m)
	if err != nil {
		return err
	}
	return validate(m, o)
}

var hostnamePattern = regexp.MustCompile("^[A-Za-z0-9_.-]+$")

func validHost(host string) bool {
	if net.ParseIP(host) != nil {
		return true
	}
	return len(host) <= 253 && !strings.HasPrefix(host, "-") && hostnamePattern.MatchString(host)
}

func validate(m database.Monitor, o options) error {
	if m.Type == "http" || m.Type == "http_content" || m.Type == "http_request" {
		u, err := url.Parse(m.Host)
		if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Fragment != "" || m.Port != 0 {
			return fmt.Errorf("HTTP target must be an http:// or https:// URL without userinfo or fragment; port column must be 0")
		}
	} else if !validHost(m.Host) {
		return fmt.Errorf("invalid host; use IP or hostname without brackets")
	}
	switch m.Type {
	case "icmp":
		if m.Port != 0 {
			return fmt.Errorf("ICMP port must be 0")
		}
		if _, err := exec.LookPath("ping"); err != nil {
			return fmt.Errorf("ping executable not found; install iputils-ping")
		}
	case "tcp", "tcp_request", "udp_request", "dns", "tls", "mqtt":
		if m.Port < 1 || m.Port > 65535 {
			return fmt.Errorf("%s requires port 1..65535", m.Type)
		}
	}
	switch m.Type {
	case "icmp", "tcp":
		return nil
	case "tcp_request", "udp_request":
		payload, err := buildPayload(o)
		if err != nil || len(payload) == 0 {
			return fmt.Errorf("request payload must be valid and nonempty")
		}
		if m.Type == "udp_request" && len(payload) > 65507 {
			return fmt.Errorf("UDP payload exceeds 65507 bytes")
		}
		matcher, err := newMatcher(o, true)
		if err != nil {
			return err
		}
		if m.Type == "tcp_request" {
			_, _, err = framing(o, matcher)
		}
		return err
	case "http", "http_content", "http_request":
		if m.Type != "http_request" && (o.Method != "GET" && o.Method != "HEAD") {
			return fmt.Errorf("use http_request for custom HTTP methods")
		}
		if !validMethod(o.Method) {
			return fmt.Errorf("unsupported HTTP method")
		}
		for _, code := range o.StatusCodes {
			if code < 100 || code > 599 {
				return fmt.Errorf("status_codes must be 100..599")
			}
		}
		if m.Type == "http_content" || o.Match != "" {
			if _, err := newMatcher(o, true); err != nil {
				return err
			}
			if o.Method == "HEAD" {
				return fmt.Errorf("HEAD cannot validate body content")
			}
		}
		body, err := buildPayload(o)
		if err != nil {
			return err
		}
		if len(body) != 0 && (o.Method == "GET" || o.Method == "HEAD") {
			return fmt.Errorf("request body not supported with GET/HEAD")
		}
		for k, v := range o.Headers {
			if strings.TrimSpace(k) == "" || strings.ContainsAny(k+v, "\r\n\x00") {
				return fmt.Errorf("invalid header")
			}
		}
		if _, err := makeTLSConfig(o, ""); err != nil {
			return err
		}
		return nil
	case "dns":
		if !validHost(o.DNSName) || net.ParseIP(o.DNSName) != nil {
			return fmt.Errorf("dns_name is required")
		}
		if _, err := exec.LookPath("dig"); err != nil {
			return fmt.Errorf("dig executable not found; install dnsutils")
		}
		switch o.DNSType {
		case "A", "AAAA", "CNAME", "TXT", "MX", "NS":
			return nil
		default:
			return fmt.Errorf("dns_type must be A, AAAA, CNAME, TXT, MX or NS")
		}
	case "tls":
		if o.TLSMinDays < 0 || o.TLSMinDays > 3650 {
			return fmt.Errorf("tls_min_days must be 0..3650")
		}
		_, err := makeTLSConfig(o, m.Host)
		return err
	case "mqtt":
		if o.MQTTTopicPrefix == "" || len(o.MQTTTopicPrefix) > 240 ||
			strings.ContainsAny(o.MQTTTopicPrefix, "+#\x00") {
			return fmt.Errorf("mqtt_topic_prefix must be a dedicated non-wildcard topic prefix")
		}
		if o.MQTTPasswordEnv != "" {
			if o.MQTTUsername == "" {
				return fmt.Errorf("MQTT password requires username")
			}
			if _, ok := os.LookupEnv(o.MQTTPasswordEnv); !ok {
				return fmt.Errorf("configured MQTT password environment variable is not set")
			}
		}
		if len(o.MQTTUsername) > 65535 {
			return fmt.Errorf("MQTT username too long")
		}
		if o.MQTTTLS {
			_, err := makeTLSConfig(o, m.Host)
			return err
		}
		return nil
	default:
		return fmt.Errorf("unsupported monitoring type %q", m.Type)
	}
}

func validMethod(m string) bool {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return true
	}
	return false
}

// Check is called by the Step 02 engine under a per-monitor context deadline.
func Check(ctx context.Context, m database.Monitor) error {
	o, err := parseOptions(m)
	if err != nil {
		return fmt.Errorf("CONFIG: %w", err)
	}
	switch m.Type {
	case "icmp":
		return checkICMP(ctx, m)
	case "tcp":
		if err := monitor.TCPCheck(ctx, m); err != nil {
			return fmt.Errorf("CONNECT_FAILED: %w", err)
		}
		return nil
	case "tcp_request", "udp_request":
		return checkRequest(ctx, m, o)
	case "http", "http_content", "http_request":
		return checkHTTP(ctx, m, o)
	case "dns":
		return checkDNS(ctx, m, o)
	case "tls":
		return checkTLS(ctx, m, o)
	case "mqtt":
		return checkMQTT(ctx, m, o)
	default:
		return fmt.Errorf("CONFIG: unsupported monitoring type")
	}
}

func decodeBytes(s, format string) ([]byte, error) {
	switch format {
	case "ascii":
		return []byte(s), nil // literal UTF-8 bytes, not escape-sequence substitution
	case "hex":
		s = strings.Join(strings.Fields(s), "")
		return hex.DecodeString(s)
	default:
		return nil, fmt.Errorf("format must be ascii or hex")
	}
}

func buildPayload(o options) ([]byte, error) {
	b, err := decodeBytes(o.Payload, o.PayloadFormat)
	if err != nil {
		return nil, err
	}
	switch o.SendTerminator {
	case "none":
	case "cr":
		b = append(b, '\r')
	case "lf":
		b = append(b, '\n')
	case "crlf":
		b = append(b, '\r', '\n')
	default:
		return nil, fmt.Errorf("send_terminator must be none, cr, lf or crlf")
	}
	if len(b) > 1<<20 {
		return nil, fmt.Errorf("payload exceeds 1 MiB")
	}
	return b, nil
}

type matcher struct {
	mode string
	want []byte
	re   *regexp.Regexp
}

func newMatcher(o options, defaultExact bool) (matcher, error) {
	m := matcher{mode: o.Match}
	if m.mode == "" && defaultExact {
		m.mode = "exact"
	}
	if m.mode == "any" {
		return m, nil
	}
	if m.mode != "exact" && m.mode != "contains" && m.mode != "regex" {
		return m, fmt.Errorf("match must be exact, contains, regex or any")
	}
	if m.mode == "regex" {
		if o.ExpectedFormat != "ascii" || o.Expected == "" || len(o.Expected) > 4096 {
			return m, fmt.Errorf("regex requires a nonempty ASCII pattern of at most 4096 bytes")
		}
		var err error
		m.re, err = regexp.Compile(o.Expected)
		return m, err
	}
	var err error
	m.want, err = decodeBytes(o.Expected, o.ExpectedFormat)
	if err != nil || len(m.want) == 0 || len(m.want) > o.MaxResponseBytes {
		return m, fmt.Errorf("expected response must be valid, nonempty and within max_response_bytes")
	}
	return m, nil
}

func endpoint(m database.Monitor) string {
	return net.JoinHostPort(m.Host, fmt.Sprint(m.Port))
}
