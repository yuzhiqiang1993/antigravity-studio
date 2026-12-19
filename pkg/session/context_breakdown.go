package session

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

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

const (
	maxTranscriptBreakdownCacheSize = 32
	transcriptLargeFileBytes        = 2 << 20 // 2 MiB
	transcriptLargeFileCooldown     = 2 * time.Second
	transcriptHeadHashBytes         = 512
)

// AnalyzeSessionContext 定位指定会话的 transcript.jsonl 并进行结构化上下文拆解统计。
// 当会话或转录文件不存在时，优雅返回空指标与默认参考预算而不报错。
func (r *Reader) AnalyzeSessionContext(ctx context.Context, conversationID string, appDataDir string) (*ContextBreakdownResult, error) {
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
	return r.AnalyzeTranscriptFile(ctx, cleanID, transcriptPath)
}

// AnalyzeTranscriptFile 直接流式解析指定 transcript.jsonl 路径并输出结构化上下文拆解结果。
// 文件缺失时返回空指标；单行超长（>64KB）或个别损坏 JSON 行不会中断整体解析。
func (r *Reader) AnalyzeTranscriptFile(ctx context.Context, conversationID string, transcriptPath string) (*ContextBreakdownResult, error) {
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
	now := r.now()

	r.transcriptBreakdownCacheMu.Lock()
	cached, hasCached := r.transcriptBreakdownCache[res.TranscriptPath]
	if hasCached && (cached.mtimeNano == mtimeNano && cached.size == fileSize ||
		(fileSize >= transcriptLargeFileBytes && now.Sub(cached.checkedAt) < transcriptLargeFileCooldown)) {
		cp := cached.result
		cp.ConversationID = res.ConversationID
		r.transcriptBreakdownCacheMu.Unlock()
		return &cp, nil
	}
	if flight := r.transcriptBreakdownFlights[res.TranscriptPath]; flight != nil {
		r.transcriptBreakdownCacheMu.Unlock()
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
	r.transcriptBreakdownFlights[res.TranscriptPath] = flight
	r.transcriptBreakdownCacheMu.Unlock()

	var (
		parsedRes ContextBreakdownResult
		parseErr  error
	)
	defer func() {
		r.transcriptBreakdownCacheMu.Lock()
		flight.result = parsedRes
		flight.err = parseErr
		if r.transcriptBreakdownFlights[res.TranscriptPath] == flight {
			delete(r.transcriptBreakdownFlights, res.TranscriptPath)
		}
		r.transcriptBreakdownCacheMu.Unlock()
		close(flight.done)
	}()

	parsedRes, parseErr = r.analyzeTranscriptFileFromDisk(ctx, res.ConversationID, res.TranscriptPath, mtimeNano, fileSize, cached, hasCached)
	if parseErr != nil {
		return nil, parseErr
	}
	return &parsedRes, nil
}

func (r *Reader) analyzeTranscriptFileFromDisk(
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

	r.transcriptBreakdownCacheMu.Lock()
	if _, exists := r.transcriptBreakdownCache[transcriptPath]; !exists && len(r.transcriptBreakdownCache) >= maxTranscriptBreakdownCacheSize {
		clear(r.transcriptBreakdownCache)
	}
	r.transcriptBreakdownCache[transcriptPath] = transcriptBreakdownCacheEntry{
		mtimeNano:    mtimeNano,
		size:         fileSize,
		parsedOffset: completeEnd,
		headHash:     headHash,
		checkedAt:    r.now(),
		buckets:      buckets,
		sawToolCalls: sawToolCalls,
		committed:    committed,
		result:       finalRes,
	}
	r.transcriptBreakdownCacheMu.Unlock()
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
