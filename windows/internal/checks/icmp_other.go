//go:build !windows

package checks

import (
	"context"
	"errors"
	"fmt"
	"ncm/internal/database"
	"os/exec"
	"strconv"
	"strings"
)

func validateICMP() error {
	if _, err := exec.LookPath("ping"); err != nil {
		return fmt.Errorf("ping executable not found; install iputils-ping")
	}
	return nil
}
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
		if len(detail) > 256 {
			detail = detail[:256]
		}
		return fmt.Errorf("PING_EXEC_ERROR: %w: %s", err, detail)
	}
	return nil
}
