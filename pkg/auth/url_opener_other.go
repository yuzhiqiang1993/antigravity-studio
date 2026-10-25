//go:build !windows

package auth

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"time"
)

func openBrowserURL(ctx context.Context, targetURL string) error {
	return openBrowserCommand(ctx, runtime.GOOS, targetURL, func(ctx context.Context, name string, args ...string) error {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.WaitDelay = time.Second
		return cmd.Run()
	})
}

func openBrowserCommand(parent context.Context, goos, targetURL string, run func(context.Context, string, ...string) error) error {
	var command string
	switch goos {
	case "darwin":
		command = "open"
	case "linux":
		command = "xdg-open"
	default:
		return fmt.Errorf("browser opener unsupported on %s", goos)
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	err := run(ctx, command, targetURL)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
