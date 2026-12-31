package control

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestControlPoolWindowThresholds(t *testing.T) {
	h := fixtureControls(t)
	check := func(env Envelope, fiveHour, weekly int) {
		t.Helper()
		var out model.AccountPoolRelayConfig
		if !env.OK {
			t.Fatal(env.Error)
		}
		if err := json.Unmarshal(env.Data, &out); err != nil {
			t.Fatal(err)
		}
		if got := out.QuotaThresholds(); got != (model.QuotaThresholds{FiveHour: fiveHour, Weekly: weekly}) {
			t.Fatalf("thresholds = %+v, want %d/%d", got, fiveHour, weekly)
		}
	}
	check(h.cliResult(t, "account", "pool", "set", "--five-hour-min-percent", "10", "--weekly-min-percent", "2"), 10, 2)
	check(h.mcpResult(t, "studio_account_pool_configure", `{"weekly_min_percent":3}`), 10, 3)
	for _, tool := range dispatchMCPRequest(t.Context(), nil, jsonRPCRequest{Method: "tools/list"}).Result.Tools {
		if tool.Name == "studio_account_pool_configure" {
			for _, field := range []string{"five_hour_min_percent", "weekly_min_percent"} {
				if tool.InputSchema.Properties[field].Type != "integer" {
					t.Fatalf("MCP missing integer field %s", field)
				}
			}
		}
	}
	before := h.svc.GetConfig()
	for _, args := range [][]string{
		{"--min-percent", "5", "--weekly-min-percent", "2"},
		{"--five-hour-min-percent", "0"}, {"--weekly-min-percent", "101"},
		{"--weekly-min-percent", "-1"},
	} {
		if h.cliResult(t, append([]string{"account", "pool", "set"}, args...)...).OK {
			t.Fatalf("accepted invalid thresholds %v", args)
		}
	}
	for _, input := range []string{`{"candidate_min_percent":5,"weekly_min_percent":2}`, `{"five_hour_min_percent":0}`, `{"weekly_min_percent":-1}`} {
		if h.mcpResult(t, "studio_account_pool_configure", input).OK {
			t.Fatalf("accepted invalid thresholds %s", input)
		}
	}
	if !reflect.DeepEqual(before, h.svc.GetConfig()) {
		t.Fatal("invalid input changed the stored configuration")
	}
	check(h.cliResult(t, "account", "pool", "set", "--min-percent", "7"), 7, 7)
	cfg := h.svc.GetConfig().AccountPoolRelayConfig
	if cfg.FiveHourMinPercent != 0 || cfg.WeeklyMinPercent != 0 || cfg.CandidateMinPercent != 7 {
		t.Fatalf("legacy uniform setting did not clear window overrides: %+v", cfg)
	}
}

func TestAccountCheckWindowThresholds(t *testing.T) {
	h := fixtureControls(t)
	if err := h.configStore.Update(func(cfg *model.AppConfig) error {
		cfg.AccountPoolRelayConfig.Enabled = true
		cfg.AccountPoolRelayConfig.SetQuotaThresholds(10, 2)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	snap := model.AccountQuotaSnapshot{AccountID: "a", Models: []model.ModelQuotaInfo{
		{ID: "gemini-3-pro", Window: model.QuotaWindowFiveHour, RemainingFraction: .10},
		{ID: "gemini-3-pro", Window: model.QuotaWindowWeekly, RemainingFraction: .08},
	}}
	if err := h.accountStore.SaveQuotaSnapshot("a", snap); err != nil {
		t.Fatal(err)
	}
	env := h.cliResult(t, "account", "check", "a")
	if !env.OK {
		t.Fatal(env.Error)
	}
	var out struct {
		FiveHour int `json:"five_hour_min_percent"`
		Weekly   int `json:"weekly_min_percent"`
	}
	if err := json.Unmarshal(env.Data, &out); err != nil {
		t.Fatal(err)
	}
	warnings := strings.Join(env.Warnings, "\n")
	if out.FiveHour != 10 || out.Weekly != 2 || !strings.Contains(warnings, "门槛 10%") || strings.Contains(warnings, "weekly 窗口余量未超过") {
		t.Fatalf("window thresholds=%+v, warnings=%s", out, warnings)
	}
	snap.Models[0].RemainingFraction, snap.Models[1].RemainingFraction = .11, .02
	if err := h.accountStore.SaveQuotaSnapshot("a", snap); err != nil {
		t.Fatal(err)
	}
	env = h.mcpResult(t, "studio_account_check", `{"target":"a"}`)
	warnings = strings.Join(env.Warnings, "\n")
	if !env.OK || !strings.Contains(warnings, "weekly 窗口余量未超过调度门槛 2%") || strings.Contains(warnings, "门槛 10%") {
		t.Fatalf("weekly threshold was not applied: %s", warnings)
	}
}

func TestAccountListSelectsQuotaWindowsAcrossGroups(t *testing.T) {
	h := fixtureControls(t)
	snap := model.AccountQuotaSnapshot{
		AccountID: "a",
		Groups: []model.QuotaGroup{
			{ID: "gemini-pro", Buckets: []model.ModelQuotaInfo{{ID: "shared", Window: "5h", RemainingFraction: .42, Percentage: 42}}},
			{Family: "gemini", Buckets: []model.ModelQuotaInfo{{ID: "shared", Window: "5h", RemainingFraction: .01, Percentage: 1}}},
			{Family: "claude", Buckets: []model.ModelQuotaInfo{{ID: "short", Window: "5h", RemainingFraction: .95, Percentage: 95, IsExhausted: true}}},
			{Family: "claude", Buckets: []model.ModelQuotaInfo{
				{ID: "inactive", Window: "weekly", Disabled: true},
				{ID: "active", Window: "weekly", RemainingFraction: .34, Percentage: 34},
			}},
		},
		Models: []model.ModelQuotaInfo{{ID: "gemini-week", Window: "weekly", RemainingFraction: .17, Percentage: 17}},
	}
	if err := h.accountStore.SaveQuotaSnapshot("a", snap); err != nil {
		t.Fatal(err)
	}
	for _, env := range []Envelope{h.cliResult(t, "account", "list"), h.mcpResult(t, "studio_accounts_list", "{}")} {
		var list accountsResponse
		if !env.OK || json.Unmarshal(env.Data, &list) != nil {
			t.Fatalf("账号列表失败：%s", env.ErrorCode)
		}
		found := false
		for _, a := range list.Accounts {
			if a.ID != "a" {
				continue
			}
			found = true
			if a.Gemini5h == nil || a.Gemini5h.Percent != 42 || a.GeminiWeekly == nil || a.GeminiWeekly.Percent != 17 ||
				a.Claude5h == nil || a.Claude5h.Percent != 0 || a.ClaudeWeekly == nil || a.ClaudeWeekly.Percent != 34 {
				t.Fatalf("双窗口选择错误：%+v %+v %+v %+v", a.Gemini5h, a.GeminiWeekly, a.Claude5h, a.ClaudeWeekly)
			}
		}
		if !found {
			t.Fatal("缺少账号 a")
		}
	}
	// 列表过滤禁用桶，单号诊断仍要能显示它。
	check := h.cliResult(t, "account", "check", "a")
	if !check.OK || !strings.Contains(strings.Join(check.Warnings, "\n"), "claude weekly 窗口已禁用") {
		t.Fatalf("单号诊断缺少禁用桶告警：%v", check.Warnings)
	}
}
