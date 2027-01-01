package models

import (
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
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

func TestOfficialAccountSearchNavigation(t *testing.T) {
	src := catalogSource{key: sourceKey{explicit: "18", account: "18"}}
	for i := range 24 {
		id := strconv.Itoa(i)
		src.accounts = append(src.accounts, catalogAccount{id: id, email: "studio" + id + "@example.test", tier: model.TierPro})
	}
	src.accounts = append(src.accounts, catalogAccount{id: "invalid", email: "expired@example.test", blocked: true, badge: "accountsBadgeExpired"})
	var v *screen
	var chosen []string
	tt := ui.NewTester(func() {
		v = newScreen(kit.NewPage(nil, nil, "zh-CN", false, nil))
		open := ui.NewSignal(false)
		trigger := ui.Button("Picker").OnClick(func() { open.Set(true) })
		ui.PopoverBase(trigger, open, func(panel ui.Element) {
			v.accountMenu(src, panel, 48, func(id string) { chosen = append(chosen, id); open.Set(false) })
		}, sourcePlacement)
	}, 800, 600)
	defer tt.Close()
	show := func() {
		t.Helper()
		if err := tt.Click("Picker"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
	}
	show()
	if !tt.HasExactText("studio18@example.test") {
		t.Fatal("未置顶手动指定的账号")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(chosen) > 0 {
		t.Fatal("打开后直接回车不应切换来源")
	}
	tt.Type("expired")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(chosen) != 0 || !tt.HasText(v.T("accountsBadgeExpired")) {
		t.Fatalf("不可用账号被选中或原因缺失 %v %v", chosen, tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !tt.HasText("studio18@example.test") {
		t.Fatal("第一次 Esc 应清空搜索并恢复列表", tt.Texts())
	}
	tt.Type("nomatch")
	tt.Frame()
	if !tt.HasText(v.T("accountsNoMatchingAccounts")) {
		t.Fatal("没有空结果提示")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if !tt.Focused("Picker") {
		t.Fatal("关闭后未还焦")
	}
	show()
	tt.Type("StuDio2")
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Second)
	if len(chosen) != 1 || chosen[0] != "20" || !tt.Focused("Picker") {
		t.Fatalf("键盘选择或还焦失败 %v %v", chosen, tt.Texts())
	}
	show()
	for range 18 {
		tt.Key(0, ui.KeyDown)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Second)
	if len(chosen) != 2 || chosen[1] != "17" {
		t.Fatalf("快速选择未挂载选项失败 %v", chosen)
	}
	show()
	tt.Type("pRo")
	tt.Frame()
	if err := tt.Click("studio0@example.test"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if len(chosen) != 3 || chosen[2] != "0" {
		t.Fatal("套餐筛选后点击错误", chosen)
	}
	if len(tt.OwnedWrites())+len(tt.Untracked()) != 0 {
		t.Fatal(tt.OwnedWrites(), tt.Untracked())
	}
}

func TestOfficialSearchSurvivesCatalogUpdate(t *testing.T) {
	var src catalogSource
	for i := range 10 {
		id := strconv.Itoa(i)
		src.accounts = append(src.accounts, catalogAccount{id: id, email: "hidden" + id + "@example.test"})
	}
	v, tt := testScreen(t, &snapshot{source: src}, true)
	if err := tt.Click(v.T("modelsOfficialAccountLabel")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if tt.HasText(src.accounts[0].email) {
		t.Fatal("展开菜单泄露邮箱")
	}
	tt.Type("hidden0")
	tt.Frame()
	v.data.Set(&snapshot{source: src, nodeIssue: "offline"})
	tt.Frame()
	if !tt.Focused(v.T("modelsOfficialAccountSearch")) || !tt.HasText(v.T("accountsNoMatchingAccounts")) {
		t.Fatalf("更新打断搜索，或隐私搜索命中了未遮罩内容 %v", tt.Texts())
	}
}
