package store

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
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

func resolveConversationFallbackTranscriptPath(dbPath, conversationID string) (string, bool) {
	convDir := filepath.Dir(dbPath)
	if !strings.EqualFold(filepath.Base(convDir), "conversations") {
		return "", false
	}
	brainConvoDir := filepath.Join(filepath.Dir(convDir), "brain", conversationID)
	transcriptPath, info, ok := resolveBrainTranscriptPath(brainConvoDir)
	if !ok || info == nil || info.Size() == 0 {
		return "", false
	}
	return transcriptPath, true
}

func hasFallbackTranscript(dbPath, conversationID string) bool {
	_, ok := resolveConversationFallbackTranscriptPath(dbPath, conversationID)
	return ok
}

func readFallbackTranscript(dbPath, conversationID, appSource string) ([]ParsedEntry, string, bool) {
	transcriptPath, ok := resolveConversationFallbackTranscriptPath(dbPath, conversationID)
	if !ok {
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
