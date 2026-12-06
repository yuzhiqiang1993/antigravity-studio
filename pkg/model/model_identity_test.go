package model

import (
	"reflect"
	"testing"
)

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
	} {
		if got := FormatActivityModelLabel(tc.name, tc.level); got != tc.want {
			t.Errorf("FormatActivityModelLabel(%q, %q) = %q, want %q", tc.name, tc.level, got, tc.want)
		}
	}
}
