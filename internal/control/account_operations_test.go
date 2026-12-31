package control

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func fixtureControls(t *testing.T) *testControlHarness {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	h := newTestControlHarness(t)
	for _, id := range []string{"a", "b", "c", "d"} {
		if err := h.accountStore.SaveAccount(model.AccountInfo{ID: id, Profile: model.AccountProfile{Email: id + "@example.invalid", Tier: model.TierPro}, Tokens: model.OAuthTokens{RefreshToken: "fixture-refresh"}, Status: model.AccountStatusStandby}); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func (h *testControlHarness) cliResult(t *testing.T, args ...string) Envelope {
	t.Helper()
	var out, errout bytes.Buffer
	code := RunCLI(append(args, "--json"), &out, &errout, strings.NewReader(""), WithStatePath(h.paths.ControlStateFile()), WithAutoStart(false))
	var env Envelope
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if (code == 0) != env.OK {
		t.Fatal("CLI exit code does not match response")
	}
	return env
}

func (h *testControlHarness) mcpResult(t *testing.T, name, args string) Envelope {
	t.Helper()
	client := NewClient(WithStatePath(h.paths.ControlStateFile()), WithAutoStart(false))
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(args), &fields); err != nil {
		t.Fatal(err)
	}
	env, found := executeMCPTool(context.Background(), client, name, fields)
	if !found {
		t.Fatalf("unknown tool %s", name)
	}
	return env
}

func TestMCPAdvertisesPoolMembership(t *testing.T) {
	resp := dispatchMCPRequest(t.Context(), nil, jsonRPCRequest{Method: "tools/list"})
	for _, tool := range resp.Result.Tools {
		if tool.Name != "studio_account_pool_configure" {
			continue
		}
		props := tool.InputSchema.Properties
		for _, key := range []string{"exclude", "include", "excluded_account_ids"} {
			if p := props[key]; p.Type != "array" || p.Items == nil || p.Items.Type != "string" {
				t.Fatalf("账号池缺少字符串数组参数 %s", key)
			}
		}
		if props["replace_excluded"].Type != "boolean" {
			t.Fatal("未声明整表替换标记")
		}
		return
	}
	t.Fatal("未注册账号池工具")
}

func TestAccountPoolMembershipWithForbiddenQuota(t *testing.T) {
	h := fixtureControls(t)
	for id, status := range map[string]string{"a": model.AccountStatusActive, "b": model.AccountStatusError} {
		if err := h.accountStore.MarkAccountStatus(id, status, nil); err != nil {
			t.Fatal(err)
		}
		if err := h.accountStore.SaveQuotaSnapshot(id, model.AccountQuotaSnapshot{AccountID: id, IsForbidden: true}); err != nil {
			t.Fatal(err)
		}
	}
	if env := h.cliResult(t, "account", "pool", "set", "--exclude", "c"); !env.OK {
		t.Fatal(env.Error)
	}
	check := func(env Envelope, recovered bool) {
		t.Helper()
		if !env.OK {
			t.Fatal(env.Error)
		}
		var data struct {
			Accounts []struct {
				ID               string `json:"id"`
				Status           string `json:"status"`
				QuotaError       string `json:"quota_error"`
				ExcludedFromPool bool   `json:"excluded_from_pool"`
				PoolMember       *bool  `json:"pool_member"`
			} `json:"accounts"`
		}
		if err := json.Unmarshal(env.Data, &data); err != nil {
			t.Fatal(err)
		}
		if len(data.Accounts) != 4 {
			t.Fatalf("got %d accounts, want 4", len(data.Accounts))
		}
		members := 0
		for _, a := range data.Accounts {
			want := a.ID == "d" || a.ID == "a" && recovered
			if a.PoolMember == nil || *a.PoolMember != want {
				t.Fatalf("account %s: missing or incorrect pool_member, want %t", a.ID, want)
			}
			if a.ID == "a" && a.Status != model.AccountStatusActive || a.ID == "b" && a.Status != model.AccountStatusError {
				t.Errorf("unexpected account status for %s: %s", a.ID, a.Status)
			}
			forbidden := a.ID == "b" || a.ID == "a" && !recovered
			if (a.QuotaError == "account_forbidden") != forbidden || a.ExcludedFromPool != (a.ID == "c") {
				t.Errorf("account %s: quota_error=%q, excluded_from_pool=%t", a.ID, a.QuotaError, a.ExcludedFromPool)
			}
			if *a.PoolMember {
				members++
			}
		}
		if count := h.svc.GetSummary().RelayPoolCount; count != members {
			t.Errorf("pool size = %d, want %d", count, members)
		}
	}
	check(h.mcpResult(t, "studio_accounts_list", "{}"), false)
	check(h.cliResult(t, "account", "list"), false)
	if err := h.accountStore.SaveQuotaSnapshot("a", model.AccountQuotaSnapshot{AccountID: "a"}); err != nil {
		t.Fatal(err)
	}
	check(h.mcpResult(t, "studio_accounts_list", "{}"), true)
}

func TestPoolMembershipKeepsOtherAccountsAndClearsLast(t *testing.T) {
	h := fixtureControls(t)
	check := func(env Envelope, want ...string) {
		t.Helper()
		got := h.configStore.GetRelayConfig().ExcludedAccountIDs
		if !env.OK || !slices.Equal(got, want) || got == nil {
			t.Fatalf("%s: got %v, want %v", env.Error, got, want)
		}
	}
	check(h.cliResult(t, "account", "pool", "set", "--exclude", "A@EXAMPLE.invalid"), "a")
	check(h.cliResult(t, "account", "pool", "set", "--exclude", "b,b"), "a", "b")
	check(h.mcpResult(t, "studio_account_pool_configure", `{"include":["b"]}`), "a")
	check(h.cliResult(t, "account", "pool", "set", "--include", "a"))
	check(h.mcpResult(t, "studio_account_pool_configure", `{"exclude":["b@example.invalid"]}`), "b")
	for _, input := range []string{
		`{"exclude":["unknown"]}`, `{"exclude":["a"],"include":["a"]}`,
		`{"exclude":["a"],"excluded_account_ids":[],"replace_excluded":true}`,
		`{"excluded_account_ids":[]}`, `{"excluded_account_ids":["a"],"replace_excluded":false}`,
		`{"replace_excluded":true}`, `{"excluded_account_ids":null,"replace_excluded":true}`,
	} {
		if h.mcpResult(t, "studio_account_pool_configure", input).OK || !slices.Equal(h.configStore.GetRelayConfig().ExcludedAccountIDs, []string{"b"}) {
			t.Fatal("invalid operation changed exclusions")
		}
	}
	// v1.26.0 的 --exclude a 只发送 excluded_account_ids，不能误清已排除的 b。
	client := NewClient(WithStatePath(h.paths.ControlStateFile()), WithAutoStart(false))
	env, _, err := client.Do(t.Context(), http.MethodPost, wire.PathAccountsPool, json.RawMessage(`{"excluded_account_ids":["a"]}`))
	if err != nil || env.ErrorCode != "EXCLUSION_REPLACE_REQUIRED" || !slices.Equal(h.configStore.GetRelayConfig().ExcludedAccountIDs, []string{"b"}) {
		t.Fatal("应拒绝旧版未明确要求替换的请求并保留原名单")
	}
	check(h.mcpResult(t, "studio_account_pool_configure", `{"excluded_account_ids":["a"],"replace_excluded":true}`), "a")
	check(h.cliResult(t, "account", "pool", "set", "--replace-excluded", ""))
}

func TestMetadataPartialWritesAndExplicitClear(t *testing.T) {
	h := fixtureControls(t)
	check := func(wantNote string, wantTags []string, args ...string) {
		t.Helper()
		env := h.cliResult(t, append([]string{"account", "meta", "a"}, args...)...)
		a, err := h.accountStore.GetAccount(context.Background(), "a")
		if err != nil || !env.OK || !slices.Equal(a.Tags, wantTags) || model.StringOrEmpty(a.CustomNote) != wantNote {
			t.Fatalf("metadata mismatch after %v: %v %v", args, err, env.Error)
		}
	}
	check("work", []string{"one", "two"}, "--tags", "one,two", "--note", "work")
	check("work", nil, "--tags", "")
	check("work", []string{"backup"}, "--tags", "backup")
	check("", []string{"backup"}, "--note", "")
}

func TestMissingOrNullSwitchDoesNotWrite(t *testing.T) {
	h := fixtureControls(t)
	if !h.cliResult(t, "account", "proxy", "set", "c", "--host", "example.invalid", "--port", "7890").OK {
		t.Fatal("proxy fixture")
	}
	for _, flag := range []string{"", `,"enabled":null`, `,"enabled":"no"`} {
		env := h.mcpResult(t, "studio_account_proxy_set", `{"target":"c","host":"example.invalid","port":7891`+flag+`}`)
		a, err := h.accountStore.GetAccount(context.Background(), "c")
		if env.OK || err != nil || a.ProxyConfig == nil || a.ProxyConfig.Port != 7890 {
			t.Fatal("implicit proxy change")
		}
		if h.mcpResult(t, "studio_hud_configure", `{"host":"app"`+flag+`}`).OK {
			t.Fatal("implicit HUD change")
		}
	}
	if h.mcpResult(t, "studio_models_official", `{"model_ids":["foo"]}`).OK {
		t.Fatal("implicit model change")
	}
	if h.mcpResult(t, "studio_account_switch", `{"target":"c","apply_ide":true,"restart_ide":true}`).ErrorCode != "CONFIRMATION_REQUIRED" {
		t.Fatal("unconfirmed switch")
	}
	if !h.mcpResult(t, "studio_account_proxy_set", `{"target":"c","enabled":false}`).OK {
		t.Fatal("explicit clear failed")
	}
	if a, _ := h.accountStore.GetAccount(context.Background(), "c"); a.ProxyConfig != nil {
		t.Fatal("proxy still enabled")
	}
}

func TestSwitchResultNeverSerializesAccountOrDiagnosticSecrets(t *testing.T) {
	secret := "private-fixture-0000"
	mail := "alice@example.invalid"
	for _, state := range []model.AccountSwitchOverallStatus{model.SwitchOverallSuccess, model.SwitchOverallWarning, model.SwitchOverallError} {
		report := &model.AccountSwitchReport{TargetEmail: mail, OverallStatus: state, ErrorMessage: &secret, AppliedAccount: model.AccountInfo{ProxyConfig: &model.AccountProxyConfig{Username: &secret, Password: &secret}, Tokens: model.OAuthTokens{AccessToken: secret}}, Targets: map[string]model.AccountSwitchTargetResult{"app": {Status: model.SwitchTargetConfirmed, ActualEmail: &mail, Message: &secret}}}
		var err error
		if state == model.SwitchOverallError {
			err = errors.New(secret)
		}
		env := switchOutcome(report, err)
		raw, _ := json.Marshal(env)
		if env.OK != (state == model.SwitchOverallSuccess) || !bytes.Contains(env.Data, []byte("CONFIRMED")) {
			t.Fatal("invalid switch status")
		}
		for _, bad := range []string{secret, mail, "appliedAccount", "proxy_config", "password", "access_token"} {
			if bytes.Contains(raw, []byte(bad)) {
				t.Fatal("switch disclosed a private field")
			}
		}
	}
}

func TestProxyProbeAndCredentialBoundaries(t *testing.T) {
	h := fixtureControls(t)
	const key = "STUDIO_PROXY_TEST"
	const sample = "fake-password-0987"
	t.Setenv(key, sample)
	got := h.cliResult(t, "account", "proxy", "set", "a", "--host", "example.invalid", "--port", "6789", "--username", "user", "--password-env", key)
	acc, err := h.accountStore.GetAccount(context.Background(), "a")
	if !got.OK || err != nil || acc.ProxyConfig == nil || model.StringOrEmpty(acc.ProxyConfig.Password) != sample || bytes.Contains(got.Data, []byte(sample)) {
		t.Fatal("credential resolution or redaction failed")
	}
	if h.cliResult(t, "account", "proxy", "test", "a", "--protocol", "unknown").OK {
		t.Fatal("invalid proxy test succeeded")
	}
	got = h.mcpResult(t, "studio_outbound_proxy_set", fmt.Sprintf(`{"mode":"manual","protocol":"socks5","host":"example.invalid","port":7890,"username":"test-name","password_env":%q}`, key))
	if !got.OK || bytes.Contains(got.Data, []byte(sample)) || bytes.Contains(got.Data, []byte("test-name")) || h.configStore.GetOutboundProxy().Auth == nil {
		t.Fatal("global proxy leaked or lost credentials")
	}
	if !h.cliResult(t, "proxy", "set", "--host", "new.example.invalid").OK || h.configStore.GetOutboundProxy().Auth != nil {
		t.Fatal("old credentials followed changed endpoint")
	}
}

func TestControlTargetsAndReadback(t *testing.T) {
	h := fixtureControls(t)
	for _, tool := range []string{"studio_accounts_list", "studio_hosts_list", "studio_byok_list", "studio_experiments_get"} {
		if env := h.mcpResult(t, tool, `{}`); !env.OK || len(env.Data) == 0 {
			t.Fatalf("%s 没有读取到状态 %s", tool, env.ErrorCode)
		}
	}
	for _, args := range [][]string{{"host", "connect"}, {"host", "disconnect", "--host", "app"}, {"host", "clear-local-key"}, {"account", "pool", "set"}, {"account", "pool", "set", "--enable", "--include", ""}} {
		if h.cliResult(t, args...).OK {
			t.Fatalf("不应接受参数 %v", args)
		}
	}
	for _, name := range []string{"studio_host_clear_local_key", "studio_host_connect", "studio_host_disconnect"} {
		for _, input := range []string{`{}`, `{"host":"appp"}`} {
			if env := h.mcpResult(t, name, input); env.ErrorCode != "INVALID_HOST" {
				t.Fatalf("%s 目标不明确 %s", name, env.ErrorCode)
			}
		}
	}
	if env := h.mcpResult(t, "studio_host_clear_local_key", `{"host":"app"}`); env.ErrorCode != "CONFIRMATION_REQUIRED" {
		t.Fatal("清除密钥前必须确认")
	}
}

func TestOlderControlCannotIgnoreWriteConditions(t *testing.T) {
	state := filepath.Join(t.TempDir(), "control.json")
	if err := WriteStateFile(state, wire.StateFile{Port: 1, Token: "fixture"}); err != nil {
		t.Fatal(err)
	}
	c := NewClient(WithStatePath(state), WithAutoStart(false))
	c.httpClient.Transport = modelsListTransport{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatal("不应向旧版发送写入请求")
		}
		if r.URL.Path == wire.PathPing {
			writeEnvelope(w, http.StatusOK, Envelope{OK: true})
			return
		}
		http.Error(w, "private-response", http.StatusNotFound)
	})}
	for _, req := range []struct{ method, path string }{{http.MethodPost, wire.PathAccountsProxy}, {http.MethodGet, wire.PathModelsList}} {
		env, _, err := c.Do(context.Background(), req.method, req.path, nil)
		if err != nil || env.ErrorCode != "CONTROL_VERSION_MISMATCH" || strings.Contains(env.Error, "private-response") {
			t.Fatal("旧版应提示升级，不能回显响应正文")
		}
	}
}

func TestAccountProxyChangedDuringTest(t *testing.T) {
	h := fixtureControls(t)
	before, err := h.accountStore.GetAccount(context.Background(), "a")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.svc.UpdateAccountProxyConfig("a", &model.AccountProxyConfig{Enabled: true, Host: "new.invalid", Protocol: "http", Port: 8080}); err != nil {
		t.Fatal(err)
	}
	if err := h.accountStore.UpdateAccountProxyConfigIfCurrent("a", nil, before); err == nil {
		t.Fatal("探测后不能覆盖用户新保存的配置")
	}
	got, err := h.accountStore.GetAccount(context.Background(), "a")
	if err != nil || got.ProxyConfig == nil || got.ProxyConfig.Host != "new.invalid" {
		t.Fatal("原代理已被覆盖")
	}
}

func TestQuotaExplicitScopeAndPartialFailure(t *testing.T) {
	h := fixtureControls(t)
	for _, args := range [][]string{{"account", "quota"}, {"account", "quota", "a"}, {"account", "quota", "--all", "--target", "a"}, {"account", "quota", "--target", "a", "--enable"}, {"account", "proxy", "clear", "a", "b"}, {"hud", "enable", "app"}} {
		if h.cliResult(t, args...).OK {
			t.Fatalf("不明确的操作范围 %v", args)
		}
	}
	for _, args := range []string{`{"refresh_now":true}`, `{"refresh_now":true,"target":null}`, `{"target":"a","enabled":true}`} {
		if env := h.mcpResult(t, "studio_quota_refresh", args); env.ErrorCode != "INVALID_REQUEST" {
			t.Fatalf("不应执行范围不明确的刷新 %s", env.ErrorCode)
		}
	}
	result := service.ControlQuotaRefreshResult{All: map[string]model.QuotaRefreshResult{
		"a": {Success: true, Email: "unmasked@example.invalid"}, "b": {Skipped: true, Message: "private"}, "c": {ProbeMessage: "private"},
	}}
	env := quotaOutcome(result)
	if env.OK || !strings.Contains(env.Error, "成功 1 个，跳过 1 个，失败 1 个") || strings.Contains(string(env.Data), "private") || strings.Contains(string(env.Data), "unmasked") {
		t.Fatal("刷新结果未正确脱敏或未区分跳过和失败")
	}
	if !quotaOutcome(service.ControlQuotaRefreshResult{Account: &model.QuotaRefreshResult{Success: true}}).OK {
		t.Fatal("单号刷新成功被误判")
	}
}
