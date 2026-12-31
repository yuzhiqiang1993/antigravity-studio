package control

import (
	"bytes"
	"encoding/json"
	"flag"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
)

func TestSettingsHelpIsLocalAndComplete(t *testing.T) {
	fs, _ := newSettingsFlags()
	if !strings.Contains(rootHelpText, "settings --help") {
		t.Error("根帮助缺少设置入口")
	}
	for _, arg := range []string{"--help", "-h", "help"} {
		var out, stderr bytes.Buffer
		state := filepath.Join(t.TempDir(), "missing.json")
		code := RunCLI([]string{"settings", arg}, &out, &stderr, strings.NewReader(""), WithStatePath(state), func(c *Client) {
			c.startStudio = func(*wire.StateFile) error {
				t.Fatal("查看帮助不应启动 Studio")
				return nil
			}
		})
		if code != 0 || stderr.Len() != 0 || !strings.Contains(out.String(), "studioctl settings") {
			t.Fatalf("settings %s 退出码 %d，错误 %s", arg, code, stderr.String())
		}
		fs.VisitAll(func(f *flag.Flag) {
			if f.Usage == "" || !strings.Contains(out.String(), "--"+f.Name) || !strings.Contains(out.String(), f.Usage) {
				t.Errorf("帮助遗漏 --%s 或其说明", f.Name)
			}
		})
	}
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
