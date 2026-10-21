package model

import (
	"testing"
)

func strPtr(v string) *string { return &v }
func i64Ptr(v int64) *int64   { return &v }

func TestFilterMainAgentModelsRequiresAgentAndRecommended(t *testing.T) {
	models := []OfficialCatalogModel{
		{CatalogModelID: "gemini-3.8-flash-high", DisplayName: "Gemini 3.8 Flash (High)", Roles: []string{"agent"}, IsRecommended: true},
		{CatalogModelID: "gemini-3.8-flash-low", DisplayName: "Gemini 3.8 Flash (Low)", Roles: []string{"agent"}, IsRecommended: true},
		{CatalogModelID: "chat_20706", DisplayName: "chat_20706", Roles: []string{"agent"}, IsRecommended: false},
		{CatalogModelID: "gemini-2.5-flash", DisplayName: "Gemini 3.5 Flash Lite", Roles: []string{"agent"}, IsRecommended: true, IsDeprecated: true},
		{CatalogModelID: "gemini-3.1-flash-image", DisplayName: "Gemini 3.1 Flash Image", Roles: []string{"image"}},
	}

	got := FilterMainAgentModels(models)
	if len(got) != 2 {
		t.Fatalf("expected 2 agent models, got %d: %+v", len(got), got)
	}
	for _, m := range got {
		if m.CatalogModelID == "chat_20706" || m.CatalogModelID == "gemini-2.5-flash" || m.CatalogModelID == "gemini-3.1-flash-image" {
			t.Fatalf("unexpected model kept: %s", m.CatalogModelID)
		}
	}
}

func TestFilterMainAgentModelsFallsBackToNotDeprecated(t *testing.T) {
	models := []OfficialCatalogModel{
		{CatalogModelID: "a", DisplayName: "A"},
		{CatalogModelID: "b", DisplayName: "B", IsDeprecated: true},
	}
	got := FilterMainAgentModels(models)
	if len(got) != 1 || got[0].CatalogModelID != "a" {
		t.Fatalf("expected only non-deprecated model, got %+v", got)
	}
}

func TestGroupOfficialModelsSplitsBaseAndVariant(t *testing.T) {
	models := []OfficialCatalogModel{
		{CatalogModelID: "g38-low", DisplayName: "Gemini 3.8 Flash (Low)", Roles: []string{"agent"}, IsRecommended: true, AgentSortOrder: i64Ptr(3)},
		{CatalogModelID: "g38-high", DisplayName: "Gemini 3.8 Flash (High)", Roles: []string{"agent"}, IsRecommended: true, AgentSortOrder: i64Ptr(1)},
		{CatalogModelID: "g38-med", DisplayName: "Gemini 3.8 Flash (Medium)", Roles: []string{"agent"}, IsRecommended: true, AgentSortOrder: i64Ptr(2)},
	}

	groups := GroupOfficialModels(models)
	if len(groups) != 1 {
		t.Fatalf("expected 1 group, got %d", len(groups))
	}
	group := groups[0]
	if group.BaseName != "Gemini 3.8 Flash" {
		t.Fatalf("baseName = %q", group.BaseName)
	}
	wantOrder := []string{"High", "Medium", "Low"}
	if len(group.Variants) != len(wantOrder) {
		t.Fatalf("variants = %d", len(group.Variants))
	}
	for i, want := range wantOrder {
		if group.Variants[i].Label != want {
			t.Fatalf("variant[%d] = %q, want %q", i, group.Variants[i].Label, want)
		}
	}
}

func TestDeriveTitleModelOptionsKeepsOnlyGemini(t *testing.T) {
	models := []OfficialCatalogModel{
		{CatalogModelID: "gemini-3.8-flash-high", DisplayName: "Gemini 3.8 Flash (High)", Roles: []string{"agent"}, IsRecommended: true},
		{CatalogModelID: "claude-opus-4-6-thinking", DisplayName: "Claude Opus 4.6 (Thinking)", Roles: []string{"agent"}, IsRecommended: true},
		{CatalogModelID: "chat_20706", DisplayName: "chat_20706", Roles: []string{"agent"}, IsRecommended: false},
	}

	options := DeriveTitleModelOptions(models)
	if len(options) != 1 {
		t.Fatalf("expected 1 gemini option, got %d: %+v", len(options), options)
	}
	option := options[0]
	if option.ID != "gemini-3.8-flash-high" || option.GroupName != "Gemini 3.8 Flash" || option.VariantLabel != "High" {
		t.Fatalf("unexpected option: %+v", option)
	}
}

func TestDeriveTitleModelOptionsFallsBackWhenCatalogEmpty(t *testing.T) {
	options := DeriveTitleModelOptions(nil)
	if len(options) != len(OfficialGeminiTitleFallbackOptions) {
		t.Fatalf("expected %d fallback options, got %d", len(OfficialGeminiTitleFallbackOptions), len(options))
	}
	if options[0].ID != "gemini-3.8-flash-high" {
		t.Fatalf("unexpected first fallback option: %+v", options[0])
	}
}

func TestSplitModelName(t *testing.T) {
	cases := []struct {
		raw     string
		base    string
		variant string
	}{
		{"Gemini 3.8 Flash (High)", "Gemini 3.8 Flash", "High"},
		{"Gemini 2.5 Pro", "Gemini 2.5 Pro", ""},
		{"chat_20706", "chat_20706", ""},
		{"Gemini 3.1 Pro (Low)", "Gemini 3.1 Pro", "Low"},
	}
	for _, c := range cases {
		base, variant := SplitModelName(c.raw)
		if base != c.base || variant != c.variant {
			t.Fatalf("SplitModelName(%q) = (%q, %q), want (%q, %q)", c.raw, base, variant, c.base, c.variant)
		}
	}
}
