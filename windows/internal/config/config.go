package config

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Retention struct {
	HistoryDays          int `json:"history_days"`
	AuditDays            int `json:"audit_days"`
	CleanupIntervalHours int `json:"cleanup_interval_hours"`
}
type Config struct {
	AppName             string    `json:"app_name"`
	ListenAddress       string    `json:"listen_address"`
	Port                int       `json:"port"`
	DatabasePath        string    `json:"database_path"`
	TLSCertFile         string    `json:"tls_cert_file"`
	TLSKeyFile          string    `json:"tls_key_file"`
	MaxConcurrentChecks int       `json:"max_concurrent_checks"`
	Retention           Retention `json:"retention"`
}

func Load(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open config: %w", err)
	}
	defer f.Close()
	cfg, err := decode(f)
	if err != nil {
		return Config{}, err
	}
	if !filepath.IsAbs(cfg.DatabasePath) {
		cfg.DatabasePath = filepath.Join(filepath.Dir(path), cfg.DatabasePath)
	}
	for _, p := range []*string{&cfg.TLSCertFile, &cfg.TLSKeyFile} {
		if *p != "" && !filepath.IsAbs(*p) {
			*p = filepath.Join(filepath.Dir(path), *p)
		}
	}
	return cfg, nil
}

func decode(r io.Reader) (Config, error) {
	cfg := Config{DatabasePath: "data/ncm.db", MaxConcurrentChecks: 20, Retention: Retention{HistoryDays: 30, AuditDays: 30, CleanupIntervalHours: 24}}
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if err := d.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return Config{}, fmt.Errorf("config must contain exactly one JSON object")
	}
	if strings.TrimSpace(cfg.AppName) == "" {
		return Config{}, fmt.Errorf("app_name is required")
	}
	if net.ParseIP(cfg.ListenAddress) == nil {
		return Config{}, fmt.Errorf("listen_address must be a valid IP address")
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return Config{}, fmt.Errorf("port must be between 1 and 65535")
	}
	if strings.TrimSpace(cfg.DatabasePath) == "" {
		return Config{}, fmt.Errorf("database_path is required")
	}
	if cfg.MaxConcurrentChecks < 1 || cfg.MaxConcurrentChecks > 1000 {
		return Config{}, fmt.Errorf("max_concurrent_checks must be between 1 and 1000")
	}
	if cfg.Retention.HistoryDays < 1 || cfg.Retention.HistoryDays > 3650 ||
		cfg.Retention.AuditDays < 1 || cfg.Retention.AuditDays > 3650 ||
		cfg.Retention.CleanupIntervalHours < 1 || cfg.Retention.CleanupIntervalHours > 24 {
		return Config{}, fmt.Errorf("retention history_days and audit_days must be 1..3650; cleanup_interval_hours must be 1..24")
	}
	return cfg, nil
}

func (c Config) Address() string {
	return net.JoinHostPort(c.ListenAddress, strconv.Itoa(c.Port))
}

// Validate transport at server startup; migration/bootstrap commands do not start a listener.
func (c Config) ValidateTransport() error {
	if (c.TLSCertFile == "") != (c.TLSKeyFile == "") {
		return fmt.Errorf("configure both tls_cert_file and tls_key_file")
	}
	if !net.ParseIP(c.ListenAddress).IsLoopback() && c.TLSCertFile == "" {
		return fmt.Errorf("HTTPS is required for non-loopback listening addresses; configure TLS certificate and key")
	}
	return nil
}
