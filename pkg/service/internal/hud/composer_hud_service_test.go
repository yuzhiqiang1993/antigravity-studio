package hud

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestRetainBoundedCacheInitializesAndEvictsOnlyNewKeys(t *testing.T) {
	cache := retainBoundedCache[int](nil, "a", 2)
	if cache == nil {
		t.Fatal("nil cache was not initialized")
	}
	cache["a"] = 1
	cache["b"] = 2

	kept := retainBoundedCache(cache, "a", 2)
	kept["a"] = 3
	if len(kept) != 2 || kept["a"] != 3 || kept["b"] != 2 {
		t.Fatalf("overwriting an existing key cleared the cache: %#v", kept)
	}

	evicted := retainBoundedCache(kept, "c", 2)
	if len(evicted) != 0 {
		t.Fatalf("new key at capacity did not clear the cache: %#v", evicted)
	}
	evicted["c"] = 4
	if len(evicted) != 1 || evicted["c"] != 4 {
		t.Fatalf("cache after eviction = %#v", evicted)
	}
}

func TestInFlightBYOKRoutingModelLabel(t *testing.T) {
	sess := model.ActiveSessionNodeState{
		ModelName: "GPT-6.2-Astra (Max)",
		SessionAttribution: model.SessionAttribution{
			RequestedModelID: "byok-gpt-6-2-astra-db498837-max",
			RuntimeModelID:   "MODEL_PLACEHOLDER_M999",
			UpstreamModelID:  "gpt-6.2-astra",
		},
	}
	if got := BuildRoutingFromSession(&sess, "", "").DisplayModel; got != sess.ModelName {
		t.Fatalf("display model = %q, want %q", got, sess.ModelName)
	}
	sess.ModelName = sess.RequestedModelID
	if got := BuildRoutingFromSession(&sess, "", "").DisplayModel; got != "" {
		t.Fatalf("upstream evidence incorrectly used as the called model: %q", got)
	}
	sess.UpstreamModelID = ""
	if got := BuildRoutingFromSession(&sess, "", "").DisplayModel; got != "" {
		t.Fatalf("only internal identifiers available, got %q", got)
	}
}

func TestHistoricalRoutingKeepsModelEvidenceOnLatestRequest(t *testing.T) {
	name := "new-model"
	provider := "Provider"
	reported := `{"upstream_model_id":"old-target","response_model_id":"old-response"}`
	previous := model.ActivityLog{ID: "previous", ProviderName: &provider, ModelIdentityJSON: &reported}
	latest := model.ActivityLog{ID: "latest", ModelID: &name}
	route := buildComposerHUDRoutingFromActivity(nil, latest, previous, nil, "", "en")
	if route.DisplayModel != name || route.UpstreamModelID != "" || route.ResponseModelID != "" {
		t.Fatalf("prior request's evidence leaked into latest model: %+v", route)
	}
}

func TestCalledModelNeverFallsBackToResponseEvidence(t *testing.T) {
	const reported = "provider-response-only"
	sess := model.ActiveSessionNodeState{SessionAttribution: model.SessionAttribution{ResponseModelID: reported}}
	json := `{"response_model_id":"provider-response-only","provider_model_id":"configured-target"}`
	row := model.ActivityLog{ModelIdentityJSON: &json}
	for _, route := range []*model.ComposerHUDRoutingMetrics{
		BuildRoutingFromSession(&sess, "", "en"),
		buildComposerHUDRoutingFromActivity(nil, row, row, nil, "", "en"),
	} {
		if route.DisplayModel != "" || route.RequestedModelID != "" || route.UpstreamModelID != "" || route.ResponseModelID != reported {
			t.Fatalf("response used as called or sent model: %+v", route)
		}
	}
}
