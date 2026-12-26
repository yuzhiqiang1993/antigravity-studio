package store_test

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestRepriceActivityLogs(t *testing.T) {
	const original = `{"usage_complete":true,"request":{"id":9007199254740993},"custom":null}`
	db := persistedActivityLogs(t, &model.ActivityLog{
		ID: "free", StatusCode: 200, InputTokens: new(1000), ModelID: new("model"),
		ModelIdentityJSON: new(`{"provider_config_id":"vendor","provider_model_id":"model"}`),
		ExtraMetadataJSON: new(original),
	})
	logs, err := db.ListRecentCompleted(1)
	if err != nil || len(logs) != 1 {
		t.Fatalf("ListRecentCompleted = %+v, %v", logs, err)
	}
	free := store.NewPricingCatalogFromJSON([]byte(`{"vendor/model":{"input":0}}`)).Snapshot()
	free.RepriceActivityLogs(logs)
	meta := jsonwire.ParseObject([]byte(*logs[0].ExtraMetadataJSON))
	if meta.Text("pricing_key") != "vendor/model" || string(meta["pricing_matched"]) != "true" ||
		string(meta["cost_usd"]) != "0" || string(meta["savings_usd"]) != "0" || string(meta["cost_lower_bound"]) != "false" {
		t.Fatalf("explicit zero price lost: %s", *logs[0].ExtraMetadataJSON)
	}
	missing := store.NewPricingCatalogFromJSON(nil)
	missing.RepriceActivityLogs(logs)
	meta = jsonwire.ParseObject([]byte(*logs[0].ExtraMetadataJSON))
	if meta.Text("pricing_revision") != missing.Revision() || string(meta["pricing_matched"]) != "false" || string(meta["cost_lower_bound"]) != "true" ||
		meta["pricing_key"] != nil || meta["cost_usd"] != nil || meta["savings_usd"] != nil ||
		string(meta["request"]) != `{"id":9007199254740993}` || string(meta["custom"]) != "null" || meta["usage_semantics_version"] != nil {
		t.Fatalf("stale pricing or changed metadata: %s", *logs[0].ExtraMetadataJSON)
	}
	stored, err := db.ListRecentCompleted(1)
	if err != nil || len(stored) != 1 || model.StringOrEmpty(stored[0].ExtraMetadataJSON) != original {
		t.Fatalf("repricing changed stored log: %+v, %v", stored, err)
	}
	for _, raw := range []string{`{"broken":`, `[]`, `{"pricing_revision":"` + free.Revision() + `"}`} {
		logs[0].ExtraMetadataJSON = &raw
		free.RepriceActivityLogs(logs)
		if logs[0].ExtraMetadataJSON != &raw {
			t.Fatalf("unexpected rewrite of %s", raw)
		}
	}
}
