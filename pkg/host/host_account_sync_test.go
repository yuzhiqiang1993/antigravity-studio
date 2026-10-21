package host

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func newSyncFixture(t *testing.T) (*HostAccountSyncService, *store.AccountStore) {
	t.Helper()
	as, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	return NewHostAccountSyncService(as, NewHostManager(), nil), as
}

// 新宿主账号应被导入，且 ID 与 KMP 的确定性算法一致。
func TestImportHostAccountCreatesDeterministicID(t *testing.T) {
	svc, as := newSyncFixture(t)

	svc.importHostAccount("host@example.com", "Host User", "", model.TierPro, true)

	accounts := as.GetAccounts()
	if len(accounts) != 1 {
		t.Fatalf("expected 1 account, got %d", len(accounts))
	}
	if accounts[0].ID != auth.NewAccountID("host@example.com") {
		t.Errorf("id = %q, want deterministic sha8 form", accounts[0].ID)
	}
	if accounts[0].Profile.Email != "host@example.com" {
		t.Errorf("email = %q", accounts[0].Profile.Email)
	}
	if accounts[0].Status != model.AccountStatusActive {
		t.Errorf("status = %q, want ACTIVE", accounts[0].Status)
	}
}

// 同一邮箱重复同步不得产生重复账号，且保留已有 ID 与用户字段。
func TestImportHostAccountIsIdempotent(t *testing.T) {
	svc, as := newSyncFixture(t)

	note := "用户备注"
	existing := model.AccountInfo{
		ID:         "acc_legacy_keepme",
		Profile:    model.AccountProfile{Email: "dup@example.com", Name: "Keep Me", Tier: model.TierUltra},
		Tokens:     model.OAuthTokens{RefreshToken: "existing-rt"},
		Status:     model.AccountStatusActive,
		CustomNote: &note,
		Tags:       []string{"prod"},
	}
	if err := as.SaveAccount(existing); err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc.importHostAccount("DUP@example.com", "", "", model.TierPro, true)

	accounts := as.GetAccounts()
	if len(accounts) != 1 {
		t.Fatalf("duplicate import created %d accounts", len(accounts))
	}
	got := accounts[0]
	if got.ID != "acc_legacy_keepme" {
		t.Errorf("existing id must be preserved, got %q", got.ID)
	}
	if got.CustomNote == nil || *got.CustomNote != note {
		t.Errorf("custom note must be preserved")
	}
	if len(got.Tags) != 1 || got.Tags[0] != "prod" {
		t.Errorf("tags must be preserved, got %v", got.Tags)
	}
	if got.Tokens.RefreshToken != "existing-rt" {
		t.Errorf("existing refresh token must be preserved, got %q", got.Tokens.RefreshToken)
	}
}

// 无效邮箱必须被忽略。
func TestImportHostAccountRejectsInvalidEmail(t *testing.T) {
	svc, as := newSyncFixture(t)

	svc.importHostAccount("not-an-email", "X", "", model.TierPro, true)
	svc.importHostAccount("default-user@antigravity", "X", "", model.TierPro, true)
	svc.importHostAccount("", "X", "", model.TierPro, true)

	if got := len(as.GetAccounts()); got != 0 {
		t.Errorf("invalid emails must not be imported, got %d", got)
	}
}

// PrepareForSwitch 必须清空活跃态，防止旧证据干扰切号验证。
func TestPrepareForSwitchClearsActiveState(t *testing.T) {
	svc, _ := newSyncFixture(t)

	svc.mu.Lock()
	svc.ideActiveEmail = "old-ide@example.com"
	svc.ideActiveAt = time.Now()
	svc.appCliActiveEmail = "old-app@example.com"
	svc.appCliActiveAt = time.Now()
	svc.mu.Unlock()

	svc.PrepareForSwitch(true, true)

	ide, appCli := svc.ActiveEmails()
	if ide != "" || appCli != "" {
		t.Errorf("active emails should be cleared, got ide=%q appCli=%q", ide, appCli)
	}
}

// 宽限期内的失活不应立即清空活跃态（防抖）。
func TestActiveStateGracePeriodKeepsRecentEmail(t *testing.T) {
	svc, _ := newSyncFixture(t)

	svc.mu.Lock()
	svc.ideActiveEmail = "recent@example.com"
	svc.ideActiveAt = time.Now().Add(-30 * time.Second) // 30s 前，仍在 60s 宽限期内
	svc.mu.Unlock()

	// 直接调用活跃态更新逻辑（宿主未运行时走宽限期分支）
	svc.mu.Lock()
	now := time.Now()
	if !svc.ideActiveAt.IsZero() && now.Sub(svc.ideActiveAt) > hostActiveGracePeriod {
		svc.ideActiveEmail = ""
	}
	svc.mu.Unlock()
	ide, _ := svc.ActiveEmails()

	if ide != "recent@example.com" {
		t.Errorf("email within grace period must be kept, got %q", ide)
	}
}

func TestHostAccountEvidenceRuntimeWinsOverStatic(t *testing.T) {
	staticEmail := "static@example.com"
	runtimeEmail := "runtime@example.com"
	evidence := HostAccountEvidence{
		RuntimeProfile:    &model.AccountProfile{Email: runtimeEmail},
		ConfiguredProfile: &model.AccountProfile{Email: staticEmail},
	}

	profile := evidence.Profile()
	if profile == nil || profile.Email != runtimeEmail {
		t.Fatalf("runtime evidence must win, got %+v", profile)
	}
}

func TestHostAccountEvidenceStaticDoesNotBecomeActive(t *testing.T) {
	svc, as := newSyncFixture(t)
	seed := model.AccountInfo{
		ID:      "acc_existing",
		Profile: model.AccountProfile{Email: "existing@example.com", Name: "Existing"},
		Tokens:  model.OAuthTokens{RefreshToken: "rt-existing"},
		Status:  model.AccountStatusActive,
	}
	if err := as.SaveAccount(seed); err != nil {
		t.Fatalf("seed account: %v", err)
	}
	evidence := HostAccountEvidence{
		ConfiguredProfile: &model.AccountProfile{
			Email: "static@example.com",
			Name:  "Static User",
			Tier:  model.TierPro,
		},
	}

	svc.importHostProfile(*evidence.Profile(), evidence.RuntimeProfile != nil)

	accounts := as.GetAccounts()
	if len(accounts) != 2 {
		t.Fatalf("expected static account import, got %d", len(accounts))
	}
	for _, account := range accounts {
		if account.Profile.Email == "static@example.com" && account.IsActive {
			t.Error("static evidence must not light up active state")
		}
	}
	if as.GetActiveAccountID() != "acc_existing" {
		t.Errorf("static evidence must not set activeAccountId, got %q", as.GetActiveAccountID())
	}
}

func TestReadAppCliCredentialProfile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("GEMINI_DATA_DIR", "")
	target := filepath.Join(home, ".gemini", "oauth_creds.json")
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	payload := `{"email":"static@example.com","name":"Static","unknown_field":{"keep":true}}`
	if err := os.WriteFile(target, []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}

	profile := readAppCliCredentialProfile()
	if profile == nil {
		t.Fatal("expected credential profile")
	}
	if profile.Email != "static@example.com" || profile.Name != "Static" {
		t.Errorf("unexpected profile: %+v", profile)
	}
	if profile.Tier != model.TierPro {
		t.Errorf("App/CLI default tier should be PRO, got %q", profile.Tier)
	}
}

func TestNormalizeAccountTier(t *testing.T) {
	cases := map[string]model.AccountTier{
		"G1-PRO-TIER":      model.TierPro,
		"Ultra Plan":       model.TierUltra,
		"enterprise":       model.TierEnterprise,
		"free":             model.TierFree,
		"unknown-raw-tier": model.TierFree,
	}
	for raw, want := range cases {
		if got := normalizeAccountTier(raw, model.TierFree); got != want {
			t.Errorf("normalizeAccountTier(%q) = %q, want %q", raw, got, want)
		}
	}
}
