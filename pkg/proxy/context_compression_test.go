package proxy

import "testing"

func TestDetectContextCompressionState(t *testing.T) {
	cases := []struct {
		name          string
		body          string
		wantState     ContextCompressionState
		wantAuxiliary bool
	}{
		{
			name:          "title generation",
			body:          `{"requestId":"checkpoint/123e4567-e89b-12d3-a456-426614174000","systemInstruction":{"parts":[{"text":"You are a conversation title generator."}]}}`,
			wantState:     CompressionStateTitleGeneration,
			wantAuxiliary: true,
		},
		{
			name:          "terminal classifier",
			body:          `{"requestId":"chat/123e4567-e89b-12d3-a456-426614174000","systemInstruction":{"parts":[{"text":"The terminal is actively waiting for the user to type something into stdin."}]}}`,
			wantState:     CompressionStateTerminalClassifier,
			wantAuxiliary: true,
		},
		{
			name:          "web search",
			body:          `{"requestId":"search/123e4567-e89b-12d3-a456-426614174000","systemInstruction":{"parts":[{"text":"You are a search engine bot."}]}}`,
			wantState:     CompressionStateWebSearch,
			wantAuxiliary: true,
		},
		{
			name:          "compression task",
			body:          `{"requestId":"checkpoint/123e4567-e89b-12d3-a456-426614174000","contents":[{"parts":[{"text":"summarize"}]}]}`,
			wantState:     CompressionStateCompressionTask,
			wantAuxiliary: true,
		},
		{
			name:          "agent request never auxiliary",
			body:          `{"requestId":"agent/123e4567-e89b-12d3-a456-426614174000","systemInstruction":{"parts":[{"text":"conversation title generator"}]}}`,
			wantState:     CompressionStateNone,
			wantAuxiliary: false,
		},
		{
			name:          "normal request",
			body:          `{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}`,
			wantState:     CompressionStateNone,
			wantAuxiliary: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state := DetectContextCompressionState([]byte(tc.body))
			if state != tc.wantState {
				t.Fatalf("state = %s, want %s", state, tc.wantState)
			}
			if got := IsAuxiliaryTask(state); got != tc.wantAuxiliary {
				t.Fatalf("auxiliary = %v, want %v", got, tc.wantAuxiliary)
			}
		})
	}
}
