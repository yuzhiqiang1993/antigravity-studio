package store

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	_ "modernc.org/sqlite"
)

// parseTimestampMessage 解析 google.protobuf.Timestamp 消息 (field 1: seconds, field 2: nanos)。
// 1:1 对齐 CMP SqliteConversationReader.parseTimestampMessage。
func parseTimestampMessage(timestampBytes []byte) (int64, string) {
	if len(timestampBytes) == 0 {
		return 0, ""
	}
	fields, err := ReadProtoFields(timestampBytes)
	if err != nil {
		return 0, ""
	}
	secField := FindProtoField(fields, 1, wireVarint)
	if secField == nil || secField.Varint == 0 {
		return 0, ""
	}
	seconds := int64(secField.Varint)
	if seconds <= 0 {
		return 0, ""
	}
	var nanos int64
	if nanoField := FindProtoField(fields, 2, wireVarint); nanoField != nil {
		nanos = int64(nanoField.Varint)
	}
	if nanos < 0 || nanos > 999999999 {
		nanos = 0
	}
	epochMillis := seconds*1000 + nanos/1000000
	iso := time.Unix(seconds, nanos).UTC().Format(time.RFC3339Nano)
	return epochMillis, iso
}

// readCreatedAtTimestamp 从 chatFields 中提取 field 9 (time) -> field 4 (timestamp)。
// 1:1 对齐 CMP SqliteConversationReader.readCreatedAtTimestamp。
func readCreatedAtTimestamp(chatFields []ProtoField) (int64, string) {
	timeBytes := FindProtoField(chatFields, 9, wireLengthDelim)
	if timeBytes == nil || len(timeBytes.Bytes) == 0 {
		return 0, ""
	}
	timeFields, err := ReadProtoFields(timeBytes.Bytes)
	if err != nil {
		return 0, ""
	}
	tsField := FindProtoField(timeFields, 4, wireLengthDelim)
	if tsField == nil || len(tsField.Bytes) == 0 {
		return 0, ""
	}
	return parseTimestampMessage(tsField.Bytes)
}

// parseDurationMillis 解析 google.protobuf.Duration 消息 (field 1: seconds, field 2: nanos) 为毫秒。
func parseDurationMillis(durationBytes []byte) int64 {
	if len(durationBytes) == 0 {
		return 0
	}
	fields, err := ReadProtoFields(durationBytes)
	if err != nil {
		return 0
	}
	var seconds, nanos int64
	if secField := FindProtoField(fields, 1, wireVarint); secField != nil && secField.Varint <= math.MaxInt64 {
		seconds = int64(secField.Varint)
	}
	if nanoField := FindProtoField(fields, 2, wireVarint); nanoField != nil && nanoField.Varint <= 999_999_999 {
		nanos = int64(nanoField.Varint)
	}
	if seconds < 0 || nanos < 0 || seconds > (math.MaxInt64-nanos/1_000_000)/1000 {
		return 0
	}
	return seconds*1000 + nanos/1_000_000
}

// readStringMetadata 从 chatFields 的 field 20 (键值对数组) 中读取指定 key 的 string 值。
// 1:1 对齐 CMP SqliteConversationReader.readStringMetadata。
func readStringMetadata(chatFields []ProtoField, key string) string {
	for _, f := range chatFields {
		if f.Number == 20 && f.WireType == wireLengthDelim && len(f.Bytes) > 0 {
			pairFields, err := ReadProtoFields(f.Bytes)
			if err != nil {
				continue
			}
			kf := FindProtoField(pairFields, 1, wireLengthDelim)
			vf := FindProtoField(pairFields, 2, wireLengthDelim)
			if kf != nil && kf.AsString() == key && vf != nil {
				return strings.TrimSpace(vf.AsString())
			}
		}
	}
	return ""
}

// stepTimestampIndex 缓存 steps 表中的 step UUID 到时间戳的映射。
type stepTimestampIndex struct {
	byUuid  map[string]int64
	entries []ParsedEntry
}

// readStepInfo 从 steps 表中提取步骤级别的时间戳索引及步骤级用量。
// 1:1 对齐 CMP SqliteConversationReader.readStepInfo。
func readStepInfo(db *sql.DB, conversationID, appSource string, fallbackTs int64) stepTimestampIndex {
	idx := stepTimestampIndex{
		byUuid: make(map[string]int64),
	}

	rows, err := db.Query("SELECT idx, metadata FROM steps WHERE metadata IS NOT NULL ORDER BY idx ASC")
	if err != nil {
		return idx
	}
	defer rows.Close()

	for rows.Next() {
		var stepIdx int
		var metadataBlob []byte
		if err := rows.Scan(&stepIdx, &metadataBlob); err != nil || len(metadataBlob) == 0 {
			continue
		}

		fields, err := ReadProtoFields(metadataBlob)
		if err != nil {
			continue
		}

		var stepEpoch int64
		var stepIso string
		if tsField := FindProtoField(fields, 1, wireLengthDelim); tsField != nil && len(tsField.Bytes) > 0 {
			stepEpoch, stepIso = parseTimestampMessage(tsField.Bytes)
		}

		var stepID string
		if sidField := FindProtoField(fields, 12, wireLengthDelim); sidField != nil && len(sidField.Bytes) > 0 {
			stepID = strings.TrimSpace(sidField.AsString())
		}

		if stepEpoch > 0 && stepID != "" {
			idx.byUuid[stepID] = stepEpoch
		}

		// 无 usage 的普通步骤不是生成调用；显式存在但损坏/缺字段的 usage 则保留不完整标记。
		if uField := FindProtoField(fields, 9, wireLengthDelim); uField != nil {
			uFields, usageErr := ReadProtoFields(uField.Bytes)
			entry := readConversationUsage(uFields)
			entry.UsageIncomplete = entry.UsageIncomplete || usageErr != nil
			entry.RecordID = fmt.Sprintf("%s:%s:steps:%d", appSource, conversationID, stepIdx)
			entry.ConversationID, entry.AppSource = conversationID, appSource
			if entry.ResponseID == "" {
				entry.ResponseID = fmt.Sprintf("steps-%d", stepIdx)
			}
			if strongUsageResponseID(entry.ResponseID) == "" {
				entry.UsageIncomplete = true
			}
			if modelEnum := FindProtoField(uFields, 1, wireVarint); modelEnum != nil && modelEnum.Varint >= 1000 && modelEnum.Varint <= math.MaxInt32 {
				entry.RawModelID = fmt.Sprintf("MODEL_PLACEHOLDER_M%d", modelEnum.Varint-1000)
			}
			entry.ModelID, entry.DisplayName = ResolveModelIdentity(entry.RawModelID, entry.RawDisplayName)
			entry.IdentityUncertain = usageIdentityUncertain(entry.RawModelID)
			entry.TimeEstimated = stepEpoch <= 0
			if entry.TimeEstimated {
				stepEpoch = fallbackTs
				stepIso = time.UnixMilli(stepEpoch).UTC().Format(time.RFC3339Nano)
			}
			entry.EpochMillis, entry.Timestamp = stepEpoch, stepIso
			idx.entries = append(idx.entries, entry)
		}
	}

	return idx
}

// resolveBrainTitleAndSource 解析会话标题与客户端来源（检查 brain 目录与 custom-meta.json/task.md）。
// 1:1 对齐 CMP SqliteConversationReader.resolveBrainTitle 与 UsageLogScanner.resolveEffectiveAppSource。
func resolveBrainTitleAndSource(dbPath, conversationID, defaultAppSource string) (string, string) {
	convDir := filepath.Dir(dbPath)
	rootDir := filepath.Dir(convDir)
	brainDir := filepath.Join(rootDir, "brain", conversationID)
	return resolveBrainTitleAndSourceFromBrainDir(brainDir, conversationID, defaultAppSource)
}

func resolveBrainTitleAndSourceFromBrainDir(brainDir, conversationID, defaultAppSource string) (string, string) {
	shortID := conversationID
	if len(conversationID) > 8 {
		shortID = conversationID[:8]
	}
	defaultTitle := fmt.Sprintf("会话 %s", shortID)
	title := defaultTitle
	appSource := defaultAppSource

	// 1. 读取 custom-meta.json 与宿主实时注解，按更新时间裁决
	var customUpdatedAt int64
	customMetaPath := filepath.Join(brainDir, "custom-meta.json")
	if data, err := os.ReadFile(customMetaPath); err == nil && len(data) > 0 {
		var meta struct {
			CustomTitle    string `json:"customTitle"`
			Title          string `json:"title"`
			TitleUpdatedAt int64  `json:"titleUpdatedAt"`
			UpdatedAt      int64  `json:"updatedAt"`
			HostClient     string `json:"hostClient"`
		}
		if err := json.Unmarshal(data, &meta); err == nil {
			if strings.TrimSpace(meta.CustomTitle) != "" {
				title = strings.TrimSpace(meta.CustomTitle)
			} else if strings.TrimSpace(meta.Title) != "" {
				title = strings.TrimSpace(meta.Title)
			}
			if meta.TitleUpdatedAt > 0 {
				customUpdatedAt = meta.TitleUpdatedAt
			} else if meta.UpdatedAt > 0 {
				customUpdatedAt = meta.UpdatedAt
			}
			if strings.EqualFold(meta.HostClient, "vscode") {
				appSource = "vscode"
			}
		}
	}
	if strings.EqualFold(filepath.Base(filepath.Dir(brainDir)), "brain") {
		rootDir := filepath.Dir(filepath.Dir(brainDir))
		if annTitle, annModMs := session.ReadAnnotationTitle(rootDir, conversationID); annTitle != "" {
			if title == defaultTitle || (customUpdatedAt > 0 && annModMs > customUpdatedAt) {
				title = annTitle
			}
		}
	}

	// 2. 检查 task.md 提取第一行作为标题
	if title == defaultTitle {
		taskPath := filepath.Join(brainDir, "task.md")
		if file, err := os.Open(taskPath); err == nil {
			defer file.Close()
			reader := bufio.NewReader(file)
			for {
				line, err := reader.ReadString('\n')
				if err != nil && !errors.Is(err, io.EOF) {
					break
				}
				line = strings.TrimSpace(line)
				line = strings.TrimPrefix(line, "#")
				line = strings.TrimSpace(line)
				if line != "" {
					if len([]rune(line)) > 40 {
						title = string([]rune(line)[:40])
					} else {
						title = strings.Clone(line)
					}
					break
				}
				if err != nil {
					break
				}
			}
		}
	}

	return title, appSource
}

func resolveEffectiveBrainAppSource(brainDir, defaultAppSource string) string {
	if !strings.EqualFold(defaultAppSource, "standalone") {
		return defaultAppSource
	}
	customMetaPath := filepath.Join(brainDir, "custom-meta.json")
	if data, err := os.ReadFile(customMetaPath); err == nil && len(data) > 0 {
		var meta struct {
			HostClient string `json:"hostClient"`
		}
		if json.Unmarshal(data, &meta) == nil && strings.EqualFold(meta.HostClient, "vscode") {
			return "vscode"
		}
	}
	return defaultAppSource
}

func resolveBrainTranscriptPath(brainConvoDir string) (string, os.FileInfo, bool) {
	logsDir := filepath.Join(brainConvoDir, ".system_generated", "logs")
	transcript0 := filepath.Join(logsDir, "transcript.jsonl")
	transcript1 := filepath.Join(logsDir, "transcript_full.jsonl")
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

func hasFallbackTranscript(dbPath, conversationID string) bool {
	convDir := filepath.Dir(dbPath)
	if !strings.EqualFold(filepath.Base(convDir), "conversations") {
		return false
	}
	brainConvoDir := filepath.Join(filepath.Dir(convDir), "brain", conversationID)
	_, info, ok := resolveBrainTranscriptPath(brainConvoDir)
	return ok && info != nil && info.Size() > 0
}

func readFallbackTranscript(dbPath, conversationID, appSource string) ([]ParsedEntry, string, bool) {
	convDir := filepath.Dir(dbPath)
	if !strings.EqualFold(filepath.Base(convDir), "conversations") {
		return nil, "", false
	}
	brainConvoDir := filepath.Join(filepath.Dir(convDir), "brain", conversationID)
	transcriptPath, info, ok := resolveBrainTranscriptPath(brainConvoDir)
	if !ok || info == nil || info.Size() == 0 {
		return nil, "", false
	}
	entries, title, err := ReadTranscriptEntries(transcriptPath, conversationID, appSource)
	if err != nil || len(entries) == 0 {
		return nil, "", false
	}
	return entries, title, true
}

// readConversationUsage 按 presence 而非数值/字段顺序选取 output。
func readConversationUsage(fields []ProtoField) ParsedEntry {
	var entry ParsedEntry
	readCount := func(number int, required bool) int64 {
		field := FindProtoField(fields, number, wireVarint)
		if field == nil {
			entry.UsageIncomplete = entry.UsageIncomplete || required
			for _, f := range fields {
				if f.Number == number { // 字段存在但 wire type 不正确，不能当作省略的零值。
					entry.UsageIncomplete = true
				}
			}
			return 0
		}
		if field.Varint > math.MaxInt64 {
			entry.UsageIncomplete = true
			return 0
		}
		return int64(field.Varint)
	}
	entry.Input = readCount(2, true)
	entry.CacheRead = readCount(5, false)
	entry.CacheWrite = readCount(4, false)
	entry.Reasoning = readCount(9, false)
	if FindProtoField(fields, 10, wireVarint) != nil {
		entry.Output = readCount(10, true)
		if FindProtoField(fields, 3, wireVarint) != nil {
			totalOutput := readCount(3, false)
			if entry.Output > totalOutput || entry.Reasoning != totalOutput-entry.Output {
				entry.UsageIncomplete = true
			}
		}
	} else {
		readCount(10, false)
		entry.Output = readCount(3, true)
		if entry.Output < entry.Reasoning {
			entry.Output = 0
			entry.UsageIncomplete = true
		} else {
			entry.Output -= entry.Reasoning
		}
	}
	for _, count := range []*int64{&entry.Input, &entry.Output, &entry.CacheRead, &entry.CacheWrite, &entry.Reasoning} {
		if *count > math.MaxInt64-entry.TotalTokens {
			// 保留可验证的非负部分，避免溢出污染整份用量。
			*count = 0
			entry.UsageIncomplete = true
		}
		entry.TotalTokens += *count
	}
	for _, number := range []int{11, 7} {
		if field := FindProtoField(fields, number, wireLengthDelim); field != nil {
			if id := strings.TrimSpace(field.AsString()); id != "" {
				entry.ResponseID = id
				break
			}
		}
	}
	return entry
}

func strongUsageResponseID(id string) string {
	id = strings.TrimSpace(id)
	if strings.HasPrefix(id, "steps-") || strings.HasPrefix(id, "cli-gen-") || strings.HasPrefix(id, "transcript-") {
		return ""
	}
	return id
}

// 重复响应整条选优，不能从不同快照拼接 token 分量制造一条不存在的调用。
func usageEntryQuality(entry ParsedEntry) int {
	quality := 0
	if !entry.UsageIncomplete {
		quality += 8
	}
	if !entry.IdentityUncertain && entry.ModelID != "" && entry.ModelID != "unknown" {
		quality += 4
	}
	if !entry.TimeEstimated {
		quality += 2
	}
	if entry.RawDisplayName != "" {
		quality++
	}
	return quality
}

func usageTokenCountsEqual(a, b ParsedEntry) bool {
	return a.Input == b.Input && a.Output == b.Output &&
		a.CacheRead == b.CacheRead && a.CacheWrite == b.CacheWrite &&
		a.Reasoning == b.Reasoning && a.Unattributed == b.Unattributed &&
		a.TotalTokens == b.TotalTokens
}

type usageMergeEvidence struct {
	knownModelID                    string
	usageConflict, identityConflict bool
}

func (e *usageMergeEvidence) observe(winner *ParsedEntry, entry ParsedEntry, duplicate bool) {
	if duplicate {
		e.usageConflict = e.usageConflict || !usageTokenCountsEqual(*winner, entry)
		if usageEntryQuality(entry) > usageEntryQuality(*winner) {
			*winner = entry
		}
	}
	e.usageConflict = e.usageConflict || entry.UsageConflict
	e.identityConflict = e.identityConflict || entry.IdentityConflict
	// A losing observation can still prove a model conflict.
	known := entry.ObservedModelID
	if known == "" && !entry.IdentityUncertain && entry.ModelID != "unknown" {
		known = entry.ModelID
	}
	if known != "" {
		e.identityConflict = e.identityConflict || e.knownModelID != "" && e.knownModelID != known
		if e.knownModelID == "" {
			e.knownModelID = known
		}
	}
}

// Apply evidence after selection, so conflicts neither change candidate quality
// nor get overwritten by a later winner.
func (e usageMergeEvidence) apply(entry *ParsedEntry) {
	entry.UsageConflict = e.usageConflict
	entry.IdentityConflict = e.identityConflict
	entry.ObservedModelID = e.knownModelID
	entry.UsageIncomplete = entry.UsageIncomplete || e.usageConflict
	entry.IdentityUncertain = entry.IdentityUncertain || e.identityConflict
}

func mergeConversationUsage(genEntries, stepEntries []ParsedEntry) []ParsedEntry {
	combined := make([]ParsedEntry, 0, len(genEntries)+len(stepEntries))
	type responseEvidence struct {
		usageMergeEvidence
		index int
	}
	seen := make(map[string]responseEvidence)
	appendEntry := func(entry ParsedEntry) {
		id := strongUsageResponseID(entry.ResponseID)
		if id == "" {
			combined = append(combined, entry)
			return
		}
		evidence, exists := seen[id]
		if !exists {
			evidence.index = len(combined)
			combined = append(combined, entry)
		}
		evidence.observe(&combined[evidence.index], entry, exists)
		seen[id] = evidence
	}
	genHasWeakID := false
	for _, entry := range genEntries {
		genHasWeakID = genHasWeakID || strongUsageResponseID(entry.ResponseID) == ""
		appendEntry(entry)
	}
	ambiguousSteps := false
	for _, entry := range stepEntries {
		id := strongUsageResponseID(entry.ResponseID)
		_, matched := seen[id]
		if len(genEntries) > 0 && !matched && (id == "" || genHasWeakID) {
			// 无跨表关联时采用 gen_metadata 主源，不用 token/时间相似性猜测。
			// 这可能漏计独立 step，故保留主源也必须暴露不完整状态。
			ambiguousSteps = true
			continue
		}
		if id == "" {
			entry.UsageIncomplete = true
		}
		appendEntry(entry)
	}
	for _, evidence := range seen {
		evidence.apply(&combined[evidence.index])
	}
	if ambiguousSteps {
		for i := range combined {
			combined[i].UsageIncomplete = true
		}
	}
	return combined
}

// ReadConversationEntries 从指定会话 SQLite 数据库（conversations/<id>.db）
// 中提取全部有效的用量条目（1:1 对齐 CMP SqliteConversationReader.readConversationDb 与 UsageLogScanner fallback）。
func ReadConversationEntries(dbPath string, conversationID string, appSource string) ([]ParsedEntry, string, error) {
	session.ConversationFilesMu.RLock()
	defer session.ConversationFilesMu.RUnlock()

	fi, err := os.Stat(dbPath)
	if err != nil {
		return nil, "", err
	}
	if fi.Size() == 0 {
		if fbEntries, fbTitle, ok := readFallbackTranscript(dbPath, conversationID, appSource); ok {
			return fbEntries, fbTitle, nil
		}
		return nil, "", fmt.Errorf("empty conversation database: %s", dbPath)
	}

	fallbackTs := fi.ModTime().UnixMilli()
	title, resolvedSource := resolveBrainTitleAndSource(dbPath, conversationID, appSource)

	db, err := sql.Open("sqlite", usageReadOnlyDSN(dbPath))
	if err != nil {
		if fbEntries, fbTitle, ok := readFallbackTranscript(dbPath, conversationID, appSource); ok {
			return fbEntries, fbTitle, nil
		}
		return nil, title, err
	}
	defer db.Close()

	// 1. 读取 steps 表的时间戳索引及用量
	stepIndex := readStepInfo(db, conversationID, resolvedSource, fallbackTs)

	// 2. 读取 gen_metadata 表（支持双游标增量解析与 Undo 回退自愈）
	decodedRows, err := readGenMetadataRows(db, dbPath)
	if err != nil {
		_ = db.Close()
		// 若 gen_metadata 失败但 steps 中有记录，仍返回 steps 结果
		if len(stepIndex.entries) > 0 {
			return enrichConversationEntriesWithTranscript(mergeConversationUsage(nil, stepIndex.entries), dbPath, conversationID, appSource), title, nil
		}
		if fbEntries, fbTitle, ok := readFallbackTranscript(dbPath, conversationID, appSource); ok {
			return fbEntries, fbTitle, nil
		}
		return nil, title, err
	}
	_ = db.Close()

	genEntries := make([]ParsedEntry, 0, len(decodedRows))
	for _, row := range decodedRows {
		if !row.valid {
			continue
		}
		entry := row.baseEntry
		entry.RecordID = fmt.Sprintf("%s:%s:gen_metadata:%d", resolvedSource, conversationID, row.idx)
		entry.ConversationID, entry.AppSource = conversationID, resolvedSource

		// 时间戳提取（严格对齐 CMP SqliteConversationReader.readCreatedAtTimestamp）:
		// 1) 优先从 chatFields[9][4] 提取消息创建绝对时间戳
		// 2) 其次根据 topStepId 从 stepIndex.byUuid 提取
		// 3) 兜底采用文件修改时间戳；两表 idx 是局部序号，不是可靠关联。
		epochMillis, iso := row.createdEpoch, row.createdISO
		if epochMillis <= 0 && row.topStepID != "" {
			if ep, ok := stepIndex.byUuid[row.topStepID]; ok && ep > 0 {
				epochMillis = ep
			}
		}
		entry.TimeEstimated = epochMillis <= 0
		if entry.TimeEstimated {
			epochMillis = fallbackTs
		}
		if iso == "" {
			iso = time.UnixMilli(epochMillis).UTC().Format(time.RFC3339Nano)
		}

		entry.EpochMillis, entry.Timestamp = epochMillis, iso
		genEntries = append(genEntries, entry)
	}
	merged := mergeConversationUsage(genEntries, stepIndex.entries)
	if len(merged) == 0 {
		if fbEntries, fbTitle, ok := readFallbackTranscript(dbPath, conversationID, appSource); ok {
			return fbEntries, fbTitle, nil
		}
	}
	return enrichConversationEntriesWithTranscript(merged, dbPath, conversationID, appSource), title, nil
}

type decodedGenMetadataRow struct {
	idx          int
	dataHash     uint64
	valid        bool
	topStepID    string
	baseEntry    ParsedEntry
	createdEpoch int64
	createdISO   string
}

type incrementalGenState struct {
	maxIdx int
	rows   []decodedGenMetadataRow
}

const maxIncrementalGenCacheSize = 32

var (
	incrementalGenMu    sync.Mutex
	incrementalGenCache = make(map[string]incrementalGenState)
)

func hashGenBlob(blob []byte) uint64 {
	h := fnv.New64a()
	_, _ = h.Write(blob)
	return h.Sum64()
}

func decodeGenMetadataRow(idx int, blob []byte) decodedGenMetadataRow {
	out := decodedGenMetadataRow{
		idx:      idx,
		dataHash: hashGenBlob(blob),
	}
	if len(blob) == 0 {
		return out
	}
	topFields, err := ReadProtoFields(blob)
	if err != nil {
		return out
	}
	if sf := FindProtoField(topFields, 4, wireLengthDelim); sf != nil && len(sf.Bytes) > 0 {
		out.topStepID = strings.TrimSpace(sf.AsString())
	}
	chatModelField := FindProtoField(topFields, 1, wireLengthDelim)
	if chatModelField == nil || len(chatModelField.Bytes) == 0 {
		return out
	}
	chatFields, err := ReadProtoFields(chatModelField.Bytes)
	if err != nil {
		return out
	}

	// chat_model field 4 = usage；缺失时保留调用，不能把缺失当作完整的零值。
	var usageFields []ProtoField
	var usageErr error
	if usageField := FindProtoField(chatFields, 4, wireLengthDelim); usageField != nil {
		usageFields, usageErr = ReadProtoFields(usageField.Bytes)
	}
	entry := readConversationUsage(usageFields)
	entry.UsageIncomplete = entry.UsageIncomplete || usageErr != nil
	if entry.ResponseID == "" {
		entry.ResponseID = fmt.Sprintf("cli-gen-%d", idx)
	}

	// 提取流式首字耗时 (field 11: TTFT Duration) 与流式生成耗时 (field 12: Stream Duration)
	if ttftField := FindProtoField(chatFields, 11, wireLengthDelim); ttftField != nil {
		entry.FirstTokenMs = parseDurationMillis(ttftField.Bytes)
	}
	if streamField := FindProtoField(chatFields, 12, wireLengthDelim); streamField != nil {
		entry.StreamDurationMs = parseDurationMillis(streamField.Bytes)
	}

	// 原始字段单独保存；缺失身份由 resolver 返回 unknown，不能默认 Flash。
	var modelID, dispName string
	if rf := FindProtoField(chatFields, 19, wireLengthDelim); rf != nil && len(rf.Bytes) > 0 {
		modelID = rf.AsString()
	}
	if df := FindProtoField(chatFields, 21, wireLengthDelim); df != nil && len(df.Bytes) > 0 {
		dispName = df.AsString()
	}
	if strings.TrimSpace(modelID) == "" {
		if runtimeModel := readStringMetadata(chatFields, "model_enum"); runtimeModel != "" {
			modelID = runtimeModel
		}
	}
	entry.RawModelID, entry.RawDisplayName = modelID, dispName
	entry.ModelID, entry.DisplayName = ResolveModelIdentity(modelID, dispName)
	entry.IdentityUncertain = usageIdentityUncertain(modelID)

	out.createdEpoch, out.createdISO = readCreatedAtTimestamp(chatFields)
	out.baseEntry = entry
	out.valid = true
	return out
}

func scanGenMetadataQuery(rows *sql.Rows) ([]decodedGenMetadataRow, error) {
	defer rows.Close()
	var result []decodedGenMetadataRow
	for rows.Next() {
		var idx int
		var blob []byte
		if err := rows.Scan(&idx, &blob); err != nil {
			continue
		}
		result = append(result, decodeGenMetadataRow(idx, blob))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func readGenMetadataRows(db *sql.DB, dbPath string) ([]decodedGenMetadataRow, error) {
	var rowCount, maxIdx int
	if err := db.QueryRow("SELECT COUNT(*), COALESCE(MAX(idx), -1) FROM gen_metadata").Scan(&rowCount, &maxIdx); err != nil {
		return nil, err
	}
	if rowCount == 0 || maxIdx < 0 {
		incrementalGenMu.Lock()
		delete(incrementalGenCache, dbPath)
		incrementalGenMu.Unlock()
		return nil, nil
	}

	incrementalGenMu.Lock()
	prev, hasPrev := incrementalGenCache[dbPath]
	incrementalGenMu.Unlock()

	if hasPrev && len(prev.rows) >= 2 && rowCount >= len(prev.rows) && maxIdx >= prev.maxIdx {
		anchorPos := len(prev.rows) - 2
		anchorRow := prev.rows[anchorPos]
		firstMatched := true
		if anchorPos > 0 {
			var firstBlob []byte
			if err := db.QueryRow("SELECT data FROM gen_metadata WHERE idx = ? LIMIT 1", prev.rows[0].idx).Scan(&firstBlob); err != nil || hashGenBlob(firstBlob) != prev.rows[0].dataHash {
				firstMatched = false
			}
		}
		if firstMatched {
			deltaQuery, err := db.Query("SELECT idx, data FROM gen_metadata WHERE idx >= ? ORDER BY idx ASC", anchorRow.idx)
			if err == nil {
				deltaRows, scanErr := scanGenMetadataQuery(deltaQuery)
				if scanErr == nil && len(deltaRows) > 0 &&
					deltaRows[0].idx == anchorRow.idx &&
					deltaRows[0].dataHash == anchorRow.dataHash &&
					anchorPos+len(deltaRows) == rowCount {
					merged := make([]decodedGenMetadataRow, 0, rowCount)
					merged = append(merged, prev.rows[:anchorPos]...)
					merged = append(merged, deltaRows...)
					saveIncrementalGenState(dbPath, incrementalGenState{
						maxIdx: merged[len(merged)-1].idx,
						rows:   merged,
					})
					return merged, nil
				}
			}
		}
	}

	fullQuery, err := db.Query("SELECT idx, data FROM gen_metadata ORDER BY idx ASC")
	if err != nil {
		return nil, err
	}
	allRows, err := scanGenMetadataQuery(fullQuery)
	if err != nil {
		return nil, err
	}
	if len(allRows) == rowCount && len(allRows) > 0 {
		saveIncrementalGenState(dbPath, incrementalGenState{
			maxIdx: allRows[len(allRows)-1].idx,
			rows:   allRows,
		})
	} else {
		incrementalGenMu.Lock()
		delete(incrementalGenCache, dbPath)
		incrementalGenMu.Unlock()
	}
	return allRows, nil
}

func saveIncrementalGenState(dbPath string, state incrementalGenState) {
	incrementalGenMu.Lock()
	defer incrementalGenMu.Unlock()
	if _, exists := incrementalGenCache[dbPath]; !exists && len(incrementalGenCache) >= maxIncrementalGenCacheSize {
		for k := range incrementalGenCache {
			delete(incrementalGenCache, k)
			break
		}
	}
	incrementalGenCache[dbPath] = state
}

func clearIncrementalGenCache() {
	incrementalGenMu.Lock()
	clear(incrementalGenCache)
	incrementalGenMu.Unlock()
}

// enrichConversationEntriesWithTranscript 当 SQLite 条目存在不完整记录时，
// 按强 ResponseID 从同会话 transcript.jsonl 优选补全（对齐 CMP UsageLogScanner.readFallbackTranscript）。
func enrichConversationEntriesWithTranscript(entries []ParsedEntry, dbPath, conversationID, appSource string) []ParsedEntry {
	needsFallback := false
	for _, entry := range entries {
		if (entry.UsageIncomplete || entry.IdentityUncertain || entry.TimeEstimated) && strongUsageResponseID(entry.ResponseID) != "" {
			needsFallback = true
			break
		}
	}
	if !needsFallback {
		return entries
	}
	fbEntries, _, ok := readFallbackTranscript(dbPath, conversationID, appSource)
	if !ok || len(fbEntries) == 0 {
		return entries
	}
	byID := make(map[string]ParsedEntry, len(fbEntries))
	for _, fb := range fbEntries {
		if id := strongUsageResponseID(fb.ResponseID); id != "" {
			if existing, exists := byID[id]; !exists || usageEntryQuality(fb) > usageEntryQuality(existing) {
				byID[id] = fb
			}
		}
	}
	if len(byID) == 0 {
		return entries
	}
	for i := range entries {
		id := strongUsageResponseID(entries[i].ResponseID)
		if id == "" {
			continue
		}
		fb, exists := byID[id]
		if !exists {
			continue
		}
		old := entries[i]
		usageConflict := old.UsageConflict || fb.UsageConflict || (!old.UsageIncomplete && !fb.UsageIncomplete && !usageTokenCountsEqual(old, fb))
		knownOld := old.ObservedModelID
		if knownOld == "" && !old.IdentityUncertain && old.ModelID != "unknown" {
			knownOld = old.ModelID
		}
		knownFb := fb.ObservedModelID
		if knownFb == "" && !fb.IdentityUncertain && fb.ModelID != "unknown" {
			knownFb = fb.ModelID
		}
		identityConflict := old.IdentityConflict || fb.IdentityConflict || (knownOld != "" && knownFb != "" && knownOld != knownFb)
		winner := old
		if usageEntryQuality(fb) > usageEntryQuality(old) {
			winner = fb
		}
		if knownOld != "" {
			winner.ObservedModelID = knownOld
		} else if knownFb != "" {
			winner.ObservedModelID = knownFb
		}
		winner.UsageConflict = usageConflict
		winner.IdentityConflict = identityConflict
		winner.UsageIncomplete = winner.UsageIncomplete || usageConflict
		winner.IdentityUncertain = winner.IdentityUncertain || identityConflict
		entries[i] = winner
	}
	return entries
}

// ReadTranscriptEntries 从 brain/<id>/.system_generated/logs/transcript.jsonl (或 transcript_full.jsonl)
// 流式提取会话用量条目（1:1 对齐 CMP UsageExtractor.extractEntriesFromTranscript）。
func ReadTranscriptEntries(transcriptPath string, conversationID string, appSource string) ([]ParsedEntry, string, error) {
	fi, err := os.Stat(transcriptPath)
	if err != nil {
		return nil, "", err
	}
	if !fi.Mode().IsRegular() {
		return nil, "", fmt.Errorf("transcript is not a regular file: %s", transcriptPath)
	}

	brainDir := resolveBrainDirFromTranscriptPath(transcriptPath, conversationID)
	title, resolvedSource := resolveBrainTitleAndSourceFromBrainDir(brainDir, conversationID, appSource)

	file, err := os.Open(transcriptPath)
	if err != nil {
		return nil, title, err
	}
	defer file.Close()
	if fi.Size() == 0 {
		return nil, title, nil
	}

	fallbackTs := fi.ModTime().UnixMilli()
	reader := bufio.NewReaderSize(file, 64*1024)
	var rawEntries []ParsedEntry
	lineNum := 0
	for {
		line, readErr := reader.ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return nil, title, readErr
		}
		lineNum++
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "{") && containsTranscriptUsageKeyword(trimmed) {
			extracted := parseTranscriptUsageLine(trimmed, conversationID, resolvedSource, fallbackTs, lineNum)
			rawEntries = append(rawEntries, extracted...)
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
	}
	if len(rawEntries) == 0 {
		return nil, title, nil
	}
	return mergeConversationUsage(rawEntries, nil), title, nil
}

func resolveBrainDirFromTranscriptPath(transcriptPath, conversationID string) string {
	logsDir := filepath.Dir(transcriptPath)
	sysDir := filepath.Dir(logsDir)
	if strings.EqualFold(filepath.Base(logsDir), "logs") && strings.EqualFold(filepath.Base(sysDir), ".system_generated") {
		return filepath.Dir(sysDir)
	}
	return filepath.Join(filepath.Dir(logsDir), "brain", conversationID)
}

func containsTranscriptUsageKeyword(s string) bool {
	lower := strings.ToLower(s)
	return strings.Contains(lower, "usage") ||
		strings.Contains(lower, "tokens") ||
		strings.Contains(lower, "tool_calls") ||
		strings.Contains(lower, "toolcalls")
}

type transcriptUsageContext struct {
	usage     map[string]any
	container map[string]any
}

func findTranscriptUsageContext(obj map[string]any) *transcriptUsageContext {
	usageKeys := []string{"usage", "model_usage", "modelUsage", "usage_metadata", "usageMetadata"}
	if meta, ok := obj["metadata"].(map[string]any); ok {
		for _, k := range usageKeys {
			if u, ok := meta[k].(map[string]any); ok {
				return &transcriptUsageContext{usage: u, container: meta}
			}
		}
	}
	for _, k := range usageKeys {
		if u, ok := obj[k].(map[string]any); ok {
			return &transcriptUsageContext{usage: u, container: obj}
		}
	}
	for _, ck := range []string{"chat_model", "chatModel"} {
		if chat, ok := obj[ck].(map[string]any); ok {
			for _, k := range usageKeys {
				if u, ok := chat[k].(map[string]any); ok {
					return &transcriptUsageContext{usage: u, container: chat}
				}
			}
		}
	}
	return nil
}

func parseTranscriptUsageLine(line, conversationID, appSource string, fallbackTs int64, lineNum int) []ParsedEntry {
	dec := json.NewDecoder(strings.NewReader(line))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil || len(obj) == 0 {
		return nil
	}

	var contexts []transcriptUsageContext
	if primary := findTranscriptUsageContext(obj); primary != nil {
		contexts = append(contexts, *primary)
	}
	for _, tk := range []string{"tool_calls", "toolCalls"} {
		if arr, ok := obj[tk].([]any); ok {
			for _, item := range arr {
				if tcObj, ok := item.(map[string]any); ok {
					if ctx := findTranscriptUsageContext(tcObj); ctx != nil {
						contexts = append(contexts, *ctx)
					}
				}
			}
		}
	}
	if len(contexts) == 0 {
		return nil
	}

	var results []ParsedEntry
	for idx, ctx := range contexts {
		entry, ok := buildTranscriptParsedEntry(ctx.usage, ctx.container, obj, conversationID, appSource, fallbackTs, lineNum, idx)
		if ok {
			results = append(results, entry)
		}
	}
	return results
}

type transcriptTokenField struct {
	value int64
	known bool
}

func readTranscriptTokenField(m map[string]any, keys ...string) transcriptTokenField {
	for _, k := range keys {
		raw, exists := m[k]
		if !exists || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case json.Number:
			if i, err := v.Int64(); err == nil && i >= 0 {
				return transcriptTokenField{value: i, known: true}
			}
			if f, err := v.Float64(); err == nil && f >= 0 && f <= math.MaxInt64 {
				return transcriptTokenField{value: int64(f), known: true}
			}
		case float64:
			if v >= 0 && v <= math.MaxInt64 {
				return transcriptTokenField{value: int64(v), known: true}
			}
		case string:
			if i, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && i >= 0 {
				return transcriptTokenField{value: i, known: true}
			}
		}
	}
	return transcriptTokenField{}
}

func readNestedTranscriptTokenField(m map[string]any, parentKeys []string, childKeys []string) transcriptTokenField {
	for _, pk := range parentKeys {
		if child, ok := m[pk].(map[string]any); ok {
			if f := readTranscriptTokenField(child, childKeys...); f.known {
				return f
			}
		}
	}
	return transcriptTokenField{}
}

func firstKnownTranscriptField(fields ...transcriptTokenField) transcriptTokenField {
	for _, f := range fields {
		if f.known {
			return f
		}
	}
	return transcriptTokenField{}
}

func readTranscriptString(maps []*map[string]any, keys ...string) string {
	for _, mp := range maps {
		if mp == nil || *mp == nil {
			continue
		}
		m := *mp
		for _, k := range keys {
			raw, exists := m[k]
			if !exists || raw == nil {
				continue
			}
			switch v := raw.(type) {
			case string:
				if s := strings.TrimSpace(v); s != "" {
					return s
				}
			case json.Number:
				if s := strings.TrimSpace(v.String()); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

func buildTranscriptParsedEntry(usage, container, root map[string]any, conversationID, appSource string, fallbackTs int64, lineNum, callIdx int) (ParsedEntry, bool) {
	reportedInput := readTranscriptTokenField(usage,
		"input_tokens", "inputTokens", "prompt_tokens", "promptTokens", "prompt_token_count", "promptTokenCount", "input")
	aggregateOutput := readTranscriptTokenField(usage,
		"output_tokens", "outputTokens", "completion_tokens", "completionTokens", "output")
	responseOutput := readTranscriptTokenField(usage,
		"response_output_tokens", "responseOutputTokens", "candidates_token_count", "candidatesTokenCount")
	flatCacheRead := readTranscriptTokenField(usage,
		"cache_read_tokens", "cacheReadTokens", "cache_read_input_tokens", "cacheReadInputTokens", "cache_read")
	detailedCacheRead := readNestedTranscriptTokenField(usage,
		[]string{"input_tokens_details", "inputTokensDetails", "prompt_tokens_details", "promptTokensDetails"},
		[]string{"cached_tokens", "cachedTokens"})
	geminiCacheRead := readTranscriptTokenField(usage, "cached_content_token_count", "cachedContentTokenCount")
	rawCacheRead := firstKnownTranscriptField(flatCacheRead, detailedCacheRead, geminiCacheRead)
	rawCacheWrite := readTranscriptTokenField(usage,
		"cache_write_tokens", "cacheWriteTokens", "cache_creation_input_tokens", "cacheCreationInputTokens", "cache_write")
	flatReasoning := readTranscriptTokenField(usage,
		"thinking_output_tokens", "thinkingOutputTokens", "reasoning_tokens", "reasoningTokens",
		"thoughts_token_count", "thoughtsTokenCount", "thinking")
	detailedReasoning := readNestedTranscriptTokenField(usage,
		[]string{"completion_tokens_details", "completionTokensDetails", "output_tokens_details", "outputTokensDetails"},
		[]string{"reasoning_tokens", "reasoningTokens"})
	rawReasoning := firstKnownTranscriptField(flatReasoning, detailedReasoning)
	reportedTotal := readTranscriptTokenField(usage,
		"total_tokens", "totalTokens", "total_token_count", "totalTokenCount")

	anyKnown := reportedInput.known || aggregateOutput.known || responseOutput.known ||
		rawCacheRead.known || rawCacheWrite.known || rawReasoning.known || reportedTotal.known
	if !anyKnown {
		return ParsedEntry{}, false
	}

	rawOutput := firstKnownTranscriptField(responseOutput, aggregateOutput)
	inputIncludesCache := !flatCacheRead.known && !rawCacheWrite.known && (detailedCacheRead.known || geminiCacheRead.known)
	inputValue := reportedInput.value
	if inputIncludesCache {
		if inputValue >= rawCacheRead.value {
			inputValue -= rawCacheRead.value
		} else {
			inputValue = 0
		}
	}

	outputIncludesReasoning := !responseOutput.known && aggregateOutput.known && rawReasoning.known &&
		(!reportedTotal.known ||
			reportedTotal.value == inputValue+rawCacheRead.value+rawCacheWrite.value+aggregateOutput.value ||
			reportedTotal.value == reportedInput.value+aggregateOutput.value)
	outputValue := rawOutput.value
	if outputIncludesReasoning {
		if outputValue >= rawReasoning.value {
			outputValue -= rawReasoning.value
		} else {
			outputValue = 0
		}
	}

	inconsistentOutput := (responseOutput.known && aggregateOutput.known &&
		(responseOutput.value > aggregateOutput.value || rawReasoning.value != aggregateOutput.value-responseOutput.value)) ||
		(outputIncludesReasoning && rawOutput.value < rawReasoning.value)

	var entry ParsedEntry
	entry.Input = inputValue
	entry.Output = outputValue
	entry.CacheRead = rawCacheRead.value
	entry.CacheWrite = rawCacheWrite.value
	entry.Reasoning = rawReasoning.value
	entry.TotalTokens = reportedTotal.value
	entry.UsageIncomplete = !reportedInput.known || !rawOutput.known || inconsistentOutput
	normalizeUsageCounts(&entry)
	if entry.TotalTokens <= 0 && !reportedInput.known && !rawOutput.known {
		return ParsedEntry{}, false
	}

	var metaMap map[string]any
	if m, ok := root["metadata"].(map[string]any); ok {
		metaMap = m
	}
	searchMaps := []*map[string]any{&usage, &container, &metaMap, &root}

	respID := readTranscriptString(searchMaps[:2], "response_id", "responseId", "message_id", "messageId", "id")
	if respID == "" {
		respID = fmt.Sprintf("transcript-%d-%d", lineNum, callIdx)
		entry.UsageIncomplete = true
	}
	entry.ResponseID = respID
	entry.RecordID = fmt.Sprintf("%s:%s:transcript:%d:%d", appSource, conversationID, lineNum, callIdx)
	entry.ConversationID = conversationID
	entry.AppSource = appSource

	rawModelID := readTranscriptString(searchMaps,
		"response_model", "responseModel", "provider_model_id", "providerModelId",
		"model", "model_id", "modelId", "runtime_model_id", "runtimeModelId",
		"model_enum", "modelEnum", "requested_model_id", "requestedModelId")
	if n, err := strconv.ParseInt(rawModelID, 10, 64); err == nil && n >= 1000 && n <= math.MaxInt32 {
		rawModelID = fmt.Sprintf("MODEL_PLACEHOLDER_M%d", n-1000)
	}
	rawDisplayName := readTranscriptString(searchMaps, "display_name", "displayName", "model_display_name", "modelDisplayName")
	entry.RawModelID = rawModelID
	entry.RawDisplayName = rawDisplayName
	entry.ModelID, entry.DisplayName = ResolveModelIdentity(rawModelID, rawDisplayName)
	entry.IdentityUncertain = usageIdentityUncertain(rawModelID)

	epochMillis, iso := parseTranscriptTimestamp(searchMaps)
	entry.TimeEstimated = epochMillis <= 0
	if entry.TimeEstimated {
		epochMillis = fallbackTs
	}
	if iso == "" {
		iso = time.UnixMilli(epochMillis).UTC().Format(time.RFC3339Nano)
	}
	entry.EpochMillis = epochMillis
	entry.Timestamp = iso
	return entry, true
}

func parseTranscriptTimestamp(maps []*map[string]any) (int64, string) {
	keys := []string{"created_at", "createdAt", "timestamp"}
	for _, mp := range maps {
		if mp == nil || *mp == nil {
			continue
		}
		m := *mp
		for _, k := range keys {
			raw, exists := m[k]
			if !exists || raw == nil {
				continue
			}
			switch v := raw.(type) {
			case string:
				s := strings.TrimSpace(v)
				if s == "" {
					continue
				}
				if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
					return t.UnixMilli(), t.UTC().Format(time.RFC3339Nano)
				}
				if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
					return normalizeTranscriptEpoch(n)
				}
			case json.Number:
				if n, err := v.Int64(); err == nil && n > 0 {
					return normalizeTranscriptEpoch(n)
				}
				if f, err := v.Float64(); err == nil && f > 0 {
					return normalizeTranscriptEpoch(int64(f))
				}
			case float64:
				if v > 0 {
					return normalizeTranscriptEpoch(int64(v))
				}
			}
		}
	}
	return 0, ""
}

func normalizeTranscriptEpoch(n int64) (int64, string) {
	if n < 10_000_000_000 {
		n *= 1000
	}
	return n, time.UnixMilli(n).UTC().Format(time.RFC3339Nano)
}
