package session

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEstimateTextTokensMixedCJKAndASCII(t *testing.T) {
	cjkTok, cjkChars := EstimateTextTokens("一二三四五六七八九十")
	if cjkChars != 10 || cjkTok != 12 {
		t.Fatalf("pure CJK = (%d, %d), want (12, 10)", cjkTok, cjkChars)
	}

	asciiTok, asciiChars := EstimateTextTokens(strings.Repeat("a", 40))
	if asciiChars != 40 || asciiTok != 10 {
		t.Fatalf("pure ASCII = (%d, %d), want (10, 40)", asciiTok, asciiChars)
	}

	mixedTok, mixedChars := EstimateTextTokens("一二三四五六七八九十" + strings.Repeat("b", 40))
	if mixedChars != 50 || mixedTok != 22 {
		t.Fatalf("mixed = (%d, %d), want (22, 50)", mixedTok, mixedChars)
	}

	emptyTok, emptyChars := EstimateTextTokens("")
	if emptyTok != 0 || emptyChars != 0 {
		t.Fatalf("empty = (%d, %d), want (0, 0)", emptyTok, emptyChars)
	}
}

func TestAnalyzeSessionContextMissingAndInvalid(t *testing.T) {
	r := NewReader()
	tempDir := t.TempDir()

	// 1. 不存在的会话应优雅返回空指标
	res, err := r.AnalyzeSessionContext(context.Background(), "non-existent-session", tempDir)
	if err != nil {
		t.Fatalf("expected nil error for missing file, got: %v", err)
	}
	if res.TotalTokens != 0 || res.StepsCount != 0 || res.BudgetLimit != 200_000 || res.UsagePercent != 0 {
		t.Fatalf("unexpected missing result: %+v", res)
	}

	// 2. 空字符串会话 ID 也应返回空指标
	emptyRes, err := r.AnalyzeSessionContext(context.Background(), "", tempDir)
	if err != nil || emptyRes.TotalTokens != 0 || emptyRes.BudgetLimit != 200_000 {
		t.Fatalf("unexpected empty id result: %+v, err=%v", emptyRes, err)
	}

	// 3. 路径穿越拦截
	if _, err := r.AnalyzeSessionContext(context.Background(), "../escape", tempDir); err == nil {
		t.Fatalf("expected path traversal error, got nil")
	}

	// 4. 空文件应优雅返回零值
	logsDir := filepath.Join(tempDir, "brain", "empty-session", ".system_generated", "logs")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logsDir, "transcript.jsonl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	zeroRes, err := r.AnalyzeSessionContext(context.Background(), "empty-session", tempDir)
	if err != nil {
		t.Fatalf("expected nil error for empty file, got: %v", err)
	}
	if zeroRes.TotalTokens != 0 || zeroRes.StepsCount != 0 {
		t.Fatalf("unexpected zero file result: %+v", zeroRes)
	}
}

func TestAnalyzeSessionContextBreakdownAndBudgets(t *testing.T) {
	r := NewReader()
	baseDir := t.TempDir()
	appDir := filepath.Join(baseDir, "antigravity")
	convoID := "conv-breakdown-001"
	logsDir := filepath.Join(appDir, "brain", convoID, ".system_generated", "logs")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	userMsg := "请帮我检查下代码"                                           // 8 CJK => 10 tok
	thinkingMsg := strings.Repeat("t", 40)                          // 40 ASCII => 10 tok
	assistantMsg := strings.Repeat("a", 80)                         // 80 ASCII => 20 tok
	toolOutputMsg := "Created At: 2026\n" + strings.Repeat("o", 24) // 40 ASCII => 10 tok
	summaryMsg := "上下文检查点"                                          // 6 CJK => 7 tok

	toolCallsJSON := `[{"name":"read_file","args":{"Path":"main.go"}}]`
	expectedToolsTok, expectedToolsChars := EstimateTextTokens(toolCallsJSON + toolOutputMsg)

	lines := []string{
		fmt.Sprintf(`{"type":"SYSTEM_MESSAGE","source":"SYSTEM","content":%q}`, summaryMsg),
		fmt.Sprintf(`{"type":"USER_INPUT","source":"USER_EXPLICIT","content":%q,"media":[{"mime_type":"image/png","uri":"a.png"},{"mime_type":"image/jpeg","uri":"b.jpg"}]}`, userMsg),
		fmt.Sprintf(`{"type":"PLANNER_RESPONSE","source":"MODEL","model":"gemini-3-flash","thinking":%q,"tool_calls":%s,"content":%q,"input_tokens":1000,"cache_read_tokens":2000,"output_tokens":300}`, thinkingMsg, toolCallsJSON, assistantMsg),
		fmt.Sprintf(`{"type":"GENERIC","source":"MODEL","content":%q}`, toolOutputMsg),
	}
	if err := os.WriteFile(filepath.Join(logsDir, "transcript.jsonl"), []byte("\ufeff"+strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := r.AnalyzeSessionContext(context.Background(), convoID, appDir)
	if err != nil {
		t.Fatalf("r.AnalyzeSessionContext failed: %v", err)
	}

	if res.StepsCount != 1 {
		t.Fatalf("StepsCount = %d, want 1", res.StepsCount)
	}
	if res.AttachmentCount != 2 || res.AttachmentsTokens != 2*attachmentTokensImage {
		t.Fatalf("attachments = (%d, %d), want (2, %d)", res.AttachmentCount, res.AttachmentsTokens, 2*attachmentTokensImage)
	}
	if res.ModelID != "gemini-3-flash" || res.BudgetLimit != 1_000_000 {
		t.Fatalf("model/budget = (%q, %d), want (gemini-3-flash, 1000000)", res.ModelID, res.BudgetLimit)
	}
	if res.ReportedContextTokens != 3300 {
		t.Fatalf("ReportedContextTokens = %d, want 3300", res.ReportedContextTokens)
	}
	if res.UserTokens != 10 {
		t.Fatalf("UserTokens = %d, want 10", res.UserTokens)
	}
	if res.ThinkingTokens != 10 {
		t.Fatalf("ThinkingTokens = %d, want 10", res.ThinkingTokens)
	}
	if res.AssistantTokens != 20 {
		t.Fatalf("AssistantTokens = %d, want 20", res.AssistantTokens)
	}
	if res.ToolsTokens != expectedToolsTok {
		t.Fatalf("ToolsTokens = %d, want %d", res.ToolsTokens, expectedToolsTok)
	}
	if res.SummariesTokens != 7 {
		t.Fatalf("SummariesTokens = %d, want 7", res.SummariesTokens)
	}

	wantTotal := res.UserTokens + res.AssistantTokens + res.ThinkingTokens + res.ToolsTokens + res.SummariesTokens + res.AttachmentsTokens
	if res.TotalTokens != wantTotal {
		t.Fatalf("TotalTokens = %d, want %d", res.TotalTokens, wantTotal)
	}
	wantChars := int64(8+40+80+6) + expectedToolsChars
	if res.TotalChars != wantChars {
		t.Fatalf("TotalChars = %d, want %d", res.TotalChars, wantChars)
	}
	if res.RemainingTokens != res.BudgetLimit-res.TotalTokens {
		t.Fatalf("RemainingTokens = %d, want %d", res.RemainingTokens, res.BudgetLimit-res.TotalTokens)
	}

	hud := res.ToHUDContextMetrics()
	if hud == nil || hud.UsedTokens != res.TotalTokens || hud.AttachmentCount != 2 || hud.StepsCount != 1 {
		t.Fatalf("ToHUDContextMetrics mismatch: %+v", hud)
	}

	// 验证同级 antigravity-ide 目录自动兼容 + transcript_full.jsonl 回退
	ideConvo := "ide-session-002"
	ideLogs := filepath.Join(baseDir, "antigravity-ide", "brain", ideConvo, ".system_generated", "logs")
	if err := os.MkdirAll(ideLogs, 0o755); err != nil {
		t.Fatal(err)
	}
	ideContent := `{"type":"USER_INPUT","model":"claude-sonnet-4-6","content":"hello world!"}` + "\n"
	if err := os.WriteFile(filepath.Join(ideLogs, "transcript_full.jsonl"), []byte(ideContent), 0o600); err != nil {
		t.Fatal(err)
	}
	ideRes, err := r.AnalyzeSessionContext(context.Background(), ideConvo, appDir)
	if err != nil {
		t.Fatalf("r.AnalyzeSessionContext(IDE) failed: %v", err)
	}
	if ideRes.ModelID != "claude-sonnet-4-6" || ideRes.BudgetLimit != 200_000 || ideRes.StepsCount != 1 {
		t.Fatalf("unexpected IDE result: %+v", ideRes)
	}
	if DefaultModelContextBudget("claude-sonnet-4-6[1m]") != 1_000_000 {
		t.Fatalf("expected 1M budget for [1m] suffix")
	}
}

func TestAnalyzeSessionContextLongLinesAndMalformedJSON(t *testing.T) {
	r := NewReader()
	tempDir := t.TempDir()
	convoID := "long-line-session"
	logsDir := filepath.Join(tempDir, "brain", convoID, ".system_generated", "logs")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// 构造 256KB 超长单行（远超 bufio.Scanner 64KB 默认上限）+ 损坏 JSON 行 + 内联 Base64 图片行 + 后续正常行
	hugeText := strings.Repeat("x", 256*1024)
	hugeBase64 := "data:image/png;base64," + strings.Repeat("A", 128*1024)
	content := strings.Join([]string{
		fmt.Sprintf(`{"type":"USER_INPUT","content":%q}`, hugeText),
		`{"type":"USER_INPUT","content": broken json`,
		fmt.Sprintf(`{"type":"USER_INPUT","content":[{"type":"image_url","image_url":{"url":%q}},{"type":"text","text":%q}]}`, hugeBase64, hugeBase64),
		`{"type":"PLANNER_RESPONSE","content":[{"text":"done","image_url":null,"functionCall":null}]}`,
	}, "\n") + "\n"

	if err := os.WriteFile(filepath.Join(logsDir, "transcript.jsonl"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := r.AnalyzeSessionContext(context.Background(), convoID, tempDir)
	if err != nil {
		t.Fatalf("r.AnalyzeSessionContext failed on long lines: %v", err)
	}
	if res.StepsCount != 2 {
		t.Fatalf("StepsCount = %d, want 2 (broken line skipped, valid lines kept)", res.StepsCount)
	}
	wantUserTok := int64((256 * 1024) / 4)
	if res.UserTokens != wantUserTok {
		t.Fatalf("UserTokens = %d, want %d", res.UserTokens, wantUserTok)
	}
	if res.AttachmentCount != 2 || res.AttachmentsTokens != 2*attachmentTokensImage {
		t.Fatalf("inline base64 attachments = (%d, %d), want (2, %d)", res.AttachmentCount, res.AttachmentsTokens, 2*attachmentTokensImage)
	}
	if res.AssistantTokens != 1 {
		t.Fatalf("AssistantTokens = %d, want 1 (trailing line after huge lines)", res.AssistantTokens)
	}
}

func makeTestPNGDataURI(t *testing.T, w, h int) string {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode test png: %v", err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestAnalyzeTranscriptImageDimensionsAndTileCalculation(t *testing.T) {
	r := NewReader()
	smallURI := makeTestPNGDataURI(t, 300, 200)
	largeURI := makeTestPNGDataURI(t, 1600, 900) // ceil(1600/768)*ceil(900/768) = 3*2 = 6 tiles -> 6*258 = 1548

	localImgPath := filepath.Join(t.TempDir(), "shot.png")
	rawLarge, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(largeURI, "data:image/png;base64,"))
	if err != nil {
		t.Fatalf("decode large png: %v", err)
	}
	if err := os.WriteFile(localImgPath, rawLarge, 0o600); err != nil {
		t.Fatalf("write local img: %v", err)
	}

	transcriptPath := filepath.Join(t.TempDir(), "transcript.jsonl")
	lines := []string{
		fmt.Sprintf(`{"type":"USER_INPUT","content":[{"type":"image_url","image_url":{"url":%q}},{"type":"image_url","image_url":{"url":%q}}],"media":[{"mime_type":"image/png","uri":%q}]}`, smallURI, largeURI, localImgPath),
	}
	if err := os.WriteFile(transcriptPath, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	res, err := r.AnalyzeTranscriptFile(context.Background(), "conv-img-tiles", transcriptPath)
	if err != nil {
		t.Fatalf("r.AnalyzeTranscriptFile: %v", err)
	}
	wantTokens := int64(258 + 1548 + 1548)
	if res.AttachmentCount != 3 || res.AttachmentsTokens != wantTokens {
		t.Fatalf("AttachmentCount=%d Tokens=%d, want (3, %d)", res.AttachmentCount, res.AttachmentsTokens, wantTokens)
	}

	// 验证 WebP VP8X 头部位运算优先级（奇数低字节 + 多字节位移）
	webp := make([]byte, 30)
	copy(webp[0:4], "RIFF")
	copy(webp[8:12], "WEBP")
	copy(webp[12:16], "VP8X")
	// 1201 x 901 -> width-1 = 1200 (0x04b0), height-1 = 900 (0x0384)
	webp[24], webp[25], webp[26] = 0xb0, 0x04, 0x00
	webp[27], webp[28], webp[29] = 0x84, 0x03, 0x00
	w, h, ok := parseWebPDimensions(webp)
	if !ok || w != 1201 || h != 901 {
		t.Fatalf("parseWebPDimensions = (%d, %d, %v), want (1201, 901, true)", w, h, ok)
	}
}

func TestAnalyzeTranscriptFileIncrementalAppendAndTruncate(t *testing.T) {
	r := NewReader()
	transcriptPath := filepath.Join(t.TempDir(), "incremental.jsonl")
	line1 := fmt.Sprintf(`{"type":"USER_INPUT","content":%q}`+"\n", strings.Repeat("a", 40))
	if err := os.WriteFile(transcriptPath, []byte(line1), 0o600); err != nil {
		t.Fatal(err)
	}

	r1, err := r.AnalyzeTranscriptFile(context.Background(), "conv-inc", transcriptPath)
	if err != nil {
		t.Fatalf("first analyze: %v", err)
	}
	if r1.StepsCount != 1 || r1.UserTokens != 10 {
		t.Fatalf("first analyze = (steps=%d, user=%d), want (1, 10)", r1.StepsCount, r1.UserTokens)
	}

	// 追加一条不含换行符的末行，再补齐换行符与新行，确认半行不会被重复累计
	line2 := fmt.Sprintf(`{"type":"PLANNER_RESPONSE","content":%q}`, strings.Repeat("b", 80))
	f, err := os.OpenFile(transcriptPath, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(line2); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()

	r2, err := r.AnalyzeTranscriptFile(context.Background(), "conv-inc", transcriptPath)
	if err != nil {
		t.Fatalf("partial tail analyze: %v", err)
	}
	if r2.StepsCount != 1 || r2.UserTokens != 10 || r2.AssistantTokens != 20 {
		t.Fatalf("partial tail = (steps=%d, user=%d, asst=%d), want (1, 10, 20)", r2.StepsCount, r2.UserTokens, r2.AssistantTokens)
	}

	line3 := "\n" + fmt.Sprintf(`{"type":"USER_INPUT","content":%q}`+"\n", strings.Repeat("c", 40))
	f, err = os.OpenFile(transcriptPath, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(line3); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()

	r3, err := r.AnalyzeTranscriptFile(context.Background(), "conv-inc", transcriptPath)
	if err != nil {
		t.Fatalf("continued append analyze: %v", err)
	}
	if r3.StepsCount != 2 || r3.UserTokens != 20 || r3.AssistantTokens != 20 {
		t.Fatalf("continued append = (steps=%d, user=%d, asst=%d), want (2, 20, 20)", r3.StepsCount, r3.UserTokens, r3.AssistantTokens)
	}

	// 截断覆写必须自动回退全量重读
	rewritten := fmt.Sprintf(`{"type":"USER_INPUT","content":%q}`+"\n", strings.Repeat("d", 20))
	if err := os.WriteFile(transcriptPath, []byte(rewritten), 0o600); err != nil {
		t.Fatal(err)
	}
	r4, err := r.AnalyzeTranscriptFile(context.Background(), "conv-inc", transcriptPath)
	if err != nil {
		t.Fatalf("truncate analyze: %v", err)
	}
	if r4.StepsCount != 1 || r4.UserTokens != 5 || r4.AssistantTokens != 0 {
		t.Fatalf("after truncate = (steps=%d, user=%d, asst=%d), want (1, 5, 0)", r4.StepsCount, r4.UserTokens, r4.AssistantTokens)
	}
}
