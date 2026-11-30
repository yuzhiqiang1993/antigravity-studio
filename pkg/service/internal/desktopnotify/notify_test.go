package desktopnotify

import (
	"bytes"
	"context"
	"errors"
	"log"
	"reflect"
	"strings"
	"testing"
)

func TestDesktopNotificationTextIsData(t *testing.T) {
	const title = "--中文标题 ' \" \\ & % !"
	const message = "正文\n第二行\r\n' \" \\ & % ! $(not-a-command)"
	failure := errors.New("fake command failed")
	for _, goos := range []string{"darwin", "linux"} {
		t.Run(goos, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var script string
			for i, text := range [][2]string{{"first title", "first message"}, {title, message}} {
				title, message := text[0], text[1]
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
						if i == 0 {
							script = args[1]
						} else if args[1] != script {
							t.Fatal("changing notification text changed the executed script")
						}
					}
					return failure
				})
				if !errors.Is(err, failure) {
					t.Fatalf("lost command failure: %v", err)
				}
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
