package main

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

func restartLCD(ctx context.Context) error {
	if err := exec.CommandContext(ctx, "/usr/bin/systemctl", "restart", serviceName).Run(); err != nil {
		return fmt.Errorf("systemctl restart: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	var stablePID string
	stableSince := time.Now()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		output, err := exec.CommandContext(ctx, "/usr/bin/systemctl", "show", serviceName, "--property=ActiveState,MainPID", "--value").Output()
		if err == nil {
			fields := strings.Fields(string(output))
			if len(fields) == 2 && fields[0] == "active" && fields[1] != "0" {
				if stablePID == fields[1] && time.Since(stableSince) >= 5*time.Second {
					return nil
				}
				if stablePID != fields[1] {
					stablePID = fields[1]
					stableSince = time.Now()
				}
			} else {
				stablePID = ""
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("service failed to stay active: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}
