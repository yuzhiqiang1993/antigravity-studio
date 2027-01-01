package relay

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestScenarioSelectionPreviewsOnlyStrategyChange(t *testing.T) {
	v, tt := testPage(t, false)
	latest := *v.live.Peek()
	latest.revision++
	latest.config.Enabled = false
	latest.config.SetQuotaThresholds(10, 2)
	v.accept(&latest)
	tt.Frame()
	d := v.editor.Peek()
	before := d.value()
	if !tt.HasText(v.T("relayDialogStrategySceneHint")) {
		t.Fatal("missing scheduling scenario guidance")
	}
	for _, opt := range strategies {
		click(t, tt, v.T(opt.label))
		after := d.value()
		if after.Strategy != opt.id {
			t.Fatalf("scenario selected %s, want %s", after.Strategy, opt.id)
		}
		after.Strategy = before.Strategy
		if !reflect.DeepEqual(after, before) || !reflect.DeepEqual(v.live.Peek().config, latest.config) {
			t.Fatal("scenario changed thresholds, enabled state, exclusions or saved configuration")
		}
		preview := v.T("relayDialogStrategyChangePreview", "from", v.T("accountsPoolStrategyRelay"), "to", v.T(opt.label))
		if opt.id != model.StrategyFailoverRelay && !tt.HasText(preview) {
			t.Fatalf("missing change preview %q", preview)
		}
	}
	click(t, tt, v.T("accountsPoolStrategyRelay"))
	if d.dirty() || tt.HasText(v.T("relayDialogStrategyChangePreview", "from", v.T("accountsPoolStrategyRelay"), "to", v.T("accountsPoolStrategyRelay"))) {
		t.Fatal("restoring the saved strategy left a pending change")
	}
}

func TestPreviewUsesEffectiveDraftWithoutSaving(t *testing.T) {
	v, tt := testPage(t, true)
	d := v.editor.Peek()
	click(t, tt, v.T("accountsPoolStrategyResetFirst"))
	before := d.value()
	click(t, tt, v.T("relayPreviewTitle"))
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText(v.T("relayPreviewHint")) || !tt.HasText(v.T("accountsPoolStrategyResetFirst")) {
		t.Fatal("missing draft strategy")
	}
	if strings.Contains(strings.Join(tt.Texts(), " "), "primary@example.invalid") {
		t.Fatal("preview revealed host identity")
	}
	button, ok := tt.AccessNamed(v.T("relayPreviewRun"))
	if !ok || !button.Disabled {
		t.Fatal("empty model must not be simulated")
	}
	click(t, tt, v.T("providerModelIdLabel"))
	tt.Type("gemini-2.5-pro")
	tt.Frame()
	if button, ok = tt.AccessNamed(v.T("relayPreviewRun")); !ok || button.Disabled {
		t.Fatal("model input did not enable simulation")
	}
	click(t, tt, v.T("commonClose"))
	tt.Advance(300 * time.Millisecond)
	if !sameConfig(before, d.value()) || v.live.Peek().config.Strategy != model.StrategyFailoverRelay || !d.dirty() {
		t.Fatal("preview changed the draft or saved strategy")
	}
}

func TestPreviewRequiresCurrentHostAndConfig(t *testing.T) {
	v, tt := testPage(t, true)
	tt.SetReduceMotion(true)
	click(t, tt, v.T("accountsPoolStrategyResetFirst"))
	click(t, tt, v.T("relayPreviewTitle"))
	click(t, tt, v.T("providerModelIdLabel"))
	tt.Type("sample-model")
	latest := *v.live.Peek()
	latest.members = latest.members[1:]
	v.accept(&latest)
	tt.Frame()
	blocked := func() bool {
		button, ok := tt.AccessByRole(ui.RoleButton, v.T("relayPreviewRun"))
		if !ok {
			t.Fatal("试算按钮不可访问")
		}
		return button.Disabled
	}
	if !blocked() || !tt.HasText(v.T("modelsOfficialAccountMissing")) {
		t.Fatal("宿主被移除，应保留输入并要求重新选择")
	}
	if err := tt.Focus(v.T("browserAccountChoose")); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeySpace)
	tt.Key(0, ui.KeyHome)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	host, ok := tt.AccessByRole(ui.RolePopUpButton, v.T("relayDialogHostAccount"))
	if blocked() || !ok || host.Value != v.displayEmail(latest.members[0].email) {
		t.Fatal("键盘重选宿主后仍不能试算")
	}
	conflict := latest
	conflict.config.RateLimitCooldownSeconds++
	v.accept(&conflict)
	tt.Frame()
	if !blocked() || !tt.HasText(v.T("accountsRelayConfigStale")) {
		t.Fatal("同版本配置冲突时试算与保存应一并阻止")
	}
}
