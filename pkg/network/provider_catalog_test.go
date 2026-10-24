package network

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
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
	if codex.ReasoningMappings["x_high"].Kind != "effort" || codex.ReasoningMappings["x_high"].Value != "xhigh" {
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
	if opus.ReasoningMappings["high"].Kind != "budget_tokens" || opus.ReasoningMappings["high"].Value != 16384 {
		t.Fatalf("unexpected anthropic high mapping: %+v", opus.ReasoningMappings["high"])
	}
	if opus.ReasoningMappings["adaptive"].Kind != "adaptive" {
		t.Fatalf("unexpected anthropic adaptive mapping: %+v", opus.ReasoningMappings["adaptive"])
	}
	if opus.ReasoningMappings["off"].Kind != "disabled" {
		t.Fatalf("unexpected anthropic off mapping: %+v", opus.ReasoningMappings["off"])
	}
}
