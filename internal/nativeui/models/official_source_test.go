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
	accounts := []model.AccountInfo{
		{ID: "main", Profile: model.AccountProfile{Email: email}, HasUsableCredential: true},
		{ID: "extra", Profile: model.AccountProfile{Email: "extra@example.invalid", Tier: model.TierUltra}, UltraTier: model.UltraTier20x, HasUsableCredential: true},
	}
	quotas := map[string]model.AccountQuotaSnapshot{"main": {Tier: model.TierPro, HasAdvancedModelsCohort: true}}
	for _, tc := range []struct {
		name, explicit string
		private        bool
	}{{"follow", "", false}, {"private", "", true}, {"chosen", "main", false}} {
		t.Run(tc.name, func(t *testing.T) {
			src := resolveSource(model.AppConfig{OfficialCatalogAccountID: tc.explicit}, host, nil, accounts, quotas)
			v, tt := testScreen(t, &snapshot{source: src}, tc.private)
			if tt.HasText(v.T("modelsOfficialAccountFollowHost")) != (tc.explicit == "") || !tt.HasText(v.Mask(email)) {
				t.Fatalf("wrong account mode: %v", tt.Texts())
			}
			if !tt.HasExactText(v.T("accountsTierPro")) {
				t.Fatal("账号按钮未使用账号页的套餐标签")
			}
			if err := tt.Click(v.T("modelsOfficialAccountLabel")); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			if !tt.HasExactText("ULTRA 20×") || tt.HasExactText(model.TierPro) {
				t.Fatalf("账号列表未使用细分套餐徽章 %v", tt.Texts())
			}
			if !tt.HasText(v.T("modelsOfficialAccountFollowHost")) || tc.private && (tt.HasText(email) || tt.HasText(accounts[1].Profile.Email)) {
				t.Fatal("account menu mode or privacy mismatch")
			}
		})
	}
}
