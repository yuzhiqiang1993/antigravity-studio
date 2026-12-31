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

func TestOfficialAccountPickerShowsFollowModeAndMasksAccount(t *testing.T) {
	email := "workspace@example.invalid"
	host := []model.HostDetailedStatus{{Type: model.HostTypeApp, IsRunning: true, IsInstalled: true, ActiveEmail: &email}}
	accounts := []model.AccountInfo{{ID: "main", Profile: model.AccountProfile{Email: email}, HasUsableCredential: true}}
	for _, tc := range []struct {
		name, explicit string
		private        bool
	}{{"follow", "", false}, {"private", "", true}, {"chosen", "main", false}} {
		t.Run(tc.name, func(t *testing.T) {
			src := resolveSource(model.AppConfig{OfficialCatalogAccountID: tc.explicit}, host, nil, accounts, nil)
			v, tt := testScreen(t, &snapshot{source: src}, tc.private)
			if tt.HasText(v.T("modelsOfficialAccountFollowHost")) != (tc.explicit == "") || !tt.HasText(v.Mask(email)) {
				t.Fatalf("wrong account mode: %v", tt.Texts())
			}
			if err := tt.Click(v.T("modelsOfficialAccountLabel")); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			if !tt.HasText(v.T("modelsOfficialAccountFollowHost")) || tc.private && tt.HasText(email) {
				t.Fatal("account menu mode or privacy mismatch")
			}
		})
	}
}
