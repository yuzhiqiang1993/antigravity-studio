package accountmgr

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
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
	if err := accounts.SetAccountDisabled(old.ID, true); err != nil {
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
	if err != nil || got == nil || got.ID != old.ID || !got.Disabled || got.IsActive || got.NeedsAICodeReauth || got.Tokens != (model.OAuthTokens{}) {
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
	if reloaded.GetActiveAccountID() != primary.ID || len(reloaded.GetAccounts()) != 2 || stored == nil || !stored.Disabled || stored.IsActive ||
		stored.ID != old.ID || stored.AddedAt != old.AddedAt || stored.LastRefreshedAt != fresh.LastRefreshedAt ||
		stored.IsPinned != old.IsPinned || stored.SortOrder != old.SortOrder || stored.UltraTier != old.UltraTier ||
		!reflect.DeepEqual(stored.Tags, old.Tags) || !reflect.DeepEqual(stored.CustomNote, old.CustomNote) ||
		!reflect.DeepEqual(stored.ProxyConfig, old.ProxyConfig) || !reflect.DeepEqual(stored.Tokens, fresh.Tokens) {
		t.Fatal("重登或过期宿主快照覆盖了新凭据、主账号或本地资料")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRevokeAccountRefreshToken(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	seed := model.AccountInfo{
		ID:         "acc-1",
		Profile:    model.AccountProfile{Email: "user@example.org", Tier: model.TierPro},
		Tokens:     model.OAuthTokens{AccessToken: "at-old", RefreshToken: "rt-old", TokenType: "Bearer"},
		Status:     model.AccountStatusActive,
		Tags:       []string{"work"},
		CustomNote: new("keep-note"),
	}
	if err := accounts.SaveAccounts([]model.AccountInfo{seed}); err != nil {
		t.Fatal(err)
	}

	clients := network.NewRegistry()
	defer clients.Close()
	var seenTokens []string
	var handler func(token string) (int, string)
	clients.GlobalAPIClient().Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(r.Body)
		vals, _ := url.ParseQuery(string(raw))
		tok := vals.Get("token")
		seenTokens = append(seenTokens, tok)
		code, body := handler(tok)
		return &http.Response{
			StatusCode: code,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	})
	oauthMgr := auth.NewOAuthFlowManager(clients, func() string { return "antigravity/hub/1.0.0 (aidev_client; os_type=darwin; arch=arm64)" })
	svc := Service{Accounts: accounts, Clients: clients, OAuth: oauthMgr, EnforceRelay: func() {}}

	// 1. 网络/服务端失败时必须保留本机凭据，不误清。
	handler = func(string) (int, string) { return http.StatusBadGateway, `bad gateway` }
	if _, err := svc.RevokeAccountRefreshToken(seed.ID); err == nil {
		t.Fatal("expected error on 502 revoke response")
	}
	if got := accounts.GetAccountByEmail(seed.Profile.Email); got == nil || got.Tokens.RefreshToken != "rt-old" || got.Status != model.AccountStatusActive {
		t.Fatalf("failed revoke mutated local credentials: %+v", got)
	}

	// 2. 撤销成功：清空本地 Tokens、置 EXPIRED、保留元数据，且阻止宿主自动同步将旧 RT 写回。
	seenTokens = nil
	handler = func(string) (int, string) { return http.StatusOK, `{}` }
	res, err := svc.RevokeAccountRefreshToken(seed.ID)
	if err != nil || res == nil || !res.RemoteRevoked || !res.LocalCleared || res.Status != model.RevokeRefreshTokenRevoked {
		t.Fatalf("unexpected revoke result: res=%+v err=%v", res, err)
	}
	if !reflect.DeepEqual(seenTokens, []string{"rt-old"}) {
		t.Fatalf("expected only refresh token sent on 200 OK, got %v", seenTokens)
	}
	after := accounts.GetAccountByEmail(seed.Profile.Email)
	if after == nil || after.Tokens != (model.OAuthTokens{}) || after.Status != model.AccountStatusExpired ||
		!reflect.DeepEqual(after.Tags, seed.Tags) || !reflect.DeepEqual(after.CustomNote, seed.CustomNote) {
		t.Fatalf("account state after revoke wrong: %+v", after)
	}
	if ipc := ForIPC(*after); ipc.HasRefreshToken || ipc.HasUsableCredential {
		t.Fatalf("ForIPC should report no usable credentials: %+v", ipc)
	}
	if imported, err := accounts.ImportHostSyncedAccount(seed); err != nil || imported {
		t.Fatalf("host sync should be blocked for revoked account: imported=%v err=%v", imported, err)
	}
	if still := accounts.GetAccountByEmail(seed.Profile.Email); still == nil || still.Tokens != (model.OAuthTokens{}) || still.Status != model.AccountStatusExpired {
		t.Fatalf("host sync revived revoked credentials: %+v", still)
	}

	// 3. 重新授权可正常恢复新凭据，且 RT 无效时自动尝试 AT。
	fresh := &model.AccountInfo{
		ID:      seed.ID,
		Profile: seed.Profile,
		Tokens:  model.OAuthTokens{AccessToken: "at-new", RefreshToken: "rt-stale", TokenType: "Bearer"},
		Status:  model.AccountStatusActive,
	}
	if _, err := svc.commitSignIn(fresh); err != nil {
		t.Fatalf("commitSignIn after revoke failed: %v", err)
	}
	seenTokens = nil
	handler = func(tok string) (int, string) {
		if tok == "rt-stale" {
			return http.StatusBadRequest, `{"error":"invalid_token"}`
		}
		return http.StatusOK, `{}`
	}
	res, err = svc.RevokeAccountRefreshToken(seed.ID)
	if err != nil || res == nil || !res.RemoteRevoked || !res.LocalCleared || res.Status != model.RevokeRefreshTokenRevoked {
		t.Fatalf("expected fallback to access token revoke success, got res=%+v err=%v", res, err)
	}
	if !reflect.DeepEqual(seenTokens, []string{"rt-stale", "at-new"}) {
		t.Fatalf("expected RT then AT revoke attempts, got %v", seenTokens)
	}

	// 4. 全部令牌均返回 invalid_token 时诚实报告 already_invalid，不谎称远程已撤销。
	if _, err := svc.commitSignIn(&model.AccountInfo{
		ID:      seed.ID,
		Profile: seed.Profile,
		Tokens:  model.OAuthTokens{AccessToken: "at-dead", RefreshToken: "rt-dead", TokenType: "Bearer"},
		Status:  model.AccountStatusActive,
	}); err != nil {
		t.Fatal(err)
	}
	handler = func(string) (int, string) { return http.StatusBadRequest, `{"error":"invalid_token"}` }
	res, err = svc.RevokeAccountRefreshToken(seed.ID)
	if err != nil || res == nil || res.RemoteRevoked || !res.LocalCleared || res.Status != model.RevokeRefreshTokenAlreadyInvalid {
		t.Fatalf("expected already_invalid outcome, got res=%+v err=%v", res, err)
	}

	// 5. 并发重登保护：撤销耗时期间已换上新凭据时，不得清空最新凭据。
	if _, err := svc.commitSignIn(&model.AccountInfo{
		ID:      seed.ID,
		Profile: seed.Profile,
		Tokens:  model.OAuthTokens{AccessToken: "at-1", RefreshToken: "rt-1", TokenType: "Bearer"},
		Status:  model.AccountStatusActive,
	}); err != nil {
		t.Fatal(err)
	}
	handler = func(string) (int, string) {
		_, _ = svc.commitSignIn(&model.AccountInfo{
			ID:      seed.ID,
			Profile: seed.Profile,
			Tokens:  model.OAuthTokens{AccessToken: "at-2", RefreshToken: "rt-2", TokenType: "Bearer"},
			Status:  model.AccountStatusActive,
		})
		return http.StatusOK, `{}`
	}
	res, err = svc.RevokeAccountRefreshToken(seed.ID)
	if err != nil || res == nil || !res.RemoteRevoked || res.LocalCleared {
		t.Fatalf("expected remote revoked without clearing newer credentials, got res=%+v err=%v", res, err)
	}
	if kept := accounts.GetAccountByEmail(seed.Profile.Email); kept == nil || kept.Tokens.RefreshToken != "rt-2" || kept.Status != model.AccountStatusActive {
		t.Fatalf("concurrent newer credentials were overwritten: %+v", kept)
	}
}
