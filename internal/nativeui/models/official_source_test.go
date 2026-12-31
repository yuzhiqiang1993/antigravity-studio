package models

import (
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestOfficialHostPickerUsesTranslatedNames(t *testing.T) {
	hosts := []model.HostDetailedStatus{
		{Type: model.HostTypeApp, IsInstalled: true},
		{Type: model.HostTypeCLI, IsInstalled: true},
		{Type: model.HostTypeVSCode, IsInstalled: true, IsRunning: true},
		{Type: model.HostTypeIDE, IsInstalled: true},
	}
	src := resolveSource(model.AppConfig{}, hosts, nil, nil, nil)
	v, tt := testScreen(t, &snapshot{source: src}, false)
	if err := tt.Click(v.T("modelsOfficialHostLabel")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	for _, name := range []string{"Antigravity App", "Antigravity CLI", "VS Code 扩展", "Antigravity IDE"} {
		if !tt.HasText(name) {
			t.Errorf("宿主菜单缺少 %q: %v", name, tt.Texts())
		}
	}
}
