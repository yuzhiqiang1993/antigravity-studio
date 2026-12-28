package model

import (
	"reflect"
	"testing"
)

func TestCLIGatewayWindow(t *testing.T) {
	for _, tc := range []struct {
		window, output, requested, input, working int64
	}{
		{256000, 128000, 224000, 256000, 128000},
		{256000, 128000, 90000, 218000, 90000},
		{256000, 16000, 96000, 136000, 96000},
		{256000, 16000, 230000, 256000, 216000},
		{512000, 128000, 380000, 512000, 256000},
		{32000, 8000, 26000, 32000, 24000},
	} {
		limits := ModelTokenLimits{ContextWindow: &tc.window, OutputTokenLimit: &tc.output}
		if input, work := limits.CLIGatewayWindow(tc.requested); input != tc.input || work != tc.working {
			t.Errorf("%+v: got input=%d working=%d", tc, input, work)
		}
	}
}

func TestAcceptedIDsPreserveAllModelIdentities(t *testing.T) {
	variant := ModelRouteVariant{
		VariantID:      "route",
		RuntimeModelID: "models/gpt-4o[128k]",
		CatalogModelID: "models/catalog-gpt-4o",
	}
	want := []string{"route", "gpt-4o[128k]", "gpt-4o", "catalog-gpt-4o"}
	if got := AcceptedIDs(variant); !reflect.DeepEqual(got, want) {
		t.Fatalf("AcceptedIDs() = %v, want %v", got, want)
	}

	lvXHigh := ReasoningLevelXHigh
	xhighVariant := ModelRouteVariant{
		VariantID:        "variant-neon-x-high",
		RuntimeModelID:   "MODEL_PLACEHOLDER_M901",
		CatalogModelID:   "byok-ai-studio-gemini-4-neon-668a7c76-xhigh",
		Kind:             ModelVariantReasoningVariant,
		ReasoningProfile: &ReasoningProfile{Level: &lvXHigh},
	}
	wantXHigh := []string{
		"variant-neon-x-high",
		"MODEL_PLACEHOLDER_M901",
		"byok-ai-studio-gemini-4-neon-668a7c76-xhigh",
		"byok-ai-studio-gemini-4-neon-668a7c76-x-high",
	}
	if got := AcceptedIDs(xhighVariant); !reflect.DeepEqual(got, wantXHigh) {
		t.Fatalf("AcceptedIDs(xhigh) = %v, want %v", got, wantXHigh)
	}
}

func TestFormatActivityModelLabel(t *testing.T) {
	for _, tc := range []struct {
		name  string
		level ReasoningLevel
		want  string
	}{
		{"GPT-6.2-Astra (Extra High)", ReasoningLevelXHigh, "GPT-6.2-Astra (Extra High)"},
		{"GPT-6.2-Astra (Extra High)", ReasoningLevelHigh, "GPT-6.2-Astra (High)"},
		{"GPT-6.2-Astra (High)", ReasoningLevelXHigh, "GPT-6.2-Astra (X-High)"},
		{"GPT-6.2-Astra", ReasoningLevelXHigh, "GPT-6.2-Astra (X-High)"},
		{"GPT-6.2-Astra (High)", ReasoningLevelOff, "GPT-6.2-Astra"},
		{"GPT-6.2-Astra Extra High", ReasoningLevelOff, "GPT-6.2-Astra"},
		{"GPT-6.2-Astra", ReasoningLevelOff, "GPT-6.2-Astra"},
		{"GPT-6.2-Astra (Off)", ReasoningLevelOff, "GPT-6.2-Astra (Off)"},
	} {
		if got := FormatActivityModelLabel(tc.name, tc.level); got != tc.want {
			t.Errorf("FormatActivityModelLabel(%q, %q) = %q, want %q", tc.name, tc.level, got, tc.want)
		}
		identity := ActivityModelIdentity{DisplayName: &tc.name, ReasoningProfile: &ActivityReasoningProfile{Level: &tc.level}}
		if got := identity.DetailedDisplayName(); got != tc.want {
			t.Errorf("DetailedDisplayName(%q, %q) = %q, want %q", tc.name, tc.level, got, tc.want)
		}
	}

	reqID, upID, respID := "gemini-4-neon-xhigh", "gemini-4-neon-xhigh", "gemini-4-neon"
	official := ActivityModelIdentity{RequestedModelID: &reqID, UpstreamModelID: &upID, ResponseModelID: &respID}
	if got := official.DetailedDisplayName(); got != "gemini-4-neon-xhigh" {
		t.Errorf("official DetailedDisplayName() = %q, want gemini-4-neon-xhigh", got)
	}
	onlyReq := ActivityModelIdentity{RequestedModelID: &reqID, ResponseModelID: &respID}
	if got := onlyReq.DetailedDisplayName(); got != "gemini-4-neon-xhigh" {
		t.Errorf("requested-only DetailedDisplayName() = %q, want gemini-4-neon-xhigh", got)
	}
}

func TestProviderPresetSnapshotsAreIndependent(t *testing.T) {
	first := ProviderPresets()
	key, category := first[0].ID, first[0].Categories[0]
	first[0].ID, first[0].Categories[0] = "changed", "changed"
	found, ok := FindProviderPreset(key)
	if !ok || found.ID != key || found.Categories[0] != category {
		t.Fatal("修改预设快照不应影响控制面查询")
	}
	found.Categories[0] = "changed"
	if got := ProviderPresets()[0]; got.ID != key || got.Categories[0] != category {
		t.Fatal("控制面查询结果不应暴露共享分类切片")
	}
}

func TestMigrateZeroedCompressionPolicies(t *testing.T) {
	zeroed := ModelCompressionPolicy{
		Enabled:                     true,
		MaxOverheadRatio:            "0.0",
		MovingWindowSize:            "0.0",
		MaxUserRequests:             0,
		IncludeConversationLog:      false,
		IncludeRunningTaskSnapshots: false,
		IncludeSubagentSnapshots:    false,
		IncludeArtifactSnapshots:    false,
		RetryConfig:                 CustomModelCheckpointRetryConfig{MaxRetries: 0, InitialSleepDurationMs: 0, ExponentialMultiplier: 1},
		TokenThreshold:              252000,
		MaxTokenLimit:               280000,
		MaxOutputTokens:             16384,
	}
	minimal := ModelCompressionPolicy{Enabled: true, TokenThreshold: 12345, MaxTokenLimit: 24000, Strategy: "CHECKPOINT_STRATEGY_SAME_MODEL"}
	disabled := zeroed
	disabled.Enabled = false
	cfg := AppConfig{
		CompressionPolicyAssignments: []ModelCompressionPolicyAssignment{
			{TargetType: CompressionTargetProviderBinding, TargetID: "b1", Policy: zeroed},
			{TargetType: CompressionTargetOfficialCatalog, TargetID: "m1", Policy: minimal},
			{TargetType: CompressionTargetProviderBinding, TargetID: "b2", Policy: disabled},
		},
		ProviderModelBindings: []ProviderModelBinding{
			{BindingID: "b1", CompressionPolicy: new(zeroed)},
		},
	}
	if !MigrateZeroedCompressionPolicies(&cfg) {
		t.Fatal("expected v1.28.0 zeroed compression policy to be repaired")
	}
	got := cfg.CompressionPolicyAssignments[0].Policy
	if got.MaxOverheadRatio != "0.30" || got.MovingWindowSize != "1" || got.MaxUserRequests != 10 ||
		!got.IncludeConversationLog || !got.IncludeRunningTaskSnapshots || !got.IncludeSubagentSnapshots || !got.IncludeArtifactSnapshots ||
		got.RetryConfig.InitialSleepDurationMs != 1000 || got.RetryConfig.ExponentialMultiplier != 2 ||
		got.MaxTokenLimit != 280000 || got.TokenThreshold != 252000 || got.MaxOutputTokens != 16384 {
		t.Fatalf("unexpected repaired assignment policy: %+v", got)
	}
	if cfg.ProviderModelBindings[0].CompressionPolicy.MaxOverheadRatio != "0.30" {
		t.Fatalf("expected embedded binding policy to be repaired: %+v", cfg.ProviderModelBindings[0].CompressionPolicy)
	}
	if cfg.CompressionPolicyAssignments[1].Policy != minimal {
		t.Fatalf("minimal policy without 0.0 fingerprint must not be modified: %+v", cfg.CompressionPolicyAssignments[1].Policy)
	}
	if cfg.CompressionPolicyAssignments[2].Policy != disabled {
		t.Fatalf("disabled policy must not be modified: %+v", cfg.CompressionPolicyAssignments[2].Policy)
	}
	if MigrateZeroedCompressionPolicies(&cfg) {
		t.Fatal("migration must be idempotent on second pass")
	}
}
