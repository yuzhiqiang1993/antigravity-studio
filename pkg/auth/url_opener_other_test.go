//go:build !windows

package auth

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestBrowserCommandPreservesURLAndFailure(t *testing.T) {
	const target = "https://accounts.example/auth?state=a&code_challenge=b&redirect_uri=http%3A%2F%2F127.0.0.1%3A41321&text=中文 ! % ' \" &"
	failure := errors.New("fake opener failed")
	for goos, command := range map[string]string{"darwin": "open", "linux": "xdg-open"} {
		t.Run(goos, func(t *testing.T) {
			err := openBrowserCommand(context.Background(), goos, target, func(ctx context.Context, name string, args ...string) error {
				if name != command || !reflect.DeepEqual(args, []string{target}) {
					t.Fatalf("URL must be one unchanged argument: %q %q", name, args)
				}
				deadline, ok := ctx.Deadline()
				if !ok || time.Until(deadline) > 5*time.Second {
					t.Fatal("opener must have a bounded deadline")
				}
				return failure
			})
			if !errors.Is(err, failure) {
				t.Fatalf("lost opener exit failure: %v", err)
			}
		})
	}
}

func TestBrowserCommandCancellationAndUnsupportedPlatform(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	run := func(context.Context, string, ...string) error {
		t.Fatal("canceled or unsupported opener must not execute")
		return nil
	}
	if err := openBrowserCommand(ctx, "linux", "https://example.invalid", run); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if err := openBrowserCommand(context.Background(), "unknown", "https://example.invalid", run); err == nil {
		t.Fatal("unsupported platform must return an error")
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	err := openBrowserCommand(ctx, "linux", "https://example.invalid", func(commandCtx context.Context, _ string, _ ...string) error {
		cancel()
		<-commandCtx.Done()
		return errors.New("killed")
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("command must inherit flow cancellation: %v", err)
	}
}
