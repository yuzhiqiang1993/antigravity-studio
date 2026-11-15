package session

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const (
	// 混合启发式 Token 系数：CJK 约 1.2 tok/字，非 CJK 约 0.25 tok/char
	cjkTokenWeight    = 1.2
	nonCJKTokenWeight = 0.25

	// 附件媒体基础 Token 占位估算（按 Gemini 标准分片基线）
	attachmentTokensImage    int64 = 258
	attachmentTokensAudio    int64 = 512
	attachmentTokensVideo    int64 = 1024
	attachmentTokensDocument int64 = 512
	imageTileEdgePx                = 768
	imageSmallThresholdPx          = 384
	maxImageTilesPerFile           = 64
	maxImageHeaderReadBytes        = 64 * 1024

	// 流式解析缓冲区与单行容错上限（远超 bufio.Scanner 的 64KB 限制）
	transcriptReaderBufSize = 64 * 1024
	maxTranscriptLineBytes  = 64 * 1024 * 1024
)

type transcriptBuckets struct {
	user        tokenBucket
	assistant   tokenBucket
	thinking    tokenBucket
	tools       tokenBucket
	summaries   tokenBucket
	attachments attachmentTotals
}

func parseTranscriptStream(ctx context.Context, r io.Reader, res *ContextBreakdownResult) (transcriptBuckets, error) {
	var (
		buckets      transcriptBuckets
		sawToolCalls bool
	)
	reader := bufio.NewReaderSize(r, transcriptReaderBufSize)
	for lineIdx := 0; ; lineIdx++ {
		if err := ctx.Err(); err != nil {
			return buckets, err
		}
		rawLine, oversized, readErr := readJSONLLine(reader, maxTranscriptLineBytes)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return buckets, fmt.Errorf("流式读取会话转录第 %d 行失败: %w", lineIdx+1, readErr)
		}
		if !oversized {
			trimmed := bytes.TrimSpace(rawLine)
			if lineIdx == 0 {
				trimmed = bytes.TrimSpace(bytes.TrimPrefix(trimmed, []byte("\xef\xbb\xbf")))
			}
			if len(trimmed) > 0 && trimmed[0] == '{' {
				sawToolCalls = parseTranscriptEventLine(trimmed, res, &buckets, sawToolCalls)
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
	}
	return buckets, nil
}

type tokenBucket struct {
	cjkChars    int64
	nonCJKChars int64
}

func (b *tokenBucket) addText(text string) {
	for _, r := range text {
		if isCJKRune(r) {
			b.cjkChars++
		} else {
			b.nonCJKChars++
		}
	}
}

func (b *tokenBucket) addRawJSON(raw json.RawMessage) {
	if trimmed, ok := isMeaningfulJSON(raw); ok {
		b.addText(string(trimmed))
	}
}

func (b *tokenBucket) totalChars() int64 { return b.cjkChars + b.nonCJKChars }

func (b *tokenBucket) tokens() int64 {
	if b.cjkChars == 0 && b.nonCJKChars == 0 {
		return 0
	}
	est := int64(math.Round(float64(b.cjkChars)*cjkTokenWeight + float64(b.nonCJKChars)*nonCJKTokenWeight))
	if est <= 0 {
		return 1
	}
	return est
}

func isCJKRune(r rune) bool {
	if r < 0x2E80 {
		return false
	}
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) ||
		(r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF)
}

type attachmentTotals struct {
	count  int
	tokens int64
}

func (a *attachmentTotals) addByMime(mime string) {
	a.count++
	lower := strings.ToLower(strings.TrimSpace(mime))
	switch {
	case strings.HasPrefix(lower, "video/"):
		a.tokens += attachmentTokensVideo
	case strings.HasPrefix(lower, "audio/"):
		a.tokens += attachmentTokensAudio
	case strings.Contains(lower, "pdf"):
		a.tokens += attachmentTokensDocument
	default:
		a.tokens += attachmentTokensImage
	}
}

func (a *attachmentTotals) addMedia(mime, uriOrURL, inlineB64 string) {
	lower := strings.ToLower(strings.TrimSpace(mime))
	if strings.HasPrefix(lower, "video/") || strings.HasPrefix(lower, "audio/") || strings.Contains(lower, "pdf") {
		a.addByMime(mime)
		return
	}
	a.count++
	if w, h, ok := probeImageDimensionsFromRef(uriOrURL, inlineB64); ok {
		a.tokens += calcImageTileTokens(w, h)
		return
	}
	a.tokens += attachmentTokensImage
}

func (a *attachmentTotals) addDataURI(text string) {
	trimmed := strings.ToLower(strings.TrimSpace(text))
	switch {
	case strings.HasPrefix(trimmed, "data:audio/"):
		a.addByMime("audio/mpeg")
	case strings.HasPrefix(trimmed, "data:video/"):
		a.addByMime("video/mp4")
	default:
		a.addMedia("image/png", text, "")
	}
}

func calcImageTileTokens(w, h int) int64 {
	if w <= 0 || h <= 0 || (w <= imageSmallThresholdPx && h <= imageSmallThresholdPx) {
		return attachmentTokensImage
	}
	tilesX := (w + imageTileEdgePx - 1) / imageTileEdgePx
	tilesY := (h + imageTileEdgePx - 1) / imageTileEdgePx
	tiles := min(max(tilesX*tilesY, 1), maxImageTilesPerFile)
	return int64(tiles) * attachmentTokensImage
}

func probeImageDimensionsFromRef(uriOrURL, inlineB64 string) (int, int, bool) {
	b64 := strings.TrimSpace(inlineB64)
	ref := strings.TrimSpace(uriOrURL)
	if b64 == "" && strings.HasPrefix(strings.ToLower(ref), "data:image/") {
		if idx := strings.Index(ref, ","); idx > 0 && strings.Contains(strings.ToLower(ref[:idx]), ";base64") {
			b64 = strings.TrimSpace(ref[idx+1:])
		}
	}
	if b64 != "" {
		if head := decodeBase64Prefix(b64, maxImageHeaderReadBytes); len(head) > 0 {
			return probeImageDimensions(head)
		}
		return 0, 0, false
	}
	if ref == "" || strings.HasPrefix(strings.ToLower(ref), "http://") || strings.HasPrefix(strings.ToLower(ref), "https://") {
		return 0, 0, false
	}
	localPath := resolveLocalMediaPath(ref)
	if localPath == "" {
		return 0, 0, false
	}
	fi, err := os.Stat(localPath)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() <= 0 {
		return 0, 0, false
	}
	f, err := os.Open(localPath)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	head, err := io.ReadAll(io.LimitReader(f, maxImageHeaderReadBytes))
	if err != nil || len(head) == 0 {
		return 0, 0, false
	}
	return probeImageDimensions(head)
}

func decodeBase64Prefix(encoded string, maxDecodedBytes int) []byte {
	clean := strings.TrimSpace(encoded)
	if clean == "" || maxDecodedBytes <= 0 {
		return nil
	}
	maxChars := ((maxDecodedBytes + 2) / 3) * 4
	if len(clean) > maxChars {
		clean = clean[:maxChars]
	}
	clean = strings.TrimRight(clean, "=")
	if clean == "" {
		return nil
	}
	if decoded, err := base64.RawStdEncoding.DecodeString(clean); err == nil {
		return decoded
	}
	if decoded, err := base64.RawURLEncoding.DecodeString(clean); err == nil {
		return decoded
	}
	return nil
}

func resolveLocalMediaPath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "file://") {
		u, err := url.Parse(trimmed)
		if err != nil {
			return ""
		}
		p := u.Path
		if unescaped, err := url.PathUnescape(p); err == nil {
			p = unescaped
		}
		// Windows file:///C:/... 形式去掉前导斜杠
		if len(p) >= 3 && p[0] == '/' && ((p[1] >= 'A' && p[1] <= 'Z') || (p[1] >= 'a' && p[1] <= 'z')) && p[2] == ':' {
			p = p[1:]
		}
		trimmed = filepath.FromSlash(p)
	}
	if !filepath.IsAbs(trimmed) {
		return ""
	}
	return filepath.Clean(trimmed)
}

func probeImageDimensions(head []byte) (int, int, bool) {
	if len(head) < 8 {
		return 0, 0, false
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(head)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
		return cfg.Width, cfg.Height, true
	}
	return parseWebPDimensions(head)
}

func parseWebPDimensions(data []byte) (int, int, bool) {
	if len(data) < 30 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return 0, 0, false
	}
	switch string(data[12:16]) {
	case "VP8 ":
		if data[23] == 0x9d && data[24] == 0x01 && data[25] == 0x2a {
			w := int(binary.LittleEndian.Uint16(data[26:28]) & 0x3fff)
			h := int(binary.LittleEndian.Uint16(data[28:30]) & 0x3fff)
			if w > 0 && h > 0 {
				return w, h, true
			}
		}
	case "VP8L":
		if data[20] == 0x2f {
			bits := binary.LittleEndian.Uint32(data[21:25])
			w := int(bits&0x3fff) + 1
			h := int((bits>>14)&0x3fff) + 1
			if w > 0 && h > 0 {
				return w, h, true
			}
		}
	case "VP8X":
		w := (int(data[24]) | int(data[25])<<8 | int(data[26])<<16) + 1
		h := (int(data[27]) | int(data[28])<<8 | int(data[29])<<16) + 1
		if w > 0 && h > 0 {
			return w, h, true
		}
	}
	return 0, 0, false
}

type transcriptEvent struct {
	Type              string              `json:"type"`
	Source            string              `json:"source"`
	Role              string              `json:"role"`
	Content           json.RawMessage     `json:"content"`
	Text              string              `json:"text"`
	Thinking          string              `json:"thinking"`
	Reasoning         string              `json:"reasoning"`
	ReasoningContent  string              `json:"reasoning_content"`
	Thoughts          string              `json:"thoughts"`
	Summary           string              `json:"summary"`
	VisualSummary     string              `json:"visual_summary"`
	EraSummary        string              `json:"era_summary"`
	CheckpointSummary string              `json:"checkpoint_summary"`
	Error             json.RawMessage     `json:"error"`
	ToolCalls         json.RawMessage     `json:"tool_calls"`
	ToolCallsCamel    json.RawMessage     `json:"toolCalls"`
	ToolResult        json.RawMessage     `json:"tool_result"`
	ToolResults       json.RawMessage     `json:"tool_results"`
	FunctionCall      json.RawMessage     `json:"function_call"`
	FunctionResponse  json.RawMessage     `json:"function_response"`
	Media             []transcriptMedia   `json:"media"`
	Attachments       []transcriptMedia   `json:"attachments"`
	Images            []transcriptMedia   `json:"images"`
	Model             string              `json:"model"`
	ModelID           string              `json:"model_id"`
	ModelIDCamel      string              `json:"modelID"`
	Metadata          *transcriptMetadata `json:"metadata"`
	Usage             json.RawMessage     `json:"usage"`
	ModelUsage        json.RawMessage     `json:"modelUsage"`
	ModelUsageSnake   json.RawMessage     `json:"model_usage"`
	UsageMetadata     json.RawMessage     `json:"usage_metadata"`
	UsageMetaCamel    json.RawMessage     `json:"usageMetadata"`
	ChatModel         *transcriptChat     `json:"chat_model"`

	// 顶层用量字段（如 Antigravity PLANNER_RESPONSE 直接平铺）
	InputTokens         int64 `json:"input_tokens"`
	OutputTokens        int64 `json:"output_tokens"`
	CacheReadTokens     int64 `json:"cache_read_tokens"`
	CacheCreationTokens int64 `json:"cache_creation_input_tokens"`
	TotalTokens         int64 `json:"total_tokens"`
}

type transcriptMedia struct {
	MimeType string `json:"mime_type"`
	Mime     string `json:"mimeType"`
	Type     string `json:"type"`
	URI      string `json:"uri"`
	URL      string `json:"url"`
	Path     string `json:"path"`
	Data     string `json:"data"`
}

type transcriptMetadata struct {
	Model        string          `json:"model"`
	ModelID      string          `json:"model_id"`
	ModelIDCamel string          `json:"modelID"`
	Usage        json.RawMessage `json:"usage"`
}

type transcriptChat struct {
	Model        string          `json:"model"`
	ModelID      string          `json:"model_id"`
	Usage        json.RawMessage `json:"usage"`
	UsageMeta    json.RawMessage `json:"usage_metadata"`
	UsageMetaCam json.RawMessage `json:"usageMetadata"`
}

type inlineMediaRef struct {
	MimeType      string `json:"mimeType"`
	MimeTypeSnake string `json:"mime_type"`
	Data          string `json:"data"`
}

func parseTranscriptEventLine(
	raw []byte,
	res *ContextBreakdownResult,
	buckets *transcriptBuckets,
	prevSawToolCalls bool,
) bool {
	var ev transcriptEvent
	if json.Unmarshal(raw, &ev) != nil {
		return prevSawToolCalls
	}
	if modelID := extractEventModelID(&ev); modelID != "" {
		res.ModelID = modelID
	}
	if reported := extractEventReportedTokens(&ev); reported > 0 {
		res.ReportedContextTokens = reported
	}

	// 附件计数与基础占位估算
	for _, list := range [][]transcriptMedia{ev.Media, ev.Attachments, ev.Images} {
		for _, item := range list {
			mime := firstNonEmptyRaw(item.MimeType, item.Mime, item.Type)
			uriOrURL := firstNonEmptyRaw(item.URI, item.URL, item.Path)
			buckets.attachments.addMedia(mime, uriOrURL, item.Data)
		}
	}
	// 思考内容优先归入 Thinking 桶
	for _, thought := range []string{ev.Thinking, ev.Reasoning, ev.ReasoningContent, ev.Thoughts} {
		buckets.thinking.addText(thought)
	}
	// 工具调用与工具载荷归入 Tools 桶
	hasToolCalls := false
	for _, rawTool := range []json.RawMessage{
		ev.ToolCalls, ev.ToolCallsCamel, ev.ToolResult, ev.ToolResults, ev.FunctionCall, ev.FunctionResponse,
	} {
		if trimmed, ok := isMeaningfulJSON(rawTool); ok {
			hasToolCalls = true
			buckets.tools.addText(string(trimmed))
		}
	}
	// 显式摘要字段归入 Summaries 桶
	for _, summaryText := range []string{ev.Summary, ev.VisualSummary, ev.EraSummary, ev.CheckpointSummary} {
		buckets.summaries.addText(summaryText)
	}

	eventType := strings.ToUpper(strings.TrimSpace(ev.Type))
	source := strings.ToUpper(strings.TrimSpace(ev.Source))
	role := strings.ToLower(strings.TrimSpace(ev.Role))

	var targetBucket *tokenBucket
	nextSawToolCalls := prevSawToolCalls

	switch {
	case eventType == "USER_INPUT" || role == "user" || ((eventType == "" || eventType == "MESSAGE") && (source == "USER_EXPLICIT" || source == "USER")):
		res.StepsCount++
		targetBucket = &buckets.user
		nextSawToolCalls = false
	case eventType == "THINKING" || eventType == "THOUGHT" || eventType == "REASONING":
		targetBucket = &buckets.thinking
	case eventType == "TOOL_CALL" || eventType == "TOOL_RESULT" || eventType == "TOOL_RESPONSE" ||
		eventType == "FUNCTION_CALL" || eventType == "FUNCTION_RESPONSE" || role == "tool" || source == "TOOL":
		targetBucket = &buckets.tools
		nextSawToolCalls = true
	case isSummaryEventType(eventType) || role == "summary" || role == "system" || source == "SYSTEM":
		targetBucket = &buckets.summaries
		nextSawToolCalls = false
		if len(bytes.TrimSpace(ev.Error)) > 0 {
			buckets.summaries.addRawJSON(ev.Error)
		}
	case eventType == "PLANNER_RESPONSE" || eventType == "ASSISTANT" || eventType == "MODEL_RESPONSE" ||
		role == "assistant" || role == "model":
		targetBucket = &buckets.assistant
		nextSawToolCalls = hasToolCalls
	case eventType == "GENERIC":
		switch source {
		case "USER", "USER_EXPLICIT":
			res.StepsCount++
			targetBucket = &buckets.user
			nextSawToolCalls = false
		case "SYSTEM":
			targetBucket = &buckets.summaries
			nextSawToolCalls = false
		case "MODEL":
			if hasToolCalls || prevSawToolCalls || looksLikeToolOutputRaw(ev.Content) {
				targetBucket = &buckets.tools
			} else {
				targetBucket = &buckets.assistant
			}
		default:
			targetBucket = &buckets.assistant
		}
	default:
		if hasToolCalls {
			targetBucket = &buckets.tools
			nextSawToolCalls = true
		} else if source == "MODEL" {
			targetBucket = &buckets.assistant
		} else {
			targetBucket = &buckets.summaries
		}
	}

	consumeContentPayload(ev.Content, targetBucket, buckets)
	targetBucket.addText(ev.Text)
	return nextSawToolCalls
}

func isSummaryEventType(eventType string) bool {
	switch eventType {
	case "SUMMARY", "CHECKPOINT", "COMPACTION", "CONVERSATION_SUMMARY",
		"MEMORY_SUMMARY", "ERA_SUMMARY", "TASK_BOUNDARY", "SYSTEM_MESSAGE", "ERROR_MESSAGE":
		return true
	default:
		return strings.Contains(eventType, "SUMMARY") || strings.Contains(eventType, "CHECKPOINT")
	}
}

func looksLikeToolOutputRaw(raw json.RawMessage) bool {
	var text string
	if json.Unmarshal(raw, &text) != nil || text == "" {
		return false
	}
	trimmed := strings.TrimSpace(text)
	for _, prefix := range []string{
		"Created At:", "Completed At:", "Showing lines ",
		"Command exited ", "The tool's output", "Encountered error",
	} {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}

func consumeContentPayload(raw json.RawMessage, targetBucket *tokenBucket, buckets *transcriptBuckets) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return
	}
	switch trimmed[0] {
	case '"':
		var text string
		if json.Unmarshal(trimmed, &text) == nil {
			if isDataURIOrBase64Image(text) {
				buckets.attachments.addDataURI(text)
				return
			}
			targetBucket.addText(text)
		}
	case '[':
		var parts []json.RawMessage
		if json.Unmarshal(trimmed, &parts) != nil {
			targetBucket.addRawJSON(trimmed)
			return
		}
		for _, part := range parts {
			consumeContentPart(part, targetBucket, buckets)
		}
	case '{':
		consumeContentPart(trimmed, targetBucket, buckets)
	default:
		targetBucket.addRawJSON(trimmed)
	}
}

func consumeContentPart(part json.RawMessage, targetBucket *tokenBucket, buckets *transcriptBuckets) {
	pTrim := bytes.TrimSpace(part)
	if len(pTrim) == 0 || bytes.Equal(pTrim, []byte("null")) {
		return
	}
	if pTrim[0] == '"' {
		var s string
		if json.Unmarshal(pTrim, &s) == nil {
			if isDataURIOrBase64Image(s) {
				buckets.attachments.addDataURI(s)
			} else {
				targetBucket.addText(s)
			}
		}
		return
	}
	var partObj struct {
		Type             string          `json:"type"`
		Text             string          `json:"text"`
		Thinking         string          `json:"thinking"`
		Thought          bool            `json:"thought"`
		Content          json.RawMessage `json:"content"`
		ImageURL         json.RawMessage `json:"image_url"`
		InlineData       *inlineMediaRef `json:"inlineData"`
		InlineDataSnake  *inlineMediaRef `json:"inline_data"`
		FunctionCall     json.RawMessage `json:"functionCall"`
		FunctionCallSn   json.RawMessage `json:"function_call"`
		FunctionResponse json.RawMessage `json:"functionResponse"`
		FunctionRespSn   json.RawMessage `json:"function_response"`
	}
	if json.Unmarshal(pTrim, &partObj) != nil {
		targetBucket.addRawJSON(pTrim)
		return
	}
	lowerType := strings.ToLower(strings.TrimSpace(partObj.Type))
	switch {
	case partObj.InlineData != nil || partObj.InlineDataSnake != nil ||
		hasNonNullJSON(partObj.ImageURL) ||
		lowerType == "image" || lowerType == "image_url" || lowerType == "input_image":
		inline := partObj.InlineData
		if inline == nil {
			inline = partObj.InlineDataSnake
		}
		mime, inlineData := "image/png", ""
		if inline != nil {
			if m := firstNonEmptyRaw(inline.MimeType, inline.MimeTypeSnake); m != "" {
				mime = m
			}
			inlineData = inline.Data
		}
		buckets.attachments.addMedia(mime, extractImageURLString(partObj.ImageURL), inlineData)
	case partObj.Thought || lowerType == "thinking":
		buckets.thinking.addText(partObj.Thinking)
		buckets.thinking.addText(partObj.Text)
	case lowerType == "tool_use" || lowerType == "tool_result" ||
		hasNonNullJSON(partObj.FunctionCall) || hasNonNullJSON(partObj.FunctionCallSn) ||
		hasNonNullJSON(partObj.FunctionResponse) || hasNonNullJSON(partObj.FunctionRespSn):
		buckets.tools.addRawJSON(pTrim)
	default:
		hasKnownField := false
		if partObj.Text != "" {
			hasKnownField = true
			if isDataURIOrBase64Image(partObj.Text) {
				buckets.attachments.addDataURI(partObj.Text)
			} else {
				targetBucket.addText(partObj.Text)
			}
		}
		if hasNonNullJSON(partObj.Content) {
			hasKnownField = true
			consumeContentPayload(partObj.Content, targetBucket, buckets)
		}
		if !hasKnownField {
			targetBucket.addRawJSON(pTrim)
		}
	}
}

func extractImageURLString(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	if trimmed[0] == '"' {
		var s string
		if json.Unmarshal(trimmed, &s) == nil {
			return s
		}
	} else if trimmed[0] == '{' {
		var obj struct {
			URL string `json:"url"`
		}
		if json.Unmarshal(trimmed, &obj) == nil {
			return obj.URL
		}
	}
	return ""
}

func hasNonNullJSON(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null"))
}

func isMeaningfulJSON(raw json.RawMessage) ([]byte, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte("[]")) || bytes.Equal(trimmed, []byte("{}")) {
		return nil, false
	}
	return trimmed, true
}

func firstNonEmptyRaw(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func firstNonEmptyTrimmed(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func isDataURIOrBase64Image(text string) bool {
	trimmed := strings.TrimSpace(text)
	return strings.HasPrefix(trimmed, "data:image/") ||
		strings.HasPrefix(trimmed, "data:audio/") ||
		strings.HasPrefix(trimmed, "data:video/")
}

func extractEventModelID(ev *transcriptEvent) string {
	if s := firstNonEmptyTrimmed(ev.Model, ev.ModelID, ev.ModelIDCamel); s != "" {
		return s
	}
	if ev.Metadata != nil {
		if s := firstNonEmptyTrimmed(ev.Metadata.Model, ev.Metadata.ModelID, ev.Metadata.ModelIDCamel); s != "" {
			return s
		}
	}
	if ev.ChatModel != nil {
		if s := firstNonEmptyTrimmed(ev.ChatModel.Model, ev.ChatModel.ModelID); s != "" {
			return s
		}
	}
	for _, rawUsage := range []json.RawMessage{ev.Usage, ev.ModelUsage, ev.ModelUsageSnake} {
		if len(bytes.TrimSpace(rawUsage)) == 0 {
			continue
		}
		var m struct {
			Model   string `json:"model"`
			ModelID string `json:"model_id"`
		}
		if json.Unmarshal(rawUsage, &m) == nil {
			if s := firstNonEmptyTrimmed(m.Model, m.ModelID); s != "" {
				return s
			}
		}
	}
	return ""
}

func extractEventReportedTokens(ev *transcriptEvent) int64 {
	// 1. 优先读取显式 usage 对象
	usageCandidates := []json.RawMessage{
		ev.Usage, ev.ModelUsage, ev.ModelUsageSnake, ev.UsageMetadata, ev.UsageMetaCamel,
	}
	if ev.Metadata != nil {
		usageCandidates = append(usageCandidates, ev.Metadata.Usage)
	}
	if ev.ChatModel != nil {
		usageCandidates = append(usageCandidates, ev.ChatModel.Usage, ev.ChatModel.UsageMeta, ev.ChatModel.UsageMetaCam)
	}
	for _, rawUsage := range usageCandidates {
		if !hasNonNullJSON(rawUsage) {
			continue
		}
		var u map[string]any
		if json.Unmarshal(bytes.TrimSpace(rawUsage), &u) == nil {
			if _, ctxTok := extractTranscriptTokens(map[string]any{"usage": u}); ctxTok > 0 {
				return ctxTok
			}
		}
	}

	// 2. 兼容真实 transcript.jsonl 中 PLANNER_RESPONSE 顶层平铺字段
	if ev.TotalTokens > 0 {
		return ev.TotalTokens
	}
	if sum := ev.InputTokens + ev.CacheReadTokens + ev.CacheCreationTokens + ev.OutputTokens; sum > 0 {
		return sum
	}
	return 0
}

func readJSONLLine(r *bufio.Reader, maxBytes int) ([]byte, bool, error) {
	var line []byte
	oversized := false
	for {
		frag, err := r.ReadSlice('\n')
		if !oversized {
			if len(line)+len(frag) > maxBytes {
				oversized = true
				line = nil
			} else if len(line) == 0 && !errors.Is(err, bufio.ErrBufferFull) {
				line = frag
			} else {
				line = append(line, frag...)
			}
		}
		if err == nil {
			return line, oversized, nil
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(err, io.EOF) {
			if len(line) == 0 && !oversized {
				return nil, false, io.EOF
			}
			return line, oversized, nil
		}
		return nil, oversized, err
	}
}
