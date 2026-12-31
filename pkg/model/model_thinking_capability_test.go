package model

import "testing"

func TestLevelStringToBudgetCompatibility(t *testing.T) {
	for raw, want := range map[string]int{
		" NONE ": 0, "disabled": 0, "minimal": 1024,
		"medium": 4096, "adaptive": 4096, "X-HIGH": 24576, "xhigh": 24576, "max": 24576,
		" +42 ": 42, "-1": 0, "25000": 24576,
		"very-high": 4096, "": 4096,
	} {
		if got := LevelStringToBudget(raw); got != want {
			t.Errorf("LevelStringToBudget(%q) = %d, want %d", raw, got, want)
		}
	}
	if got := NormalizeThinkingLevelString("very-high"); got != "HIGH" {
		t.Errorf("NormalizeThinkingLevelString(very-high) = %q, want HIGH", got)
	}
}

func TestCustomReasoningMappingByProtocol(t *testing.T) {
	for _, tc := range []struct{ protocol, text, kind, value string }{
		{ProtocolOpenAIChatCompletions, " high ", "effort", `"high"`},
		{ProtocolOpenAIResponses, "512", "effort", `"512"`},
		{ProtocolAnthropicMessages, " ADAPTIVE ", "adaptive", ""},
		{ProtocolAnthropicMessages, "medium", "effort", `"medium"`},
		{ProtocolAnthropicMessages, "1024", "budget_tokens", "1024"},
		{ProtocolAnthropicMessages, "4096", "", ""},
		{ProtocolGeminiGenerateContent, "HIGH", "native_level", `"HIGH"`},
		{ProtocolGeminiGenerateContent, "4096", "budget_tokens", "4096"},
		{ProtocolGeminiGenerateContent, "512", "", ""},
	} {
		got, ok := ParseCustomReasoningMapping(tc.protocol, tc.text, new(int64(4096)))
		if ok != (tc.kind != "") || ok && (got.Kind != tc.kind || string(got.Value) != tc.value) {
			t.Errorf("%s %q 得到 %+v %t", tc.protocol, tc.text, got, ok)
		}
	}
}
