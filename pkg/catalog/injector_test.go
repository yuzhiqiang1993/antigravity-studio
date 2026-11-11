package catalog

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestMergeCheckpointExperimentSynchronizesVariantsAndPreservesExtraFields(t *testing.T) {
	originalSiblingVariant := map[string]any{
		"stringValue": `{"checkpoint_model":"MODEL_GOOGLE_GEMINI_2_5_FLASH","max_token_limit":"840000","session_summary_prompt_override":"keep-variant-prompt","use_model_reported_token_count":true}`,
	}
	originalRetry := map[string]any{"boolValue": true}
	existingExps := map[string]any{
		"CASCADE_USE_EXPERIMENT_CHECKPOINTER": map[string]any{
			"stringValue": `{"strategy":"CHECKPOINT_STRATEGY_SAME_MODEL","max_token_limit":"256000","token_threshold":"50000","max_output_tokens":"32768","max_overhead_ratio":"0.15","is_sync":true,"use_model_reported_token_count":true,"session_summary_prompt_override":"keep-base-prompt","custom_experiment_flag":"preserve-me"}`,
		},
		"CASCADE_USE_EXPERIMENT_CHECKPOINTER/claude-1m_840k": originalSiblingVariant,
		"retry_model_capacity_exhausted":                     originalRetry,
	}
	item := map[string]any{
		"modelExperiments": map[string]any{
			"experiments": existingExps,
		},
	}

	policy := &model.ModelCompressionPolicy{
		Enabled:         true,
		CheckpointModel: "MODEL_PLACEHOLDER_M18",
		Strategy:        "CHECKPOINT_STRATEGY_HYBRID",
		TokenThreshold:  120000,
		MaxTokenLimit:   180000,
		MaxOutputTokens: 16000,
	}
	mergeCheckpointExperiment(item, policy)

	if _, ok := existingExps["CASCADE_USE_EXPERIMENT_CHECKPOINTER"].(map[string]any); !ok {
		t.Fatal("original experiments map missing checkpointer key")
	}

	modelExps, _ := item["modelExperiments"].(map[string]any)
	exps, _ := modelExps["experiments"].(map[string]any)

	if !reflect.DeepEqual(exps["retry_model_capacity_exhausted"], originalRetry) {
		t.Fatalf("retry_model_capacity_exhausted sibling altered: %+v", exps["retry_model_capacity_exhausted"])
	}

	cp, _ := exps["CASCADE_USE_EXPERIMENT_CHECKPOINTER"].(map[string]any)
	rawCP, _ := cp["stringValue"].(string)
	var payload map[string]any
	if err := json.Unmarshal([]byte(rawCP), &payload); err != nil {
		t.Fatalf("unmarshal checkpointer payload: %v", err)
	}
	if payload["token_threshold"] != "120000" || payload["max_token_limit"] != "180000" || payload["max_output_tokens"] != "16000" {
		t.Fatalf("unexpected injected checkpointer payload: %+v", payload)
	}
	if payload["session_summary_prompt_override"] != "keep-base-prompt" || payload["use_model_reported_token_count"] != true || payload["custom_experiment_flag"] != "preserve-me" {
		t.Fatalf("base checkpointer lost existing experiment fields: %+v", payload)
	}

	// 1B 强接管：变体键的上限/阈值/输出预留同步生效，原有专属字段保留。
	variantMap, _ := exps["CASCADE_USE_EXPERIMENT_CHECKPOINTER/claude-1m_840k"].(map[string]any)
	variantRaw, _ := variantMap["stringValue"].(string)
	var variantPayload map[string]any
	if err := json.Unmarshal([]byte(variantRaw), &variantPayload); err != nil {
		t.Fatalf("unmarshal variant checkpointer payload: %v", err)
	}
	if variantPayload["max_token_limit"] != "180000" || variantPayload["token_threshold"] != "120000" || variantPayload["max_output_tokens"] != "16000" {
		t.Fatalf("variant checkpointer limits were not synchronized: %+v", variantPayload)
	}
	if variantPayload["checkpoint_model"] != "MODEL_GOOGLE_GEMINI_2_5_FLASH" || variantPayload["session_summary_prompt_override"] != "keep-variant-prompt" || variantPayload["use_model_reported_token_count"] != true {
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
			Models map[string]map[string]any `json:"models"`
		} `json:"response"`
	}
	if err := json.Unmarshal([]byte(modified), &decoded); err != nil {
		t.Fatalf("decode modified catalog: %v", err)
	}

	modelExps, _ := decoded.Response.Models["claude-opus-5-5-high"]["modelExperiments"].(map[string]any)
	exps, _ := modelExps["experiments"].(map[string]any)

	cp, _ := exps["CASCADE_USE_EXPERIMENT_CHECKPOINTER"].(map[string]any)
	rawCP, _ := cp["stringValue"].(string)
	var cpPayload map[string]any
	if err := json.Unmarshal([]byte(rawCP), &cpPayload); err != nil {
		t.Fatalf("decode CASCADE_USE_EXPERIMENT_CHECKPOINTER: %v", err)
	}
	if cpPayload["token_threshold"] != "120000" || cpPayload["max_token_limit"] != "180000" {
		t.Fatalf("CASCADE_USE_EXPERIMENT_CHECKPOINTER payload = %+v", cpPayload)
	}

	variant, _ := exps["CASCADE_USE_EXPERIMENT_CHECKPOINTER/claude-1m_840k"].(map[string]any)
	rawVariant, _ := variant["stringValue"].(string)
	var variantPayload map[string]any
	if err := json.Unmarshal([]byte(rawVariant), &variantPayload); err != nil {
		t.Fatalf("decode variant checkpointer: %v", err)
	}
	if variantPayload["max_token_limit"] != "180000" || variantPayload["token_threshold"] != "120000" || variantPayload["checkpoint_model"] != "MODEL_GOOGLE_GEMINI_2_5_FLASH" {
		t.Fatalf("CASCADE_USE_EXPERIMENT_CHECKPOINTER/claude-1m_840k = %+v", variantPayload)
	}
	retry, _ := exps["retry_model_capacity_exhausted"].(map[string]any)
	if retry["boolValue"] != true {
		t.Fatalf("retry_model_capacity_exhausted = %+v", retry)
	}
}
