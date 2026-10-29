package host

import (
	"context"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestHostVersionCheckerPublishesCachedVersion(t *testing.T) {
	checker := NewHostVersionChecker()
	cached := model.HostVersionInfo{
		HostKey:        "app",
		CurrentVersion: "2.28.0",
		LatestVersion:  "2.29.0",
		LastCheckedAt:  time.Now().UnixMilli(),
	}
	checker.cache["app"] = cached

	var resolved model.HostVersionInfo
	checker.SetVersionResolvedCallback(func(hostKey string, info model.HostVersionInfo) {
		if hostKey != "app" {
			t.Fatalf("resolved host = %q", hostKey)
		}
		resolved = info
	})

	got := checker.CheckVersion(context.Background(), "app", "2.28.0", false)
	if got.LatestVersion != cached.LatestVersion || resolved.LatestVersion != cached.LatestVersion {
		t.Fatalf("cache result=%+v resolved=%+v", got, resolved)
	}
}
