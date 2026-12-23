package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"golang.org/x/term"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"ncm/internal/checks"
	"ncm/internal/config"
	"ncm/internal/database"
	"ncm/internal/monitor"
	"ncm/internal/web"
)

func main() {
	configPath := flag.String("config", "config.json", "path to JSON configuration")
	initDB := flag.Bool("init-db", false, "initialize database and exit")
	createAdmin := flag.String("create-admin", "", "create the first admin interactively and exit")
	resetAdmin := flag.String("reset-admin-password", "", "reset an enabled admin password interactively and exit")
	service := flag.Bool("service", false, "run under Windows Service Control Manager")
	generateTLS := flag.Bool("generate-tls", false, "generate a new self-signed certificate and private key at configured paths")
	checkReady := flag.Bool("check-ready", false, "validate database, enabled admin and transport without starting the engine")
	flag.Parse()
	ops := 0
	for _, enabled := range []bool{*initDB, *createAdmin != "", *resetAdmin != "", *service, *generateTLS, *checkReady} {
		if enabled {
			ops++
		}
	}
	if ops > 1 {
		log.Fatal("choose only one setup or service operation")
	}
	if *generateTLS {
		if err := generateCertificate(*configPath); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *service {
		if err := runService(*configPath); err != nil {
			log.Fatal(err)
		}
		return
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if (*createAdmin != "" && *resetAdmin != "") || (*initDB && (*createAdmin != "" || *resetAdmin != "")) {
		log.Fatal("choose only one setup operation")
	}
	if err := run(ctx, *configPath, *initDB, *createAdmin, *resetAdmin, *checkReady, nil); err != nil {
		log.Fatal(err)
	}
}

func run(parent context.Context, configPath string, initDB bool, createAdmin, resetAdmin string, checkReady bool, ready func()) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	ctx, stop := context.WithCancel(parent)
	defer stop()

	store, err := database.Open(ctx, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer store.Close()
	log.Printf("SQLite database ready: %s", cfg.DatabasePath)
	if initDB {
		return nil
	}

	if createAdmin != "" || resetAdmin != "" {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return fmt.Errorf("a terminal is required for password entry")
		}
		name := strings.TrimSpace(createAdmin)
		if resetAdmin != "" {
			name = strings.TrimSpace(resetAdmin)
		}
		if err := database.ValidateUser(name, "admin"); err != nil {
			return err
		}
		fmt.Print("Password (minimum 12 characters): ")
		p, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if err != nil {
			return err
		}
		fmt.Print("Confirm password: ")
		p2, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if err != nil {
			return err
		}
		if string(p) != string(p2) {
			return fmt.Errorf("passwords do not match")
		}
		hash, err := web.HashPassword(string(p))
		if err != nil {
			return err
		}
		action := "bootstrap_admin"
		if createAdmin != "" {
			err = store.CreateUser(ctx, name, "admin", hash, true)
		} else {
			action = "reset_admin_password"
			u, e := store.UserByName(ctx, name)
			if e != nil {
				return e
			}
			if u.Role != "admin" || !u.Enabled {
				return fmt.Errorf("enabled admin required")
			}
			err = store.ChangePassword(ctx, u.ID, u.PasswordHash, hash)
		}
		if err != nil {
			return err
		}
		if err = store.RecordAudit(ctx, database.AuditEvent{Actor: "local-cli", Action: action, Target: name, Outcome: "success", RemoteIP: "local"}); err != nil {
			log.Printf("user saved but audit write failed: %v", err)
		}
		log.Printf("Admin %s ready", name)
		return nil
	}
	if err := cfg.ValidateTransport(); err != nil {
		return err
	}
	count, err := store.AdminCount(ctx)
	if err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("no enabled admin; run ncm -config %s -create-admin admin", configPath)
	}
	var cert tls.Certificate
	if cfg.TLSCertFile != "" {
		cert, err = tls.LoadX509KeyPair(cfg.TLSCertFile, cfg.TLSKeyFile)
		if err != nil {
			return fmt.Errorf("TLS certificate/key: %w", err)
		}
	}
	if checkReady {
		log.Print("Database, enabled administrator and transport OK")
		return nil
	}
	auth, err := web.NewAuth(store)
	if err != nil {
		return err
	}
	targets, err := store.ListEnabled(ctx)
	if err != nil {
		return err
	}
	for _, target := range targets {
		if err := checks.Validate(target); err != nil {
			return fmt.Errorf("monitor %q: %w", target.Name, err)
		}
	}
	engine, err := monitor.New(ctx, store, targets, cfg.MaxConcurrentChecks, checks.Registry())
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", cfg.Address())
	if err != nil {
		return err
	}
	defer listener.Close()
	server := &http.Server{
		Addr:              cfg.Address(),
		Handler:           web.SecureHandler(cfg.AppName, store, engine, web.NewManagement(store, engine), auth),
		TLSConfig:         &tls.Config{MinVersion: tls.VersionTLS12},
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	if cfg.TLSCertFile != "" {
		server.TLSConfig.Certificates = []tls.Certificate{cert}
	}
	if err := store.ConfigureRetention(cfg.Retention.HistoryDays, cfg.Retention.AuditDays); err != nil {
		return err
	}
	// Start automatic deletion only on a normal server run, not -init-db
	// or admin bootstrap/reset. Read filters enforce the configured dates
	// between cleanup cycles.
	cleanup := func() {
		purgeCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		result, err := store.PurgeHistory(purgeCtx, time.Now())
		if err != nil {
			log.Printf("Retention cleanup failed: %v", err)
			return
		}
		log.Printf("Retention cleanup: incidents=%d, notes=%d, transient=%d, audit=%d", result.Incidents, result.Notes, result.Transients, result.Audit)
	}
	log.Printf("Retention: history=%d days, audit=%d days, cleanup interval=%d hours", cfg.Retention.HistoryDays, cfg.Retention.AuditDays, cfg.Retention.CleanupIntervalHours)
	cleanup()
	retentionDone := make(chan struct{})
	go func() {
		defer close(retentionDone)
		ticker := time.NewTicker(time.Duration(cfg.Retention.CleanupIntervalHours) * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cleanup()
			}
		}
	}()
	defer func() { stop(); <-retentionDone }()
	engine.Start(ctx)
	defer func() {
		stop()
		engine.Wait()
	}()
	log.Printf("%s v%s listening on %s; %d enabled monitors", cfg.AppName, web.Version, server.Addr, len(targets))
	if ready != nil {
		ready()
	}
	errCh := make(chan error, 1)
	go func() {
		if cfg.TLSCertFile != "" {
			errCh <- server.ServeTLS(listener, "", "")
		} else {
			errCh <- server.Serve(listener)
		}
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Print("Shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return err
		}
	}
	return nil
}
