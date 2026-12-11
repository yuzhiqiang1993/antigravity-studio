package codec

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestAdaptersOmitOrphanToolChoiceNoneAndFixResponses(t *testing.T) {
	// 1. Chat & Anthropic 在构建后 tools 为空时不写入孤立 tool_choice。
	orphanReq := &NeutralRequest{
		TargetModelID: "test-model",
		Messages:      []NeutralMessage{{Role: NeutralRoleUser, Contents: []NeutralContent{{Kind: NeutralContentText, Text: "hi"}}}},
		Tools:         []NeutralToolDefinition{{Name: "web_search", Kind: NeutralToolHostedWebSearch}},
		ToolChoice:    &NeutralToolChoice{Mode: NeutralToolChoiceNone},
	}
	for name, build := range map[string]func(*NeutralRequest, *ResolvedExecution, *model.DiagnosticCollector) ([]byte, error){
		"openai_chat": BuildOpenAIChatRequestBody,
		"anthropic":   BuildAnthropicRequestBody,
	} {
		raw, err := build(orphanReq, nil, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatal(err)
		}
		if _, hasChoice := body["tool_choice"]; hasChoice {
			t.Fatalf("%s emitted orphan tool_choice without tools: %s", name, raw)
		}
	}

	// 2. Responses OfficialOpenAI allowed_tools 必须与 req.Tools 求交集，且 encodeResponsesMessage 跳过残留 system 并将 PrefixItems 置于 content 之前。
	replay := &ResponsesReasoningBundle{
		CallID: "call_1", ToolName: "tool_a", CanonicalArgs: `{"x":1}`,
		PrefixItems: []map[string]any{{"type": "reasoning", "encrypted_content": "enc_1"}},
	}
	respReq := &NeutralRequest{
		TargetModelID:  "gpt-5.4",
		OfficialOpenAI: true,
		Tools: []NeutralToolDefinition{
			{Name: "tool_a", Kind: NeutralToolFunction},
			{Name: "tool_b", Kind: NeutralToolFunction},
		},
		ToolChoice: &NeutralToolChoice{Mode: NeutralToolChoiceRequired, AllowedNames: []string{"tool_a", "undeclared_tool"}},
		Messages: []NeutralMessage{
			{Role: NeutralRoleSystem, Contents: []NeutralContent{{Kind: NeutralContentText, Text: "stray system"}}},
			{Role: NeutralRoleUser, Contents: []NeutralContent{{Kind: NeutralContentText, Text: "go"}}},
			{Role: NeutralRoleAssistant, Contents: []NeutralContent{
				{Kind: NeutralContentText, Text: "calling tool"},
				{Kind: NeutralContentToolCall, ToolCallID: "call_1", ToolName: "tool_a", Arguments: `{"x":1}`, responsesReplay: replay},
			}},
		},
	}
	raw, err := BuildOpenAIResponsesRequestBody(respReq, nil, nil)
	if err != nil {
		t.Fatalf("BuildOpenAIResponsesRequestBody: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	tc := body["tool_choice"].(map[string]any)
	tcTools := tc["tools"].([]any)
	if len(tcTools) != 1 || tcTools[0].(map[string]any)["name"] != "tool_a" {
		t.Fatalf("allowed_tools = %+v, want only [tool_a]", tcTools)
	}
	input := body["input"].([]any)
	if len(input) != 4 {
		t.Fatalf("expected 4 input items (stray system skipped), got %d: %s", len(input), raw)
	}
	if input[0].(map[string]any)["role"] != "user" ||
		input[1].(map[string]any)["type"] != "reasoning" ||
		input[2].(map[string]any)["role"] != "assistant" ||
		input[3].(map[string]any)["type"] != "function_call" {
		t.Fatalf("unexpected input ordering: %s", raw)
	}
}

func TestAnthropicAndGeminiDecodeAndSafeResponseID(t *testing.T) {
	// 1. Anthropic content_block_start type=text 提取非空初始文本。
	anth := NewAnthropicStreamDecoder()
	chunks, err := anth.Decode([]byte(`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"initial "}}`))
	if err != nil || len(chunks) != 1 || chunks[0].Kind != NeutralChunkText || chunks[0].Text != "initial " {
		t.Fatalf("Anthropic content_block_start text = %+v, err=%v", chunks, err)
	}

	// 2. Gemini 解码提取 responseId；编码与非流式聚合透传合法 ID、拦截非法 ID。
	gemChunks, err := DecodeGeminiChunk([]byte(`{"responseId":"resp_gem_1","modelVersion":"gemini-2.5-pro","candidates":[{"content":{"parts":[{"text":"ok"}]}}]}`))
	if err != nil || len(gemChunks) < 1 || gemChunks[0].Kind != NeutralChunkMetadata || gemChunks[0].ResponseID != "resp_gem_1" {
		t.Fatalf("DecodeGeminiChunk metadata = %+v, err=%v", gemChunks, err)
	}

	enc := NewGeminiStreamEncoder(false)
	enc.Encode(NeutralChunk{Kind: NeutralChunkMetadata, ResponseID: "bad\nid"})
	enc.Encode(NeutralChunk{Kind: NeutralChunkMetadata, ResponseID: strings.Repeat("a", 257)})
	frames := enc.Finish()
	if strings.Contains(strings.Join(frames, ""), `"responseId"`) {
		t.Fatalf("invalid responseId leaked into Gemini stream: %v", frames)
	}

	badRes, err := EncodeNeutralNonStreamRaw([]NeutralChunk{
		{Kind: NeutralChunkMetadata, ResponseID: "has space"},
		{Kind: NeutralChunkText, Text: "hi"},
	}, DownstreamGemini, false, "m")
	if err != nil || strings.Contains(string(badRes.Payload), `"responseId"`) {
		t.Fatalf("invalid responseId leaked into Gemini non-stream: %s, err=%v", badRes.Payload, err)
	}

	goodRes, err := EncodeNeutralNonStreamRaw([]NeutralChunk{
		{Kind: NeutralChunkMetadata, ResponseID: "resp_safe-123"},
		{Kind: NeutralChunkText, Text: "hi"},
	}, DownstreamGemini, false, "m")
	if err != nil || !strings.Contains(string(goodRes.Payload), `"responseId":"resp_safe-123"`) {
		t.Fatalf("valid responseId missing in Gemini non-stream: %s, err=%v", goodRes.Payload, err)
	}
}

func TestGeminiInlineTextAttachmentDecoding(t *testing.T) {
	// 1. 兼容无 padding / URL-safe / 含空白 base64 与扩展 MIME。
	urlSafeNoPad := base64.RawURLEncoding.EncodeToString([]byte("key: <?>>\n"))
	withSpaces := urlSafeNoPad[:4] + "\n " + urlSafeNoPad[4:]
	part, err := parseGeminiInlineData(map[string]any{
		"mimeType": "application/x-yaml",
		"data":     withSpaces,
	}, nil, "contents[0].parts[0]")
	if err != nil || part.Kind != NeutralContentText || !strings.Contains(part.Text, "key: <?>>") {
		t.Fatalf("parseGeminiInlineData(yaml/url-safe/no-pad) = %+v, err=%v", part, err)
	}
	for _, mimeType := range []string{
		"application/problem+json", "application/atom+xml", "application/yaml",
		"application/toml", "application/typescript", "application/x-sh",
	} {
		if !isTextInlineMime(mimeType) {
			t.Fatalf("expected %q to be treated as text inline mime", mimeType)
		}
	}

	// 2. 超过 2 MiB 解码上限拒绝。
	oversized := base64.StdEncoding.EncodeToString(make([]byte, maxGeminiTextInlineBytes+1))
	if _, err := parseGeminiInlineData(map[string]any{"mimeType": "text/plain", "data": oversized}, nil, "p"); err == nil {
		t.Fatal("expected oversized text inline attachment error")
	}

	// 3. utf16 / utf32 / utf32le / utf32be 字符集别名。
	utf16BE := []byte{0x00, 'A', 0x00, 'B'}
	if got, warn := decodeTextAttachmentBytes(utf16BE, "utf16"); got != "AB" || warn != "" {
		t.Fatalf("utf16 = %q warn=%q", got, warn)
	}
	utf32LE := make([]byte, 8)
	binary.LittleEndian.PutUint32(utf32LE[0:4], 'H')
	binary.LittleEndian.PutUint32(utf32LE[4:8], 'i')
	if got, warn := decodeTextAttachmentBytes(utf32LE, "utf32le"); got != "Hi" || warn != "" {
		t.Fatalf("utf32le = %q warn=%q", got, warn)
	}
	utf32BE := make([]byte, 8)
	binary.BigEndian.PutUint32(utf32BE[0:4], 'O')
	binary.BigEndian.PutUint32(utf32BE[4:8], 'K')
	for _, cs := range []string{"utf32", "utf32be"} {
		if got, warn := decodeTextAttachmentBytes(utf32BE, cs); got != "OK" || warn != "" {
			t.Fatalf("%s = %q warn=%q", cs, got, warn)
		}
	}
}

func TestInboundToolChoiceParsing(t *testing.T) {
	for _, tc := range []struct {
		name     string
		proto    DownstreamProtocol
		body     string
		wantMode NeutralToolChoiceMode
		wantTool string
		wantList []string
	}{
		{"chat none", DownstreamOpenAIChat, `{"messages":[{"role":"user","content":"hi"}],"tool_choice":"none"}`, NeutralToolChoiceNone, "", nil},
		{"chat specific", DownstreamOpenAIChat, `{"messages":[{"role":"user","content":"hi"}],"tool_choice":{"type":"function","function":{"name":"lookup"}}}`, NeutralToolChoiceTool, "lookup", nil},
		{"chat allowed_tools", DownstreamOpenAIChat, `{"messages":[{"role":"user","content":"hi"}],"tool_choice":{"type":"allowed_tools","allowed_tools":{"mode":"required","tools":[{"type":"function","function":{"name":"a"}},{"type":"function","function":{"name":"b"}}]}}}`, NeutralToolChoiceRequired, "", []string{"a", "b"}},
		{"responses required", DownstreamOpenAIResponses, `{"input":"hi","tool_choice":"required"}`, NeutralToolChoiceRequired, "", nil},
		{"responses function", DownstreamOpenAIResponses, `{"input":"hi","tool_choice":{"type":"function","name":"search"}}`, NeutralToolChoiceTool, "search", nil},
		{"responses allowed_tools", DownstreamOpenAIResponses, `{"input":"hi","tool_choice":{"type":"allowed_tools","mode":"auto","tools":[{"type":"function","name":"x"}]}}`, NeutralToolChoiceAuto, "", []string{"x"}},
		{"anthropic any", DownstreamAnthropic, `{"messages":[{"role":"user","content":"hi"}],"tool_choice":{"type":"any"}}`, NeutralToolChoiceRequired, "", nil},
		{"anthropic tool", DownstreamAnthropic, `{"messages":[{"role":"user","content":"hi"}],"tool_choice":{"type":"tool","name":"calc"}}`, NeutralToolChoiceTool, "calc", nil},
		{"anthropic none", DownstreamAnthropic, `{"messages":[{"role":"user","content":"hi"}],"tool_choice":{"type":"none"}}`, NeutralToolChoiceNone, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := ParseInboundRequestWithDiagnostics([]byte(tc.body), false, nil, tc.proto)
			if err != nil {
				t.Fatalf("ParseInboundRequestWithDiagnostics: %v", err)
			}
			if req.ToolChoice == nil || req.ToolChoice.Mode != tc.wantMode || req.ToolChoice.ToolName != tc.wantTool ||
				strings.Join(req.ToolChoice.AllowedNames, ",") != strings.Join(tc.wantList, ",") {
				t.Fatalf("ToolChoice = %+v, want mode=%q tool=%q allowed=%v", req.ToolChoice, tc.wantMode, tc.wantTool, tc.wantList)
			}
		})
	}
}
