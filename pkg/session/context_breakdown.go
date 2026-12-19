package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type transcriptBreakdownCacheEntry struct {
	mtimeNano    int64
	size         int64
	parsedOffset int64
	headHash     uint64
	checkedAt    time.Time
	buckets      transcriptBuckets
	sawToolCalls bool
	committed    ContextBreakdownResult
	result       ContextBreakdownResult
}

type transcriptBreakdownFlight struct {
	done   chan struct{}
	result ContextBreakdownResult
	err    error
}

var (
	transcriptBreakdownCacheMu sync.Mutex
	transcriptBreakdownCache   = make(map[string]transcriptBreakdownCacheEntry)
	transcriptBreakdownFlights = make(map[string]*transcriptBreakdownFlight)
	transcriptBreakdownNowFunc = time.Now
)

const (
	maxTranscriptBreakdownCacheSize = 32
	transcriptLargeFileBytes        = 2 << 20 // 2 MiB
	transcriptLargeFileCooldown     = 2 * time.Second
	transcriptHeadHashBytes         = 512
)

const (
	// 未知/默认模型参考上下文上限（200K / 1M）
	defaultUnknownContextBudget int64 = 200_000
	defaultGeminiContextBudget  int64 = 1_000_000
	defaultClaudeContextBudget  int64 = 200_000
	defaultOpenAIContextBudget  int64 = 128_000
	defaultReasoningBudget      int64 = 200_000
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

const (
	// 混合启发式 Token 系数：CJK 约 1.2 tok/字，非 CJK 约 0.25 tok/char
	cjkTokenWeight    = 1.2
	nonCJKTokenWeight = 0.25
)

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
	mtimeNano := fi.ModTime().UnixNano()
	fileSize := fi.Size()
	now := transcriptBreakdownNowFunc()

	transcriptBreakdownCacheMu.Lock()
	cached, hasCached := transcriptBreakdownCache[res.TranscriptPath]
	if hasCached && (cached.mtimeNano == mtimeNano && cached.size == fileSize ||
		(fileSize >= transcriptLargeFileBytes && now.Sub(cached.checkedAt) < transcriptLargeFileCooldown)) {
		cp := cached.result
		cp.ConversationID = res.ConversationID
		transcriptBreakdownCacheMu.Unlock()
		return &cp, nil
	}
	if flight := transcriptBreakdownFlights[res.TranscriptPath]; flight != nil {
		transcriptBreakdownCacheMu.Unlock()
		select {
		case <-flight.done:
			if flight.err != nil {
				return nil, flight.err
			}
			cp := flight.result
			cp.ConversationID = res.ConversationID
			return &cp, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	flight := &transcriptBreakdownFlight{done: make(chan struct{})}
	transcriptBreakdownFlights[res.TranscriptPath] = flight
	transcriptBreakdownCacheMu.Unlock()

	var (
		parsedRes ContextBreakdownResult
		parseErr  error
	)
	defer func() {
		transcriptBreakdownCacheMu.Lock()
		flight.result = parsedRes
		flight.err = parseErr
		if transcriptBreakdownFlights[res.TranscriptPath] == flight {
			delete(transcriptBreakdownFlights, res.TranscriptPath)
		}
		transcriptBreakdownCacheMu.Unlock()
		close(flight.done)
	}()

	parsedRes, parseErr = analyzeTranscriptFileFromDisk(ctx, res.ConversationID, res.TranscriptPath, mtimeNano, fileSize, cached, hasCached)
	if parseErr != nil {
		return nil, parseErr
	}
	return &parsedRes, nil
}

func analyzeTranscriptFileFromDisk(
	ctx context.Context,
	conversationID string,
	transcriptPath string,
	mtimeNano int64,
	fileSize int64,
	cached transcriptBreakdownCacheEntry,
	hasCached bool,
) (ContextBreakdownResult, error) {
	file, err := os.Open(transcriptPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			empty := ContextBreakdownResult{ConversationID: conversationID}
			empty.ApplyBudgetLimit(defaultUnknownContextBudget)
			return empty, nil
		}
		return ContextBreakdownResult{}, fmt.Errorf("打开会话转录文件失败: %w", err)
	}
	defer file.Close()

	headHash := readTranscriptHeadHash(file, fileSize)
	incremental := hasCached && cached.parsedOffset > 0 && fileSize >= cached.parsedOffset && cached.headHash == headHash

	var (
		startOffset  int64
		buckets      transcriptBuckets
		sawToolCalls bool
		committed    ContextBreakdownResult
	)
	if incremental {
		startOffset = cached.parsedOffset
		buckets = cached.buckets
		sawToolCalls = cached.sawToolCalls
		committed = cached.committed
		committed.ConversationID = conversationID
		committed.TranscriptPath = transcriptPath
	} else {
		committed = ContextBreakdownResult{
			ConversationID: conversationID,
			TranscriptPath: transcriptPath,
		}
	}

	completeEnd := findTranscriptCompleteEnd(file, startOffset, fileSize)
	if completeEnd > startOffset {
		sr := io.NewSectionReader(file, startOffset, completeEnd-startOffset)
		sawToolCalls, err = parseTranscriptStreamInto(ctx, sr, &committed, &buckets, sawToolCalls)
		if err != nil {
			return ContextBreakdownResult{}, err
		}
	}

	finalRes := committed
	finalBuckets := buckets
	if fileSize > completeEnd {
		tailReader := io.NewSectionReader(file, completeEnd, fileSize-completeEnd)
		if _, err := parseTranscriptStreamInto(ctx, tailReader, &finalRes, &finalBuckets, sawToolCalls); err != nil {
			return ContextBreakdownResult{}, err
		}
	}
	applyTranscriptBuckets(&finalRes, finalBuckets)

	transcriptBreakdownCacheMu.Lock()
	if _, exists := transcriptBreakdownCache[transcriptPath]; !exists && len(transcriptBreakdownCache) >= maxTranscriptBreakdownCacheSize {
		clear(transcriptBreakdownCache)
	}
	transcriptBreakdownCache[transcriptPath] = transcriptBreakdownCacheEntry{
		mtimeNano:    mtimeNano,
		size:         fileSize,
		parsedOffset: completeEnd,
		headHash:     headHash,
		checkedAt:    transcriptBreakdownNowFunc(),
		buckets:      buckets,
		sawToolCalls: sawToolCalls,
		committed:    committed,
		result:       finalRes,
	}
	transcriptBreakdownCacheMu.Unlock()
	return finalRes, nil
}

func applyTranscriptBuckets(res *ContextBreakdownResult, buckets transcriptBuckets) {
	res.UserTokens = buckets.user.tokens()
	res.AssistantTokens = buckets.assistant.tokens()
	res.ThinkingTokens = buckets.thinking.tokens()
	res.ToolsTokens = buckets.tools.tokens()
	res.SummariesTokens = buckets.summaries.tokens()
	res.AttachmentsTokens = buckets.attachments.tokens
	res.AttachmentCount = buckets.attachments.count
	res.TotalChars = buckets.user.totalChars() +
		buckets.assistant.totalChars() +
		buckets.thinking.totalChars() +
		buckets.tools.totalChars() +
		buckets.summaries.totalChars()
	res.TotalTokens = res.UserTokens +
		res.AssistantTokens +
		res.ThinkingTokens +
		res.ToolsTokens +
		res.SummariesTokens +
		res.AttachmentsTokens
	res.ApplyBudgetLimit(DefaultModelContextBudget(res.ModelID))
}

func readTranscriptHeadHash(file *os.File, fileSize int64) uint64 {
	n := min(fileSize, int64(transcriptHeadHashBytes))
	if n <= 0 {
		return 0
	}
	var buf [transcriptHeadHashBytes]byte
	readN, err := file.ReadAt(buf[:n], 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0
	}
	h := fnv.New64a()
	_, _ = h.Write(buf[:readN])
	return h.Sum64()
}

func findTranscriptCompleteEnd(file *os.File, startOffset, fileSize int64) int64 {
	if fileSize <= startOffset {
		return startOffset
	}
	var last [1]byte
	if n, err := file.ReadAt(last[:], fileSize-1); (err == nil || errors.Is(err, io.EOF)) && n == 1 && last[0] == '\n' {
		return fileSize
	}
	const chunkSize int64 = 4096
	const maxBacktrack int64 = 64 * 1024
	minPos := max(startOffset, fileSize-maxBacktrack)
	var buf [chunkSize]byte
	for end := fileSize; end > minPos; {
		begin := max(minPos, end-chunkSize)
		n, err := file.ReadAt(buf[:end-begin], begin)
		if (err != nil && !errors.Is(err, io.EOF)) || n <= 0 {
			break
		}
		if idx := bytes.LastIndexByte(buf[:n], '\n'); idx >= 0 {
			return begin + int64(idx) + 1
		}
		end = begin
	}
	return startOffset
}

func hasPathTraversal(id string) bool {
	if id == "." || id == ".." || strings.Contains(id, "..") || strings.ContainsAny(id, `/\`) {
		return true
	}
	return filepath.Base(id) != id
}

// ResolveBrainTranscriptPath 在 brain/<id> 目录下按非空优先回退规则解析 transcript.jsonl 或 transcript_full.jsonl。
func ResolveBrainTranscriptPath(brainConvoDir string) (string, os.FileInfo, bool) {
	logsDir := filepath.Join(brainConvoDir, ".system_generated", "logs")
	transcript0 := filepath.Join(logsDir, TranscriptName)
	transcript1 := filepath.Join(logsDir, FullTranscriptName)
	info0, err0 := os.Stat(transcript0)
	if err0 == nil && info0.Mode().IsRegular() && info0.Size() > 0 {
		return transcript0, info0, true
	}
	if info1, err1 := os.Stat(transcript1); err1 == nil && info1.Mode().IsRegular() {
		return transcript1, info1, true
	}
	if err0 == nil && info0.Mode().IsRegular() {
		return transcript0, info0, true
	}
	return "", nil, false
}

func resolveSessionTranscriptPath(conversationID, appDataDir string) string {
	for _, root := range candidateSessionDataRoots(appDataDir) {
		var emptyFallback string
		for _, dir := range []string{filepath.Join(root, "brain", conversationID), filepath.Join(root, conversationID)} {
			if p, fi, ok := ResolveBrainTranscriptPath(dir); ok {
				if fi.Size() > 0 {
					return p
				}
				if emptyFallback == "" {
					emptyFallback = p
				}
			}
		}
		legacy := filepath.Join(root, "brain", conversationID, TranscriptName)
		if fi, err := os.Stat(legacy); err == nil && fi.Mode().IsRegular() {
			if fi.Size() > 0 {
				return legacy
			}
			if emptyFallback == "" {
				emptyFallback = legacy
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
		if envDir := strings.TrimSpace(os.Getenv(model.AppDataDirEnv)); envDir != "" {
			clean = envDir
		} else {
			home, err := os.UserHomeDir()
			if err != nil {
				home = "."
			}
			clean = filepath.Join(home, model.GeminiDirName, model.AppDataDirName)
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
	case strings.EqualFold(base, model.GeminiDirName):
		addRoot(filepath.Join(clean, model.AppDataDirName))
		addRoot(filepath.Join(clean, model.IDEDataDirName))
		addRoot(filepath.Join(clean, model.CLIDataDirName))
		addRoot(clean)
	case strings.EqualFold(base, "antigravity"):
		addRoot(clean)
		parent := filepath.Dir(clean)
		addRoot(filepath.Join(parent, model.IDEDataDirName))
		addRoot(filepath.Join(parent, model.CLIDataDirName))
	default:
		addRoot(clean)
	}
	return roots
}
