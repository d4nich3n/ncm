//go:build !windows

package main

import "fmt"

func runService(configPath string) error { return fmt.Errorf("-service requires Windows") }
