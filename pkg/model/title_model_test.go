package model

import "testing"

func TestGroupOfficialModelsSeparatesSameBaseNameAcrossFamiliesAndVendors(t *testing.T) {
	models := []OfficialCatalogModel{
		{
			CatalogModelID:     "gemini-alpha-low",
			BaseModelID:        "gemini-alpha",
			DisplayName:        "Alpha Preview (Low)",
			ProviderVendor:     "MODEL_PROVIDER_GOOGLE",
			CatalogAPIProvider: "API_PROVIDER_GOOGLE_GEMINI",
			IsRecommended:      true,
			Roles:              []string{"agent"},
		},
		{
			CatalogModelID:     "gemini-alpha-high",
			DisplayName:        "Alpha Preview (High)",
			ProviderVendor:     "MODEL_PROVIDER_GOOGLE",
			CatalogAPIProvider: "API_PROVIDER_GOOGLE_GEMINI",
			IsRecommended:      true,
			Roles:              []string{"agent"},
		},
		{
			CatalogModelID:     "claude-alpha-high",
			BaseModelID:        "claude-alpha",
			DisplayName:        "Alpha Preview (High)",
			ProviderVendor:     "MODEL_PROVIDER_ANTHROPIC",
			CatalogAPIProvider: "API_PROVIDER_ANTHROPIC_VERTEX",
			IsRecommended:      true,
			Roles:              []string{"agent"},
		},
	}

	groups := GroupOfficialModels(models)
	if len(groups) != 2 {
		t.Fatalf("expected 2 isolated groups for same BaseName across vendors/families, got %d: %+v", len(groups), groups)
	}
	if groups[0].BaseName != "Alpha Preview" || groups[1].BaseName != "Alpha Preview" {
		t.Fatalf("expected preserved BaseName 'Alpha Preview', got %q and %q", groups[0].BaseName, groups[1].BaseName)
	}

	var claudeCount, geminiCount int
	for _, g := range groups {
		switch g.BaseItem.ProviderVendor {
		case "MODEL_PROVIDER_GOOGLE":
			geminiCount = len(g.Variants)
		case "MODEL_PROVIDER_ANTHROPIC":
			claudeCount = len(g.Variants)
		}
	}
	if geminiCount != 2 || claudeCount != 1 {
		t.Fatalf("expected gemini variants=2 and claude variants=1, got gemini=%d claude=%d", geminiCount, claudeCount)
	}
}

func TestDeriveTitleModelOptionsZeroHardcodedColdStartAndTextFilter(t *testing.T) {
	if got := DeriveTitleModelOptions(nil); len(got) != 0 {
		t.Fatalf("expected empty title model options without catalog, got %+v", got)
	}

	opts := DeriveTitleModelOptions([]OfficialCatalogModel{
		{
			CatalogModelID: "gemini-test-flash-high",
			DisplayName:    "Gemini Test Flash (High)",
			IsRecommended:  true,
			Roles:          []string{"agent"},
		},
		{
			CatalogModelID: "gemini-test-image",
			DisplayName:    "Gemini Test Image",
			IsRecommended:  true,
			Roles:          []string{"agent"},
		},
		{
			CatalogModelID: "claude-test-sonnet",
			DisplayName:    "Claude Test Sonnet",
			IsRecommended:  true,
			Roles:          []string{"agent"},
		},
	})
	if len(opts) != 1 || opts[0].ID != "gemini-test-flash-high" {
		t.Fatalf("expected only text Gemini title model option, got %+v", opts)
	}
}
