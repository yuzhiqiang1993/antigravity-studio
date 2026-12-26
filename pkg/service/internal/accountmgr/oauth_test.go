package accountmgr

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestOAuthBrowserBindingRequiresSelectedBrowser(t *testing.T) {
	target := model.BrowserLaunchTarget{Mode: model.BrowserTargetSystemProfile, BrowserID: "chrome", ProfileDirectory: "Profile 2"}
	for _, tc := range []struct {
		name                                         string
		copyOnly, fallback, failed, reauth, wantBind bool
	}{
		{name: "指定环境成功打开", wantBind: true},
		{name: "仅复制链接", copyOnly: true},
		{name: "回退到系统浏览器", fallback: true},
		{name: "启动失败", failed: true},
		{name: "重新授权", reauth: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pending := "older"
			s := Service{OAuth: auth.NewOAuthFlowManager(nil)}
			defer s.CancelOAuthFlow()
			s.ClearPendingOAuthBind = func() { pending = "" }
			s.SetPendingOAuthBind = func(state string, got model.BrowserLaunchTarget) {
				if got != target || state == "" {
					t.Fatal("绑定目标或授权轮次错误")
				}
				pending = state
			}
			s.OpenBrowserURL = func(_ context.Context, _ string, id string, got *model.BrowserLaunchTarget) (model.ExternalURLOpenResult, error) {
				if tc.copyOnly || got == nil || *got != target || (id == "account") != tc.reauth {
					t.Fatal("打开了错误的账号或浏览器")
				}
				if tc.failed {
					return model.ExternalURLOpenResult{}, errors.New("browser unavailable")
				}
				return model.ExternalURLOpenResult{Opened: true, UsedFallback: tc.fallback}, nil
			}
			var account *model.AccountInfo
			if tc.reauth {
				account = &model.AccountInfo{ID: "account"}
			}
			resp, err := s.startOAuth(account, model.StartOAuthBrowserOptions{OpenBrowser: !tc.copyOnly, Target: &target, AutoBindAccount: true})
			if err != nil || resp == nil || resp.AuthURL == "" {
				t.Fatal("应保留手动授权入口")
			}
			if (pending != "") != tc.wantBind || tc.wantBind && pending != resp.State {
				t.Fatal("自动绑定未按本次打开结果处理")
			}
			if !tc.copyOnly && (resp.BrowserOpen == nil || resp.BrowserOpen.UsedFallback != tc.fallback || resp.BrowserOpen.Opened == tc.failed) {
				t.Fatal("未返回正确的打开结果")
			}
		})
	}
}

func TestReauthorizeExistingAccountKeepsLocalState(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	primary := model.AccountInfo{ID: "primary", IsActive: true, Profile: model.AccountProfile{Email: "primary@example.org"}, Tokens: model.OAuthTokens{RefreshToken: "primary"}}
	old := model.AccountInfo{
		ID: "local-id", Profile: model.AccountProfile{Email: "same@example.org", Tier: model.TierUltra, PlanName: new("Ultra")},
		ClaudeStatus: model.ProviderStatusRestricted,
		Tokens:       model.OAuthTokens{RefreshToken: "old", AICodeScope: model.AICodeScopeMissing},
		AddedAt:      1, LastRefreshedAt: 2, IsPinned: true, SortOrder: 3, Tags: []string{"local"},
		CustomNote: new("note"), ProxyConfig: &model.AccountProxyConfig{Host: "proxy.invalid"}, UltraTier: model.UltraTier20x,
	}
	if err := accounts.SaveAccounts([]model.AccountInfo{primary, old}); err != nil {
		t.Fatal(err)
	}
	if !ForIPC(old).NeedsAICodeReauth {
		t.Fatal("未提示需要补授权的个人账号")
	}
	s := Service{Accounts: accounts, EnforceRelay: func() {}}
	fresh := &model.AccountInfo{
		ID: "generated", Profile: model.AccountProfile{Email: "SAME@example.org", Tier: model.TierPro, PlanName: new("Google AI Pro")}, IsActive: true,
		ClaudeStatus: model.ProviderStatusAvailable,
		Tokens:       model.OAuthTokens{RefreshToken: "new", AccessToken: "access", AICodeScope: model.AICodeScopeGranted},
		AddedAt:      4, LastRefreshedAt: 4,
	}
	accessOnly := *fresh
	accessOnly.Tokens.RefreshToken = ""
	if _, err := s.commitSignIn(&accessOnly); err == nil || accounts.GetAccountByEmail(old.Profile.Email).Tokens != old.Tokens {
		t.Fatal("仅返回短期访问令牌时不能将缺权限的旧授权标记为已修复")
	}
	got, err := s.commitSignIn(fresh)
	if err != nil || got == nil || got.ID != old.ID || got.IsActive || got.NeedsAICodeReauth || got.Tokens != (model.OAuthTokens{}) {
		t.Fatalf("重登没有返回已保存账号的脱敏状态，错误 %v", err)
	}
	if got.Profile.Tier != old.Profile.Tier || !reflect.DeepEqual(got.Profile.PlanName, old.Profile.PlanName) || got.ClaudeStatus != old.ClaudeStatus {
		t.Fatal("重登的默认资料覆盖了已确认的套餐或模型筛查结果")
	}
	// 模拟重登前已经取得快照的宿主同步晚于重登写入。
	old.LastRefreshedAt = 0
	if _, err := accounts.ImportHostSyncedAccount(old); err != nil {
		t.Fatal(err)
	}
	reloaded, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	stored := reloaded.GetAccountByEmail(old.Profile.Email)
	if reloaded.GetActiveAccountID() != primary.ID || len(reloaded.GetAccounts()) != 2 || stored == nil || stored.IsActive ||
		stored.ID != old.ID || stored.AddedAt != old.AddedAt || stored.LastRefreshedAt != fresh.LastRefreshedAt ||
		stored.IsPinned != old.IsPinned || stored.SortOrder != old.SortOrder || stored.UltraTier != old.UltraTier ||
		!reflect.DeepEqual(stored.Tags, old.Tags) || !reflect.DeepEqual(stored.CustomNote, old.CustomNote) ||
		!reflect.DeepEqual(stored.ProxyConfig, old.ProxyConfig) || !reflect.DeepEqual(stored.Tokens, fresh.Tokens) {
		t.Fatal("重登或过期宿主快照覆盖了新凭据、主账号或本地资料")
	}
}
