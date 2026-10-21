package proxy

import (
	"net/http/httptest"
	"testing"
)

func TestExtractSessionID_AllSources(t *testing.T) {
	// 1. Header: X-Antigravity-Session-Id
	req1 := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	req1.Header.Set("X-Antigravity-Session-Id", "sess-hdr-anti")
	if sid := ExtractSessionID(req1, nil); sid != "sess-hdr-anti" {
		t.Errorf("expected sess-hdr-anti, got %s", sid)
	}

	// 2. Header: X-Session-Id
	req2 := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	req2.Header.Set("X-Session-Id", "sess-hdr-normal")
	if sid := ExtractSessionID(req2, nil); sid != "sess-hdr-normal" {
		t.Errorf("expected sess-hdr-normal, got %s", sid)
	}

	// 3. Query Parameter: session_id
	req3 := httptest.NewRequest("POST", "/v1/chat/completions?session_id=sess-query-1", nil)
	if sid := ExtractSessionID(req3, nil); sid != "sess-query-1" {
		t.Errorf("expected sess-query-1, got %s", sid)
	}

	// 4. Body JSON: conversationId
	req4 := httptest.NewRequest("POST", "/v1internal:streamGenerateContent", nil)
	body4 := []byte(`{"project":"test","conversationId":"conv-uuid-1234","contents":[]}`)
	if sid := ExtractSessionID(req4, body4); sid != "conv-uuid-1234" {
		t.Errorf("expected conv-uuid-1234, got %s", sid)
	}

	// 5. Body JSON: sessionId
	body5 := []byte(`{"model":"gemini-2.5-pro","sessionId":"sess-uuid-5678"}`)
	if sid := ExtractSessionID(req4, body5); sid != "sess-uuid-5678" {
		t.Errorf("expected sess-uuid-5678, got %s", sid)
	}

	// 6. Body JSON: session_id
	body6 := []byte(`{"stream":true,"session_id":"sess-uuid-9999"}`)
	if sid := ExtractSessionID(req4, body6); sid != "sess-uuid-9999" {
		t.Errorf("expected sess-uuid-9999, got %s", sid)
	}
}

// TestHostKeyFromClientSource 锁定「展示名 → 宿主键」归一化。
//
// 回归背景：DetectClientSource 返回的是展示名（"Antigravity 2.0" 等），
// 曾被直接当作 source_host 下发，前端 normalizeHostKey 匹配不到宿主，
// 导致会话拿不到宿主锚点、整条拓扑光缆被丢弃（只剩待机虚线）。
func TestHostKeyFromClientSource(t *testing.T) {
	cases := map[string]string{
		"Antigravity 2.0":         "app",
		"Antigravity":             "app",
		"app":                     "app",
		"standalone_app":          "app",
		"Antigravity for VS Code": "vscode",
		"VS Code":                 "vscode",
		"vscode":                  "vscode",
		"Cockpit Plugin":          "vscode",
		"Antigravity CLI":         "cli",
		"cli":                     "cli",
		"agy/1.0":                 "cli",
		"Antigravity IDE":         "ide",
		"ide":                     "ide",
		"Cursor":                  "ide",
		"JetBrains":               "ide",
		"Zed":                     "ide",
		"Xcode":                   "ide",
		"Other Client":            "",
		"":                        "",
	}
	for input, want := range cases {
		if got := HostKeyFromClientSource(input); got != want {
			t.Errorf("HostKeyFromClientSource(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestDetectIsSubagent_Headers(t *testing.T) {
	// 1. X-Is-Subagent: true
	req1 := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	req1.Header.Set("X-Is-Subagent", "true")
	if !DetectIsSubagent(req1, "sess-1", nil) {
		t.Errorf("expected isSubagent=true with X-Is-Subagent header")
	}

	// 2. X-Antigravity-Subagent: 1
	req2 := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	req2.Header.Set("X-Antigravity-Subagent", "1")
	if !DetectIsSubagent(req2, "sess-2", nil) {
		t.Errorf("expected isSubagent=true with X-Antigravity-Subagent header")
	}

	// 3. 无任何标记的主会话
	req3 := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	if DetectIsSubagent(req3, "sess-main-none", nil) {
		t.Errorf("expected isSubagent=false for normal request")
	}
}

func TestDetectIsSubagent_Body(t *testing.T) {
	// 1. body 中含 is_subagent: true
	body1 := []byte(`{"model":"gemini-3-flash","is_subagent":true,"messages":[]}`)
	if !DetectIsSubagent(nil, "sess-b1", body1) {
		t.Errorf("expected isSubagent=true from body is_subagent:true")
	}

	// 2. body 中含 subagent: true
	body2 := []byte(`{"model":"gemini-3-flash","subagent": true}`)
	if !DetectIsSubagent(nil, "sess-b2", body2) {
		t.Errorf("expected isSubagent=true from body subagent:true")
	}

	// 3. body 包含 Parent Agent 标记
	body3 := []byte(`{"messages":[{"role":"user","content":"Message from Parent Agent: do something"}]}`)
	if !DetectIsSubagent(nil, "sess-b3", body3) {
		t.Errorf("expected isSubagent=true from parent agent marker in body")
	}
}

func TestDetectClientSource_VsCodeAndAliases(t *testing.T) {
	// 显式 Header
	req1 := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	req1.Header.Set("X-Antigravity-Client", "VS Code")
	if src := DetectClientSource(req1); src != "VS Code" {
		t.Errorf("expected VS Code, got %s", src)
	}

	// UA 精准匹配 VS Code
	req2 := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	req2.Header.Set("User-Agent", "antigravity/vscode/1.0.0 (darwin; arm64)")
	if src := DetectClientSource(req2); src != "VS Code" {
		t.Errorf("expected VS Code from UA, got %s", src)
	}
}
