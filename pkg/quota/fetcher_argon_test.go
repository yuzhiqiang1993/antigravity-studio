package quota

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const ordinaryGeminiSummary = `{"displayName":"Gemini Models","buckets":[
	{"bucketId":"gemini-weekly","window":"weekly","remainingFraction":0.82,"resetTime":"2030-01-02T03:04:05Z"},
	{"bucketId":"gemini-5h","window":"5h","remainingFraction":0.43}]}`
const argonSummary = `{"displayName":"Gemini4Argon","buckets":[
	{"bucketId":"gemini-argon-wtu-weekly","window":"weekly","remainingFraction":0.17,"resetTime":"2030-01-03T03:04:05Z"}]}`
const claudeSummary = `{"displayName":"Claude","buckets":[
	{"bucketId":"claude-weekly","window":"weekly","remainingFraction":0.66}]}`

func TestParseQuotaSummaryArgonIndependentOfOrder(t *testing.T) {
	for _, entries := range [][]string{
		{argonSummary, ordinaryGeminiSummary, claudeSummary},
		{ordinaryGeminiSummary, claudeSummary, argonSummary},
		{claudeSummary, argonSummary, ordinaryGeminiSummary},
	} {
		body := `{"response":{"quotaSummary":{"groups":[` + strings.Join(entries, ",") + `]}}}`
		groups := parseQuotaSummaryGroups(body)
		sortQuotaBuckets(groups)
		if len(groups) != 3 {
			t.Fatalf("independent groups = %+v", groups)
		}
		byID := make(map[string]model.QuotaGroup)
		for _, group := range groups {
			if _, exists := byID[group.ID]; exists {
				t.Fatalf("duplicate group ID: %q", group.ID)
			}
			byID[group.ID] = group
		}
		gemini := byID["gemini"]
		if gemini.Family != "gemini" || gemini.DisplayName != "Gemini Models" || len(gemini.Buckets) != 2 {
			t.Fatalf("ordinary Gemini = %+v", gemini)
		}
		for i, want := range []struct {
			id     string
			window model.QuotaWindow
			value  float64
		}{
			{"gemini-5h", model.QuotaWindowFiveHour, 0.43},
			{"gemini-weekly", model.QuotaWindowWeekly, 0.82},
		} {
			bucket := gemini.Buckets[i]
			if bucket.ID != want.id || bucket.Window != want.window || bucket.RemainingFraction != want.value {
				t.Fatalf("ordinary slot %d = %+v", i, bucket)
			}
		}
		argon := byID[model.QuotaGroupGeminiArgon]
		if argon.Family != "gemini" || argon.DisplayName != "Gemini4Argon" || argon.Label != "Gemini Argon" || len(argon.Buckets) != 1 {
			t.Fatalf("Argon = %+v", argon)
		}
		bucket := argon.Buckets[0]
		if bucket.ID != "gemini-argon-wtu-weekly" || bucket.Window != model.QuotaWindowWeekly || bucket.RemainingFraction != 0.17 || bucket.Percentage != 17 || bucket.Family == nil || *bucket.Family != "gemini" || bucket.ResetTimeEpochSeconds == nil {
			t.Fatalf("Argon weekly bucket = %+v", bucket)
		}
		if byID["claude"].Family != "claude" || len(byID["claude"].Buckets) != 1 {
			t.Fatalf("Claude = %+v", byID["claude"])
		}
	}
}

func TestParseQuotaSummaryMixedGeminiBuckets(t *testing.T) {
	ordinary := `{"bucketId":"gemini-weekly","remainingFraction":0.82}`
	argon := `{"bucketId":"gemini-argon-wtu-weekly","remainingFraction":0.17}`
	for _, metadata := range []string{`"displayName":"Gemini Models",`, ""} {
		for _, buckets := range []string{ordinary + "," + argon, argon + "," + ordinary} {
			groups := parseQuotaSummaryGroups(`{"groups":[{` + metadata + `"buckets":[` + buckets + `]}]}`)
			if len(groups) != 2 {
				t.Fatalf("ordinary and Argon buckets must remain independent: %+v", groups)
			}
			for _, group := range groups {
				wantID, wantFraction := "gemini-weekly", 0.82
				if group.ID == model.QuotaGroupGeminiArgon {
					wantID, wantFraction = "gemini-argon-wtu-weekly", 0.17
				} else if group.ID != "gemini" {
					t.Fatalf("unexpected group ID: %q", group.ID)
				}
				if group.Family != "gemini" || len(group.Buckets) != 1 {
					t.Fatalf("mixed group: %+v", group)
				}
				if bucket := group.Buckets[0]; bucket.ID != wantID || bucket.RemainingFraction != wantFraction || bucket.Window != model.QuotaWindowWeekly {
					t.Fatalf("wrong independent weekly bucket: %+v", bucket)
				}
			}
		}
	}
}

func TestParseQuotaSummaryArgonWeeklyOnly(t *testing.T) {
	for _, body := range []string{
		`{"groups":[` + argonSummary + `]}`,
		`{"groups":[{"buckets":[{"bucketId":"gemini-argon-wtu-weekly","remainingFraction":0.17}]}]}`,
		`{"groups":{"gemini-argon":{"weekly":{"remainingFraction":0.17}}}}`,
		`{"buckets":[{"family":"gemini","bucketId":"gemini-argon-wtu-weekly","remainingFraction":0.17}]}`,
	} {
		groups := parseQuotaSummaryGroups(body)
		if len(groups) != 1 || groups[0].ID != model.QuotaGroupGeminiArgon || groups[0].Family != "gemini" || len(groups[0].Buckets) != 1 {
			t.Fatalf("weekly-only summary = %+v for %s", groups, body)
		}
		if bucket := groups[0].Buckets[0]; bucket.Window != model.QuotaWindowWeekly || bucket.RemainingFraction != 0.17 {
			t.Fatalf("must not invent a 5h slot: %+v", bucket)
		}
	}
}

func TestParseQuotaSummaryLegacyAndSameFamilyWindows(t *testing.T) {
	for name, body := range map[string]string{
		"legacy map":           `{"quotaSummary":{"groups":{"gemini":{"fiveHour":{"remainingFraction":0.4},"weekly":{"remainingFraction":0.8}}}}}`,
		"flat":                 `{"buckets":[{"family":"gemini","window":"5h","remainingFraction":0.4},{"family":"gemini","window":"weekly","remainingFraction":0.8}]}`,
		"native split windows": `{"groups":[{"displayName":"Gemini Models","buckets":[{"bucketId":"gemini-weekly","remainingFraction":0.8}]},{"displayName":"Gemini Models","buckets":[{"bucketId":"gemini-5h","remainingFraction":0.4}]}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			groups := parseQuotaSummaryGroups(body)
			sortQuotaBuckets(groups)
			if len(groups) != 1 || groups[0].ID != "gemini" || len(groups[0].Buckets) != 2 {
				t.Fatalf("legacy/same-family grouping = %+v", groups)
			}
			for i, want := range []model.QuotaWindow{model.QuotaWindowFiveHour, model.QuotaWindowWeekly} {
				if groups[0].Buckets[i].Window != want || groups[0].Buckets[i].RemainingFraction != []float64{0.4, 0.8}[i] {
					t.Fatalf("window %d = %+v", i, groups[0].Buckets[i])
				}
			}
		})
	}
	groups := parseQuotaSummaryGroups(`{"buckets":[{"family":"gpt","id":"shared","remainingFraction":0.2},{"family":"anthropic","id":"shared","window":"weekly","remainingFraction":0.3}]}`)
	if len(groups) != 1 || groups[0].ID != "claude" || groups[0].Buckets[0].Window != model.QuotaWindowFiveHour || groups[0].Buckets[1].ID != "shared#2" {
		t.Fatalf("flat default/third-party merge/duplicate IDs changed: %+v", groups)
	}
}

const argonModels = `{"response":{"models":{
	"gemini-4-argon":{"displayName":"Gemini 4 Argon","model":" models/MODEL_PLACEHOLDER_M417 ","quotaInfo":{"remainingFraction":0.17,"resetTime":"2030-01-03T03:04:05Z"}},
	"gemini-4-argon-disabled":{"disabled":true,"model":"models/MODEL_PLACEHOLDER_M418"},
	"gemini-disabled-with-quota":{"disabled":true,"quotaInfo":{"remainingFraction":0.8}},
	" models/gemini-no-quota ":{"disabled":false,"model":" models/MODEL_PLACEHOLDER_M419 "},
	"gemini-missing-quota":{},
	"gemini-regular":{"disabled":false,"quotaInfo":{"remainingFraction":0.43}},
	"claude-regular":{"quotaInfo":{"remainingFraction":0}},
	"invalid":"not an object"
}}}`

func TestParseModelQuotasArgonAndDisabled(t *testing.T) {
	for name, body := range map[string]string{
		"wrapped": argonModels,
		"root":    strings.TrimSuffix(strings.TrimPrefix(argonModels, `{"response":`), "}"),
	} {
		t.Run(name, func(t *testing.T) {
			models := parseModelQuotas(body, parseQuotaSummaryGroups(`{"groups":[`+argonSummary+`]}`))
			if len(models) != 7 {
				t.Fatalf("models = %+v", models)
			}
			byID := make(map[string]model.ModelQuotaInfo)
			for _, quota := range models {
				byID[quota.ID] = quota
			}
			argon := byID["gemini-4-argon"]
			if argon.RuntimeModelID != "MODEL_PLACEHOLDER_M417" || argon.Window != model.QuotaWindowWeekly || argon.RemainingFraction != 0.17 || argon.Percentage != 17 || argon.Disabled || argon.ResetTimeEpochSeconds == nil {
				t.Fatalf("Argon model weekly quota = %+v", argon)
			}
			disabled := byID["gemini-4-argon-disabled"]
			if !disabled.Disabled || disabled.RuntimeModelID != "MODEL_PLACEHOLDER_M418" || disabled.Window != model.QuotaWindowUnknown || disabled.RemainingFraction != 0 || disabled.ResetTimeIso != nil || disabled.IsExhausted {
				t.Fatalf("disabled without quota must survive without invented quota evidence: %+v", disabled)
			}
			for _, id := range []string{"gemini-no-quota", "gemini-missing-quota"} {
				quota, ok := byID[id]
				if !ok || quota.Disabled || quota.Window != model.QuotaWindowUnknown || quota.RemainingFraction != 0 || quota.Percentage != 0 || quota.ResetTimeIso != nil || quota.ResetTimeEpochSeconds != nil || quota.IsExhausted {
					t.Fatalf("model without quota must survive without invented quota evidence: %q = %+v", id, quota)
				}
			}
			if quota := byID["gemini-no-quota"]; quota.RuntimeModelID != "MODEL_PLACEHOLDER_M419" || quota.DisplayName != "gemini-no-quota" {
				t.Fatalf("normalized catalog/runtime alias = %+v", quota)
			}
			if quota := byID["gemini-missing-quota"]; quota.RuntimeModelID != "" {
				t.Fatalf("missing runtime alias must stay empty: %+v", quota)
			}
			if quota := byID["gemini-disabled-with-quota"]; !quota.Disabled || quota.RemainingFraction != 0.8 {
				t.Fatalf("disabled with quota = %+v", quota)
			}
			if quota := byID["gemini-regular"]; quota.Window != model.QuotaWindowFiveHour || quota.Disabled || quota.RemainingFraction != 0.43 {
				t.Fatalf("ordinary model changed: %+v", quota)
			}
			if !byID["claude-regular"].IsExhausted {
				t.Fatal("zero quota must remain exhausted")
			}
			for _, quota := range parseModelQuotas(body) {
				if quota.ID == "gemini-4-argon" && quota.Window != model.QuotaWindowWeekly {
					t.Fatalf("Argon ID fallback = %+v", quota)
				}
			}
		})
	}
}

func TestParseModelQuotasUltraWithoutIndependentArgon(t *testing.T) {
	groups := parseQuotaSummaryGroups(`{"groups":[` + ordinaryGeminiSummary + `,` + claudeSummary + `]}`)
	if len(groups) != 2 {
		t.Fatalf("must not invent an Argon group: %+v", groups)
	}
	for _, quota := range parseModelQuotas(argonModels, groups) {
		if quota.ID == "gemini-4-argon" && quota.Window != model.QuotaWindowFiveHour {
			t.Fatalf("shared-pool Argon must retain legacy window, not an independent weekly pool: %+v", quota)
		}
	}
}

func TestQuotaIdentityJSONCompatibility(t *testing.T) {
	var old model.QuotaGroup
	if err := json.Unmarshal([]byte(`{"family":"gemini","buckets":[{"id":"gemini-argon-wtu-weekly","window":"weekly"}]}`), &old); err != nil {
		t.Fatal(err)
	}
	if old.ID != "" || old.Buckets[0].Disabled || old.Buckets[0].RuntimeModelID != "" {
		t.Fatalf("legacy optional fields = %+v", old)
	}
	data, err := json.Marshal(old)
	if err != nil || strings.Contains(string(data), `"disabled"`) || strings.Contains(string(data), `"runtimeModelId"`) || strings.Contains(string(data), `"id":""`) {
		t.Fatalf("optional fields not omitted: %s (%v)", data, err)
	}
	want := model.QuotaGroup{ID: model.QuotaGroupGeminiArgon, Family: "gemini", Buckets: []model.ModelQuotaInfo{{ID: "gemini-4-argon-disabled", RuntimeModelID: "MODEL_PLACEHOLDER_M418", Disabled: true}}}
	data, err = json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"runtimeModelId":"MODEL_PLACEHOLDER_M418"`) {
		t.Fatalf("runtime alias JSON field = %s", data)
	}
	var got model.QuotaGroup
	if err := json.Unmarshal(data, &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("new fields round trip = %+v (%v)", got, err)
	}
}

func TestParseModelQuotasAgentSortAndMetadataFamily(t *testing.T) {
	body := `{
		"models": {
			"gemini-3.8-flash-high": {"displayName":"Gemini 3.8 Flash (High)","recommended":true,"quotaInfo":{"remainingFraction":0.43}},
			"orchestrator-argon": {"displayName":"Orchestrator (Argon)","apiProvider":"API_PROVIDER_GOOGLE_GEMINI","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"tagTitle":"New","quotaInfo":{"remainingFraction":0.17}},
			"tab_flash_lite_preview": {"apiProvider":"API_PROVIDER_GOOGLE_GEMINI","recommended":false,"quotaInfo":{"remainingFraction":1}}
		},
		"agentModelSorts": [{"displayName":"Recommended","groups":[{"modelIds":["orchestrator-argon","gemini-3.8-flash-high"]}]}]
	}`
	groups := parseQuotaSummaryGroups(`{"groups":[` + ordinaryGeminiSummary + `,` + argonSummary + `]}`)
	quotas := parseModelQuotas(body, groups)
	byID := make(map[string]model.ModelQuotaInfo, len(quotas))
	for _, q := range quotas {
		byID[q.ID] = q
	}
	orch := byID["orchestrator-argon"]
	if orch.Family == nil || *orch.Family != "gemini" || orch.Window != model.QuotaWindowWeekly || orch.AgentSortOrder == nil || *orch.AgentSortOrder != 0 || orch.TagTitle != "New" {
		t.Fatalf("orchestrator metadata family/order failed: %+v", orch)
	}
	flash38 := byID["gemini-3.8-flash-high"]
	if flash38.AgentSortOrder == nil || *flash38.AgentSortOrder != 1 {
		t.Fatalf("gemini 3.8 sort order failed: %+v", flash38)
	}
	tab := byID["tab_flash_lite_preview"]
	if tab.Family == nil || *tab.Family != "other" || tab.AgentSortOrder != nil {
		t.Fatalf("internal tab model must stay non-gemini and unsorted: %+v", tab)
	}
	if tab.IsRecommended == nil || *tab.IsRecommended {
		t.Fatalf("expected tab model recommended=false metadata, got %+v", tab.IsRecommended)
	}
}

func TestParseModelQuotasDeprecatedAndInternalMetadata(t *testing.T) {
	body := `{
		"models": {
			"claude-opus-4-6": {"displayName":"Claude Opus 4.6","recommended":true,"quotaInfo":{"remainingFraction":0.9}},
			"claude-opus-5-5@default": {"displayName":"Claude Opus 5.5","recommended":true,"quotaInfo":{"remainingFraction":1}},
			"chat_internal": {"displayName":"Internal Chat","isInternal":true,"quotaInfo":{"remainingFraction":1}},
			"gemini-3-flash": {"displayName":"Gemini 3 Flash","replacement":"gemini-3.8-flash","quotaInfo":{"remainingFraction":0.8}}
		},
		"deprecatedModelIds": {
			"claude-opus-4-6": "claude-opus-5-5"
		},
		"agentModelSorts": [{"displayName":"Recommended","groups":[{"modelIds":["claude-opus-5-5@default"]}]}]
	}`
	quotas := parseModelQuotas(body)
	byID := make(map[string]model.ModelQuotaInfo, len(quotas))
	for _, q := range quotas {
		byID[q.ID] = q
	}
	if !byID["claude-opus-4-6"].IsDeprecated {
		t.Fatalf("expected claude-opus-4-6 IsDeprecated=true")
	}
	if !byID["gemini-3-flash"].IsDeprecated {
		t.Fatalf("expected gemini-3-flash IsDeprecated=true via replacement")
	}
	if !byID["chat_internal"].IsInternal {
		t.Fatalf("expected chat_internal IsInternal=true")
	}
	opus55 := byID["claude-opus-5-5@default"]
	if opus55.IsDeprecated || opus55.IsInternal || opus55.AgentSortOrder == nil || *opus55.AgentSortOrder != 0 {
		t.Fatalf("unexpected opus 5.5 metadata: %+v", opus55)
	}
}

func TestParseModelQuotasInternalProviderDisabledVisibleModel(t *testing.T) {
	body := `{
		"models": {
			"agent-synth-argon": {"displayName":"Agent Synth (Argon)","apiProvider":"API_PROVIDER_GOOGLE_INTERNAL","recommended":false,"quotaInfo":{"remainingFraction":0.65}},
			"agent-synth-ultra": {"displayName":"Agent Synth (Ultra)","apiProvider":"API_PROVIDER_GOOGLE_INTERNAL","disabled":true,"recommended":false,"tagTitle":"Unavailable","tagDescription":"Available to Ultra subscribers."},
			"tab_flash_lite_preview": {"apiProvider":"API_PROVIDER_GOOGLE_GEMINI","recommended":false,"quotaInfo":{"remainingFraction":1}}
		},
		"agentModelSorts": [{"displayName":"Recommended","groups":[{"modelIds":["agent-synth-argon","agent-synth-ultra"]}]}]
	}`
	quotas := parseModelQuotas(body)
	byID := make(map[string]model.ModelQuotaInfo, len(quotas))
	for _, q := range quotas {
		byID[q.ID] = q
	}
	for _, id := range []string{"agent-synth-argon", "agent-synth-ultra"} {
		got, ok := byID[id]
		if !ok || got.Family == nil || *got.Family != "gemini" {
			t.Fatalf("%s expected visible gemini family, got ok=%v item=%+v", id, ok, got)
		}
	}
	if !byID["agent-synth-ultra"].Disabled {
		t.Fatalf("expected agent-synth-ultra without quotaInfo to stay disabled")
	}
	if tab := byID["tab_flash_lite_preview"]; tab.Family == nil || *tab.Family != "other" {
		t.Fatalf("tab_flash_lite_preview must remain other family: %+v", tab)
	}
}

func TestParseQuotaSummaryAndModelsUltraSharedDescriptionWithArgon(t *testing.T) {
	summaryJSON := `{
		"groups": [
			{
				"displayName": "Gemini Models",
				"description": "Shared quota across Gemini 4 Neon, Gemini 4 Hydrogen, and Gemini 4 Argon",
				"buckets": [
					{"bucketId": "gemini-5h", "refreshWindowLabel": "5h", "remainingFraction": 0.96, "resetTime": "2030-01-02T03:04:05Z"},
					{"bucketId": "gemini-weekly", "refreshWindowLabel": "weekly", "remainingFraction": 0.94, "resetTime": "2030-01-07T03:04:05Z"}
				]
			},
			{
				"displayName": "Claude and GPT models",
				"buckets": [
					{"bucketId": "3p-5h", "refreshWindowLabel": "5h", "remainingFraction": 1},
					{"bucketId": "3p-weekly", "refreshWindowLabel": "weekly", "remainingFraction": 1}
				]
			}
		]
	}`
	groups := parseQuotaSummaryGroups(summaryJSON)
	if len(groups) != 2 {
		t.Fatalf("expected 2 groups (gemini, claude), got %+v", groups)
	}
	if groups[0].ID != "gemini" || groups[0].Family != "gemini" || groups[0].Label != "Gemini" || len(groups[0].Buckets) != 2 {
		t.Fatalf("shared Ultra gemini group misclassified: %+v", groups[0])
	}

	modelsJSON := `{
		"models": {
			"gemini-4-neon-high": {"displayName": "Gemini 4 Neon (High)", "quotaInfo": {"remainingFraction": 0.96, "resetTime": "2030-01-02T03:04:05Z"}},
			"gemini-4-argon-high": {"displayName": "Gemini 4 Argon (High)", "quotaInfo": {"remainingFraction": 0.96, "resetTime": "2030-01-02T03:04:05Z"}},
			"gemini-pro-orchestrator-argon": {"displayName": "Orchestrator (Argon)", "quotaInfo": {"remainingFraction": 0.96, "resetTime": "2030-01-02T03:04:05Z"}}
		}
	}`
	models := parseModelQuotas(modelsJSON, groups)
	for _, m := range models {
		if m.Window != model.QuotaWindowFiveHour {
			t.Fatalf("Ultra shared pool model %s got window %q, want 5h", m.ID, m.Window)
		}
	}
}

func TestRefreshWindowLabelAndFreshDefaultSummaryReconciliation(t *testing.T) {
	summaryJSON := `{
		"quotaSummary": {
			"groups": [
				{
					"displayName": "Gemini Models",
					"buckets": [
						{"refreshWindowLabel": "5h", "remainingFraction": 1},
						{"refreshWindowLabel": "weekly", "remainingFraction": 0.45, "resetTime": "2026-11-27T10:30:00Z"}
					]
				}
			]
		}
	}`
	groups := parseQuotaSummaryGroups(summaryJSON)
	if len(groups) != 1 || len(groups[0].Buckets) != 2 {
		t.Fatalf("expected 1 group with 2 buckets from refreshWindowLabel, got: %+v", groups)
	}
	if groups[0].Buckets[0].Window != model.QuotaWindowFiveHour || groups[0].Buckets[1].Window != model.QuotaWindowWeekly {
		t.Fatalf("unexpected bucket windows: %+v", groups[0].Buckets)
	}

	modelsJSON := `{
		"models": {
			"gemini-3-pro": {
				"displayName": "Gemini 3 Pro",
				"quotaInfo": {"remainingFraction": 0.62, "resetTime": "2026-11-22T15:00:00Z"}
			}
		}
	}`
	models := parseModelQuotas(modelsJSON, groups)
	reconcileSummaryGroupsWithModels(groups, models)
	if groups[0].Buckets[0].RemainingFraction != 0.62 || groups[0].Buckets[0].ResetTimeIso == nil {
		t.Fatalf("expected uninitialized fresh summary bucket to reconcile with consumed model bucket, got: %+v", groups[0].Buckets[0])
	}
	if groups[0].Buckets[1].RemainingFraction != 0.45 {
		t.Fatalf("expected weekly bucket with valid resetTime to remain untouched, got: %+v", groups[0].Buckets[1])
	}
}

func TestReconcileSummaryGroupsWindowMatchingAndSharedArgon(t *testing.T) {
	now := time.Now().UTC()
	weeklyISO := now.Add(4 * 24 * time.Hour).Format(time.RFC3339)
	fiveHourISO := now.Add(2 * time.Hour).Format(time.RFC3339)

	// 1. 远期周重置单模型桶仅对口修正无 resetTime 的 weekly 漂移桶，绝不反向污染无 resetTime 的 5h 满额桶。
	summaryBothFresh := `{
		"groups": [{
			"displayName": "Gemini Models",
			"buckets": [
				{"refreshWindowLabel": "5h", "remainingFraction": 1},
				{"refreshWindowLabel": "weekly", "remainingFraction": 1}
			]
		}]
	}`
	groups := parseQuotaSummaryGroups(summaryBothFresh)
	modelsWeeklyOnly := parseModelQuotas(`{
		"models": {
			"gemini-4-neon": {"displayName": "Gemini 4 Neon", "quotaInfo": {"remainingFraction": 0.41, "resetTime": "`+weeklyISO+`"}}
		}
	}`, groups)
	reconcileSummaryGroupsWithModels(groups, modelsWeeklyOnly)
	if groups[0].Buckets[0].RemainingFraction != 1 || groups[0].Buckets[0].ResetTimeIso != nil {
		t.Fatalf("weekly model reset contaminated fresh 5h bucket: %+v", groups[0].Buckets[0])
	}
	if groups[0].Buckets[1].RemainingFraction != 0.41 || groups[0].Buckets[1].ResetTimeIso == nil {
		t.Fatalf("expected fresh weekly summary bucket reconciled to 0.41, got: %+v", groups[0].Buckets[1])
	}

	// 2. 无独立 gemini-argon 组时，共享池 Argon 模型消耗归入 gemini 组对口修正对应窗口。
	groupsShared := parseQuotaSummaryGroups(summaryBothFresh)
	modelsSharedArgon := parseModelQuotas(`{
		"models": {
			"gemini-pro-orchestrator-argon": {"displayName": "Orchestrator (Argon)", "quotaInfo": {"remainingFraction": 0.73, "resetTime": "`+fiveHourISO+`"}}
		}
	}`, groupsShared)
	reconcileSummaryGroupsWithModels(groupsShared, modelsSharedArgon)
	if groupsShared[0].Buckets[0].RemainingFraction != 0.73 {
		t.Fatalf("shared-pool Argon model failed to reconcile gemini 5h bucket: %+v", groupsShared[0].Buckets[0])
	}
	if groupsShared[0].Buckets[1].RemainingFraction != 1 {
		t.Fatalf("5h Argon model contaminated weekly bucket: %+v", groupsShared[0].Buckets[1])
	}

	// 3. DetectAdvancedModelsCohort 支持新一代 Gemini 4 主力模型且不被已下线的 gemini-4-argon-disabled 或更高代禁用哨兵一票否决。
	snapCohort := model.AccountQuotaSnapshot{
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-4-argon-disabled", Disabled: true},
			{ID: "gemini-4-neon-high", Disabled: false},
			{ID: "claude-opus-5-5-thinking", Disabled: false},
			{ID: "claude-opus-6-0-disabled", Disabled: true},
		},
	}
	if !snapCohort.DetectAdvancedModelsCohort() {
		t.Fatal("expected DetectAdvancedModelsCohort=true with active gemini-4-neon + claude-opus-5-5 despite disabled sentinels")
	}

	// 4. 低端 Pro 含内部辅助模型 gemini-4-hydrogen-sonar 与旧代 claude-opus-4-6-thinking 时，不得误判为高阶 Pro 队列，且自动修正脏缓存。
	lowEndPro := model.AccountQuotaSnapshot{
		HasAdvancedModelsCohort: true,
		Models: []model.ModelQuotaInfo{
			{ID: "gemini-4-hydrogen-sonar", DisplayName: "gemini-4-hydrogen-sonar", Disabled: false},
			{ID: "gemini-4-argon-disabled", DisplayName: "Gemini 4 Argon", Disabled: true},
			{ID: "gemini-4-carbon-disabled", DisplayName: "Gemini 4 Carbon", Disabled: true},
			{ID: "gemini-4-hydrogen-disabled", DisplayName: "Gemini 4 Hydrogen", Disabled: true},
			{ID: "gemini-4-neon-disabled", DisplayName: "Gemini 4 Neon", Disabled: true},
			{ID: "gemini-3.8-flash-high", DisplayName: "Gemini 3.8 Flash (High)", Disabled: false},
			{ID: "claude-opus-4-6-thinking", DisplayName: "Claude Opus 4.6 (Thinking)", Disabled: false},
		},
	}
	if lowEndPro.DetectAdvancedModelsCohort() {
		t.Fatal("expected DetectAdvancedModelsCohort=false for low-end Pro with hydrogen-sonar and opus-4.6")
	}
	if lowEndPro.EffectiveAdvancedModelsCohort() {
		t.Fatal("expected EffectiveAdvancedModelsCohort=false to self-heal stale HasAdvancedModelsCohort on live snapshot")
	}
}
