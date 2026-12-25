package catalog

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestMergeCheckpointExperimentSynchronizesVariantsAndPreservesExtraFields(t *testing.T) {
	originalSiblingVariant := catalogJSON(map[string]string{"stringValue": `{"checkpoint_model":"MODEL_GOOGLE_GEMINI_2_5_FLASH","max_token_limit":"840000","session_summary_prompt_override":"keep-variant-prompt","use_model_reported_token_count":true}`})
	originalRetry := catalogJSON(map[string]bool{"boolValue": true})
	existingExps := jsonwire.Object{
		checkpointExperiment:                     catalogJSON(map[string]string{"stringValue": `{"strategy":"CHECKPOINT_STRATEGY_SAME_MODEL","max_token_limit":"256000","token_threshold":"50000","max_output_tokens":"32768","max_overhead_ratio":"0.15","is_sync":true,"use_model_reported_token_count":true,"session_summary_prompt_override":"keep-base-prompt","custom_experiment_flag":"preserve-me"}`}),
		checkpointExperiment + "/claude-1m_840k": originalSiblingVariant,
		"retry_model_capacity_exhausted":         originalRetry,
	}
	item := jsonwire.Object{"modelExperiments": catalogJSON(jsonwire.Object{"experiments": catalogJSON(existingExps)})}

	policy := &model.ModelCompressionPolicy{
		Enabled:         true,
		CheckpointModel: "MODEL_PLACEHOLDER_M18",
		Strategy:        "CHECKPOINT_STRATEGY_HYBRID",
		TokenThreshold:  120000,
		MaxTokenLimit:   180000,
		MaxOutputTokens: 16000,
	}
	mergeCheckpointExperiment(item, policy)

	if existingExps.Object(checkpointExperiment) == nil {
		t.Fatal("original experiments map missing checkpointer key")
	}

	modelExps := item.Object("modelExperiments")
	exps := modelExps.Object("experiments")

	if !reflect.DeepEqual(exps["retry_model_capacity_exhausted"], originalRetry) {
		t.Fatalf("retry_model_capacity_exhausted sibling altered: %+v", exps["retry_model_capacity_exhausted"])
	}

	cp := exps.Object("CASCADE_USE_EXPERIMENT_CHECKPOINTER")
	rawCP := cp.Text("stringValue")
	var payload jsonwire.Object
	if err := json.Unmarshal([]byte(rawCP), &payload); err != nil {
		t.Fatalf("unmarshal checkpointer payload: %v", err)
	}
	if payload.Text("token_threshold") != "120000" || payload.Text("max_token_limit") != "180000" || payload.Text("max_output_tokens") != "16000" {
		t.Fatalf("unexpected injected checkpointer payload: %+v", payload)
	}
	if payload.Text("session_summary_prompt_override") != "keep-base-prompt" || string(payload["use_model_reported_token_count"]) != "true" || payload.Text("custom_experiment_flag") != "preserve-me" {
		t.Fatalf("base checkpointer lost existing experiment fields: %+v", payload)
	}

	// 1B 强接管：变体键的上限/阈值/输出预留同步生效，原有专属字段保留。
	variantMap := exps.Object("CASCADE_USE_EXPERIMENT_CHECKPOINTER/claude-1m_840k")
	variantRaw := variantMap.Text("stringValue")
	var variantPayload jsonwire.Object
	if err := json.Unmarshal([]byte(variantRaw), &variantPayload); err != nil {
		t.Fatalf("unmarshal variant checkpointer payload: %v", err)
	}
	if variantPayload.Text("max_token_limit") != "180000" || variantPayload.Text("token_threshold") != "120000" || variantPayload.Text("max_output_tokens") != "16000" {
		t.Fatalf("variant checkpointer limits were not synchronized: %+v", variantPayload)
	}
	if variantPayload.Text("checkpoint_model") != "MODEL_GOOGLE_GEMINI_2_5_FLASH" || variantPayload.Text("session_summary_prompt_override") != "keep-variant-prompt" || string(variantPayload["use_model_reported_token_count"]) != "true" {
		t.Fatalf("variant checkpointer extra metadata altered: %+v", variantPayload)
	}
}

func TestBuildModifiedCatalogSynchronizesSiblingCheckpointerVariants(t *testing.T) {
	const rawCatalog = `{"response":{"models":{
		"claude-opus-5-5-high":{
			"model":"MODEL_PLACEHOLDER_M402",
			"displayName":"Claude Opus 5.5 (High)",
			"maxContextWindow":256000,
			"outputTokenLimit":16000,
			"modelExperiments":{
				"experiments":{
					"CASCADE_USE_EXPERIMENT_CHECKPOINTER":{"stringValue":"{\"max_token_limit\":\"256000\"}"},
					"CASCADE_USE_EXPERIMENT_CHECKPOINTER/claude-1m_840k":{"stringValue":"{\"checkpoint_model\":\"MODEL_GOOGLE_GEMINI_2_5_FLASH\",\"max_token_limit\":\"840000\"}"},
					"retry_model_capacity_exhausted":{"boolValue":true}
				}
			},
			"roles":["agent"]
		}
	}}}`

	cfg := model.AppConfig{
		CompressionPolicyAssignments: []model.ModelCompressionPolicyAssignment{{
			TargetType: model.CompressionTargetOfficialCatalog,
			TargetID:   "claude-opus-5-5-high",
			Policy: model.ModelCompressionPolicy{
				Enabled:         true,
				CheckpointModel: "MODEL_PLACEHOLDER_M18",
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

	var decoded struct {
		Response struct {
			Models map[string]jsonwire.Object `json:"models"`
		} `json:"response"`
	}
	if err := json.Unmarshal([]byte(modified), &decoded); err != nil {
		t.Fatalf("decode modified catalog: %v", err)
	}

	modelExps := decoded.Response.Models["claude-opus-5-5-high"].Object("modelExperiments")
	exps := modelExps.Object("experiments")

	cp := exps.Object("CASCADE_USE_EXPERIMENT_CHECKPOINTER")
	rawCP := cp.Text("stringValue")
	var cpPayload jsonwire.Object
	if err := json.Unmarshal([]byte(rawCP), &cpPayload); err != nil {
		t.Fatalf("decode CASCADE_USE_EXPERIMENT_CHECKPOINTER: %v", err)
	}
	if cpPayload.Text("token_threshold") != "120000" || cpPayload.Text("max_token_limit") != "180000" {
		t.Fatalf("CASCADE_USE_EXPERIMENT_CHECKPOINTER payload = %+v", cpPayload)
	}

	variant := exps.Object("CASCADE_USE_EXPERIMENT_CHECKPOINTER/claude-1m_840k")
	rawVariant := variant.Text("stringValue")
	var variantPayload jsonwire.Object
	if err := json.Unmarshal([]byte(rawVariant), &variantPayload); err != nil {
		t.Fatalf("decode variant checkpointer: %v", err)
	}
	if variantPayload.Text("max_token_limit") != "180000" || variantPayload.Text("token_threshold") != "120000" || variantPayload.Text("checkpoint_model") != "MODEL_GOOGLE_GEMINI_2_5_FLASH" {
		t.Fatalf("CASCADE_USE_EXPERIMENT_CHECKPOINTER/claude-1m_840k = %+v", variantPayload)
	}
	retry := exps.Object("retry_model_capacity_exhausted")
	if string(retry["boolValue"]) != "true" {
		t.Fatalf("retry_model_capacity_exhausted = %+v", retry)
	}
}

func TestBuildModifiedCatalogInjectsBYOKIconsAndGroupedModels(t *testing.T) {
	const officialGeminiURI = "https://www.gstatic.com/images/branding/productlogos/gemini_2026/v1/192px.svg"
	const orchestratorURI = "https://www.gstatic.com/antigravity/logos/orchestrator-icon.png"
	const rawCatalog = `{
		"response": {
			"models": {
				"gemini-0-disabled": {
					"model": "MODEL_PLACEHOLDER_M500",
					"displayName": "Disabled Gemini",
					"modelProvider": "MODEL_PROVIDER_GOOGLE",
					"disabled": true,
					"iconDetails": {"uri": "` + orchestratorURI + `"},
					"roles": ["agent"]
				},
				"gemini-3-orchestrator": {
					"model": "MODEL_PLACEHOLDER_M536",
					"displayName": "Orchestrator (Preview)",
					"modelProvider": "MODEL_PROVIDER_GOOGLE",
					"iconDetails": {"uri": "` + orchestratorURI + `"},
					"roles": ["agent"]
				},
				"gemini-pro-coordinator": {
					"model": "MODEL_PLACEHOLDER_M537",
					"displayName": "Coordinator",
					"modelProvider": "MODEL_PROVIDER_GOOGLE",
					"iconDetails": {"uri": "` + orchestratorURI + `"},
					"roles": ["agent"]
				},
				"gemini-4-neon-high": {
					"model": "MODEL_PLACEHOLDER_M532",
					"displayName": "Gemini 4 Neon (High)",
					"modelProvider": "MODEL_PROVIDER_GOOGLE",
					"iconDetails": {"uri": "` + officialGeminiURI + `"},
					"roles": ["agent"]
				}
			},
			"agentModelSorts": [{"displayName": "Recommended", "groups": [{"modelIds": ["gemini-4-neon-high"]}]}],
			"groupedModels": {
				"gemini-4-neon": {
					"displayName": "Gemini 4 Neon",
					"supportedThinkingLevels": [{"thinkingSuffix": "high", "thinkingDisplayName": "High"}]
				}
			}
		}
	}`

	vertexBindingID := "bind-vertex-argon"
	magpieBindingID := "bind-magpie-gpt"
	singleBindingID := "bind-vertex-carbon"
	lvMedium := model.ReasoningLevelMedium
	lvHigh := model.ReasoningLevelHigh
	lvXHigh := model.ReasoningLevelXHigh
	lvMax := model.ReasoningLevelMax
	supported := true

	cfg := model.AppConfig{
		Providers: []model.Provider{
			{ID: "prov-vertex", Name: "Google Vertex AI", Protocol: model.ProtocolGeminiGenerateContent, Enabled: true},
			{ID: "prov-magpie", Name: "Magpie", Protocol: model.ProtocolOpenAIResponses, Enabled: true},
		},
		ProviderModelBindings: []model.ProviderModelBinding{
			{
				BindingID: vertexBindingID, ProviderConfigID: "prov-vertex", ProviderModelID: "gemini-4-argon",
				ProviderVendor: "Google", DisplayName: "gemini-4-argon", Enabled: true,
				Capabilities: model.ModelCapabilities{Roles: []model.ModelRole{model.ModelRoleAgent}, Reasoning: model.ReasoningCapability{Supported: &supported}},
			},
			{
				BindingID: singleBindingID, ProviderConfigID: "prov-vertex", ProviderModelID: "gemini-4-carbon",
				ProviderVendor: "Google", DisplayName: "gemini-4-carbon", Enabled: true,
				Capabilities: model.ModelCapabilities{Roles: []model.ModelRole{model.ModelRoleAgent}, Reasoning: model.ReasoningCapability{Supported: &supported}},
			},
			{
				BindingID: magpieBindingID, ProviderConfigID: "prov-magpie", ProviderModelID: "gpt-6.2-sol",
				ProviderVendor: "codex", DisplayName: "GPT-6.2-Sol", Enabled: true,
				Capabilities: model.ModelCapabilities{Roles: []model.ModelRole{model.ModelRoleAgent}, Reasoning: model.ReasoningCapability{Supported: &supported}},
			},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{VariantID: "v-argon-high", BindingID: &vertexBindingID, CatalogModelID: "byok-gemini-4-argon-85033c7b-high", RuntimeModelID: "MODEL_PLACEHOLDER_M901", DisplayName: "gemini-4-argon (HIGH)", Kind: model.ModelVariantReasoningVariant, ReasoningProfile: &model.ReasoningProfile{Level: &lvHigh}, Enabled: true},
			{VariantID: "v-argon-med", BindingID: &vertexBindingID, CatalogModelID: "byok-gemini-4-argon-85033c7b-medium", RuntimeModelID: "MODEL_PLACEHOLDER_M902", DisplayName: "gemini-4-argon (MEDIUM)", Kind: model.ModelVariantReasoningVariant, ReasoningProfile: &model.ReasoningProfile{Level: &lvMedium}, Enabled: true},
			{VariantID: "v-carbon-high", BindingID: &singleBindingID, CatalogModelID: "byok-gemini-4-carbon-8f073563-high", RuntimeModelID: "MODEL_PLACEHOLDER_M903", DisplayName: "gemini-4-carbon (HIGH)", Kind: model.ModelVariantReasoningVariant, ReasoningProfile: &model.ReasoningProfile{Level: &lvHigh}, Enabled: true},
			{VariantID: "v-gpt-max", BindingID: &magpieBindingID, CatalogModelID: "byok-gpt-6-2-sol-8fd78ebf-max", RuntimeModelID: "MODEL_PLACEHOLDER_M904", DisplayName: "GPT-6.2-Sol (MAX)", Kind: model.ModelVariantReasoningVariant, ReasoningProfile: &model.ReasoningProfile{Level: &lvMax}, Enabled: true},
			{VariantID: "v-gpt-high", BindingID: &magpieBindingID, CatalogModelID: "byok-gpt-6-2-sol-8fd78ebf-high", RuntimeModelID: "MODEL_PLACEHOLDER_M905", DisplayName: "GPT-6.2-Sol (HIGH)", Kind: model.ModelVariantReasoningVariant, ReasoningProfile: &model.ReasoningProfile{Level: &lvHigh}, Enabled: true},
			{VariantID: "v-gpt-xhigh", BindingID: &magpieBindingID, CatalogModelID: "byok-gpt-6-2-sol-8fd78ebf-xhigh", RuntimeModelID: "MODEL_PLACEHOLDER_M906", DisplayName: "GPT-6.2-Sol (Extra High)", Kind: model.ModelVariantReasoningVariant, ReasoningProfile: &model.ReasoningProfile{Level: &lvXHigh}, Enabled: true},
		},
	}

	modified, err := BuildModifiedCatalog(rawCatalog, &cfg, 8321)
	if err != nil {
		t.Fatalf("BuildModifiedCatalog: %v", err)
	}

	var decoded struct {
		Response struct {
			Models        map[string]jsonwire.Object `json:"models"`
			GroupedModels map[string]struct {
				DisplayName             string `json:"displayName"`
				DefaultThinkingSuffix   string `json:"defaultThinkingSuffix"`
				SupportedThinkingLevels []struct {
					ThinkingSuffix      string `json:"thinkingSuffix"`
					ThinkingDisplayName string `json:"thinkingDisplayName"`
				} `json:"supportedThinkingLevels"`
			} `json:"groupedModels"`
		} `json:"response"`
	}
	if err := json.Unmarshal([]byte(modified), &decoded); err != nil {
		t.Fatalf("decode modified catalog: %v", err)
	}

	// 1. Gemini BYOK 复用官方 gstatic 图标
	argonIcon := decoded.Response.Models["byok-gemini-4-argon-85033c7b-high"].Object("iconDetails")
	if argonIcon.Text("uri") != officialGeminiURI {
		t.Fatalf("expected BYOK Gemini icon to reuse official URI, got %+v", argonIcon)
	}

	// 2. GPT BYOK 使用合规浅/深色 data:image/svg+xml;base64 图标（不含空白字符）
	gptIcon := decoded.Response.Models["byok-gpt-6-2-sol-8fd78ebf-high"].Object("iconDetails")
	gptURI := gptIcon.Text("uri")
	gptDarkURI := gptIcon.Text("darkUri")
	if !strings.HasPrefix(gptURI, "data:image/svg+xml;base64,") || strings.ContainsAny(gptURI, " \t\r\n") {
		t.Fatalf("invalid OpenAI light icon URI: %q", gptURI)
	}
	if !strings.HasPrefix(gptDarkURI, "data:image/svg+xml;base64,") || gptDarkURI == gptURI || strings.ContainsAny(gptDarkURI, " \t\r\n") {
		t.Fatalf("invalid OpenAI dark icon URI: %q", gptDarkURI)
	}

	// 3. 多推理档位 BYOK 正确写入 groupedModels（升序排列 + 默认档位），单变体不写入
	argonGroup, ok := decoded.Response.GroupedModels["byok-gemini-4-argon-85033c7b"]
	if !ok {
		t.Fatalf("expected groupedModels entry for byok-gemini-4-argon-85033c7b, got %+v", decoded.Response.GroupedModels)
	}
	if argonGroup.DisplayName != "gemini-4-argon · Google Vertex AI" || argonGroup.DefaultThinkingSuffix != "medium" {
		t.Fatalf("unexpected argon group metadata: %+v", argonGroup)
	}
	if len(argonGroup.SupportedThinkingLevels) != 2 ||
		argonGroup.SupportedThinkingLevels[0].ThinkingSuffix != "medium" ||
		argonGroup.SupportedThinkingLevels[1].ThinkingSuffix != "high" {
		t.Fatalf("unexpected argon thinking levels order: %+v", argonGroup.SupportedThinkingLevels)
	}

	gptGroup, ok := decoded.Response.GroupedModels["byok-gpt-6-2-sol-8fd78ebf"]
	if !ok {
		t.Fatalf("expected groupedModels entry for byok-gpt-6-2-sol-8fd78ebf")
	}
	if gptGroup.DisplayName != "GPT-6.2-Sol · Magpie" || gptGroup.DefaultThinkingSuffix != "high" {
		t.Fatalf("unexpected gpt group metadata: %+v", gptGroup)
	}
	wantSuffixes := []string{"high", "xhigh", "max"}
	wantLabels := []string{"High", "Extra High", "Max"}
	if len(gptGroup.SupportedThinkingLevels) != len(wantSuffixes) {
		t.Fatalf("unexpected gpt thinking levels count: %+v", gptGroup.SupportedThinkingLevels)
	}
	for i := range wantSuffixes {
		got := gptGroup.SupportedThinkingLevels[i]
		if got.ThinkingSuffix != wantSuffixes[i] || got.ThinkingDisplayName != wantLabels[i] {
			t.Fatalf("gpt level[%d] = %+v, want (%s, %s)", i, got, wantSuffixes[i], wantLabels[i])
		}
	}
	if _, exists := decoded.Response.GroupedModels["byok-gemini-4-carbon-8f073563"]; exists {
		t.Fatalf("single-variant BYOK model should not be added to groupedModels")
	}
	if carbonName := decoded.Response.Models["byok-gemini-4-carbon-8f073563-high"].Text("displayName"); carbonName != "gemini-4-carbon · Google Vertex AI (HIGH)" {
		t.Fatalf("expected single-variant BYOK model to include provider label, got %q", carbonName)
	}
	if gptHighName := decoded.Response.Models["byok-gpt-6-2-sol-8fd78ebf-high"].Text("displayName"); gptHighName != "GPT-6.2-Sol · Magpie (HIGH)" {
		t.Fatalf("expected BYOK model entry to include provider label before level suffix, got %q", gptHighName)
	}

	// 4. 离线兜底目录回退内置 SVG（无官方图标可复用）
	fallback, err := BuildFallbackCatalog(&cfg, true)
	if err != nil {
		t.Fatalf("BuildFallbackCatalog: %v", err)
	}
	if err := json.Unmarshal([]byte(fallback), &decoded); err != nil {
		t.Fatalf("decode fallback catalog: %v", err)
	}
	fallbackIcon := decoded.Response.Models["byok-gemini-4-argon-85033c7b-high"].Object("iconDetails")
	fallbackURI := fallbackIcon.Text("uri")
	if !strings.HasPrefix(fallbackURI, "data:image/svg+xml;base64,") {
		t.Fatalf("expected offline fallback Gemini icon to use data URI, got %q", fallbackURI)
	}

	// 5. 仅含 Orchestrator 官方条目时不向 BYOK 透传其专属图标
	onlyOrch := jsonwire.ParseObject([]byte(`{
		"gemini-pro-orchestrator-neon": {
			"modelProvider": "MODEL_PROVIDER_GOOGLE",
			"iconDetails": {"uri": "` + orchestratorURI + `"}
		}
	}`))
	if icons := extractOfficialIconsByProvider(onlyOrch); len(icons) != 0 {
		t.Fatalf("expected orchestrator icon to be ignored for provider reuse, got %+v", icons)
	}
}

func TestBuildModifiedCatalogPrunesDisabledOfficialGroupedModels(t *testing.T) {
	const rawCatalog = `{
		"response": {
			"models": {
				"gemini-4-neon-low": {"model": "MODEL_PLACEHOLDER_M1", "displayName": "Gemini 4 Neon (Low)", "roles": ["agent"]},
				"gemini-4-neon-medium": {"model": "MODEL_PLACEHOLDER_M2", "displayName": "Gemini 4 Neon (Medium)", "roles": ["agent"]},
				"claude-opus-5-5-high": {"model": "MODEL_PLACEHOLDER_M3", "displayName": "Claude Opus 5.5 (High)", "roles": ["agent"]}
			},
			"agentModelSorts": [{
				"displayName": "Recommended",
				"groups": [{"modelIds": ["gemini-4-neon-low", "gemini-4-neon-medium", "claude-opus-5-5-high"]}]
			}],
			"groupedModels": {
				"gemini-4-neon": {
					"displayName": "Gemini 4 Neon",
					"defaultThinkingSuffix": "medium",
					"supportedThinkingLevels": [
						{"thinkingSuffix": "low", "thinkingDisplayName": "Low"},
						{"thinkingSuffix": "medium", "thinkingDisplayName": "Medium"}
					]
				},
				"claude-opus-5-5": {
					"displayName": "Claude Opus 5.5",
					"supportedThinkingLevels": [
						{"thinkingSuffix": "high", "thinkingDisplayName": "High"}
					]
				}
			}
		}
	}`

	cfg := model.AppConfig{
		DisabledOfficialCatalogModelIDs: []string{"gemini-4-neon-medium", "claude-opus-5-5-high"},
	}

	modified, err := BuildModifiedCatalog(rawCatalog, &cfg, 8321)
	if err != nil {
		t.Fatalf("BuildModifiedCatalog: %v", err)
	}

	var decoded struct {
		Response struct {
			Models          jsonwire.Object `json:"models"`
			AgentModelSorts []struct {
				Groups []struct {
					ModelIDs []string `json:"modelIds"`
				} `json:"groups"`
			} `json:"agentModelSorts"`
			GroupedModels map[string]jsonwire.Object `json:"groupedModels"`
		} `json:"response"`
	}
	if err := json.Unmarshal([]byte(modified), &decoded); err != nil {
		t.Fatalf("decode modified catalog: %v", err)
	}

	if _, exists := decoded.Response.GroupedModels["claude-opus-5-5"]; exists {
		t.Fatalf("fully disabled official group should be removed from groupedModels")
	}
	neonGroup, exists := decoded.Response.GroupedModels["gemini-4-neon"]
	if !exists {
		t.Fatalf("partially disabled official group should remain in groupedModels")
	}
	if _, hasDefault := neonGroup["defaultThinkingSuffix"]; hasDefault {
		t.Fatalf("disabled defaultThinkingSuffix should be cleared: %+v", neonGroup)
	}
	levels := neonGroup.Array("supportedThinkingLevels")
	if len(levels) != 1 {
		t.Fatalf("expected 1 remaining thinking level, got %+v", levels)
	}
	gotSortIDs := decoded.Response.AgentModelSorts[0].Groups[0].ModelIDs
	if !reflect.DeepEqual(gotSortIDs, []string{"gemini-4-neon-low"}) {
		t.Fatalf("unexpected agentModelSorts after pruning disabled models: %+v", gotSortIDs)
	}
}

func TestBYOKCatalogDisplayNamesAlwaysShowProviderAndAvoidDuplicateOrCollision(t *testing.T) {
	const rawCatalog = `{"response":{"models":{"gemini-helium":{"model":"MODEL_PLACEHOLDER_M10","displayName":"Gemini Helium","roles":["agent"]}}}}`
	bNeon, bHelium, bPrefixed, bDup1, bDup2 := "b-neon", "b-helium", "b-prefixed", "b-dup-1", "b-dup-2"
	lvHigh := model.ReasoningLevelHigh
	lvMedium := model.ReasoningLevelMedium
	cfg := model.AppConfig{
		Providers: []model.Provider{
			{ID: "prov-magpie", Name: "Magpie", Protocol: model.ProtocolOpenAIResponses, Enabled: true},
			{ID: "prov-dup-a", Name: "Relay", Protocol: model.ProtocolOpenAIResponses, Enabled: true},
			{ID: "prov-dup-b", Name: "Relay", Protocol: model.ProtocolOpenAIResponses, Enabled: true},
		},
		ProviderModelBindings: []model.ProviderModelBinding{
			{BindingID: bNeon, ProviderConfigID: "prov-magpie", ProviderModelID: "ai-studio/gemini-4-neon", DisplayName: "Gemini 4 Neon", Enabled: true, Capabilities: model.ModelCapabilities{Roles: []model.ModelRole{model.ModelRoleAgent}}},
			{BindingID: bHelium, ProviderConfigID: "prov-magpie", ProviderModelID: "ai-studio/gemini-helium", DisplayName: "Gemini Helium", Enabled: true, Capabilities: model.ModelCapabilities{Roles: []model.ModelRole{model.ModelRoleAgent}}},
			{BindingID: bPrefixed, ProviderConfigID: "prov-magpie", ProviderModelID: "auto/deepseek", DisplayName: "DeepSeek · Magpie", Enabled: true, Capabilities: model.ModelCapabilities{Roles: []model.ModelRole{model.ModelRoleAgent}}},
			{BindingID: bDup1, ProviderConfigID: "prov-dup-a", ProviderModelID: "claude-sonnet", DisplayName: "Claude Sonnet", Enabled: true, Capabilities: model.ModelCapabilities{Roles: []model.ModelRole{model.ModelRoleAgent}}},
			{BindingID: bDup2, ProviderConfigID: "prov-dup-b", ProviderModelID: "claude-sonnet", DisplayName: "Claude Sonnet", Enabled: true, Capabilities: model.ModelCapabilities{Roles: []model.ModelRole{model.ModelRoleAgent}}},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{VariantID: "v-neon-high", BindingID: &bNeon, CatalogModelID: "byok-neon-high", RuntimeModelID: "MODEL_PLACEHOLDER_M901", DisplayName: "Gemini 4 Neon (HIGH)", Kind: model.ModelVariantReasoningVariant, ReasoningProfile: &model.ReasoningProfile{Level: &lvHigh}, Enabled: true},
			{VariantID: "v-neon-med", BindingID: &bNeon, CatalogModelID: "byok-neon-medium", RuntimeModelID: "MODEL_PLACEHOLDER_M902", DisplayName: "Gemini 4 Neon (MEDIUM)", Kind: model.ModelVariantReasoningVariant, ReasoningProfile: &model.ReasoningProfile{Level: &lvMedium}, Enabled: true},
			{VariantID: "v-helium", BindingID: &bHelium, CatalogModelID: "byok-helium", RuntimeModelID: "MODEL_PLACEHOLDER_M903", DisplayName: "Gemini Helium", Kind: model.ModelVariantDirect, Enabled: true},
			{VariantID: "v-prefixed", BindingID: &bPrefixed, CatalogModelID: "byok-deepseek", RuntimeModelID: "MODEL_PLACEHOLDER_M904", DisplayName: "DeepSeek · Magpie", Kind: model.ModelVariantDirect, Enabled: true},
			{VariantID: "v-dup-1", BindingID: &bDup1, CatalogModelID: "byok-dup-1", RuntimeModelID: "MODEL_PLACEHOLDER_M905", DisplayName: "Claude Sonnet", Kind: model.ModelVariantDirect, Enabled: true},
			{VariantID: "v-dup-2", BindingID: &bDup2, CatalogModelID: "byok-dup-2", RuntimeModelID: "MODEL_PLACEHOLDER_M906", DisplayName: "Claude Sonnet", Kind: model.ModelVariantDirect, Enabled: true},
		},
	}

	modified, err := BuildModifiedCatalog(rawCatalog, &cfg, 8321)
	if err != nil {
		t.Fatalf("BuildModifiedCatalog: %v", err)
	}
	var decoded struct {
		Response struct {
			Models        map[string]jsonwire.Object `json:"models"`
			GroupedModels map[string]struct {
				DisplayName string `json:"displayName"`
			} `json:"groupedModels"`
		} `json:"response"`
	}
	if err := json.Unmarshal([]byte(modified), &decoded); err != nil {
		t.Fatalf("decode modified catalog: %v", err)
	}
	if got := decoded.Response.GroupedModels["byok-neon"].DisplayName; got != "Gemini 4 Neon · Magpie" {
		t.Fatalf("non-conflicting BYOK grouped displayName = %q, want %q", got, "Gemini 4 Neon · Magpie")
	}
	if got := decoded.Response.Models["byok-helium"].Text("displayName"); got != "Gemini Helium · Magpie" {
		t.Fatalf("conflicting BYOK displayName = %q, want %q", got, "Gemini Helium · Magpie")
	}
	if got := decoded.Response.Models["byok-deepseek"].Text("displayName"); got != "DeepSeek · Magpie" {
		t.Fatalf("already-labeled BYOK displayName should not duplicate suffix, got %q", got)
	}
	dup1 := decoded.Response.Models["byok-dup-1"].Text("displayName")
	dup2 := decoded.Response.Models["byok-dup-2"].Text("displayName")
	if !strings.HasPrefix(dup1, "Claude Sonnet · Relay #") || !strings.HasPrefix(dup2, "Claude Sonnet · Relay #") || dup1 == dup2 {
		t.Fatalf("same-name providers should get distinct short source tags, got %q and %q", dup1, dup2)
	}
}
