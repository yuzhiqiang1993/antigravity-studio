package store

import "testing"

func TestResolveModelIdentity(t *testing.T) {
	cases := []struct {
		rawID       string
		rawDisplay  string
		wantCanonID string
		wantDisplay string
	}{
		{
			rawID:       "gemini-3.8-flash-n",
			rawDisplay:  "gemini-3.8-flash-n",
			wantCanonID: "gemini-3.8-flash",
			wantDisplay: "Gemini 3.8 Flash",
		},
		{
			rawID:       "gemini-3.8-flash-exp-a",
			rawDisplay:  "gemini-3.8-flash-exp-a",
			wantCanonID: "gemini-3.8-flash",
			wantDisplay: "Gemini 3.8 Flash",
		},
		{
			rawID:       "MODEL_PLACEHOLDER_M322",
			rawDisplay:  "MODEL_PLACEHOLDER_M322",
			wantCanonID: "gemini-3.8-flash",
			wantDisplay: "Gemini 3.8 Flash",
		},
		{
			rawID:       "MODEL_PLACEHOLDER_M50",
			rawDisplay:  "MODEL_PLACEHOLDER_M50",
			wantCanonID: "gemini-1.5-flash",
			wantDisplay: "Gemini 1.5 Flash",
		},
		{
			rawID:       "workbuddy-ai/deepseek-v4.1-flash",
			rawDisplay:  "workbuddy-ai/deepseek-v4.1-flash",
			wantCanonID: "deepseek-v4.1-flash",
			wantDisplay: "DeepSeek V4.1 Flash",
		},
		{
			rawID:       "claude-opus-4-6-thinking",
			rawDisplay:  "claude-opus-4-6-thinking",
			wantCanonID: "claude-opus-4-6",
			wantDisplay: "Claude Opus 4.6",
		},
		{
			rawID:       "gemini-4-argon",
			rawDisplay:  "gemini-4-argon",
			wantCanonID: "gemini-4-argon",
			wantDisplay: "Gemini 4 Argon",
		},
		{
			rawID:       "glm-5.3",
			rawDisplay:  "glm-5.3",
			wantCanonID: "glm-5.3",
			wantDisplay: "GLM 5.3",
		},
		{
			rawID:       "grok-4.7",
			rawDisplay:  "grok-4.7",
			wantCanonID: "grok-4.7",
			wantDisplay: "Grok 4.7",
		},
	}

	for _, c := range cases {
		gotCanon, gotDisp := ResolveModelIdentity(c.rawID, c.rawDisplay)
		if gotCanon != c.wantCanonID {
			t.Errorf("ResolveModelIdentity(%q): got canon %q, want %q", c.rawID, gotCanon, c.wantCanonID)
		}
		if gotDisp != c.wantDisplay {
			t.Errorf("ResolveModelIdentity(%q): got display %q, want %q", c.rawID, gotDisp, c.wantDisplay)
		}
	}
}
