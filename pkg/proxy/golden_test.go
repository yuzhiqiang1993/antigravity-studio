package proxy_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
)

// Golden 快照回归：直接复用 CMP `proxy/src/test/resources/golden/*.golden` 基线，
// 用与 CMP GoldenSnapshotTest 相同的输入序列驱动 Go 编码器，逐帧语义比对。
//
// 说明：Kotlin 侧按字段声明顺序序列化，Go map 序列化按键名字典序，
// 因此这里做「归一化 + 语义等价」比对（ID / 时间戳归一后 JSON 等价），
// 而不是逐字节比对；帧数量与事件顺序仍严格一致。

var (
	goldenUUIDRe      = regexp.MustCompile(`\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b`)
	goldenChatCmplRe  = regexp.MustCompile(`chatcmpl-[a-zA-Z0-9]+`)
	goldenMsgIDRe     = regexp.MustCompile(`msg_[a-zA-Z0-9]+`)
	goldenRespIDRe    = regexp.MustCompile(`resp_[a-zA-Z0-9]+`)
	goldenCallIDRe    = regexp.MustCompile(`\bcall_[a-zA-Z0-9_]+`)
	goldenTooluIDRe   = regexp.MustCompile(`toolu_[a-zA-Z0-9]+`)
	goldenCreatedRe   = regexp.MustCompile(`"created":\s*\d+`)
	goldenTsRe        = regexp.MustCompile(`"timestamp":\s*\d+`)
	goldenCreatedAtRe = regexp.MustCompile(`"created_at":\s*\d+`)
)

// goldenNormalize 对齐 CMP GoldenSnapshotHelper.normalize。
func goldenNormalize(input string) string {
	input = strings.ReplaceAll(input, "\r\n", "\n")
	input = goldenUUIDRe.ReplaceAllString(input, "<UUID>")
	input = goldenChatCmplRe.ReplaceAllString(input, "chatcmpl-<ID>")
	input = goldenMsgIDRe.ReplaceAllString(input, "msg_<ID>")
	input = goldenRespIDRe.ReplaceAllString(input, "resp_<ID>")
	input = goldenCallIDRe.ReplaceAllString(input, "call_<ID>")
	input = goldenTooluIDRe.ReplaceAllString(input, "toolu_<ID>")
	input = goldenCreatedRe.ReplaceAllString(input, `"created": <TIMESTAMP>`)
	input = goldenTsRe.ReplaceAllString(input, `"timestamp": <TIMESTAMP>`)
	input = goldenCreatedAtRe.ReplaceAllString(input, `"created_at": <TIMESTAMP>`)

	lines := strings.Split(input, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

func goldenRead(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "golden", name))
	if err != nil {
		t.Fatalf("读取 golden 失败 [%s]: %v", name, err)
	}
	return goldenNormalize(string(data))
}

func goldenParseJSON(t *testing.T, raw string) any {
	t.Helper()
	// 归一化占位符不是合法 JSON 字面量，比较前替换为确定性占位值
	raw = strings.ReplaceAll(raw, "<TIMESTAMP>", "0")
	raw = strings.ReplaceAll(raw, "<UUID>", "00000000-0000-0000-0000-000000000000")
	raw = strings.ReplaceAll(raw, "chatcmpl-<ID>", "chatcmpl-X")
	raw = strings.ReplaceAll(raw, "msg_<ID>", "msg-X")
	raw = strings.ReplaceAll(raw, "resp_<ID>", "resp-X")
	raw = strings.ReplaceAll(raw, "toolu_<ID>", "toolu-X")
	raw = strings.ReplaceAll(raw, "call_<ID>", "call-X")
	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		t.Fatalf("归一化后不是合法 JSON: %v\n%s", err, raw)
	}
	return value
}

// goldenAssertFrames 流式快照：帧数量、事件名与 data 负载语义逐帧比对。
func goldenAssertFrames(t *testing.T, name string, frames []string) {
	t.Helper()
	actual := goldenNormalize(strings.Join(frames, ""))
	expected := goldenRead(t, name)

	if os.Getenv("UPDATE_GOLDEN") == "1" {
		_ = os.WriteFile(filepath.Join("testdata", "golden", name), []byte(actual+"\n"), 0o644)
		return
	}

	actualBlocks := splitSSEFrames(actual)
	expectedBlocks := splitSSEFrames(expected)
	if len(actualBlocks) != len(expectedBlocks) {
		t.Fatalf("%s: 帧数量不一致 actual=%d expected=%d\n--- actual ---\n%s\n--- expected ---\n%s",
			name, len(actualBlocks), len(expectedBlocks), actual, expected)
	}
	for i := range actualBlocks {
		actualEvent, actualData := sseEventAndData(actualBlocks[i])
		expectedEvent, expectedData := sseEventAndData(expectedBlocks[i])
		if actualEvent != expectedEvent {
			t.Errorf("%s 第 %d 帧 event 不一致: %q vs %q", name, i, actualEvent, expectedEvent)
			continue
		}
		if actualEvent == "" && !strings.HasPrefix(actualData, "{") {
			// 纯文本帧（如 data: [DONE]）直接比对
			if actualData != expectedData {
				t.Errorf("%s 第 %d 帧文本不一致: %q vs %q", name, i, actualData, expectedData)
			}
			continue
		}
		if !reflect.DeepEqual(
			goldenParseJSON(t, expectedData),
			goldenParseJSON(t, actualData),
		) {
			t.Errorf("%s 第 %d 帧语义不一致:\n--- actual ---\n%s\n--- expected ---\n%s",
				name, i, actualData, expectedData)
		}
	}
}

// goldenAssertJSON 非流式快照：归一化后语义比对。
func goldenAssertJSON(t *testing.T, name, content string) {
	t.Helper()
	actual := goldenNormalize(content)
	expected := goldenRead(t, name)
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		_ = os.WriteFile(filepath.Join("testdata", "golden", name), []byte(actual+"\n"), 0o644)
		return
	}
	if !reflect.DeepEqual(goldenParseJSON(t, expected), goldenParseJSON(t, actual)) {
		t.Errorf("%s 语义不一致:\n--- actual ---\n%s\n--- expected ---\n%s", name, actual, expected)
	}
}

func splitSSEFrames(content string) []string {
	var blocks []string
	for _, block := range strings.Split(content, "\n\n") {
		if strings.TrimSpace(block) != "" {
			blocks = append(blocks, block)
		}
	}
	return blocks
}

func sseEventAndData(block string) (event, data string) {
	for _, line := range strings.Split(block, "\n") {
		switch {
		case strings.HasPrefix(line, "event: "):
			event = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			data = strings.TrimPrefix(line, "data: ")
		case line == "data: [DONE]":
			data = "[DONE]"
		}
	}
	return event, data
}

// ---------------------------------------------------------------------------
// 与 CMP GoldenSnapshotTest 相同的输入序列
// ---------------------------------------------------------------------------

func goldenTextChunks() []proxy.NeutralChunk {
	in, out, total := int64(12), int64(6), int64(18)
	return []proxy.NeutralChunk{
		{Kind: proxy.NeutralChunkMetadata, ModelID: "test-model"},
		{Kind: proxy.NeutralChunkText, Text: "Hello "},
		{Kind: proxy.NeutralChunkText, Text: "world!"},
		{Kind: proxy.NeutralChunkCompleted,
			FinishReason: strPtr("STOP"),
			Usage:        &proxy.NeutralUsage{InputTokens: &in, OutputTokens: &out, TotalTokens: &total}},
	}
}

func goldenToolChunks() []proxy.NeutralChunk {
	in, out, total := int64(20), int64(15), int64(35)
	return []proxy.NeutralChunk{
		{Kind: proxy.NeutralChunkMetadata, ModelID: "test-model"},
		{Kind: proxy.NeutralChunkToolCall, ToolIndex: 0, ToolID: "call_abc123", ToolName: "calc_sum", ArgsText: `{"a": 1, `},
		{Kind: proxy.NeutralChunkToolCall, ToolIndex: 0, ToolID: "call_abc123", ToolName: "calc_sum", ArgsText: `"b": 2}`, IsComplete: true},
		{Kind: proxy.NeutralChunkCompleted,
			FinishReason: strPtr("TOOL_CALL"),
			Usage:        &proxy.NeutralUsage{InputTokens: &in, OutputTokens: &out, TotalTokens: &total}},
	}
}

func goldenNamespaceToolChunks() []proxy.NeutralChunk {
	in, out, total := int64(30), int64(10), int64(40)
	return []proxy.NeutralChunk{
		{Kind: proxy.NeutralChunkMetadata, ModelID: "test-model"},
		{Kind: proxy.NeutralChunkToolCall, ToolIndex: 0, ToolID: "call_ns_456", ToolName: "github__search_code", ArgsText: `{"q": "antigravity"}`, IsComplete: true},
		{Kind: proxy.NeutralChunkCompleted,
			FinishReason: strPtr("TOOL_CALL"),
			Usage:        &proxy.NeutralUsage{InputTokens: &in, OutputTokens: &out, TotalTokens: &total}},
	}
}

func runGoldenStream(t *testing.T, name string, encoder proxy.NeutralEncoder, chunks []proxy.NeutralChunk) {
	t.Helper()
	frames := make([]string, 0, 8)
	for _, chunk := range chunks {
		frames = append(frames, encoder.Encode(chunk)...)
	}
	frames = append(frames, encoder.Finish()...)
	goldenAssertFrames(t, name, frames)
}

func runGoldenNonStream(t *testing.T, name string, downstream proxy.DownstreamProtocol, modelID string, chunks []proxy.NeutralChunk) {
	t.Helper()
	payload, _, err := proxy.EncodeNeutralNonStream(chunks, downstream, false, modelID)
	if err != nil {
		t.Fatalf("非流式编码失败: %v", err)
	}
	goldenAssertJSON(t, name, string(payload))
}

// --- OpenAI Chat ---

func TestGoldenOpenAIChatStream(t *testing.T) {
	runGoldenStream(t, "openai_chat_stream.golden", proxy.NewOpenAIStreamEncoder("gpt-4o"), goldenTextChunks())
}

func TestGoldenOpenAIChatStreamTool(t *testing.T) {
	runGoldenStream(t, "openai_chat_tool_stream.golden", proxy.NewOpenAIStreamEncoder("gpt-4o"), goldenToolChunks())
}

func TestGoldenOpenAIChatNonStream(t *testing.T) {
	runGoldenNonStream(t, "openai_chat_non_stream.golden", proxy.DownstreamOpenAIChat, "gpt-4o", goldenTextChunks())
}

func TestGoldenOpenAIChatNonStreamTool(t *testing.T) {
	runGoldenNonStream(t, "openai_chat_tool_non_stream.golden", proxy.DownstreamOpenAIChat, "gpt-4o", goldenToolChunks())
}

// --- Anthropic Messages ---

func TestGoldenClaudeMessagesStream(t *testing.T) {
	runGoldenStream(t, "claude_messages_stream.golden", proxy.NewAnthropicStreamEncoder("claude-3-5-sonnet"), goldenTextChunks())
}

func TestGoldenClaudeMessagesStreamTool(t *testing.T) {
	runGoldenStream(t, "claude_messages_tool_stream.golden", proxy.NewAnthropicStreamEncoder("claude-3-5-sonnet"), goldenToolChunks())
}

func TestGoldenClaudeMessagesNonStream(t *testing.T) {
	runGoldenNonStream(t, "claude_messages_non_stream.golden", proxy.DownstreamAnthropic, "claude-3-5-sonnet", goldenTextChunks())
}

func TestGoldenClaudeMessagesNonStreamTool(t *testing.T) {
	runGoldenNonStream(t, "claude_messages_tool_non_stream.golden", proxy.DownstreamAnthropic, "claude-3-5-sonnet", goldenToolChunks())
}

// --- Gemini ---

func TestGoldenGeminiStream(t *testing.T) {
	runGoldenStream(t, "gemini_stream.golden", proxy.NewGeminiStreamEncoder(false), goldenTextChunks())
}

func TestGoldenGeminiStreamTool(t *testing.T) {
	runGoldenStream(t, "gemini_tool_stream.golden", proxy.NewGeminiStreamEncoder(false), goldenToolChunks())
}

func TestGoldenGeminiNonStream(t *testing.T) {
	runGoldenNonStream(t, "gemini_non_stream.golden", proxy.DownstreamGemini, "gemini-2.5-pro", goldenTextChunks())
}

func TestGoldenGeminiNonStreamTool(t *testing.T) {
	runGoldenNonStream(t, "gemini_tool_non_stream.golden", proxy.DownstreamGemini, "gemini-2.5-pro", goldenToolChunks())
}

// --- OpenAI Responses ---

func TestGoldenOpenAIResponsesStream(t *testing.T) {
	runGoldenStream(t, "openai_responses_stream.golden", proxy.NewResponsesStreamEncoder("gpt-4o"), goldenTextChunks())
}

func TestGoldenOpenAIResponsesStreamNamespaceTool(t *testing.T) {
	runGoldenStream(t, "openai_responses_namespace_tool_stream.golden", proxy.NewResponsesStreamEncoder("gpt-4o"), goldenNamespaceToolChunks())
}

func TestGoldenOpenAIResponsesNonStream(t *testing.T) {
	runGoldenNonStream(t, "openai_responses_non_stream.golden", proxy.DownstreamOpenAIResponses, "gpt-4o", goldenTextChunks())
}

func TestGoldenOpenAIResponsesNonStreamNamespaceTool(t *testing.T) {
	runGoldenNonStream(t, "openai_responses_namespace_tool_non_stream.golden", proxy.DownstreamOpenAIResponses, "gpt-4o", goldenNamespaceToolChunks())
}

// --- 请求解析：Responses 命名空间工具扁平化 ---

func TestGoldenResponsesRequestParseNamespaceFlattening(t *testing.T) {
	requestJSON := []byte(`{
		"model": "gpt-4o",
		"messages": [{"role": "user", "content": "Search for code"}],
		"tools": [{
			"type": "namespace",
			"namespace": "github",
			"tools": [{
				"type": "function",
				"name": "search_code",
				"description": "Search code on GitHub",
				"parameters": {"type": "object", "properties": {"q": {"type": "string"}}, "required": ["q"]}
			}]
		}]
	}`)

	diag := model.NewDiagnosticCollector()
	parsed, err := proxy.ParseInboundRequestWithDiagnostics(requestJSON, false, diag)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(parsed.Tools) != 1 {
		t.Fatalf("tools = %d, want 1", len(parsed.Tools))
	}
	tool := parsed.Tools[0]
	if tool.Name != "github__search_code" || tool.Namespace != "github" {
		t.Errorf("扁平化结果错误: %+v", tool)
	}
	found := false
	for _, item := range diag.GetAll() {
		if item.Code == model.DiagnosticResponsesNamespaceFlattened {
			found = true
		}
	}
	if !found {
		t.Errorf("缺少 RESPONSES_NAMESPACE_FLATTENED 诊断: %+v", diag.GetAll())
	}
}

// --- 诊断头：非 ASCII 必须 \u 转义（保证 HTTP 头纯可打印 ASCII） ---

func TestGoldenDiagnosticsHeaderAsciiEscaping(t *testing.T) {
	diagnostics := []model.ConversionDiagnostic{{
		Code:           model.DiagnosticGeminiBudgetClamped,
		Message:        "Gemini 模型思考预算钳位",
		Severity:       model.DiagnosticSeverityWarning,
		TargetProtocol: protoPtr(model.ProtocolGeminiGenerateContent),
	}}
	header := model.EncodeDiagnosticsHeader(diagnostics)
	for _, ch := range header {
		if ch < 32 || ch > 126 {
			t.Fatalf("诊断头必须为纯可打印 ASCII，实际含 %q", ch)
		}
	}
	if !strings.Contains(header, "GEMINI_BUDGET_CLAMPED") {
		t.Errorf("诊断头缺少编码: %s", header)
	}
	if !strings.Contains(header, "\\u") {
		t.Errorf("诊断头缺少 \\u 转义: %s", header)
	}
}

func protoPtr(p model.ProviderProtocol) *model.ProviderProtocol { return &p }
