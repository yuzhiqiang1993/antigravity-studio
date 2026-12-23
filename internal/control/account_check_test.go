package control

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestAccountCheckLocalModelAndRealWindows(t *testing.T) {
	h := fixtureControls(t)
	if err := h.accountStore.UpdateTokens("a@example.invalid", model.OAuthTokens{RefreshToken: "fixture-refresh"}, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := h.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig = model.AccountPoolRelayConfig{Enabled: true, CandidateMinPercent: 1, ExcludedAccountIDs: []string{"a"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	const id = "gemini-4-argon-high"
	snap := model.AccountQuotaSnapshot{
		AccountID: "a", FetchedAt: 123,
		Models: []model.ModelQuotaInfo{{ID: id, Window: model.QuotaWindowFiveHour, RemainingFraction: .0101, Percentage: 1}},
		Groups: []model.QuotaGroup{{Family: "claude", Buckets: []model.ModelQuotaInfo{{ID: "claude-weekly", Window: model.QuotaWindowWeekly, IsExhausted: true}}}},
	}
	if err := h.accountStore.SaveQuotaSnapshot("a", snap); err != nil {
		t.Fatal(err)
	}
	accounts, cfg := h.accountStore.GetAccounts(), h.svc.GetConfig()
	check := func(env Envelope) accountCheckResponse {
		t.Helper()
		var out accountCheckResponse
		if !env.OK || json.Unmarshal(env.Data, &out) != nil || out.AccountID != "a" {
			t.Fatalf("诊断失败 %s", env.ErrorCode)
		}
		return out
	}
	env := h.cliResult(t, "account", "check", "A@EXAMPLE.invalid", "--model", "models/"+id)
	out := check(env)
	if !out.ExcludedFromPool || out.ModelSupported == nil || !*out.ModelSupported || out.QuotaFamily != "gemini" || len(out.Windows) != 1 || out.Windows[0].RemainingFraction != .0101 || len(env.Warnings) != 1 {
		t.Fatalf("模型权限、排除与实际窗口应独立展示 %+v %v", out, env.Warnings)
	}
	if !reflect.DeepEqual(accounts, h.accountStore.GetAccounts()) || !reflect.DeepEqual(cfg, h.svc.GetConfig()) || !reflect.DeepEqual(snap, h.svc.GetQuotas()["a"]) {
		t.Fatal("只读检查改变了账号、配置或快照")
	}
	out = check(h.mcpResult(t, "studio_account_check", `{"target":"a","model":"gemini-4-argon-medium"}`))
	if out.ModelSupported == nil || *out.ModelSupported {
		t.Fatal("同族余量不能证明另一个模型档位有权限")
	}
	snap.Groups = append(snap.Groups, model.QuotaGroup{ID: "gemini", Buckets: []model.ModelQuotaInfo{{ID: "weekly", Window: model.QuotaWindowWeekly, RemainingFraction: .01, Percentage: 2}}})
	if err := h.accountStore.SaveQuotaSnapshot("a", snap); err != nil {
		t.Fatal(err)
	}
	env = h.cliResult(t, "account", "check", "a", "--model", id)
	if len(check(env).Windows) != 2 || !strings.Contains(strings.Join(env.Warnings, ""), "未超过调度门槛 1%") {
		t.Fatal("真实周余量等于门槛时应提醒")
	}
	if err := h.configStore.Update(func(cfg *model.AppConfig) error { cfg.AccountPoolRelayConfig.Enabled = false; return nil }); err != nil {
		t.Fatal(err)
	}
	env = h.cliResult(t, "account", "check", "a", "--model", id)
	out = check(env)
	if out.RelayEnabled || out.ExcludedFromPool || out.CandidateMinPercent != 0 || out.ModelSupported != nil || !strings.Contains(strings.Join(env.NextActions, ""), "直通") {
		t.Fatal("调度关闭时不应执行池准入")
	}
}

func TestAccountCheckAuthConfirmationAndRedaction(t *testing.T) {
	h := fixtureControls(t)
	const secret = "fixture-private-field"
	email := "b@example.invalid"
	if err := h.accountStore.UpdateTokens(email, model.OAuthTokens{RefreshToken: secret, AICodeScope: model.AICodeScopeMissing}, "", ""); err != nil {
		t.Fatal(err)
	}
	env := h.cliResult(t, "account", "check", email, "--model", "gemini-4-neon", "--confirm")
	var out accountCheckResponse
	if !env.OK || json.Unmarshal(env.Data, &out) != nil || out.AuthSynced || !out.NeedsAICodeReauth || out.ModelSupported != nil || out.QuotaStatus != "missing" {
		t.Fatal("单独 confirm 应保持只读，缺快照时模型权限未知")
	}
	for _, args := range []string{`{"target":"b","sync_auth":true}`, `{"target":"b","sync_auth":true,"confirm":null}`} {
		if env := h.mcpResult(t, "studio_account_check", args); env.ErrorCode != "CONFIRMATION_REQUIRED" {
			t.Fatal("同步未要求确认")
		}
	}
	if env := h.cliResult(t, "account", "check", "c", "--sync-auth", "--confirm"); env.ErrorCode != "AUTH_SYNC_NOT_REQUIRED" {
		t.Fatal("未缺权限的账号不应尝试同步")
	}
	if err := h.accountStore.SaveQuotaSnapshot("b", model.AccountQuotaSnapshot{AccountID: "b", IsError: true, ErrorMessage: new(secret), ValidationURL: secret}); err != nil {
		t.Fatal(err)
	}
	req := accountCheckRequest{Target: email, SyncAuth: true, Confirm: true}
	for _, fail := range []bool{true, false} {
		w := httptest.NewRecorder()
		h.server.checkAccount(w, req, func(id string) error {
			if id != "b" {
				t.Fatal("同步应绑定账号 ID")
			}
			if fail {
				return errors.New(secret)
			}
			return h.accountStore.UpdateTokens(email, model.OAuthTokens{RefreshToken: secret, AICodeScope: model.AICodeScopeGranted}, "", "")
		})
		var got Envelope
		if json.Unmarshal(w.Body.Bytes(), &got) != nil || got.OK == fail || bytes.Contains(w.Body.Bytes(), []byte(secret)) || strings.Contains(w.Body.String(), email) {
			t.Fatal("同步结果或脱敏错误")
		}
		if !fail && (json.Unmarshal(got.Data, &out) != nil || !out.AuthSynced || out.NeedsAICodeReauth || out.QuotaStatus != "error") {
			t.Fatal("同步成功后应重新查询账号状态，不伪造额度刷新结果")
		}
	}
}
