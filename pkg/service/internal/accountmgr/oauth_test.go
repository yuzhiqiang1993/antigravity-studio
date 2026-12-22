package accountmgr

import (
	"reflect"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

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
