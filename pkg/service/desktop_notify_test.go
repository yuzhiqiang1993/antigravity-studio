package service

import (
	"bytes"
	"context"
	"errors"
	"log"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestDesktopNotificationTextIsData(t *testing.T) {
	const title = "--中文标题 ' \" \\ & % !"
	const message = "正文\n第二行\r\n' \" \\ & % ! $(not-a-command)"
	failure := errors.New("fake command failed")
	for _, goos := range []string{"darwin", "linux"} {
		t.Run(goos, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			err := sendDesktopNotificationCommand(ctx, goos, title, message, func(gotCtx context.Context, name string, args ...string) error {
				if gotCtx != ctx {
					t.Fatal("command lost its context")
				}
				if goos == "linux" {
					if name != "notify-send" || !reflect.DeepEqual(args, []string{"--", title, message}) {
						t.Fatalf("notify-send changed raw arguments: %q %q", name, args)
					}
				} else {
					if name != "osascript" || len(args) != 5 || args[0] != "-e" || args[2] != "--" || args[3] != title || args[4] != message {
						t.Fatalf("osascript changed raw arguments: %q %q", name, args)
					}
					if strings.Contains(args[1], title) || strings.Contains(args[1], message) {
						t.Fatal("notification data was interpolated into AppleScript")
					}
				}
				return failure
			})
			if !errors.Is(err, failure) {
				t.Fatalf("lost command failure: %v", err)
			}
		})
	}
	if err := sendDesktopNotificationCommand(context.Background(), "windows", title, message, func(context.Context, string, ...string) error {
		t.Fatal("Windows must not fall back to a shell command")
		return nil
	}); err == nil {
		t.Fatal("unsupported command route must not report success")
	}
}

func TestNativeDesktopNotificationLifecycleAndFailure(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previous) })
	const title, message = "中文 ' \" \\", "message\n& % !"
	var queued func()
	called := false
	schedule := func(fn func()) { queued = fn }
	show := func(gotTitle, gotMessage string) error {
		called = true
		if gotTitle != title || gotMessage != message {
			t.Fatal("native notification text changed")
		}
		return errors.New("private notification content")
	}
	queueNativeDesktopNotification(context.Background(), title, message, false, schedule, show)
	if queued != nil || called || !strings.Contains(logs.String(), "not ready") {
		t.Fatal("unready application must skip native calls with a diagnosis")
	}
	queueNativeDesktopNotification(context.Background(), title, message, true, schedule, show)
	if queued == nil || called {
		t.Fatal("notification must run only inside the scheduled main-thread callback")
	}
	queued()
	if !called || !strings.Contains(logs.String(), "native notification failed") {
		t.Fatal("native failure was not diagnosed")
	}
	if strings.Contains(logs.String(), "private notification content") {
		t.Fatal("notification failure log must not include arbitrary error text")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	called = false
	queueNativeDesktopNotification(ctx, title, message, true, schedule, show)
	cancel()
	queued()
	if called {
		t.Fatal("queued notification ran after service cancellation")
	}
}

func TestDesktopNotificationUsesServiceLifecycle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &StudioService{lifecycleCtx: ctx, lifecycleCancel: cancel}
	previous := desktopNotifier
	started := make(chan struct{})
	finished := make(chan struct{})
	desktopNotifier = func(gotCtx context.Context, _, _ string) {
		close(started)
		<-gotCtx.Done()
		close(finished)
	}
	t.Cleanup(func() { desktopNotifier = previous })
	s.notifyDesktop("fake notification")
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("notification task did not start")
	}
	closed := make(chan struct{})
	go func() {
		s.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("service close failed to cancel and join the notification")
	}
	select {
	case <-finished:
	default:
		t.Fatal("service closed before the notification task finished")
	}
	s.notifyDesktop("must be ignored after close")
}
