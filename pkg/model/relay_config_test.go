package model

import (
	"reflect"
	"testing"
	"time"
)

func TestNormalizeAccountPoolRelayConfig(t *testing.T) {
	for _, tc := range []struct {
		name                string
		input               AccountPoolRelayConfig
		strategy            AccountSelectionStrategy
		threshold, cooldown int
		invalid             bool
	}{
		{name: "legacy defaults", strategy: StrategyFailoverRelay, threshold: 5, cooldown: 60},
		{name: "valid custom", input: AccountPoolRelayConfig{Strategy: " sticky_session ", CandidateMinPercent: 7, RateLimitCooldownSeconds: 45}, strategy: StrategyStickySession, threshold: 7, cooldown: 45},
		{name: "valid 1 percent", input: AccountPoolRelayConfig{CandidateMinPercent: 1}, strategy: StrategyFailoverRelay, threshold: 1, cooldown: 60},
		{name: "legacy invalid defaults", input: AccountPoolRelayConfig{CandidateMinPercent: -1, RateLimitCooldownSeconds: -1}, strategy: StrategyFailoverRelay, threshold: 5, cooldown: 60},
		{name: "below effective minimum", input: AccountPoolRelayConfig{CandidateMinPercent: 0}, strategy: StrategyFailoverRelay, threshold: 5, cooldown: 60},
		{name: "unknown strategy", input: AccountPoolRelayConfig{Strategy: "UNKNOWN"}, invalid: true},
		{name: "invalid threshold", input: AccountPoolRelayConfig{CandidateMinPercent: 101}, invalid: true},
		{name: "overflow cooldown", input: AccountPoolRelayConfig{RateLimitCooldownSeconds: int((1<<63-1)/time.Second) + 1}, invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeAccountPoolRelayConfig(tc.input)
			if (err != nil) != tc.invalid {
				t.Fatalf("error=%v, invalid=%v", err, tc.invalid)
			}
			if tc.invalid {
				return
			}
			if got.Strategy != tc.strategy || got.CandidateMinPercent != tc.threshold || got.RateLimitCooldownSeconds != tc.cooldown || got.Enabled != tc.input.Enabled {
				t.Fatalf("unexpected normalized config: %+v", got)
			}
			if got.ExcludedAccountIDs == nil {
				t.Fatal("empty exclusion list must serialize as []")
			}
			second, err := NormalizeAccountPoolRelayConfig(got)
			if err != nil || !reflect.DeepEqual(second, got) {
				t.Fatalf("normalization must be idempotent: %+v, %v", second, err)
			}
		})
	}
}

func TestNormalizeRelayExcludedAccountIDs(t *testing.T) {
	accounts := []AccountInfo{
		{ID: "account-a", Profile: AccountProfile{Email: "Alice@Example.invalid"}},
		{ID: "account-b", Profile: AccountProfile{Email: "bob@example.invalid"}},
	}
	input := []string{" ALICE@EXAMPLE.INVALID ", "account-a", " account-b ", "", " ", "missing-id", "missing-id", "Missing@Example.invalid"}
	original := append([]string(nil), input...)
	got := NormalizeRelayExcludedAccountIDs(input, accounts)
	want := []string{"account-a", "account-b", "missing-id", "Missing@Example.invalid"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if !reflect.DeepEqual(input, original) {
		t.Fatal("normalization mutated caller's slice")
	}
	if got := NormalizeRelayExcludedAccountIDs(nil, nil); got == nil || len(got) != 0 {
		t.Fatalf("empty list=%v", got)
	}
}

func boolPtr(v bool) *bool { return &v }

func TestNormalizeAccountPoolRelayConfig_ModelDispatch(t *testing.T) {
	t.Run("migrates legacy MODEL_DISPATCH strategy to independent toggle and clears fallback", func(t *testing.T) {
		cfg := AccountPoolRelayConfig{
			Enabled:                       true,
			Strategy:                      StrategyModelDispatch,
			ModelDispatchFallbackStrategy: AccountSelectionStrategy("sticky_session"),
			ModelPreferredAccounts: map[string][]string{
				"gemini-2.5-flash": {"acc-1"},
			},
		}
		normalized, err := NormalizeAccountPoolRelayConfig(cfg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !normalized.ModelDispatchEnabled || !normalized.IsModelDispatchActive() {
			t.Fatalf("expected ModelDispatchEnabled and IsModelDispatchActive true, got (%v, %v)", normalized.ModelDispatchEnabled, normalized.IsModelDispatchActive())
		}
		if normalized.Strategy != StrategyStickySession {
			t.Fatalf("Strategy = %q, want %q", normalized.Strategy, StrategyStickySession)
		}
		if normalized.ModelDispatchFallbackStrategy != "" {
			t.Fatalf("ModelDispatchFallbackStrategy = %q, want empty after migration", normalized.ModelDispatchFallbackStrategy)
		}
		if normalized.EffectiveModelDispatchFallbackStrategy() != StrategyStickySession {
			t.Fatalf("EffectiveModelDispatchFallbackStrategy = %q, want %q", normalized.EffectiveModelDispatchFallbackStrategy(), StrategyStickySession)
		}
		if !normalized.AllowModelPriorityFallback() {
			t.Fatalf("expected AllowModelPriorityFallback default true, got false")
		}

		// 没有优先账号规则的旧 MODEL_DISPATCH 迁移后自动关闭开关并回填默认 FAILOVER_RELAY
		noRulesNoFallback, err := NormalizeAccountPoolRelayConfig(AccountPoolRelayConfig{
			Enabled:  true,
			Strategy: StrategyModelDispatch,
		})
		if err != nil {
			t.Fatalf("unexpected error for legacy MODEL_DISPATCH without rules: %v", err)
		}
		if noRulesNoFallback.ModelDispatchEnabled || noRulesNoFallback.Strategy != StrategyFailoverRelay {
			t.Fatalf("got (enabled=%v, strategy=%q), want (false, FAILOVER_RELAY)", noRulesNoFallback.ModelDispatchEnabled, noRulesNoFallback.Strategy)
		}

		// Enabled=false 时保留 ModelDispatchEnabled，但 IsModelDispatchActive() 为 false
		disabledPool, err := NormalizeAccountPoolRelayConfig(AccountPoolRelayConfig{
			Enabled:              false,
			ModelDispatchEnabled: true,
			Strategy:             StrategyRoundRobin,
			ModelPreferredAccounts: map[string][]string{
				"gemini-2.5-flash": {"acc-1"},
			},
		})
		if err != nil {
			t.Fatalf("unexpected error for disabled pool: %v", err)
		}
		if !disabledPool.ModelDispatchEnabled || disabledPool.IsModelDispatchActive() || disabledPool.Strategy != StrategyRoundRobin {
			t.Fatalf("disabled pool unexpected state: %+v", disabledPool)
		}

		for _, invalid := range []AccountSelectionStrategy{StrategyModelDispatch, "UNKNOWN_FALLBACK"} {
			bad := AccountPoolRelayConfig{
				Strategy:                      StrategyModelDispatch,
				ModelDispatchFallbackStrategy: invalid,
			}
			if _, err := NormalizeAccountPoolRelayConfig(bad); err == nil {
				t.Fatalf("expected error for fallback strategy %q", invalid)
			}
		}
	})

	t.Run("normalizes model preferred accounts, resolves emails, deduplicates, and isolates bool flag", func(t *testing.T) {
		accounts := []AccountInfo{
			{ID: "acc-ultra", Profile: AccountProfile{Email: "Ultra@Example.com"}},
			{ID: "acc-pro", Profile: AccountProfile{Email: "pro@example.com"}},
		}
		fallbackSrc := boolPtr(false)
		cfg := AccountPoolRelayConfig{
			Enabled:               true,
			ModelDispatchEnabled:  true,
			Strategy:              StrategyFailoverRelay,
			ModelPriorityFallback: fallbackSrc,
			ModelPreferredAccounts: map[string][]string{
				"models/gemini-4-carbon-high[128k]": {"ultra@example.com", "dormant-acc", "ultra@example.com"},
				"gemini-4-carbon-low":               {"pro@example.com"},
				"gemini-2.5-flash":                  {},
				"   ":                               {"acc-pro"},
			},
		}

		normalized := NormalizeRelayConfigWithAccounts(cfg, accounts)
		// 修改源指针不应影响已归一化配置
		*fallbackSrc = true
		if normalized.AllowModelPriorityFallback() {
			t.Fatalf("bool flag mutated or wrong: AllowModelPriorityFallback=%v, want false", normalized.AllowModelPriorityFallback())
		}
		if !normalized.HasModelDispatchRules() {
			t.Fatal("expected HasModelDispatchRules() = true")
		}
		wantPreferred := map[string][]string{
			"gemini-4-carbon": {"acc-pro", "acc-ultra", "dormant-acc"},
		}
		if !reflect.DeepEqual(normalized.ModelPreferredAccounts, wantPreferred) {
			t.Fatalf("ModelPreferredAccounts = %+v, want %+v", normalized.ModelPreferredAccounts, wantPreferred)
		}
	})

	t.Run("HasModelDispatchRules reflects non-empty ModelPreferredAccounts entries", func(t *testing.T) {
		defaultCfg := AccountPoolRelayConfig{ModelDispatchEnabled: true, Strategy: StrategyFailoverRelay}
		if defaultCfg.HasModelDispatchRules() {
			t.Fatal("expected HasModelDispatchRules() = false when ModelPreferredAccounts is empty")
		}

		blankEntries := AccountPoolRelayConfig{
			ModelDispatchEnabled:  true,
			Strategy:              StrategyFailoverRelay,
			ModelPriorityFallback: boolPtr(false),
			ModelPreferredAccounts: map[string][]string{
				"gemini-2.5-flash": {"  "},
				"":                 {"acc-1"},
			},
		}
		if blankEntries.HasModelDispatchRules() {
			t.Fatal("expected HasModelDispatchRules() = false when all model/account entries are blank")
		}

		validRule := AccountPoolRelayConfig{
			ModelDispatchEnabled:  true,
			Strategy:              StrategyFailoverRelay,
			ModelPriorityFallback: boolPtr(false),
			ModelPreferredAccounts: map[string][]string{
				"gemini-2.5-flash": {"acc-1"},
			},
		}
		if !validRule.HasModelDispatchRules() {
			t.Fatal("expected HasModelDispatchRules() = true when at least one model has a preferred account")
		}
	})
}

func TestModelSeriesKey(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"models/gemini-4-carbon-high[128k]", "gemini-4-carbon"},
		{"gemini-4-carbon-disabled", "gemini-4-carbon"},
		{"claude-4.6-opus-thinking-tiered", "claude-4.6-opus"},
		{"claude-opus-5-5@default", "claude-opus-5-5"},
		{"claude-sonnet-5-5-high@default", "claude-sonnet-5-5"},
		{"models/gemini-3.8-flash@001[1m]", "gemini-3.8-flash"},
		{"GEMINI-2.5-FLASH-MINIMAL", "gemini-2.5-flash"},
		{"  ", ""},
	}
	for _, tc := range cases {
		if got := ModelSeriesKey(tc.in); got != tc.want {
			t.Errorf("ModelSeriesKey(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
