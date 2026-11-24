//go:build !windows

package ownership

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func readSystemEnvironmentUrlDefault(ctx context.Context) (string, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	if runtime.GOOS != "darwin" {
		value, exists := os.LookupEnv(EnvironmentKey)
		return value, exists, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "launchctl", "getenv", EnvironmentKey)
	cmd.WaitDelay = 100 * time.Millisecond
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return "", false, ctx.Err()
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 && len(exit.Stderr) == 0 {
			return "", false, nil
		}
		return "", false, err
	}
	// launchctl 添加的最后一个换行不是值的一部分；其他空白必须保留。
	return strings.TrimSuffix(string(out), "\n"), true, nil
}

func writeSystemEnvironmentUrlDefault(endpoint string) error {
	if runtime.GOOS != "darwin" {
		return os.Setenv(EnvironmentKey, endpoint)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "launchctl", "setenv", EnvironmentKey, endpoint).Run()
}

func unsetSystemEnvironmentUrlDefault() error {
	if runtime.GOOS != "darwin" {
		return os.Unsetenv(EnvironmentKey)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "launchctl", "unsetenv", EnvironmentKey).Run()
}
