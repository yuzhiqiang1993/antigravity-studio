package model

import (
	"encoding/json"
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
		{name: "invalid 5h threshold", input: AccountPoolRelayConfig{FiveHourMinPercent: 101}, invalid: true},
		{name: "invalid weekly threshold", input: AccountPoolRelayConfig{WeeklyMinPercent: -1}, invalid: true},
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

func TestRelayThresholdCompatibility(t *testing.T) {
	var cfg AccountPoolRelayConfig
	if err := json.Unmarshal([]byte(`{"candidate_min_percent":7}`), &cfg); err != nil {
		t.Fatal(err)
	}
	if got := cfg.QuotaThresholds(); got.FiveHour != 7 || got.Weekly != 7 {
		t.Fatalf("legacy thresholds: %+v", got)
	}
	cfg.WeeklyMinPercent = 1
	if got := cfg.QuotaThresholds(); got.FiveHour != 7 || got.Weekly != 1 {
		t.Fatalf("weekly override: %+v", got)
	}
	cfg.SetQuotaThresholds(10, 2)
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var loaded AccountPoolRelayConfig
	if err := json.Unmarshal(raw, &loaded); err != nil || loaded.QuotaThresholds() != (QuotaThresholds{FiveHour: 10, Weekly: 2}) {
		t.Fatalf("round trip: %s, %v", raw, err)
	}
	loaded.SetQuotaThresholds(3, 3)
	if loaded.CandidateMinPercent != 3 || loaded.FiveHourMinPercent != 0 || loaded.WeeklyMinPercent != 0 {
		t.Fatalf("unified threshold kept overrides: %+v", loaded)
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
