package proxy

import (
	"strings"
	"testing"
)

func TestAnalyzeRequestContextWeightsAndBreakdown(t *testing.T) {
	body := `{
		"systemInstruction": {
			"parts": [{
				"text": "` + strings.Repeat("S", 350) + `<skills>` + strings.Repeat("K", 120) + `</skills><mcp_servers>` + strings.Repeat("M", 20) + `</mcp_servers>"
			}]
		},
		"tools": [{
			"functionDeclarations": [
				{"name": "run_command", "description": "` + strings.Repeat("T", 1200) + `"},
				{"name": "mcp_chrome_click", "description": "` + strings.Repeat("C", 10) + `"}
			]
		}],
		"contents": [
			{"role": "user", "parts": [{"text": "` + strings.Repeat("H", 3900) + `"}]}
		]
	}`

	weights := AnalyzeRequestContextWeights([]byte(body))
	if weights.SystemPromptLen == 0 || weights.ToolsLen == 0 || weights.MessagesLen == 0 || weights.McpLen == 0 || weights.SkillsLen == 0 {
		t.Fatalf("expected all weight categories > 0, got %+v", weights)
	}

	breakdown := BuildContextBreakdown(weights, 169400, 300000)
	if breakdown == nil {
		t.Fatal("expected non-nil breakdown")
	}
	sumTokens := breakdown.SystemPromptTokens + breakdown.ToolsTokens + breakdown.MessagesTokens + breakdown.McpTokens + breakdown.SkillsTokens
	if sumTokens != 169400 {
		t.Fatalf("expected sum tokens = 169400, got %d", sumTokens)
	}
	if breakdown.TotalPct != 56.5 {
		t.Fatalf("expected TotalPct = 56.5, got %.1f", breakdown.TotalPct)
	}
}

func TestBuildContextBreakdownFallback(t *testing.T) {
	breakdown := BuildContextBreakdown(ContextWeights{}, 169400, 300000)
	if breakdown == nil {
		t.Fatal("expected non-nil fallback breakdown")
	}
	if breakdown.SystemPromptPct != 3.5 || breakdown.ToolsPct != 12.4 || breakdown.McpPct != 0.2 || breakdown.SkillsPct != 1.2 || breakdown.MessagesPct != 39.2 {
		t.Fatalf("unexpected fallback percentages: %+v", breakdown)
	}
}
