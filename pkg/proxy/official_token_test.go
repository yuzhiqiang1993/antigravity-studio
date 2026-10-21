package proxy

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// 控制面请求的鉴权候选：宿主 Token 优先，账号 Token 兜底，去重后依次尝试。
func TestControlPlaneAuthTokens(t *testing.T) {
	future := time.Now().Add(time.Hour).Unix()
	account := &model.AccountInfo{
		ID:     "acc-1",
		Status: model.AccountStatusActive,
		Tokens: model.OAuthTokens{
			AccessToken:     "account-token",
			RefreshToken:    "refresh-token",
			ExpiryTimestamp: future,
		},
	}
	server := &Server{}

	t.Run("宿主与账号 token 不同：宿主优先、账号兜底", func(t *testing.T) {
		got := server.controlPlaneAuthTokens("host-token", account)
		if len(got) != 2 || got[0] != "host-token" || got[1] != "account-token" {
			t.Fatalf("tokens = %v", got)
		}
	})

	t.Run("宿主未携带 token：只用账号 token", func(t *testing.T) {
		got := server.controlPlaneAuthTokens("", account)
		if len(got) != 1 || got[0] != "account-token" {
			t.Fatalf("tokens = %v", got)
		}
	})

	t.Run("宿主 token 与账号一致：去重", func(t *testing.T) {
		got := server.controlPlaneAuthTokens("account-token", account)
		if len(got) != 1 || got[0] != "account-token" {
			t.Fatalf("tokens = %v", got)
		}
	})

	t.Run("无账号：保留宿主 token", func(t *testing.T) {
		got := server.controlPlaneAuthTokens("host-token", nil)
		if len(got) != 1 || got[0] != "host-token" {
			t.Fatalf("tokens = %v", got)
		}
	})

	t.Run("都没有：空集合", func(t *testing.T) {
		if got := server.controlPlaneAuthTokens("", nil); len(got) != 0 {
			t.Fatalf("tokens = %v", got)
		}
	})
}

// 控制面宿主 Token 失效时，必须退到账号 Token，而不是直接走强制刷新。
func TestControlPlane401FallsBackToAccountToken(t *testing.T) {
	var seen []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		seen = append(seen, token)
		if token == "account-token" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer upstream.Close()
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)

	paths := store.NewAppDataPaths(t.TempDir())
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	account := model.AccountInfo{
		ID:      "acc-1",
		Profile: model.AccountProfile{Email: "ide@example.com"},
		Tokens: model.OAuthTokens{
			AccessToken:     "account-token",
			RefreshToken:    "refresh-token",
			ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
			TokenType:       "Bearer",
		},
		IsActive: true,
		Status:   model.AccountStatusActive,
	}
	if err := accountStore.SaveAccounts([]model.AccountInfo{account}); err != nil {
		t.Fatalf("save accounts: %v", err)
	}

	server := NewServer(nil, accountStore, nil, nil, nil)
	server.httpClient = upstream.Client()

	req := httptest.NewRequest(http.MethodPost, "/v1internal:loadCodeAssist", nil)
	req.Header.Set("Authorization", "Bearer host-token")
	rec := httptest.NewRecorder()
	server.handleOfficialRequest(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; seen tokens=%v", rec.Code, seen)
	}
	if len(seen) < 2 || seen[0] != "host-token" || seen[1] != "account-token" {
		t.Fatalf("token attempts = %v, want [host-token account-token]", seen)
	}
}

// 控制面按客户端来源选择宿主真实活跃账号：IDE 与 App/CLI 可能登录不同账号。
func TestFindHostOrActiveAccountUsesClientSourceProvider(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	future := time.Now().Add(time.Hour).Unix()
	accounts := []model.AccountInfo{
		{
			ID:      "global",
			Profile: model.AccountProfile{Email: "global@example.com"},
			Tokens: model.OAuthTokens{
				AccessToken:     "global-token",
				RefreshToken:    "global-refresh",
				ExpiryTimestamp: future,
			},
			IsActive: true,
			Status:   model.AccountStatusActive,
		},
		{
			ID:      "ide",
			Profile: model.AccountProfile{Email: "ide@example.com"},
			Tokens: model.OAuthTokens{
				AccessToken:     "ide-token",
				RefreshToken:    "ide-refresh",
				ExpiryTimestamp: future,
			},
			Status: model.AccountStatusActive,
		},
	}
	if err := accountStore.SaveAccounts(accounts); err != nil {
		t.Fatalf("save accounts: %v", err)
	}

	server := NewServer(nil, accountStore, nil, nil, nil)
	server.SetHostActiveEmailProvider(func(clientSource string) string {
		if clientSource == "Antigravity IDE" {
			return "ide@example.com"
		}
		return ""
	})

	ideAccount := server.findHostOrActiveAccount("", "Antigravity IDE")
	if ideAccount == nil || ideAccount.Profile.Email != "ide@example.com" {
		t.Fatalf("IDE account = %+v, want ide@example.com", ideAccount)
	}
	appAccount := server.findHostOrActiveAccount("", "Antigravity 2.0")
	if appAccount == nil || appAccount.Profile.Email != "global@example.com" {
		t.Fatalf("App account = %+v, want global@example.com", appAccount)
	}
}
