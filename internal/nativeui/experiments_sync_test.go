package nativeui

import (
	"maps"
	"testing"
	"testing/synctest"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/experiments"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestExperimentPauseResumeAndClearUseSavedSelections(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, bus := windowService(t)
		initial := model.HostExperimentsConfig{Enabled: true, Overrides: map[string]bool{"enable-developer-mode": true, "custom-saved": false}}
		if err := svc.SaveHostExperimentsConfig(initial); err != nil {
			t.Fatal(err)
		}

		var p *kit.Page
		tt := ui.NewTester(func() {
			p = kit.NewPage(svc, bus, "zh-CN", false, nil)
			experiments.View(p)
		}, 1080, 720)
		defer tt.Close()
		settle := func() {
			for range 5 {
				synctest.Wait()
				tt.Frame()
			}
		}
		settle()
		click := func(label string) {
			t.Helper()
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			settle()
		}
		click(p.T("settingsHostFlagsPause"))
		got := svc.GetConfig().HostExperiments
		if got.Enabled || !maps.Equal(got.Overrides, initial.Overrides) {
			t.Fatalf("pause changed selection: %+v", got)
		}
		item, ok := tt.AccessByRole(ui.RoleCheckBox, p.T("settingsHostI18nTitle"))
		if !ok || item.Offscreen {
			t.Fatal("missing experiment while paused")
		}
		tt.ClickAt(item.Bounds.Center())
		settle()
		got = svc.GetConfig().HostExperiments
		if got.Enabled || !got.Overrides["enable-i18n"] || !got.Overrides["enable-developer-mode"] {
			t.Fatalf("paused edit resumed or lost selection: %+v", got)
		}
		click(p.T("settingsHostFlagsResume"))
		if !svc.GetConfig().HostExperiments.Enabled || !maps.Equal(got.Overrides, svc.GetConfig().HostExperiments.Overrides) {
			t.Fatal("resume changed saved flags")
		}
		click(p.T("settingsHostFlagsClear"))
		click(p.T("commonCancel"))
		if len(svc.GetConfig().HostExperiments.Overrides) != 3 {
			t.Fatal("cancel cleared saved flags")
		}
		click(p.T("settingsHostFlagsClear"))
		if !tt.HasText(p.T("settingsHostFlagsClearDetail")) {
			t.Fatal("清空操作未告知影响范围")
		}
		click(p.T("settingsHostFlagsClear"))
		got = svc.GetConfig().HostExperiments
		if got.Enabled || len(got.Overrides) != 0 {
			t.Fatalf("clear kept saved flags: %+v", got)
		}
	})
}
