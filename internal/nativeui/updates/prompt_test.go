package updates

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestPromptsRespectEnforcementAndVerifiedPackage(t *testing.T) {
	var state Prompts
	r := model.UpdateCheckResult{HasUpdate: true, CurrentVersion: "1.26", LatestVersion: "1.27.0", DownloadURL: "https://example.invalid/app.dmg"}
	check := func(status, file string, want bool) {
		t.Helper()
		snapshot := model.UpdateSnapshot{Release: &r, DownloadState: model.UpdateDownloadState{Status: status, FilePath: file}}
		if state.ShouldOpen(snapshot) != want {
			t.Fatalf("v%s %s %s %q 应提示 %t", r.LatestVersion, r.Enforcement, status, file, want)
		}
	}
	if state.ShouldOpen(model.UpdateSnapshot{}) {
		t.Fatal("空快照误提示")
	}
	check("idle", "", false)
	r.Enforcement = model.UpdateEnforcementRecommended
	check("downloading", "", true)
	check("downloading", "", false)
	check("completed", "stale.dmg", false)
	check("completed", "app.dmg", true)
	check("completed", "app.dmg", false)
	r.Enforcement = model.UpdateEnforcementRequired
	check("idle", "", true)
	check("idle", "", true)
	r.HasUpdate = false
	check("idle", "", false)
	r.HasUpdate, r.Enforcement, r.LatestVersion = true, model.UpdateEnforcementNone, "2.0.0"
	check("downloading", "", false)
	check("idle", "", true)
	check("failed", "", false)
	check("completed", "app.dmg", true)
	check("completed", "app.dmg", false)
}

func TestSignificantlyBehind(t *testing.T) {
	for _, test := range []struct {
		current, latest string
		want            bool
	}{
		{"v1.25.0", " V1.27.0+build.1 ", true}, {"1.26.0", "1.27.0", false},
		{"1.25.0-beta", "1.27", true}, {"1.999", "2.0.0-rc.1", true},
		{"2.0", "1.99", false}, {"1", "2.0.0", false}, {"1.0.x", "2.0.0", false},
		{"", "2.0.0", false}, {"1.0.0", "v1..0", false}, {"1.0.0", "1.2.0", true},
	} {
		if significantlyBehind(test.current, test.latest) != test.want {
			t.Errorf("%q → %q 应为 %t", test.current, test.latest, test.want)
		}
	}
}
