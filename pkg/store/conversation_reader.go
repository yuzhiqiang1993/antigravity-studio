package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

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
	shortID := conversationID
	if len(conversationID) > 8 {
		shortID = conversationID[:8]
	}
	defaultTitle := fmt.Sprintf("会话 %s", shortID)
	title := defaultTitle
	appSource := defaultAppSource

	// dbPath 位于 .../conversations/<id>.db，其父级的同级 brain/<id> 目录
	convDir := filepath.Dir(dbPath)
	rootDir := filepath.Dir(convDir)
	brainDir := filepath.Join(rootDir, "brain", conversationID)

	// 1. 优先读取 custom-meta.json
	customMetaPath := filepath.Join(brainDir, "custom-meta.json")
	if data, err := os.ReadFile(customMetaPath); err == nil && len(data) > 0 {
		var meta struct {
			CustomTitle string `json:"customTitle"`
			Title       string `json:"title"`
			HostClient  string `json:"hostClient"`
		}
		if err := json.Unmarshal(data, &meta); err == nil {
			if strings.TrimSpace(meta.CustomTitle) != "" {
				title = strings.TrimSpace(meta.CustomTitle)
			} else if strings.TrimSpace(meta.Title) != "" {
				title = strings.TrimSpace(meta.Title)
			}
			if strings.EqualFold(meta.HostClient, "vscode") {
				appSource = "vscode"
			}
		}
	}

	// 2. 检查 task.md 提取第一行作为标题
	if title == defaultTitle {
		taskPath := filepath.Join(brainDir, "task.md")
		if data, err := os.ReadFile(taskPath); err == nil && len(data) > 0 {
			lines := strings.Split(string(data), "\n")
			for _, line := range lines {
				line = strings.TrimSpace(line)
				line = strings.TrimPrefix(line, "#")
				line = strings.TrimSpace(line)
				if line != "" {
					if len([]rune(line)) > 40 {
						line = string([]rune(line)[:40])
					}
					title = line
					break
				}
			}
		}
	}

	return title, appSource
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
	if strings.HasPrefix(id, "steps-") || strings.HasPrefix(id, "cli-gen-") {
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

func mergeConversationUsage(genEntries, stepEntries []ParsedEntry) []ParsedEntry {
	combined := make([]ParsedEntry, 0, len(genEntries)+len(stepEntries))
	type responseEvidence struct {
		index                           int
		knownModelID                    string
		usageConflict, identityConflict bool
	}
	seen := make(map[string]responseEvidence)
	appendEntry := func(entry ParsedEntry) {
		id := strongUsageResponseID(entry.ResponseID)
		if id == "" {
			combined = append(combined, entry)
			return
		}
		evidence, exists := seen[id]
		if exists {
			old := combined[evidence.index]
			evidence.usageConflict = evidence.usageConflict || !usageTokenCountsEqual(old, entry)
			if usageEntryQuality(entry) > usageEntryQuality(old) {
				combined[evidence.index] = entry
			}
		} else {
			evidence.index = len(combined)
			combined = append(combined, entry)
		}
		evidence.usageConflict = evidence.usageConflict || entry.UsageConflict
		evidence.identityConflict = evidence.identityConflict || entry.IdentityConflict
		known := entry.ObservedModelID
		if known == "" && !entry.IdentityUncertain && entry.ModelID != "unknown" {
			known = entry.ModelID
		}
		if known != "" {
			// 确定身份的落选记录也是证据，不改变整条选出的快照身份。
			evidence.identityConflict = evidence.identityConflict || evidence.knownModelID != "" && evidence.knownModelID != known
			if evidence.knownModelID == "" {
				evidence.knownModelID = known
			}
		}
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
	// 选优完成后才附加累计证据，避免冲突降低 quality 或被后续优选快照覆盖。
	for _, evidence := range seen {
		entry := &combined[evidence.index]
		entry.UsageConflict = evidence.usageConflict
		entry.IdentityConflict = evidence.identityConflict
		entry.ObservedModelID = evidence.knownModelID
		entry.UsageIncomplete = entry.UsageIncomplete || evidence.usageConflict
		entry.IdentityUncertain = entry.IdentityUncertain || evidence.identityConflict
	}
	if ambiguousSteps {
		for i := range combined {
			combined[i].UsageIncomplete = true
		}
	}
	return combined
}

// ReadConversationEntries 从指定会话 SQLite 数据库（conversations/<id>.db）
// 中提取全部有效的用量条目（1:1 对齐 CMP SqliteConversationReader.readConversationDb）。
func ReadConversationEntries(dbPath string, conversationID string, appSource string) ([]ParsedEntry, string, error) {
	fi, err := os.Stat(dbPath)
	if err != nil {
		return nil, "", err
	}
	if fi.Size() == 0 {
		return nil, "", fmt.Errorf("empty conversation database: %s", dbPath)
	}

	fallbackTs := fi.ModTime().UnixMilli()
	title, resolvedSource := resolveBrainTitleAndSource(dbPath, conversationID, appSource)

	db, err := sql.Open("sqlite", usageReadOnlyDSN(dbPath))
	if err != nil {
		return nil, title, err
	}
	defer db.Close()

	// 1. 读取 steps 表的时间戳索引及用量
	stepIndex := readStepInfo(db, conversationID, resolvedSource, fallbackTs)

	// 2. 读取 gen_metadata 表
	rows, err := db.Query("SELECT idx, data FROM gen_metadata ORDER BY idx ASC")
	if err != nil {
		// 若 gen_metadata 失败但 steps 中有记录，仍返回 steps 结果
		if len(stepIndex.entries) > 0 {
			return mergeConversationUsage(nil, stepIndex.entries), title, nil
		}
		return nil, title, err
	}
	defer rows.Close()

	var genEntries []ParsedEntry
	for rows.Next() {
		var idx int
		var blob []byte
		if err := rows.Scan(&idx, &blob); err != nil || len(blob) == 0 {
			continue
		}

		topFields, err := ReadProtoFields(blob)
		if err != nil {
			continue
		}

		// top-level field 4 = topStepId (UUID)
		var topStepID string
		if sf := FindProtoField(topFields, 4, wireLengthDelim); sf != nil && len(sf.Bytes) > 0 {
			topStepID = strings.TrimSpace(sf.AsString())
		}

		// top-level field 1 = chat_model
		chatModelField := FindProtoField(topFields, 1, wireLengthDelim)
		if chatModelField == nil || len(chatModelField.Bytes) == 0 {
			continue
		}

		chatFields, err := ReadProtoFields(chatModelField.Bytes)
		if err != nil {
			continue
		}

		// chat_model field 4 = usage；缺失时保留调用，不能把缺失当作完整的零值。
		var usageFields []ProtoField
		var usageErr error
		if usageField := FindProtoField(chatFields, 4, wireLengthDelim); usageField != nil {
			usageFields, usageErr = ReadProtoFields(usageField.Bytes)
		}
		entry := readConversationUsage(usageFields)
		entry.UsageIncomplete = entry.UsageIncomplete || usageErr != nil
		entry.RecordID = fmt.Sprintf("%s:%s:gen_metadata:%d", resolvedSource, conversationID, idx)
		entry.ConversationID, entry.AppSource = conversationID, resolvedSource
		if entry.ResponseID == "" {
			entry.ResponseID = fmt.Sprintf("cli-gen-%d", idx)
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

		// 时间戳提取（严格对齐 CMP SqliteConversationReader.readCreatedAtTimestamp）:
		// 1) 优先从 chatFields[9][4] 提取消息创建绝对时间戳
		// 2) 其次根据 topStepId 从 stepIndex.byUuid 提取
		// 3) 兜底采用文件修改时间戳；两表 idx 是局部序号，不是可靠关联。
		epochMillis, iso := readCreatedAtTimestamp(chatFields)
		if epochMillis <= 0 && topStepID != "" {
			if ep, ok := stepIndex.byUuid[topStepID]; ok && ep > 0 {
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

	if err := rows.Err(); err != nil {
		return nil, title, err
	}
	return mergeConversationUsage(genEntries, stepIndex.entries), title, nil
}
