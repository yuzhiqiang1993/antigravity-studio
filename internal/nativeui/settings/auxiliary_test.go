package settings

import (
	"reflect"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestAuxiliaryOverviewKeepsRoutesAndResearchRules(t *testing.T) {
	for _, private := range []bool{false, true} {
		t.Run(map[bool]string{false: "normal", true: "private"}[private], func(t *testing.T) {
			cfg := model.AppConfig{AITitleModel: "private-title", ComposerHUD: model.ComposerHUDConfig{OptimizeModel: "private-optimize"}, SubagentModelPolicy: model.SubagentModelPolicy{Mode: model.SubagentModelModeInherit, RoleRules: []model.SubagentRoleRule{
				{Match: "role:research", Enabled: false, Mode: model.SubagentModelModeCustom, ModelID: new("disabled-research")},
				{Match: "role:research", Enabled: true, Mode: model.SubagentModelModeCustom, ModelID: new("private-research")},
				{Match: "role:coder", Enabled: true, Mode: model.SubagentModelModeCustom, ModelID: new("private-coder")},
			}}, PolicyGuardianModelPolicy: model.PolicyGuardianModelPolicy{Mode: model.SubagentModelModeInherit}}
			var e *editor
			var route string
			var target kit.Destination
			tt := ui.NewTester(func() {
				p := kit.NewPage(nil, nil, "en-US", private, nil)
				p.Jump = func(next string, d kit.Destination) { route, target = next, d }
				e = newEditor(p)
				e.tab = ui.NewSignal(routingTab)
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(e.content)
			}, 1080, 820)
			defer tt.Close()
			e.accept(preferences(cfg))
			e.typeName.Set("LocalWorker")
			e.path.Set("draft-prices.json")
			original := cfg
			original.SubagentModelPolicy.RoleRules = append([]model.SubagentRoleRule(nil), cfg.SubagentModelPolicy.RoleRules...)
			tt.Frame()
			summary := e.auxiliarySummary("research")
			if !private && (e.auxiliarySummary("title") != cfg.AITitleModel || e.auxiliarySummary("optimize") != cfg.ComposerHUD.OptimizeModel) {
				t.Fatal("saved auxiliary model references were lost in the preferences snapshot")
			}
			if private {
				for _, purpose := range []string{"title", "optimize", "research", "guardian"} {
					if strings.Contains(e.auxiliarySummary(purpose), "private-") {
						t.Fatal("private auxiliary summary leaked a custom route")
					}
				}
			} else if !strings.Contains(summary, "private-research") || strings.Contains(summary, "disabled-research") {
				t.Fatal("enabled research role was not shown", summary)
			}
			e.models.Set(&catalog{routes: options{labels: map[string]string{cfg.AITitleModel: "Example title model"}}})
			if title := e.auxiliarySummary("title"); (title == "Example title model") == private {
				t.Fatalf("auxiliary label ignored model catalog or privacy setting: %q", title)
			}
			fallback := preferences(cfg)
			fallback.SubagentModelPolicy.RoleRules = nil
			e.saved.Set(&fallback)
			if summary := e.auxiliarySummary("research"); !strings.Contains(summary, e.T("settingsSubagentModeInherit")) {
				t.Fatal("research did not show the global subagent fallback", summary)
			}
			e.accept(preferences(cfg))
			click := func(key string) {
				t.Helper()
				if err := tt.Click(e.T(key)); err != nil {
					t.Fatal(err)
				}
				tt.Advance(time.Second)
			}
			click("settingsAuxOpenTitle")
			if route != "composer" || target.ComposerSetting != "title" {
				t.Fatalf("title destination=%s %+v", route, target)
			}
			click("settingsAuxOpenOptimize")
			if route != "composer" || target.ComposerSetting != "optimize" {
				t.Fatalf("optimize destination=%s %+v", route, target)
			}
			click("settingsAuxOpenResearch")
			if e.tab.Peek() != routingTab || !e.rulesOpen.Peek() {
				t.Fatal("research rules did not open")
			}
			click("commonClose")
			e.selectTab(routingTab)
			tt.Frame()
			click("settingsAuxOpenGuardian")
			if e.tab.Peek() != routingTab || e.Spotlight.Peek().ID != "guardian" {
				t.Fatal("guardian destination was not focused")
			}
			if e.typeName.Peek() != "LocalWorker" || e.path.Peek() != "draft-prices.json" {
				t.Fatal("navigation discarded an existing draft")
			}
			if !reflect.DeepEqual(cfg, original) || e.pending.Peek() != nil {
				t.Fatal("opening an entry changed saved routing")
			}
			if issues := append(tt.Untracked(), tt.OwnedWrites()...); len(issues) > 0 {
				t.Fatal(issues)
			}
		})
	}
}

func TestAuxiliaryPreferencesKeepReferencesWithoutReplacingHUD(t *testing.T) {
	current := model.AppConfig{Language: "en-US", AITitleModel: "saved-title", ComposerHUD: model.ComposerHUDConfig{OptimizeModel: "saved-optimize", OptimizeCustomPrompt: "private instructions", PredictionModel: "other-model"}}
	originalHUD := current.ComposerHUD
	before := preferences(current)
	if before.AITitleModel != "saved-title" || !reflect.DeepEqual(before.ComposerHUD, model.ComposerHUDConfig{OptimizeModel: "saved-optimize"}) {
		t.Fatal("UI preferences must retain only the auxiliary model references")
	}
	d := field(&before, func(c *model.AppConfig) *string { return &c.Language }, "zh-CN")
	saved, err := commit(d, nil, func() model.AppConfig { return current }, func(next model.AppConfig) error { current = next; return nil })
	if err != nil || current.Language != "zh-CN" || current.AITitleModel != "saved-title" || !reflect.DeepEqual(current.ComposerHUD, originalHUD) {
		t.Fatal("an unrelated setting overwrote the full HUD configuration", err)
	}
	if saved.AITitleModel != "saved-title" || saved.ComposerHUD.OptimizeModel != "saved-optimize" || saved.ComposerHUD.OptimizeCustomPrompt != "" {
		t.Fatal("committed UI snapshot lost references or retained private HUD fields")
	}
	current.AITitleModel = ""
	current.ComposerHUD.OptimizeModel = ""
	if cfg := preferences(current); cfg.AITitleModel != "" || cfg.ComposerHUD.OptimizeModel != "" {
		t.Fatal("default auxiliary references were not preserved")
	}
}
