package proxy

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBYOKStripProtectsStoreIncludeAndWordBoundaries(t *testing.T) {
	t.Run("never strips store or include", func(t *testing.T) {
		s := &Server{}
		body := []byte(`{"model":"gpt-5.4","store":false,"include":["reasoning.encrypted_content"],"input":"hi"}`)
		for _, errMsg := range []string{
			`{"error":{"message":"Unsupported parameter: cannot restore store state","type":"invalid_request_error"}}`,
			`{"error":{"message":"Unknown parameter: store","type":"invalid_request_error"}}`,
			`{"error":{"message":"Unsupported field: request must include include","type":"invalid_request_error"}}`,
		} {
			rewritten, stripped := s.tryStripUnsupportedBYOKParams("p1", "gpt-5.4", body, []byte(errMsg))
			if len(stripped) != 0 || rewritten != nil {
				t.Fatalf("err=%s unexpectedly stripped %v", errMsg, stripped)
			}
		}
	})

	t.Run("ignores generic invalid_request_error without unsupported param hint", func(t *testing.T) {
		s := &Server{}
		body := []byte(`{"model":"m1","temperature":3.5,"top_p":0.9,"messages":[]}`)
		errSnippet := []byte(`{"error":{"message":"temperature must be between 0 and 2","type":"invalid_request_error"}}`)
		rewritten, stripped := s.tryStripUnsupportedBYOKParams("p1", "m1", body, errSnippet)
		if len(stripped) != 0 || rewritten != nil {
			t.Fatalf("generic invalid_request_error should not strip params, got %v", stripped)
		}
	})

	t.Run("enforces identifier boundaries", func(t *testing.T) {
		s := &Server{}
		body := []byte(`{"model":"m1","reasoning":{"effort":"high"},"reasoning_effort":"high","top_p":0.9}`)

		// reasoning_tokens 不能误伤 reasoning 或 reasoning_effort
		if rewritten, stripped := s.tryStripUnsupportedBYOKParams("p1", "m1", body,
			[]byte(`{"error":{"message":"Unsupported parameter: reasoning_tokens"}}`)); len(stripped) != 0 || rewritten != nil {
			t.Fatalf("reasoning_tokens should not match reasoning/reasoning_effort, got %v", stripped)
		}

		// reasoning_effort 精确命中 reasoning_effort，不误伤 reasoning
		rewritten, stripped := s.tryStripUnsupportedBYOKParams("p1", "m1", body,
			[]byte(`{"error":{"message":"Unrecognized request argument supplied: reasoning_effort"}}`))
		if len(stripped) != 1 || stripped[0] != "reasoning_effort" {
			t.Fatalf("stripped = %v, want [reasoning_effort]", stripped)
		}
		var doc map[string]any
		if err := json.Unmarshal(rewritten, &doc); err != nil {
			t.Fatal(err)
		}
		if _, hasEffort := doc["reasoning_effort"]; hasEffort {
			t.Fatalf("reasoning_effort not stripped: %s", rewritten)
		}
		if _, hasReasoning := doc["reasoning"]; !hasReasoning {
			t.Fatalf("reasoning unexpectedly stripped: %s", rewritten)
		}

		// 前段为非独立词 reasoning_tokens、后段为独立词 reasoning.effort（点号为合法边界）时可命中 reasoning
		s2 := &Server{}
		rewritten2, stripped2 := s2.tryStripUnsupportedBYOKParams("p2", "m2", body,
			[]byte(`{"error":{"message":"reasoning_tokens limit; additional properties not allowed: reasoning.effort and top_p"}}`))
		if len(stripped2) != 2 || !strings.Contains(strings.Join(stripped2, ","), "reasoning") || !strings.Contains(strings.Join(stripped2, ","), "top_p") {
			t.Fatalf("stripped2 = %v, want [reasoning top_p]", stripped2)
		}
		if strings.Contains(string(rewritten2), `"reasoning":`) || strings.Contains(string(rewritten2), `"top_p"`) {
			t.Fatalf("unexpected remaining params: %s", rewritten2)
		}
		if !strings.Contains(string(rewritten2), `"reasoning_effort"`) {
			t.Fatalf("reasoning_effort should remain untouched: %s", rewritten2)
		}
	})
}

func TestBYOKStripReasoningNoneDoesNotPoisonHigherEfforts(t *testing.T) {
	t.Run("reasoning_effort none scoped cache preserves high effort", func(t *testing.T) {
		s := &Server{}
		noneBody := []byte(`{"model":"gpt-5","reasoning_effort":"none","messages":[]}`)
		errSnippet := []byte(`{"error":{"message":"Unsupported value: 'none' is not supported for reasoning_effort"}}`)

		rewritten, stripped := s.tryStripUnsupportedBYOKParams("p1", "gpt-5", noneBody, errSnippet)
		if len(stripped) != 1 || stripped[0] != "reasoning_effort" {
			t.Fatalf("stripped = %v, want [reasoning_effort]", stripped)
		}
		if strings.Contains(string(rewritten), "reasoning_effort") {
			t.Fatalf("none body still contains reasoning_effort: %s", rewritten)
		}

		// 再次发送 none 时命中 :none 缓存，直接预剥离
		cachedNone := s.stripCachedUnsupportedBYOKParams("p1", "gpt-5", noneBody)
		if strings.Contains(string(cachedNone), "reasoning_effort") {
			t.Fatalf("cached none should be pre-stripped: %s", cachedNone)
		}

		// 切回 low / medium / high 时不得被污染剥离
		for _, level := range []string{"low", "medium", "high"} {
			body := []byte(`{"model":"gpt-5","reasoning_effort":"` + level + `","messages":[]}`)
			after := s.stripCachedUnsupportedBYOKParams("p1", "gpt-5", body)
			if !strings.Contains(string(after), `"reasoning_effort":"`+level+`"`) {
				t.Fatalf("level=%s was poisoned by :none cache: %s", level, after)
			}
		}

		// 若 high 也触发不支持，则升级为全局剥离该参数
		highBody := []byte(`{"model":"gpt-5","reasoning_effort":"high","messages":[]}`)
		_, strippedHigh := s.tryStripUnsupportedBYOKParams("p1", "gpt-5", highBody,
			[]byte(`{"error":{"message":"Unknown parameter: reasoning_effort"}}`))
		if len(strippedHigh) != 1 || strippedHigh[0] != "reasoning_effort" {
			t.Fatalf("strippedHigh = %v, want [reasoning_effort]", strippedHigh)
		}
		if after := s.stripCachedUnsupportedBYOKParams("p1", "gpt-5", highBody); strings.Contains(string(after), "reasoning_effort") {
			t.Fatalf("unconditional cache should pre-strip high: %s", after)
		}
	})

	t.Run("responses reasoning object effort none preserves high effort", func(t *testing.T) {
		s := &Server{}
		noneBody := []byte(`{"model":"gpt-5","reasoning":{"effort":"none","summary":"auto"},"input":"hi"}`)
		errSnippet := []byte(`{"error":{"message":"Unsupported value: 'none' is not supported for reasoning.effort"}}`)

		rewritten, stripped := s.tryStripUnsupportedBYOKParams("p1", "gpt-5", noneBody, errSnippet)
		if len(stripped) != 1 || stripped[0] != "reasoning" || strings.Contains(string(rewritten), `"reasoning"`) {
			t.Fatalf("unexpected strip result: stripped=%v body=%s", stripped, rewritten)
		}

		// 下次仍发 effort=none 时预剥离
		if afterNone := s.stripCachedUnsupportedBYOKParams("p1", "gpt-5", noneBody); strings.Contains(string(afterNone), `"reasoning"`) {
			t.Fatalf("cached reasoning:none should pre-strip none: %s", afterNone)
		}

		// 切回 effort=high 时保留 reasoning
		highBody := []byte(`{"model":"gpt-5","reasoning":{"effort":"high","summary":"auto"},"input":"hi"}`)
		if afterHigh := s.stripCachedUnsupportedBYOKParams("p1", "gpt-5", highBody); !strings.Contains(string(afterHigh), `"effort":"high"`) {
			t.Fatalf("reasoning high was poisoned by :none cache: %s", afterHigh)
		}
	})
}
