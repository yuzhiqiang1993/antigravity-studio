package experiments

import (
	"maps"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestPausedEditsKeepSavedOverrides(t *testing.T) {
	paused := model.HostExperimentsConfig{Overrides: map[string]bool{"enable-developer-mode": true, "custom-saved": false}}
	edited := updated(paused, allItems[1:2], true)
	if edited.Enabled || !edited.Overrides["enable-developer-mode"] || !edited.Overrides["enable-i18n"] {
		t.Fatalf("paused edit resumed or lost saved flags: %+v", edited)
	}
	if value, ok := edited.Overrides["custom-saved"]; !ok || value {
		t.Fatal("custom saved flag was dropped")
	}
	if !maps.Equal(paused.Overrides, map[string]bool{"enable-developer-mode": true, "custom-saved": false}) {
		t.Fatal("edit mutated original snapshot")
	}
	empty := updated(model.HostExperimentsConfig{Overrides: map[string]bool{"enable-developer-mode": true}}, allItems[:1], false)
	if empty.Enabled || len(empty.Overrides) != 0 {
		t.Fatal("removing the last paused selection must return to the empty state")
	}
	fresh := updated(empty, allItems[:1], true)
	if !fresh.Enabled || !fresh.Overrides["enable-developer-mode"] {
		t.Fatal("a new selection after clearing must enable normally")
	}
}

func TestBatchEnableRequiresConfirmation(t *testing.T) {
	var v *panel
	tt := ui.NewTester(func() {
		v = newPanel(kit.NewPage(nil, nil, "zh-CN", false, nil))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(v.content)
	}, 1040, 720)
	defer tt.Close()
	v.accept(model.HostExperimentsConfig{}, 1)
	v.enableItems(allItems, "save")
	tt.Frame()
	if !tt.HasText(v.T("settingsHostFlagsEnableConfirmTitle")) || !tt.HasText(v.T("settingsHostFlagsEnableConfirmDetail")) {
		t.Fatal("bulk enable skipped the confirmation")
	}
	if err := tt.Click(v.T("commonCancel")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText(v.T("settingsHostFlagsEnableConfirmTitle")) {
		t.Fatal("cancel did not dismiss the confirmation")
	}
	v.toggleGroup(groups[0], true)
	tt.Frame()
	if !tt.HasText(v.T("settingsHostFlagsEnableConfirmTitle")) {
		t.Fatal("higher-impact group skipped the confirmation")
	}
	if countSelected(*v.saved.Peek(), allItems) != 0 {
		t.Fatal("unconfirmed action changed selections")
	}
}

func TestDetailsSeparateSavedAndAppliedFlags(t *testing.T) {
	var v *panel
	tt := ui.NewTester(func() {
		v = newPanel(kit.NewPage(nil, nil, "zh-CN", false, nil))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(v.content)
	}, 1080, 900)
	defer tt.Close()
	v.accept(model.HostExperimentsConfig{Overrides: map[string]bool{"custom-saved": false}}, 1)
	v.status.Set(&model.HostExperimentsStatus{LastInterceptedAtMs: 1000, LastAppliedCount: 1, LastChanges: []model.HostExperimentChange{{Name: "use-aicode-mendel", From: new(true), To: false, Source: "routing"}}})
	tt.Frame()
	if tt.HasText("custom-saved = false") {
		t.Fatal("details dialog should start closed")
	}
	if err := tt.Click(v.T("settingsHostFlagsDetails")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("custom-saved = false") || !tt.HasText("use-aicode-mendel") || !tt.HasText(v.T("settingsHostFlagsSourceRouting")) || !tt.HasText("true → false") {
		t.Fatal("saved custom flags or routing modifications are missing", tt.Texts())
	}
	v.status.Set(&model.HostExperimentsStatus{LastInterceptedAtMs: 2000, LastError: "upstream error", LastChanges: []model.HostExperimentChange{{Name: "old-success", To: true}}})
	tt.Frame()
	if tt.HasText("old-success") || !tt.HasText(v.T("settingsHostFlagsResponseError")) {
		t.Fatal("failed response presented stale successful changes")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if v.details.Peek() || tt.HasText("custom-saved = false") || tt.Animating() {
		t.Fatal("escape did not dismiss details dialog cleanly")
	}
	if len(tt.Untracked()) > 0 || len(tt.OwnedWrites()) > 0 {
		t.Fatal("details contain untracked reads or render-time writes")
	}
}
