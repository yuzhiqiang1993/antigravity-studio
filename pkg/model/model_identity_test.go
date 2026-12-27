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
