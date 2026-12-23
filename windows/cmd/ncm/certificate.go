package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"

	"ncm/internal/config"
)

func generateCertificate(path string) error {
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	if cfg.TLSCertFile == "" || cfg.TLSKeyFile == "" || cfg.TLSCertFile == cfg.TLSKeyFile {
		return fmt.Errorf("set different tls_cert_file and tls_key_file paths in config")
	}
	for _, p := range []string{cfg.TLSCertFile, cfg.TLSKeyFile} {
		if _, e := os.Lstat(p); !os.IsNotExist(e) {
			return fmt.Errorf("refusing to overwrite existing or inaccessible TLS file: %s", p)
		}
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			return e
		}
	}
	key, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		return err
	}
	number, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return err
	}
	now := time.Now()
	cert := x509.Certificate{
		SerialNumber: number, Subject: pkix.Name{CommonName: "NCM"},
		NotBefore: now.Add(-5 * time.Minute), NotAfter: now.AddDate(1, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}
	if host, e := os.Hostname(); e == nil && host != "" && host != "localhost" {
		cert.DNSNames = append(cert.DNSNames, host)
	}
	if ip := net.ParseIP(cfg.ListenAddress); ip != nil && !ip.IsUnspecified() && !ip.IsLoopback() {
		cert.IPAddresses = append(cert.IPAddresses, ip)
	}
	der, err := x509.CreateCertificate(rand.Reader, &cert, &cert, &key.PublicKey, key)
	if err != nil {
		return err
	}
	writeNew := func(p string, block *pem.Block) error {
		f, e := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return e
		}
		e = pem.Encode(f, block)
		closeErr := f.Close()
		if e == nil {
			e = closeErr
		}
		if e != nil {
			_ = os.Remove(p)
		}
		return e
	}
	if err = writeNew(cfg.TLSKeyFile, &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}); err != nil {
		return err
	}
	if err = writeNew(cfg.TLSCertFile, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
		_ = os.Remove(cfg.TLSKeyFile)
		return err
	}
	fmt.Printf("Certificate: %s\nSHA-256 fingerprint: %X\nExpires: %s\n", cfg.TLSCertFile, sha256.Sum256(der), cert.NotAfter.Format(time.RFC3339))
	return nil
}
