package catalog

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestParseModelCatalogReasoningAndModalities(t *testing.T) {
	raw := []byte(`{
		"object": "list",
		"data": [
			{
				"id": "gpt-5.3-codex",
				"object": "model",
				"owned_by": "openai",
				"reasoning": true,
				"default_reasoning_level": "high",
				"supported_reasoning_levels": [
					{"effort": "high"},
					{"effort": "xhigh"}
				],
				"reasoning_levels": ["high", "xhigh"],
				"modalities": {
					"input": ["text", "image"]
				}
			},
			{
				"id": "claude-opus-4-6",
				"owned_by": "anthropic",
				"thinking": {
					"supported": true,
					"thinking_budget": 16384,
					"min_thinking_budget": 1024,
					"levels": {
						"high": {"budget_tokens": 16384},
						"adaptive": true,
						"off": true
					}
				}
			}
		]
	}`)

	openaiModels := ParseModelCatalog(raw, model.ProtocolOpenAIResponses)
	if len(openaiModels) != 2 {
		t.Fatalf("expected 2 models, got %d", len(openaiModels))
	}

	codex := openaiModels[0]
	if codex.SupportsReasoning == nil || !*codex.SupportsReasoning {
		t.Fatalf("expected gpt-5.3-codex SupportsReasoning=true, got %v", codex.SupportsReasoning)
	}
	if codex.DefaultReasoningLevel != "high" {
		t.Fatalf("expected default_reasoning_level=high, got %q", codex.DefaultReasoningLevel)
	}
	if len(codex.SupportedReasoningLevels) != 2 || codex.SupportedReasoningLevels[0] != "high" || codex.SupportedReasoningLevels[1] != "x_high" {
		t.Fatalf("unexpected SupportedReasoningLevels: %v", codex.SupportedReasoningLevels)
	}
	if value, ok := codex.ReasoningMappings["x_high"].MappingValueAsString(); !ok || codex.ReasoningMappings["x_high"].Kind != "effort" || value != "xhigh" {
		t.Fatalf("unexpected x_high mapping: %+v", codex.ReasoningMappings["x_high"])
	}
	if codex.SupportsVision == nil || !*codex.SupportsVision {
		t.Fatalf("expected SupportsVision=true from modalities.input, got %v", codex.SupportsVision)
	}

	anthropicModels := ParseModelCatalog(raw, model.ProtocolAnthropicMessages)
	opus := anthropicModels[1]
	if opus.ThinkingBudget == nil || *opus.ThinkingBudget != 16384 {
		t.Fatalf("expected ThinkingBudget=16384, got %v", opus.ThinkingBudget)
	}
	if opus.MinThinkingBudget == nil || *opus.MinThinkingBudget != 1024 {
		t.Fatalf("expected MinThinkingBudget=1024, got %v", opus.MinThinkingBudget)
	}
	if value, ok := opus.ReasoningMappings["high"].MappingValueAsInt(); !ok || opus.ReasoningMappings["high"].Kind != "budget_tokens" || value != 16384 {
		t.Fatalf("unexpected anthropic high mapping: %+v", opus.ReasoningMappings["high"])
	}
	if opus.ReasoningMappings["adaptive"].Kind != "adaptive" {
		t.Fatalf("unexpected anthropic adaptive mapping: %+v", opus.ReasoningMappings["adaptive"])
	}
	if opus.ReasoningMappings["off"].Kind != "disabled" {
		t.Fatalf("unexpected anthropic off mapping: %+v", opus.ReasoningMappings["off"])
	}
}

func TestParseModelCatalogPreservesNamespacePrefix(t *testing.T) {
	raw := []byte(`{
		"object": "list",
		"data": [
			{
				"id": "Vertex/gemini-4-argon",
				"name": "gemini-4-argon",
				"owned_by": "google"
			},
			{
				"id": "pxpipe/gemini-4-argon",
				"display_name": "gemini-4-argon",
				"owned_by": "google"
			},
			{
				"id": "google/gemini-2.0-flash",
				"name": "Google: Gemini 2.0 Flash",
				"owned_by": "google"
			}
		]
	}`)

	models := ParseModelCatalog(raw, model.ProtocolOpenAIChatCompletions)
	if len(models) != 3 {
		t.Fatalf("expected 3 models, got %d", len(models))
	}

	// 1. Vertex/gemini-4-argon 上游返回 name 丢失了 Vertex/ 前缀，DisplayName 必须置空以直接沿用完整 ID
	if models[0].ID != "Vertex/gemini-4-argon" {
		t.Fatalf("expected ID Vertex/gemini-4-argon, got %q", models[0].ID)
	}
	if models[0].DisplayName != "" {
		t.Fatalf("expected DisplayName to be empty to preserve Vertex/ prefix, got %q", models[0].DisplayName)
	}

	// 2. pxpipe/gemini-4-argon 上游返回 display_name 丢失了 pxpipe/ 前缀，同样置空
	if models[1].ID != "pxpipe/gemini-4-argon" {
		t.Fatalf("expected ID pxpipe/gemini-4-argon, got %q", models[1].ID)
	}
	if models[1].DisplayName != "" {
		t.Fatalf("expected DisplayName to be empty to preserve pxpipe/ prefix, got %q", models[1].DisplayName)
	}

	// 3. google/gemini-2.0-flash 上游提供了带有品牌前缀的人类可读名，正常保留
	if models[2].ID != "google/gemini-2.0-flash" {
		t.Fatalf("expected ID google/gemini-2.0-flash, got %q", models[2].ID)
	}
	if models[2].DisplayName != "Google: Gemini 2.0 Flash" {
		t.Fatalf("expected DisplayName 'Google: Gemini 2.0 Flash', got %q", models[2].DisplayName)
	}
}

func TestParseVertexPublisherModels(t *testing.T) {
	body := []byte(`{"publisherModels":[{"name":"publishers/google/models/gemini-4-carbon","versionId":"default"},{"name":"publishers/google/models/gemini-4-argon"}]}`)
	models := ParseModelCatalog(body, model.ProtocolGeminiGenerateContent)
	if len(models) != 2 || models[0].ID != "gemini-4-carbon" || models[0].DisplayName != "" || models[1].ID != "gemini-4-argon" {
		t.Fatalf("解析结果错误: %+v", models)
	}
}
