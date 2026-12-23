//go:build windows

package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows/svc"
)

type ncmService struct{ config string }

func runService(configPath string) error {
	path, err := filepath.Abs(configPath)
	if err != nil {
		return err
	}
	// Service working directory is not the application directory. Resolve
	// relative monitor CA paths from the configuration directory.
	if err = os.Chdir(filepath.Dir(path)); err != nil {
		return err
	}
	logs := filepath.Join(filepath.Dir(path), "logs")
	if err = os.MkdirAll(logs, 0700); err != nil {
		return err
	}
	logPath := filepath.Join(logs, "ncm.log")
	if info, e := os.Stat(logPath); e == nil && info.Size() > 10<<20 {
		_ = os.Remove(logPath + ".1")
		_ = os.Rename(logPath, logPath+".1")
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	log.SetOutput(f)
	log.Print("Starting NCM Windows Service")
	if err = svc.Run("NCM", &ncmService{config: path}); err != nil {
		log.Print(err)
		return err
	}
	return nil
}

func (s *ncmService) Execute(args []string, requests <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	status := svc.Status{State: svc.StartPending, WaitHint: 20000, CheckPoint: 1}
	changes <- status
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- run(ctx, s.config, false, "", "", false, func() { close(ready) }) }()
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ready:
			ready = nil
			if status.State == svc.StartPending {
				status = svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
				changes <- status
			}
		case err := <-done:
			if err != nil {
				log.Printf("Service failed: %v", err)
				return true, 1
			}
			if status.State == svc.StartPending {
				log.Print("Stopped before ready")
				return true, 2
			}
			log.Print("Service stopped")
			return false, 0
		case req, ok := <-requests:
			if !ok {
				requests = nil
				cancel()
				continue
			}
			switch req.Cmd {
			case svc.Interrogate:
				changes <- status
			case svc.Stop, svc.Shutdown:
				if status.State != svc.StopPending {
					status = svc.Status{State: svc.StopPending, WaitHint: 20000, CheckPoint: 1}
					changes <- status
					cancel()
				}
			default:
				log.Printf("Unsupported service request: %v", req.Cmd)
			}
		case <-ticker.C:
			if status.State == svc.StartPending || status.State == svc.StopPending {
				status.CheckPoint++
				changes <- status
			}
		}
	}
}

var _ svc.Handler = (*ncmService)(nil)
