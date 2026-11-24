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
