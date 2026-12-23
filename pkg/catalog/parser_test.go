package catalog

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

func TestParseCatalogSnapshotExcludesDisabledAndIndexes(t *testing.T) {
	const payload = `{
		"models":{
			"gemini-4-argon-disabled":{"disabled":true,"recommended":true},
			"disabled-with-quota":{"disabled":true,"quotaInfo":{"remainingFraction":1}},
			"gemini-4-argon":{"disabled":false,"recommended":true,"quotaInfo":{"remainingFraction":0.17}},
			"ordinary":{"label":"Ordinary"},
			"lyria-music":{"label":"Music"},
			"chirp-tts":{"label":"TTS"}
		},
		"defaultAgentModelId":"gemini-4-argon-disabled",
		"agentModelSorts":[{"groups":[{"modelIds":["gemini-4-argon-disabled","gemini-4-argon","ordinary","disabled-with-quota"]}]}],
		"clientModelRoles":{"command":["gemini-4-argon-disabled","ordinary"]},
		"musicGenerationModelIds":["lyria-music"],
		"ttsModelIds":["chirp-tts"],
		"tieredModelIds":{"pro":["gemini-4-argon-disabled","gemini-4-argon","ordinary"],"disabled-only":["disabled-with-quota"]}
	}`
	for _, body := range []string{payload, `{"response":` + payload + `}`} {
		snapshot, err := ParseCatalogSnapshot(body)
		if err != nil || len(snapshot.Models) != 4 {
			t.Fatalf("parsed snapshot = %+v, %v", snapshot, err)
		}
		if snapshot.DefaultAgentModelID != "" {
			t.Fatalf("disabled default agent still recommended: %q", snapshot.DefaultAgentModelID)
		}
		if !reflect.DeepEqual(snapshot.TierGroups["pro"], []string{"gemini-4-argon", "ordinary"}) || len(snapshot.TierGroups["disabled-only"]) != 0 {
			t.Fatalf("disabled tier index references: %v", snapshot.TierGroups)
		}
		if !reflect.DeepEqual(snapshot.RoleModelIDs["agent"], []string{"gemini-4-argon", "ordinary"}) ||
			!reflect.DeepEqual(snapshot.RoleModelIDs["command"], []string{"ordinary"}) ||
			!reflect.DeepEqual(snapshot.RoleModelIDs["music_generation"], []string{"lyria-music"}) ||
			!reflect.DeepEqual(snapshot.RoleModelIDs["tts"], []string{"chirp-tts"}) {
			t.Fatalf("disabled role index references: %v", snapshot.RoleModelIDs)
		}
		for _, entry := range snapshot.Models {
			if entry.CatalogModelID == "gemini-4-argon" {
				if !entry.IsRecommended || entry.QuotaInfo == nil || entry.AgentSortOrder == nil || *entry.AgentSortOrder != 1 {
					t.Fatalf("enabled Argon metadata changed: %+v", entry)
				}
				if string(entry.RawExtra["disabled"]) != "false" {
					t.Fatalf("raw metadata was rewritten: %v", entry.RawExtra)
				}
			}
		}
	}

	// Filtering the parsed catalog must not erase disabled entries from raw diagnostics.
	probe := NewProbe(network.NewRegistry())
	if err := probe.SetRawCatalog(payload, nil); err != nil {
		t.Fatal(err)
	}
	if probe.RawBody() != payload || len(probe.Models()) != 4 {
		t.Fatal("raw diagnostics must retain the complete original payload")
	}
}

func TestParseCatalogSnapshotLegacyMetadata(t *testing.T) {
	const body = `{"models":{
		"gemini-current":{
			"model":"runtime-current","vertexModelId":"provider-current","baseModelId":"base-current","version":"v1",
			"displayName":"Current Gemini","apiProvider":"google","modelProvider":"Google",
			"thinkingBudget":1024,"minThinkingBudget":128,"maxContextWindow":10000,"maxTokens":2000,"outputTokenLimit":500,
			"supportsImages":false,"supportsTools":false,"recommended":false,"roles":["command"],
			"quotaInfo":{"remainingFraction":0.7,"resetTime":"2030-01-01T00:00:00Z"}
		},
		"old":{"label":"Old","replacement":"gemini-current"},
		"gemini-pro-orchestrator-g1-pro":{"label":"Orchestrator (Legacy)"},
		"simple":{"label":"Simple"},
		"invalid":null
	},"deprecatedModelIds":{
		"older":"gemini-current",
		"gemini-pro-orchestrator-g1-pro":{"newModelId":"gemini-pro-orchestrator-neon","oldModelEnum":"MODEL_PLACEHOLDER_M668","newModelEnum":"MODEL_PLACEHOLDER_M537"},
		"paper-volcano-eap":{"newModelId":"gemini-3.1-flash-image"}
	},"tieredModelIds":{"pro":["gemini-current"]}}`
	snapshot, err := ParseCatalogSnapshot(body)
	if err != nil || len(snapshot.Models) != 4 || snapshot.SchemaVersion != model.OfficialCatalogSnapshotSchemaVersion || snapshot.FetchedAt == 0 {
		t.Fatalf("legacy snapshot = %+v, %v", snapshot, err)
	}
	byID := make(map[string]model.OfficialCatalogModel)
	for _, entry := range snapshot.Models {
		byID[entry.CatalogModelID] = entry
	}
	current := byID["gemini-current"]
	if current.RuntimeModelID != "runtime-current" || current.ProviderModelID != "provider-current" || current.CanonicalModelID != "provider-current" || current.DisplayName != "Current Gemini" || current.SupportsVision || current.SupportsTools || current.IsRecommended || !current.SupportsReasoning {
		t.Fatalf("legacy identity/capabilities = %+v", current)
	}
	if current.ContextWindow == nil || *current.ContextWindow != 10000 || current.OutputTokenLimit == nil || *current.OutputTokenLimit != 500 || current.ReasoningProfile == nil || *current.ReasoningProfile.BudgetTokens != 1024 || current.QuotaInfo == nil || *current.QuotaInfo.RemainingFraction != 0.7 {
		t.Fatalf("legacy limits/reasoning/quota = %+v", current)
	}
	if !reflect.DeepEqual(current.Roles, []string{"command"}) || !reflect.DeepEqual(current.TierGroupIDs, []string{"pro"}) || current.IdentityResolution.Status != model.IdentityStatusResolved {
		t.Fatalf("legacy roles/tier/resolution = %+v", current)
	}
	if old := byID["old"]; !old.IsDeprecated || old.ReplacementCatalogID != "gemini-current" {
		t.Fatalf("legacy replacement = %+v", old)
	}
	if orch := byID["gemini-pro-orchestrator-g1-pro"]; !orch.IsDeprecated || orch.ReplacementCatalogID != "gemini-pro-orchestrator-neon" {
		t.Fatalf("deprecatedModelIds newModelId replacement = %+v", orch)
	}
	if len(snapshot.Replacements) != 4 || !reflect.DeepEqual(byID["simple"].Roles, []string{"agent"}) {
		t.Fatalf("legacy replacement/role fallback = %+v", snapshot)
	}
}

func TestParseCatalogSnapshotDefaultAgentAndInvalidInput(t *testing.T) {
	for _, body := range []string{"", "not-json", `{"models":{}}`, `{"response":{}}`} {
		snapshot, err := ParseCatalogSnapshot(body)
		if err != nil || len(snapshot.Models) != 0 {
			t.Fatalf("invalid input = %+v, %v", snapshot, err)
		}
	}
	for _, body := range []string{
		`{"models":{"enabled":{"disabled":false}},"defaultAgentModelId":"enabled"}`,
		`{"response":{"models":{"enabled":{}},"defaultAgentModelId":"enabled"}}`,
	} {
		snapshot, err := ParseCatalogSnapshot(body)
		if err != nil || snapshot.DefaultAgentModelID != "enabled" || !reflect.DeepEqual(snapshot.RoleModelIDs["agent"], []string{"enabled"}) {
			t.Fatalf("enabled default agent behavior changed: %+v, %v", snapshot, err)
		}
	}
}

func TestBuildModifiedCatalogAvoidsOfficialRuntimeModelSlots(t *testing.T) {
	const rawCatalog = `{"response":{"models":{
		"claude-sonnet-5-5-low":{"model":"MODEL_PLACEHOLDER_M403","displayName":"Claude Sonnet 5.5 (Low)","maxContextWindow":200000,"outputTokenLimit":16000,"modelExperiments":{"experiments":{"EXISTING_FLAG":{"stringValue":"keep"}}},"roles":["agent"]},
		"claude-sonnet-5-5-high":{"model":"MODEL_PLACEHOLDER_M404","displayName":"Claude Sonnet 5.5 (High)","maxContextWindow":200000,"outputTokenLimit":16000,"roles":["agent"]},
		"future-official-high":{"model":"MODEL_PLACEHOLDER_M999","displayName":"Future Official","roles":["agent"]}
	}}}`
	bindingID := "binding-ds"
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p-ds", Name: "DeepSeek", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{{
			BindingID: bindingID, ProviderConfigID: "p-ds", ProviderModelID: "deepseek-v4.1-flash",
			DisplayName: "Deepseek-V4.1-Flash", Enabled: true,
			Capabilities: model.ModelCapabilities{Roles: []model.ModelRole{model.ModelRoleAgent}},
		}},
		ModelRouteVariants: []model.ModelRouteVariant{
			{VariantID: "v-ds-low", BindingID: &bindingID, CatalogModelID: "byok-deepseek-low", RuntimeModelID: "MODEL_PLACEHOLDER_M403", DisplayName: "Deepseek-V4.1-Flash (Low)", Kind: model.ModelVariantReasoningVariant, Enabled: true},
			{VariantID: "v-ds-high", BindingID: &bindingID, CatalogModelID: "byok-deepseek-high", RuntimeModelID: "MODEL_PLACEHOLDER_M999", DisplayName: "Deepseek-V4.1-Flash (High)", Kind: model.ModelVariantReasoningVariant, Enabled: true},
		},
		CompressionPolicyAssignments: []model.ModelCompressionPolicyAssignment{{
			TargetType: model.CompressionTargetOfficialCatalog,
			TargetID:   "claude-sonnet-5-5-high",
			Policy: model.ModelCompressionPolicy{
				Enabled:         true,
				CheckpointModel: "MODEL_GOOGLE_GEMINI_2_5_FLASH",
				Strategy:        "CHECKPOINT_STRATEGY_HYBRID",
				TokenThreshold:  120000,
				MaxTokenLimit:   180000,
				MaxOutputTokens: 16000,
			},
		}},
	}

	modified, err := BuildModifiedCatalog(rawCatalog, &cfg, 8321)
	if err != nil {
		t.Fatalf("BuildModifiedCatalog: %v", err)
	}
	var parsed struct {
		Response struct {
			Models map[string]jsonwire.Object `json:"models"`
		} `json:"response"`
	}
	if err := json.Unmarshal([]byte(modified), &parsed); err != nil {
		t.Fatalf("decode modified catalog: %v", err)
	}
	models := parsed.Response.Models
	if got := models["claude-sonnet-5-5-low"].Text("model"); got != "MODEL_PLACEHOLDER_M403" {
		t.Fatalf("official claude model slot altered: %v", got)
	}
	for _, variantID := range []string{"claude-sonnet-5-5-high", "claude-sonnet-5-5-low"} {
		expsWrapper := models[variantID].Object("modelExperiments")
		exps := expsWrapper.Object("experiments")
		cp := exps.Object("CASCADE_USE_EXPERIMENT_CHECKPOINTER")
		rawCP := cp.Text("stringValue")
		if rawCP == "" {
			t.Fatalf("%s missing CASCADE_USE_EXPERIMENT_CHECKPOINTER: %+v", variantID, models[variantID])
		}
		var cpPayload jsonwire.Object
		if err := json.Unmarshal([]byte(rawCP), &cpPayload); err != nil {
			t.Fatalf("decode checkpointer payload for %s: %v", variantID, err)
		}
		if cpPayload.Text("token_threshold") != "120000" || cpPayload.Text("max_token_limit") != "180000" {
			t.Fatalf("unexpected checkpointer payload for %s: %+v", variantID, cpPayload)
		}
	}
	lowExps := models["claude-sonnet-5-5-low"].Object("modelExperiments").Object("experiments")
	if _, preserved := lowExps["EXISTING_FLAG"]; !preserved {
		t.Fatalf("existing modelExperiments flag was overwritten: %+v", lowExps)
	}
	lowSlot := models["byok-deepseek-low"].Text("model")
	highSlot := models["byok-deepseek-high"].Text("model")
	if lowSlot == "" || highSlot == "" || lowSlot == highSlot {
		t.Fatalf("invalid BYOK runtime slots: low=%q high=%q", lowSlot, highSlot)
	}
	if lowSlot == "MODEL_PLACEHOLDER_M403" || lowSlot == "MODEL_PLACEHOLDER_M999" ||
		highSlot == "MODEL_PLACEHOLDER_M403" || highSlot == "MODEL_PLACEHOLDER_M999" {
		t.Fatalf("BYOK runtime slots collided with official slots: low=%q high=%q", lowSlot, highSlot)
	}
}

func TestParseCatalogSnapshotExtractsCheckpointerCompressionPolicies(t *testing.T) {
	const rawCatalog = `{"models":{
		"gemini-4-argon-medium":{
			"displayName":"Gemini 4 Argon (Medium)",
			"maxTokens":1048576,
			"maxOutputTokens":65536,
			"modelExperiments":{"experiments":{
				"CASCADE_USE_EXPERIMENT_CHECKPOINTER":{
					"stringValue":"{\"strategy\":\"CHECKPOINT_STRATEGY_SAME_MODEL\",\"max_token_limit\":\"256000\",\"token_threshold\":\"50000\",\"max_overhead_ratio\":\"0.15\",\"enabled\":true,\"max_output_tokens\":\"32768\",\"checkpoint_model\":\"MODEL_PLACEHOLDER_M50\",\"use_last_planner_model\":true,\"is_sync\":true,\"max_user_requests\":10,\"include_artifact_snapshots\":true,\"use_model_reported_token_count\":true,\"session_summary_prompt_override\":\"argon-prompt\",\"retry_config\":{\"max_retries\":4,\"initial_sleep_duration_ms\":1000,\"exponential_multiplier\":2}}"
				}
			}}
		},
		"gemini-2.5-pro":{
			"displayName":"Gemini 2.5 Pro",
			"maxTokens":1048576,
			"maxOutputTokens":65535,
			"modelExperiments":{"experiments":{
				"CASCADE_USE_EXPERIMENT_CHECKPOINTER":{
					"stringValue":"{\"strategy\":\"CHECKPOINT_STRATEGY_SINGLE_PROMPT\",\"max_token_limit\":\"128000\",\"token_threshold\":\"50000\",\"max_overhead_ratio\":\"0.15\",\"enabled\":true,\"max_output_tokens\":\"16384\",\"use_last_planner_model\":false,\"is_sync\":false,\"max_user_requests\":10,\"use_model_reported_token_count\":true}"
				}
			}}
		},
		"gemini-3.1-flash-image":{"displayName":"Gemini 3.1 Flash Image","maxTokens":65536,"maxOutputTokens":65536}
	}}`

	snap, err := ParseCatalogSnapshot(rawCatalog)
	if err != nil {
		t.Fatalf("ParseCatalogSnapshot: %v", err)
	}
	byID := make(map[string]model.OfficialCatalogModel, len(snap.Models))
	for _, m := range snap.Models {
		byID[m.CatalogModelID] = m
	}

	argon := byID["gemini-4-argon-medium"].CompressionPolicy
	if argon == nil {
		t.Fatal("gemini-4-argon-medium CompressionPolicy should not be nil")
	}
	if argon.MaxTokenLimit != 256000 || argon.TokenThreshold != 50000 || argon.MaxOutputTokens != 32768 ||
		argon.Strategy != "CHECKPOINT_STRATEGY_SAME_MODEL" || !argon.IsSync || !argon.UseLastPlannerModel ||
		!argon.UseModelReportedTokenCount || argon.SessionSummaryPromptOverride != "argon-prompt" ||
		argon.MaxOverheadRatio != "0.15" || argon.RetryConfig.MaxRetries != 4 {
		t.Fatalf("unexpected argon compression policy: %+v", argon)
	}

	pro := byID["gemini-2.5-pro"].CompressionPolicy
	if pro == nil {
		t.Fatal("gemini-2.5-pro CompressionPolicy should not be nil")
	}
	if pro.MaxTokenLimit != 128000 || pro.TokenThreshold != 50000 || pro.MaxOutputTokens != 16384 ||
		pro.Strategy != "CHECKPOINT_STRATEGY_SINGLE_PROMPT" || pro.IsSync || pro.UseLastPlannerModel {
		t.Fatalf("unexpected gemini-2.5-pro compression policy: %+v", pro)
	}

	if byID["gemini-3.1-flash-image"].CompressionPolicy != nil {
		t.Fatalf("image model should not invent compression policy: %+v", byID["gemini-3.1-flash-image"].CompressionPolicy)
	}
}

func TestSubagentPolicyPreservesOfficialTieredModelIDsAndParsesNumericThinkingLevel(t *testing.T) {
	const rawCatalog = `{"response":{
		"models":{
			"gemini-3.5-flash-lite":{"model":"MODEL_PLACEHOLDER_M301","displayName":"Gemini 3.5 Flash Lite","supportsThinking":true,"thinkingLevel":1},
			"gemini-4-argon-medium":{"model":"MODEL_PLACEHOLDER_M418","displayName":"Gemini 4 Argon (Medium)","supportsThinking":true,"thinkingLevel":2},
			"gemini-3.8-flash-high":{"model":"MODEL_PLACEHOLDER_M318","displayName":"Gemini 3.8 Flash (High)","supportsThinking":true,"thinkingLevel":3},
			"gemini-4-hydrogen-xhigh":{"model":"MODEL_PLACEHOLDER_M528","displayName":"Gemini 4 Hydrogen (XHigh)","supportsThinking":true,"thinkingLevel":100}
		},
		"tieredModelIds":{
			"flashLite":["gemini-3.5-flash-lite"],
			"flash":["gemini-3.8-flash-high"],
			"pro":["gemini-3.8-flash-high"]
		}
	}}`

	snapshot, err := ParseCatalogSnapshot(rawCatalog)
	if err != nil {
		t.Fatalf("ParseCatalogSnapshot: %v", err)
	}
	wantLevels := map[string]string{
		"gemini-3.5-flash-lite":   "Low",
		"gemini-4-argon-medium":   "Medium",
		"gemini-3.8-flash-high":   "High",
		"gemini-4-hydrogen-xhigh": "XHigh",
	}
	for _, m := range snapshot.Models {
		want, ok := wantLevels[m.CatalogModelID]
		if !ok {
			continue
		}
		if !m.SupportsReasoning || m.ReasoningProfile == nil || m.ReasoningProfile.Level == nil || *m.ReasoningProfile.Level != want {
			t.Fatalf("model %s reasoning profile = %+v (supports=%v), want level %q",
				m.CatalogModelID, m.ReasoningProfile, m.SupportsReasoning, want)
		}
	}

	target := "gemini-3.8-flash-high"
	cfg := model.AppConfig{
		SubagentModelPolicy: model.SubagentModelPolicy{
			Mode:    model.SubagentModelModeCustom,
			ModelID: &target,
		},
	}
	modified, err := BuildModifiedCatalog(rawCatalog, &cfg, 8321)
	if err != nil {
		t.Fatalf("BuildModifiedCatalog: %v", err)
	}
	var decoded struct {
		Response struct {
			TieredModelIDs map[string][]string `json:"tieredModelIds"`
		} `json:"response"`
	}
	if err := json.Unmarshal([]byte(modified), &decoded); err != nil {
		t.Fatalf("decode modified catalog: %v", err)
	}
	if !reflect.DeepEqual(decoded.Response.TieredModelIDs["flashLite"], []string{"gemini-3.5-flash-lite"}) {
		t.Fatalf("flashLite tier polluted by SubagentModelPolicy: %+v", decoded.Response.TieredModelIDs)
	}
}

func TestParseCatalogSnapshotExcludesInternalButIdentityIncludes(t *testing.T) {
	const body = `{"response":{
		"models":{
			"chat_20706":{
				"model":"MODEL_PLACEHOLDER_M1",
				"canonicalModelId":"gemini-3-flash",
				"displayName":"Internal Flash",
				"maxContextWindow":131072,
				"isInternal":true,
				"tagTitle":"Internal",
				"roles":["agent"]
			},
			"chat_23310":{
				"model":"MODEL_PLACEHOLDER_M2",
				"displayName":"Internal Command",
				"is_internal":true,
				"roles":["command"]
			},
			"gemini-4-carbon-disabled":{
				"model":"MODEL_PLACEHOLDER_M670",
				"displayName":"Carbon Ultra",
				"disabled":true,
				"tagTitle":"Unavailable",
				"tagDescription":"Ultra tier only"
			},
			"gemini-3-flash":{
				"model":"MODEL_PLACEHOLDER_M18",
				"displayName":"Gemini 3 Flash",
				"maxContextWindow":1000000,
				"tagTitle":"Notice",
				"tagDescription":"Check details",
				"roles":["agent"]
			}
		},
		"defaultAgentModelId":"chat_20706",
		"agentModelSorts":[{"groups":[{"modelIds":["chat_20706","gemini-3-flash"]}]}],
		"tieredModelIds":{"pro":["chat_20706","gemini-3-flash"],"internal-only":["chat_23310"]}
	}}`

	snapshot, err := ParseCatalogSnapshot(body)
	if err != nil {
		t.Fatalf("ParseCatalogSnapshot: %v", err)
	}
	if len(snapshot.Models) != 1 || snapshot.Models[0].CatalogModelID != "gemini-3-flash" {
		t.Fatalf("snapshot.Models = %+v, want only gemini-3-flash", snapshot.Models)
	}
	if snapshot.DefaultAgentModelID != "" {
		t.Fatalf("DefaultAgentModelID = %q, want empty when internal", snapshot.DefaultAgentModelID)
	}
	if !reflect.DeepEqual(snapshot.TierGroups["pro"], []string{"gemini-3-flash"}) {
		t.Fatalf("TierGroups[pro] = %v, want [gemini-3-flash]", snapshot.TierGroups["pro"])
	}
	if len(snapshot.TierGroups["internal-only"]) != 0 {
		t.Fatalf("TierGroups[internal-only] = %v, want empty", snapshot.TierGroups["internal-only"])
	}
	if !reflect.DeepEqual(snapshot.RoleModelIDs["agent"], []string{"gemini-3-flash"}) || len(snapshot.RoleModelIDs["command"]) != 0 {
		t.Fatalf("RoleModelIDs = %+v", snapshot.RoleModelIDs)
	}

	identityModels := ParseCatalogIdentityModels(body)
	if len(identityModels) != 4 {
		t.Fatalf("len(ParseCatalogIdentityModels) = %d, want 4", len(identityModels))
	}
	byID := make(map[string]model.OfficialCatalogModel, len(identityModels))
	for _, m := range identityModels {
		byID[m.CatalogModelID] = m
	}

	chat := byID["chat_20706"]
	if chat.RuntimeModelID != model.NormalizeModelID("MODEL_PLACEHOLDER_M1") ||
		chat.CanonicalModelID != "gemini-3-flash" ||
		chat.DisplayName != "Internal Flash" ||
		chat.ContextWindow == nil || *chat.ContextWindow != 131072 ||
		chat.Tags == nil || chat.Tags.Title != "Internal" {
		t.Fatalf("identity model chat_20706 = %+v", chat)
	}
	carbon := byID["gemini-4-carbon-disabled"]
	if carbon.RuntimeModelID != model.NormalizeModelID("MODEL_PLACEHOLDER_M670") ||
		carbon.Tags == nil || carbon.Tags.Title != "Unavailable" || carbon.Tags.Description != "Ultra tier only" {
		t.Fatalf("identity model gemini-4-carbon-disabled = %+v", carbon)
	}
}

func TestParseTagsFormats(t *testing.T) {
	const body = `{"models":{
		"nested":{"tags":{"title":"New","description":"Nested detail"}},
		"flat":{"tagTitle":"Notice","tagDescription":"Removed on 2026-11-18"},
		"flat-snake":{"tag_title":"Deprecated","tag_description":"Use successor"},
		"arr-two":{"tags":["Notice","End of life"]},
		"arr-one":{"tags":["Preview"]},
		"scalar":{"tags":"Beta"},
		"hybrid":{"tags":{"title":"Notice"},"tagDescription":"Merged detail"},
		"none":{"displayName":"Plain"}
	}}`
	snapshot, err := ParseCatalogSnapshot(body)
	if err != nil {
		t.Fatalf("ParseCatalogSnapshot: %v", err)
	}
	got := make(map[string]*model.OfficialModelTags, len(snapshot.Models))
	for _, m := range snapshot.Models {
		got[m.CatalogModelID] = m.Tags
	}

	want := map[string]*model.OfficialModelTags{
		"nested":     {Title: "New", Description: "Nested detail"},
		"flat":       {Title: "Notice", Description: "Removed on 2026-11-18"},
		"flat-snake": {Title: "Deprecated", Description: "Use successor"},
		"arr-two":    {Title: "Notice", Description: "End of life"},
		"arr-one":    {Title: "Preview"},
		"scalar":     {Title: "Beta"},
		"hybrid":     {Title: "Notice", Description: "Merged detail"},
		"none":       nil,
	}
	for id, wantTag := range want {
		if !reflect.DeepEqual(got[id], wantTag) {
			t.Fatalf("tags[%s] = %+v, want %+v", id, got[id], wantTag)
		}
	}
}
