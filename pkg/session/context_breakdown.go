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
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	// 未知/默认模型参考上下文上限（200K / 1M）
	defaultUnknownContextBudget int64 = 200_000
	defaultGeminiContextBudget  int64 = 1_000_000
	defaultClaudeContextBudget  int64 = 200_000
	defaultOpenAIContextBudget  int64 = 128_000
	defaultReasoningBudget      int64 = 200_000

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

var budgetTagRegex = regexp.MustCompile(`(?i)\[\s*(\d+(?:\.\d+)?)\s*([km])\s*\]`)

// ContextBreakdownResult 会话上下文结构化拆解统计结果。
type ContextBreakdownResult struct {
	ConversationID        string  `json:"conversation_id"`
	TranscriptPath        string  `json:"transcript_path,omitempty"`
	ModelID               string  `json:"model_id,omitempty"`
	TotalTokens           int64   `json:"total_tokens"`
	TotalChars            int64   `json:"total_chars"`
	BudgetLimit           int64   `json:"budget_limit"`
	RemainingTokens       int64   `json:"remaining_tokens"`
	UsagePercent          float64 `json:"usage_percent"`
	UserTokens            int64   `json:"user_tokens"`
	AssistantTokens       int64   `json:"assistant_tokens"`
	ThinkingTokens        int64   `json:"thinking_tokens"`
	ToolsTokens           int64   `json:"tools_tokens"`
	SummariesTokens       int64   `json:"summaries_tokens"`
	AttachmentsTokens     int64   `json:"attachments_tokens"`
	AttachmentCount       int     `json:"attachment_count"`
	StepsCount            int     `json:"steps_count"`
	ReportedContextTokens int64   `json:"reported_context_tokens,omitempty"`
}

// ApplyBudgetLimit 按指定预算上限重算剩余容量与占比百分比。
func (r *ContextBreakdownResult) ApplyBudgetLimit(limit int64) {
	if r == nil {
		return
	}
	if limit <= 0 {
		r.BudgetLimit = 0
		r.RemainingTokens = 0
		r.UsagePercent = 0
		return
	}
	r.BudgetLimit = limit
	if r.TotalTokens >= limit {
		r.RemainingTokens = 0
	} else {
		r.RemainingTokens = limit - r.TotalTokens
	}
	r.UsagePercent = math.Round((float64(r.TotalTokens)/float64(limit))*10000) / 100
}

// ToHUDContextMetrics 转换为统一宿主 HUD 展示指标结构体。
func (r *ContextBreakdownResult) ToHUDContextMetrics() *model.ComposerHUDContextMetrics {
	if r == nil {
		return nil
	}
	return &model.ComposerHUDContextMetrics{
		UsedTokens:        r.TotalTokens,
		LimitTokens:       r.BudgetLimit,
		RemainingTokens:   r.RemainingTokens,
		UsedPercent:       r.UsagePercent,
		UserTokens:        r.UserTokens,
		AssistantTokens:   r.AssistantTokens,
		ThinkingTokens:    r.ThinkingTokens,
		ToolsTokens:       r.ToolsTokens,
		SummariesTokens:   r.SummariesTokens,
		AttachmentsTokens: r.AttachmentsTokens,
		AttachmentCount:   r.AttachmentCount,
		StepsCount:        r.StepsCount,
		CharCount:         r.TotalChars,
		ModelID:           r.ModelID,
	}
}

// DefaultModelContextBudget 根据模型 ID 推导默认参考上下文预算上限（1M / 200K / 128K）。
func DefaultModelContextBudget(modelID string) int64 {
	cleaned := strings.TrimSpace(modelID)
	if cleaned == "" {
		return defaultUnknownContextBudget
	}
	// 优先识别显式容量后缀标签（如 claude-sonnet-4-6[1m]、custom[200k]）
	if matches := budgetTagRegex.FindAllStringSubmatch(cleaned, -1); len(matches) > 0 {
		last := matches[len(matches)-1]
		if val, err := strconv.ParseFloat(last[1], 64); err == nil && val > 0 && !math.IsNaN(val) && !math.IsInf(val, 0) {
			mult := 1000.0
			if strings.EqualFold(last[2], "m") {
				mult = 1_000_000.0
			}
			if parsed := int64(math.Round(val * mult)); parsed > 0 {
				return parsed
			}
		}
	}

	lower := strings.ToLower(cleaned)
	switch {
	case strings.Contains(lower, "gemini"):
		return defaultGeminiContextBudget
	case strings.Contains(lower, "claude"):
		return defaultClaudeContextBudget
	case strings.Contains(lower, "gpt-5"),
		strings.HasPrefix(lower, "o1"),
		strings.HasPrefix(lower, "o3"),
		strings.HasPrefix(lower, "o4"):
		return defaultReasoningBudget
	case strings.Contains(lower, "gpt-4"),
		strings.Contains(lower, "deepseek"),
		strings.Contains(lower, "qwen"):
		return defaultOpenAIContextBudget
	default:
		return defaultUnknownContextBudget
	}
}

// EstimateTextTokens 使用高效的 CJK 与非 CJK 混合启发式算法估算文本 Token 数及总字符数。
func EstimateTextTokens(text string) (tokens int64, chars int64) {
	if text == "" {
		return 0, 0
	}
	var bucket tokenBucket
	bucket.addText(text)
	return bucket.tokens(), bucket.totalChars()
}

// AnalyzeSessionContext 定位指定会话的 transcript.jsonl 并进行结构化上下文拆解统计。
// 当会话或转录文件不存在时，优雅返回空指标与默认参考预算而不报错。
func AnalyzeSessionContext(ctx context.Context, conversationID string, appDataDir string) (*ContextBreakdownResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	cleanID := strings.TrimSpace(conversationID)
	if cleanID == "" {
		res := &ContextBreakdownResult{}
		res.ApplyBudgetLimit(defaultUnknownContextBudget)
		return res, nil
	}
	if hasPathTraversal(cleanID) {
		return nil, fmt.Errorf("无效的会话 ID: %s", conversationID)
	}

	transcriptPath := resolveSessionTranscriptPath(cleanID, appDataDir)
	if transcriptPath == "" {
		res := &ContextBreakdownResult{ConversationID: cleanID}
		res.ApplyBudgetLimit(defaultUnknownContextBudget)
		return res, nil
	}
	return AnalyzeTranscriptFile(ctx, cleanID, transcriptPath)
}

// AnalyzeTranscriptFile 直接流式解析指定 transcript.jsonl 路径并输出结构化上下文拆解结果。
// 文件缺失时返回空指标；单行超长（>64KB）或个别损坏 JSON 行不会中断整体解析。
func AnalyzeTranscriptFile(ctx context.Context, conversationID string, transcriptPath string) (*ContextBreakdownResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	res := &ContextBreakdownResult{
		ConversationID: strings.TrimSpace(conversationID),
		TranscriptPath: strings.TrimSpace(transcriptPath),
	}
	if res.TranscriptPath == "" {
		res.ApplyBudgetLimit(defaultUnknownContextBudget)
		return res, nil
	}

	fi, err := os.Stat(res.TranscriptPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			res.TranscriptPath = ""
			res.ApplyBudgetLimit(defaultUnknownContextBudget)
			return res, nil
		}
		return nil, fmt.Errorf("读取会话转录元数据失败: %w", err)
	}
	if fi.IsDir() || fi.Size() == 0 {
		res.ApplyBudgetLimit(defaultUnknownContextBudget)
		return res, nil
	}

	file, err := os.Open(res.TranscriptPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			res.TranscriptPath = ""
			res.ApplyBudgetLimit(defaultUnknownContextBudget)
			return res, nil
		}
		return nil, fmt.Errorf("打开会话转录文件失败: %w", err)
	}
	defer file.Close()

	var (
		userBucket      tokenBucket
		assistantBucket tokenBucket
		thinkingBucket  tokenBucket
		toolsBucket     tokenBucket
		summariesBucket tokenBucket
		attachments     attachmentTotals
		sawToolCalls    bool
	)

	reader := bufio.NewReaderSize(file, transcriptReaderBufSize)
	for lineIdx := 0; ; lineIdx++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		rawLine, oversized, readErr := readJSONLLine(reader, maxTranscriptLineBytes)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return nil, fmt.Errorf("流式读取会话转录第 %d 行失败: %w", lineIdx+1, readErr)
		}

		if !oversized {
			trimmed := bytes.TrimSpace(rawLine)
			if lineIdx == 0 {
				trimmed = bytes.TrimSpace(bytes.TrimPrefix(trimmed, []byte("\xef\xbb\xbf")))
			}
			if len(trimmed) > 0 && trimmed[0] == '{' {
				sawToolCalls = parseTranscriptEventLine(
					trimmed,
					res,
					&userBucket,
					&assistantBucket,
					&thinkingBucket,
					&toolsBucket,
					&summariesBucket,
					&attachments,
					sawToolCalls,
				)
			}
		}

		if errors.Is(readErr, io.EOF) {
			break
		}
	}

	res.UserTokens = userBucket.tokens()
	res.AssistantTokens = assistantBucket.tokens()
	res.ThinkingTokens = thinkingBucket.tokens()
	res.ToolsTokens = toolsBucket.tokens()
	res.SummariesTokens = summariesBucket.tokens()
	res.AttachmentsTokens = attachments.tokens
	res.AttachmentCount = attachments.count
	res.TotalChars = userBucket.totalChars() +
		assistantBucket.totalChars() +
		thinkingBucket.totalChars() +
		toolsBucket.totalChars() +
		summariesBucket.totalChars()
	res.TotalTokens = res.UserTokens +
		res.AssistantTokens +
		res.ThinkingTokens +
		res.ToolsTokens +
		res.SummariesTokens +
		res.AttachmentsTokens

	res.ApplyBudgetLimit(DefaultModelContextBudget(res.ModelID))
	return res, nil
}

type tokenBucket struct {
	cjkChars    int64
	nonCJKChars int64
}

func (b *tokenBucket) addText(text string) {
	if text == "" {
		return
	}
	for _, r := range text {
		if isCJKRune(r) {
			b.cjkChars++
		} else {
			b.nonCJKChars++
		}
	}
}

func (b *tokenBucket) addRawJSON(raw json.RawMessage) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte("[]")) || bytes.Equal(trimmed, []byte("{}")) {
		return
	}
	b.addText(string(trimmed))
}

func (b *tokenBucket) totalChars() int64 {
	return b.cjkChars + b.nonCJKChars
}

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
		(r >= 0x3000 && r <= 0x303F) ||
		(r >= 0xFF00 && r <= 0xFFEF)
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

func calcImageTileTokens(w, h int) int64 {
	if w <= 0 || h <= 0 {
		return attachmentTokensImage
	}
	if w <= imageSmallThresholdPx && h <= imageSmallThresholdPx {
		return attachmentTokensImage
	}
	tilesX := (w + imageTileEdgePx - 1) / imageTileEdgePx
	tilesY := (h + imageTileEdgePx - 1) / imageTileEdgePx
	tiles := tilesX * tilesY
	if tiles < 1 {
		tiles = 1
	} else if tiles > maxImageTilesPerFile {
		tiles = maxImageTilesPerFile
	}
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
		head := decodeBase64Prefix(b64, maxImageHeaderReadBytes)
		if len(head) > 0 {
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

func parseTranscriptEventLine(
	raw []byte,
	res *ContextBreakdownResult,
	userBucket *tokenBucket,
	assistantBucket *tokenBucket,
	thinkingBucket *tokenBucket,
	toolsBucket *tokenBucket,
	summariesBucket *tokenBucket,
	attachments *attachmentTotals,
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
			mime := item.MimeType
			if mime == "" {
				mime = item.Mime
			}
			if mime == "" {
				mime = item.Type
			}
			uriOrURL := item.URI
			if uriOrURL == "" {
				uriOrURL = item.URL
			}
			if uriOrURL == "" {
				uriOrURL = item.Path
			}
			attachments.addMedia(mime, uriOrURL, item.Data)
		}
	}

	// 思考内容优先归入 Thinking 桶
	for _, thought := range []string{ev.Thinking, ev.Reasoning, ev.ReasoningContent, ev.Thoughts} {
		if thought != "" {
			thinkingBucket.addText(thought)
		}
	}

	// 工具调用与工具载荷归入 Tools 桶
	hasToolCalls := false
	for _, rawTool := range []json.RawMessage{
		ev.ToolCalls, ev.ToolCallsCamel, ev.ToolResult, ev.ToolResults, ev.FunctionCall, ev.FunctionResponse,
	} {
		trimmed := bytes.TrimSpace(rawTool)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) && !bytes.Equal(trimmed, []byte("[]")) && !bytes.Equal(trimmed, []byte("{}")) {
			hasToolCalls = true
			toolsBucket.addRawJSON(trimmed)
		}
	}

	// 显式摘要字段归入 Summaries 桶
	for _, summaryText := range []string{ev.Summary, ev.VisualSummary, ev.EraSummary, ev.CheckpointSummary} {
		if summaryText != "" {
			summariesBucket.addText(summaryText)
		}
	}

	eventType := strings.ToUpper(strings.TrimSpace(ev.Type))
	source := strings.ToUpper(strings.TrimSpace(ev.Source))
	role := strings.ToLower(strings.TrimSpace(ev.Role))

	var targetBucket *tokenBucket
	nextSawToolCalls := prevSawToolCalls

	switch {
	case eventType == "USER_INPUT" || role == "user" || ((eventType == "" || eventType == "MESSAGE") && (source == "USER_EXPLICIT" || source == "USER")):
		res.StepsCount++
		targetBucket = userBucket
		nextSawToolCalls = false
	case eventType == "THINKING" || eventType == "THOUGHT" || eventType == "REASONING":
		targetBucket = thinkingBucket
	case eventType == "TOOL_CALL" || eventType == "TOOL_RESULT" || eventType == "TOOL_RESPONSE" ||
		eventType == "FUNCTION_CALL" || eventType == "FUNCTION_RESPONSE" || role == "tool" || source == "TOOL":
		targetBucket = toolsBucket
		nextSawToolCalls = true
	case isSummaryEventType(eventType) || role == "summary" || role == "system" || source == "SYSTEM":
		targetBucket = summariesBucket
		nextSawToolCalls = false
		if len(bytes.TrimSpace(ev.Error)) > 0 {
			summariesBucket.addRawJSON(ev.Error)
		}
	case eventType == "PLANNER_RESPONSE" || eventType == "ASSISTANT" || eventType == "MODEL_RESPONSE" ||
		role == "assistant" || role == "model":
		targetBucket = assistantBucket
		nextSawToolCalls = hasToolCalls
	case eventType == "GENERIC":
		switch source {
		case "USER", "USER_EXPLICIT":
			res.StepsCount++
			targetBucket = userBucket
			nextSawToolCalls = false
		case "SYSTEM":
			targetBucket = summariesBucket
			nextSawToolCalls = false
		case "MODEL":
			if hasToolCalls || prevSawToolCalls || looksLikeToolOutputRaw(ev.Content) {
				targetBucket = toolsBucket
			} else {
				targetBucket = assistantBucket
			}
		default:
			targetBucket = assistantBucket
		}
	default:
		if hasToolCalls {
			targetBucket = toolsBucket
			nextSawToolCalls = true
		} else if source == "MODEL" {
			targetBucket = assistantBucket
		} else {
			targetBucket = summariesBucket
		}
	}

	consumeContentPayload(ev.Content, targetBucket, thinkingBucket, toolsBucket, attachments)
	if ev.Text != "" {
		targetBucket.addText(ev.Text)
	}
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
	return strings.HasPrefix(trimmed, "Created At:") ||
		strings.HasPrefix(trimmed, "Completed At:") ||
		strings.HasPrefix(trimmed, "Showing lines ") ||
		strings.HasPrefix(trimmed, "Command exited ") ||
		strings.HasPrefix(trimmed, "The tool's output") ||
		strings.HasPrefix(trimmed, "Encountered error")
}

func consumeContentPayload(
	raw json.RawMessage,
	targetBucket *tokenBucket,
	thinkingBucket *tokenBucket,
	toolsBucket *tokenBucket,
	attachments *attachmentTotals,
) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return
	}

	switch trimmed[0] {
	case '"':
		var text string
		if json.Unmarshal(trimmed, &text) == nil {
			if isDataURIOrBase64Image(text) {
				attachments.addDataURI(text)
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
			consumeContentPart(part, targetBucket, thinkingBucket, toolsBucket, attachments)
		}
	case '{':
		consumeContentPart(trimmed, targetBucket, thinkingBucket, toolsBucket, attachments)
	default:
		targetBucket.addRawJSON(trimmed)
	}
}

func consumeContentPart(
	part json.RawMessage,
	targetBucket *tokenBucket,
	thinkingBucket *tokenBucket,
	toolsBucket *tokenBucket,
	attachments *attachmentTotals,
) {
	pTrim := bytes.TrimSpace(part)
	if len(pTrim) == 0 || bytes.Equal(pTrim, []byte("null")) {
		return
	}
	if pTrim[0] == '"' {
		var s string
		if json.Unmarshal(pTrim, &s) == nil {
			if isDataURIOrBase64Image(s) {
				attachments.addDataURI(s)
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
		mime := "image/png"
		inlineData := ""
		if partObj.InlineData != nil {
			if partObj.InlineData.MimeType != "" {
				mime = partObj.InlineData.MimeType
			} else if partObj.InlineData.MimeTypeSnake != "" {
				mime = partObj.InlineData.MimeTypeSnake
			}
			inlineData = partObj.InlineData.Data
		} else if partObj.InlineDataSnake != nil {
			if partObj.InlineDataSnake.MimeType != "" {
				mime = partObj.InlineDataSnake.MimeType
			} else if partObj.InlineDataSnake.MimeTypeSnake != "" {
				mime = partObj.InlineDataSnake.MimeTypeSnake
			}
			inlineData = partObj.InlineDataSnake.Data
		}
		attachments.addMedia(mime, extractImageURLString(partObj.ImageURL), inlineData)
	case partObj.Thought || lowerType == "thinking":
		if partObj.Thinking != "" {
			thinkingBucket.addText(partObj.Thinking)
		}
		if partObj.Text != "" {
			thinkingBucket.addText(partObj.Text)
		}
	case lowerType == "tool_use" || lowerType == "tool_result" ||
		hasNonNullJSON(partObj.FunctionCall) || hasNonNullJSON(partObj.FunctionCallSn) ||
		hasNonNullJSON(partObj.FunctionResponse) || hasNonNullJSON(partObj.FunctionRespSn):
		toolsBucket.addRawJSON(pTrim)
	default:
		hasKnownField := false
		if partObj.Text != "" {
			hasKnownField = true
			if isDataURIOrBase64Image(partObj.Text) {
				attachments.addDataURI(partObj.Text)
			} else {
				targetBucket.addText(partObj.Text)
			}
		}
		if hasNonNullJSON(partObj.Content) {
			hasKnownField = true
			consumeContentPayload(partObj.Content, targetBucket, thinkingBucket, toolsBucket, attachments)
		}
		if !hasKnownField {
			targetBucket.addRawJSON(pTrim)
		}
	}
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
		return ""
	}
	if trimmed[0] == '{' {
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

type inlineMediaRef struct {
	MimeType      string `json:"mimeType"`
	MimeTypeSnake string `json:"mime_type"`
	Data          string `json:"data"`
}

func isDataURIOrBase64Image(text string) bool {
	trimmed := strings.TrimSpace(text)
	return strings.HasPrefix(trimmed, "data:image/") ||
		strings.HasPrefix(trimmed, "data:audio/") ||
		strings.HasPrefix(trimmed, "data:video/")
}

func extractEventModelID(ev *transcriptEvent) string {
	for _, candidate := range []string{ev.Model, ev.ModelID, ev.ModelIDCamel} {
		if s := strings.TrimSpace(candidate); s != "" {
			return s
		}
	}
	if ev.Metadata != nil {
		for _, candidate := range []string{ev.Metadata.Model, ev.Metadata.ModelID, ev.Metadata.ModelIDCamel} {
			if s := strings.TrimSpace(candidate); s != "" {
				return s
			}
		}
	}
	if ev.ChatModel != nil {
		for _, candidate := range []string{ev.ChatModel.Model, ev.ChatModel.ModelID} {
			if s := strings.TrimSpace(candidate); s != "" {
				return s
			}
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
			if s := strings.TrimSpace(m.Model); s != "" {
				return s
			}
			if s := strings.TrimSpace(m.ModelID); s != "" {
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
		trimmed := bytes.TrimSpace(rawUsage)
		if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
			continue
		}
		var u map[string]any
		if json.Unmarshal(trimmed, &u) == nil {
			if _, ctxTok := extractTranscriptTokens(map[string]any{"usage": u}); ctxTok > 0 {
				return ctxTok
			}
		}
	}

	// 2. 兼容真实 transcript.jsonl 中 PLANNER_RESPONSE 顶层平铺字段
	if ev.TotalTokens > 0 {
		return ev.TotalTokens
	}
	sum := ev.InputTokens + ev.CacheReadTokens + ev.CacheCreationTokens + ev.OutputTokens
	if sum > 0 {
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

func hasPathTraversal(id string) bool {
	if id == "." || id == ".." || strings.Contains(id, "..") || strings.ContainsAny(id, `/\`) {
		return true
	}
	return filepath.Base(id) != id
}

func resolveSessionTranscriptPath(conversationID, appDataDir string) string {
	roots := candidateSessionDataRoots(appDataDir)
	for _, root := range roots {
		candidates := []string{
			filepath.Join(root, "brain", conversationID, ".system_generated", "logs", "transcript.jsonl"),
			filepath.Join(root, "brain", conversationID, ".system_generated", "logs", "transcript_full.jsonl"),
			filepath.Join(root, conversationID, ".system_generated", "logs", "transcript.jsonl"),
			filepath.Join(root, conversationID, ".system_generated", "logs", "transcript_full.jsonl"),
			filepath.Join(root, "brain", conversationID, "transcript.jsonl"),
		}
		var emptyFallback string
		for _, path := range candidates {
			fi, err := os.Stat(path)
			if err != nil || fi.IsDir() || !fi.Mode().IsRegular() {
				continue
			}
			if fi.Size() > 0 {
				return path
			}
			if emptyFallback == "" {
				emptyFallback = path
			}
		}
		if emptyFallback != "" {
			return emptyFallback
		}
	}
	return ""
}

func candidateSessionDataRoots(appDataDir string) []string {
	clean := strings.TrimSpace(appDataDir)
	if clean == "" {
		if envDir := strings.TrimSpace(os.Getenv("ANTIGRAVITY_APP_DATA_DIR")); envDir != "" {
			clean = envDir
		} else {
			home, err := os.UserHomeDir()
			if err != nil {
				home = "."
			}
			clean = filepath.Join(home, ".gemini", "antigravity")
		}
	}

	var roots []string
	seen := make(map[string]bool)
	addRoot := func(dir string) {
		dir = filepath.Clean(dir)
		if dir == "" || dir == "." || seen[dir] {
			return
		}
		seen[dir] = true
		roots = append(roots, dir)
	}

	base := filepath.Base(clean)
	switch {
	case strings.EqualFold(base, ".gemini"):
		addRoot(filepath.Join(clean, "antigravity"))
		addRoot(filepath.Join(clean, "antigravity-ide"))
		addRoot(filepath.Join(clean, "antigravity-cli"))
		addRoot(clean)
	case strings.EqualFold(base, "antigravity"):
		addRoot(clean)
		parent := filepath.Dir(clean)
		addRoot(filepath.Join(parent, "antigravity-ide"))
		addRoot(filepath.Join(parent, "antigravity-cli"))
	default:
		addRoot(clean)
	}
	return roots
}
