package relay

import (
	"reflect"
	"testing"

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
