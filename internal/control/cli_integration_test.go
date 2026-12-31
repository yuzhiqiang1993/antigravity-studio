package control

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestControlInstallationStatusIsReadOnly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "Local"))
	h := newTestControlHarness(t)
	if err := os.Mkdir(filepath.Join(home, ".codex"), 0700); err != nil {
		t.Fatal(err)
	}
	check := func(env Envelope, status string) {
		t.Helper()
		if !env.OK {
			t.Fatal(env.Error)
		}
		if bytes.Contains(env.Data, []byte(filepath.Base(home))) || bytes.Contains(env.Data, []byte(h.server.Token())) {
			t.Fatal("installation query exposed a local path or control token")
		}
		var got struct {
			CLIStatus string            `json:"cli_status"`
			Skills    map[string]string `json:"skills"`
		}
		if err := json.Unmarshal(env.Data, &got); err != nil {
			t.Fatal(err)
		}
		if got.CLIStatus != status || got.Skills["codex"] != status {
			t.Fatalf("installation state = %+v, want %s", got, status)
		}
	}
	check(h.cliResult(t, "system", "install-status"), "missing")
	if _, err := h.svc.InstallLocalControlCLI(); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.InstallLocalControlSkills([]string{"codex"}); err != nil {
		t.Fatal(err)
	}
	check(h.mcpResult(t, "studio_system", `{"action":"install_status"}`), "current")
}

func TestSettingsExplicitFalsePreservesOmittedFields(t *testing.T) {
	h := newTestControlHarness(t)
	if env := h.cliResult(t, "settings", "--theme-preview-autoplay", "--card-density", "compact"); !env.OK {
		t.Fatal(env.Error)
	}
	env := h.cliResult(t, "settings", "--theme-preview-autoplay=false", "--card-show-proxy=false")
	var settings settingsSummary
	if !env.OK || json.Unmarshal(env.Data, &settings) != nil || settings.DesktopPreferences == nil {
		t.Fatalf("无效设置响应 %s", env.ErrorCode)
	}
	got := settings.DesktopPreferences
	if got.ThemePreviewAutoplay || got.CardView.ShowProxy || got.CardView.Density != "compact" || !got.CardView.ShowTierBadge {
		t.Fatalf("显式关闭或未指定的选项错误：%+v", got)
	}
}
