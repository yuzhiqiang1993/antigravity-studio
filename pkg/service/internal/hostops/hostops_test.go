package hostops

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hostroute"
)

func TestHostExperimentsNilGuardAndStatusFallback(t *testing.T) {
	svc := &Service{Environment: &hostroute.Environment{}}
	if err := svc.SaveHostExperimentsConfig(model.HostExperimentsConfig{Enabled: true}); err == nil {
		t.Fatal("SaveHostExperimentsConfig without ConfigStore should fail")
	}
	status := svc.GetHostExperimentsStatus()
	if status.RelayProxyRunning || status.Enabled {
		t.Fatalf("zero service experiments status = %+v, want empty", status)
	}
}

func TestHostPathExistsAndLookupAliases(t *testing.T) {
	svc := &Service{Environment: &hostroute.Environment{}}
	if svc.HostPathExists("") || svc.HostPathExists("   ") {
		t.Fatal("blank path should not exist")
	}
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	if svc.HostPathExists(missing) {
		t.Fatal("missing path reported as existing")
	}
	existing := filepath.Join(t.TempDir(), "app.bin")
	if err := os.WriteFile(existing, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !svc.HostPathExists("  " + existing + "  ") {
		t.Fatal("existing trimmed path should return true")
	}

	// extension 与 vscode 互为别名。
	values := map[string]string{string(model.HostTypeVSCode): " /path/to/code "}
	if got := lookupHostConfigValue(values, model.HostTypeExtension); got != "/path/to/code" {
		t.Fatalf("lookupHostConfigValue(extension) = %q, want /path/to/code", got)
	}
	values2 := map[string]string{string(model.HostTypeExtension): "/path/ext"}
	if got := lookupHostConfigValue(values2, model.HostTypeVSCode); got != "/path/ext" {
		t.Fatalf("lookupHostConfigValue(vscode) = %q, want /path/ext", got)
	}
	if got := normalizePreflightHostType("  VSCODE "); got != model.HostTypeExtension {
		t.Fatalf("normalizePreflightHostType(VSCODE) = %q, want extension", got)
	}

	envItems := []model.HostLaunchEnvItem{
		{Key: "no_proxy", Value: " 127.0.0.1,localhost "},
	}
	if got := extractPreviewEnv(envItems, "NO_PROXY"); got != "127.0.0.1,localhost" {
		t.Fatalf("extractPreviewEnv case-insensitive mismatch: %q", got)
	}
}

func TestSummarizeHostLaunchVerificationAndStatusEvent(t *testing.T) {
	overall, summary := summarizeHostLaunchVerification([]model.HostLaunchCheckItem{
		{ID: "a", Status: "ok", Summary: "ok"},
		{ID: "b", Status: "warn", Summary: "warn-msg"},
		{ID: "c", Status: "fail", Summary: "fail-msg"},
	}, network.HostLaunchProxyTargets{})
	if overall != "fail" || summary != "fail-msg" {
		t.Fatalf("fail priority = (%q, %q), want (fail, fail-msg)", overall, summary)
	}

	overall, summary = summarizeHostLaunchVerification([]model.HostLaunchCheckItem{
		{ID: "a", Status: "ok", Summary: "ok"},
		{ID: "b", Status: "warn", Summary: "warn-msg"},
	}, network.HostLaunchProxyTargets{})
	if overall != "warn" || summary != "warn-msg" {
		t.Fatalf("warn priority = (%q, %q), want (warn, warn-msg)", overall, summary)
	}

	overall, summary = summarizeHostLaunchVerification([]model.HostLaunchCheckItem{
		{ID: "a", Status: "ok"},
	}, network.HostLaunchProxyTargets{
		Status:        network.HostLaunchProxyStatusInjected,
		HTTPSProxyURL: "http://127.0.0.1:7890",
	})
	if overall != "ok" || summary == "" {
		t.Fatalf("injected ok = (%q, %q)", overall, summary)
	}

	ev := StatusEvent(model.HostDetailedStatus{
		Type:                    model.HostTypeApp,
		Name:                    "Antigravity App",
		IsInstalled:             true,
		IsRunning:               true,
		IntegrationState:        model.IntegrationManaged,
		RuntimeRouteState:       model.HostRuntimeRouteManaged,
		LocalGeminiApiKeyActive: true,
		LocalGeminiApiKeySource: "env",
	}, 8321)
	if ev.Port != 8321 || ev.LocalGeminiApiKeyActive == nil || !*ev.LocalGeminiApiKeyActive || ev.LocalGeminiApiKeySource != "env" {
		t.Fatalf("StatusEvent mismatch: %+v", ev)
	}
}

func TestPreflightHelpersAndErrorClassification(t *testing.T) {
	// nil Service 应安全返回 skipped/service_unavailable。
	var nilSvc *Service
	res := nilSvc.PrepareHostLaunch("app")
	if res.Status != model.HostLaunchPreflightSkipped || res.SkipReason != "service_unavailable" {
		t.Fatalf("nil PrepareHostLaunch = %+v", res)
	}

	// 本地 GEMINI_API_KEY 冲突应把 OK 或 no_catalog_account 降级为 Warning。
	warned := applyLocalGeminiAPIKeyPreflight(model.HostLaunchPreflightResult{
		Status: model.HostLaunchPreflightOK,
	}, true, "~/.zshrc")
	if warned.Status != model.HostLaunchPreflightWarning || !warned.LocalGeminiApiKeyActive || warned.LocalGeminiApiKeySource != "~/.zshrc" {
		t.Fatalf("applyLocalGeminiAPIKeyPreflight = %+v", warned)
	}

	// 错误归类验证（节点拦截 vs 账号凭据 vs 未知）。
	svc := &Service{Environment: &hostroute.Environment{}}
	nodeRes := svc.failedPreflight(model.HostLaunchPreflightResult{}, &network.UpstreamNodeError{
		Kind:   model.UpstreamHealthLocationUnsupported,
		Detail: "unsupported region",
	})
	if nodeRes.Status != model.HostLaunchPreflightFailed || nodeRes.ErrorCategory != "node" || nodeRes.ErrorKind != model.UpstreamHealthLocationUnsupported {
		t.Fatalf("failedPreflight node = %+v", nodeRes)
	}

	accRes := svc.failedPreflight(model.HostLaunchPreflightResult{}, network.AccountAuthError("no token"))
	if accRes.ErrorCategory != "account" {
		t.Fatalf("failedPreflight account category = %q, want account", accRes.ErrorCategory)
	}

	unknownRes := svc.failedPreflight(model.HostLaunchPreflightResult{}, errors.New("boom"))
	if unknownRes.ErrorCategory != "unknown" {
		t.Fatalf("failedPreflight unknown category = %q, want unknown", unknownRes.ErrorCategory)
	}
}
