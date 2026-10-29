package service

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

func TestUpdateCloudCodeHostVersionOnlyAdvancesAppVersion(t *testing.T) {
	original := network.CloudCodeHostVersion()
	t.Cleanup(func() { network.SetCloudCodeHostVersion(original) })
	if !network.SetCloudCodeHostVersion("2.28.0") {
		t.Fatal("failed to set baseline")
	}

	for _, tt := range []struct {
		host, version string
		wantChanged   bool
		wantVersion   string
	}{
		{"ide", "9.0.0", false, "2.28.0"},
		{"app", "2.27.9", false, "2.28.0"},
		{"app", "invalid", false, "2.28.0"},
		{"app", "999invalid", false, "2.28.0"},
		{"app", "2.29.0", true, "2.29.0"},
		{"app", "2.28.5", false, "2.29.0"},
	} {
		if changed := updateCloudCodeHostVersion(tt.host, tt.version); changed != tt.wantChanged {
			t.Fatalf("update(%q, %q) changed=%v, want %v", tt.host, tt.version, changed, tt.wantChanged)
		}
		if got := network.CloudCodeHostVersion(); got != tt.wantVersion {
			t.Fatalf("update(%q, %q) version=%q, want %q", tt.host, tt.version, got, tt.wantVersion)
		}
	}
}
