package config

import (
	"strings"
	"testing"
)

func TestDecode(t *testing.T) {
	tests := []struct {
		name string
		body string
		ok   bool
	}{
		{"valid", `{"app_name":"NCM","listen_address":"127.0.0.1","port":8080}`, true},
		{"bad port", `{"app_name":"NCM","listen_address":"127.0.0.1","port":0}`, false},
		{"bad address", `{"app_name":"NCM","listen_address":"invalid","port":8080}`, false},
		{"unknown field", `{"app_name":"NCM","listen_address":"127.0.0.1","port":8080,"typo":true}`, false},
		{"extra object", `{"app_name":"NCM","listen_address":"127.0.0.1","port":8080}{}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := decode(strings.NewReader(tt.body))
			if (err == nil) != tt.ok {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.ok && cfg.Address() != "127.0.0.1:8080" {
				t.Fatalf("unexpected address: %s", cfg.Address())
			}
		})
	}
}

func TestTransport(t *testing.T) {
	for _, c := range []struct {
		cfg Config
		ok  bool
	}{
		{Config{ListenAddress: "127.0.0.1"}, true},
		{Config{ListenAddress: "0.0.0.0"}, false},
		{Config{ListenAddress: "192.0.2.10", TLSCertFile: "cert.pem"}, false},
		{Config{ListenAddress: "192.0.2.10", TLSCertFile: "cert.pem", TLSKeyFile: "key.pem"}, true},
	} {
		if (c.cfg.ValidateTransport() == nil) != c.ok {
			t.Fatalf("unexpected transport result for %+v", c.cfg)
		}
	}
}

func TestRetentionDefaultsAndOptions(t *testing.T) {
	prefix := `{"app_name":"NCM","listen_address":"127.0.0.1","port":8080`
	cfg, err := decode(strings.NewReader(prefix + "}"))
	if err != nil || cfg.Retention.HistoryDays != 30 || cfg.Retention.AuditDays != 30 || cfg.Retention.CleanupIntervalHours != 24 {
		t.Fatalf("default retention: %+v %v", cfg.Retention, err)
	}
	cfg, err = decode(strings.NewReader(prefix + `,"retention":{"audit_days":180}}`))
	if err != nil || cfg.Retention.HistoryDays != 30 || cfg.Retention.AuditDays != 180 || cfg.Retention.CleanupIntervalHours != 24 {
		t.Fatalf("partial retention: %+v %v", cfg.Retention, err)
	}
	for _, v := range []string{`{"history_days":0}`, `{"audit_days":-1}`, `{"cleanup_interval_hours":0}`, `{"typo":30}`} {
		if _, err := decode(strings.NewReader(prefix + `,"retention":` + v + "}")); err == nil {
			t.Fatalf("accepted invalid retention: %s", v)
		}
	}
}
