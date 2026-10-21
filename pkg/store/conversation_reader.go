package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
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

// stepTimestampIndex 缓存 steps 表中的 step UUID 和 step idx 到时间戳的映射。
type stepTimestampIndex struct {
	byUuid           map[string]int64
	byStepIdx        map[int]int64
	usageResponseIds map[string]bool
	entries          []ParsedEntry
}

// readStepInfo 从 steps 表中提取步骤级别的时间戳索引及步骤级用量。
// 1:1 对齐 CMP SqliteConversationReader.readStepInfo。
func readStepInfo(db *sql.DB, conversationID, appSource string, fallbackTs int64) stepTimestampIndex {
	idx := stepTimestampIndex{
		byUuid:           make(map[string]int64),
		byStepIdx:        make(map[int]int64),
		usageResponseIds: make(map[string]bool),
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

		if stepEpoch > 0 {
			idx.byStepIdx[stepIdx] = stepEpoch
			if stepID != "" {
				idx.byUuid[stepID] = stepEpoch
			}
		}

		// 解析 steps 表中自带的 usage (field 9)
		if uField := FindProtoField(fields, 9, wireLengthDelim); uField != nil && len(uField.Bytes) > 0 {
			if uFields, err := ReadProtoFields(uField.Bytes); err == nil {
				var input, output, cacheRead, cacheWrite, reasoning int64
				var modelEnum int64
				var usageRespID string
				for _, f := range uFields {
					switch f.Number {
					case 2:
						input = int64(f.Varint)
					case 9:
						reasoning = int64(f.Varint)
					case 10:
						output = int64(f.Varint)
					case 3:
						if output == 0 {
							output = int64(f.Varint)
						}
					case 5:
						cacheRead = int64(f.Varint)
					case 4:
						cacheWrite = int64(f.Varint)
					case 1:
						modelEnum = int64(f.Varint)
					case 11, 7:
						if usageRespID == "" && len(f.Bytes) > 0 {
							usageRespID = strings.TrimSpace(f.AsString())
						}
					}
				}
				if output > 0 && reasoning > 0 && output >= reasoning {
					if FindProtoField(uFields, 10, wireVarint) == nil {
						output -= reasoning
					}
				}
				total := input + output + cacheRead + cacheWrite + reasoning
				if total > 0 {
					if usageRespID != "" {
						idx.usageResponseIds[usageRespID] = true
					} else {
						usageRespID = fmt.Sprintf("steps-%d", stepIdx)
					}
					mid := "gemini-3.8-flash-tiered"
					if modelEnum >= 1000 {
						mid = fmt.Sprintf("MODEL_PLACEHOLDER_M%d", modelEnum-1000)
					}
					mid, stepDisp := ResolveModelIdentity(mid, mid)
					entryEpoch := stepEpoch
					if entryEpoch <= 0 {
						entryEpoch = fallbackTs
					}
					idx.entries = append(idx.entries, ParsedEntry{
						ResponseID:     usageRespID,
						ConversationID: conversationID,
						AppSource:      appSource,
						ModelID:        mid,
						DisplayName:    stepDisp,
						EpochMillis:    entryEpoch,
						Timestamp:      stepIso,
						Input:          input,
						Output:         output,
						CacheRead:      cacheRead,
						CacheWrite:     cacheWrite,
						Reasoning:      reasoning,
						TotalTokens:    total,
					})
				}
			}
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

func entryFingerprint(e ParsedEntry) string {
	if e.ResponseID != "" && !strings.HasPrefix(e.ResponseID, "steps-") && !strings.HasPrefix(e.ResponseID, "cli-gen-") {
		return "rid:" + e.ResponseID
	}
	// 提取秒级时间戳，抹平 steps 与 gen_metadata 的亚秒/微毫秒微差，保证同一 API 调用的步骤记录不被重复累加
	tsSec := e.EpochMillis / 1000
	return fmt.Sprintf("%d:%d:%d:%d:%d:%d:%d:%s",
		e.Input, e.Output, e.CacheRead, e.CacheWrite, e.Reasoning, e.Unattributed,
		tsSec, e.AppSource)
}

// ReadConversationEntries 从指定会话 SQLite 数据库（conversations/<id>.db）
// 中提取全部有效的用量条目（1:1 对齐 CMP SqliteConversationReader.readConversationDb）。
func ReadConversationEntries(dbPath string, conversationID string, appSource string) ([]ParsedEntry, string, error) {
	fi, err := os.Stat(dbPath)
	if err != nil || fi.Size() == 0 {
		return nil, "", err
	}

	fallbackTs := fi.ModTime().UnixMilli()
	title, resolvedSource := resolveBrainTitleAndSource(dbPath, conversationID, appSource)

	dsn := fmt.Sprintf("%s?_pragma=busy_timeout(2000)&_pragma=mode=ro&_pragma=query_only=true", dbPath)
	db, err := sql.Open("sqlite", dsn)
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
			return stepIndex.entries, title, nil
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

		// chat_model field 4 = usage
		usageField := FindProtoField(chatFields, 4, wireLengthDelim)
		if usageField == nil || len(usageField.Bytes) == 0 {
			continue
		}

		usageFields, err := ReadProtoFields(usageField.Bytes)
		if err != nil {
			continue
		}

		// 提取五维 Token 构成（对齐 CMP ModelUsageStats 字段号规范）
		var input, output, cacheRead, cacheWrite, reasoning int64
		var usageRespID string
		for _, uf := range usageFields {
			switch uf.Number {
			case 2: // input
				input = int64(uf.Varint)
			case 10: // response output
				output = int64(uf.Varint)
			case 3: // total output 兜底
				if output == 0 {
					output = int64(uf.Varint)
				}
			case 5: // cache read
				cacheRead = int64(uf.Varint)
			case 4: // cache write
				cacheWrite = int64(uf.Varint)
			case 9: // reasoning
				reasoning = int64(uf.Varint)
			case 11, 7:
				if usageRespID == "" && len(uf.Bytes) > 0 {
					usageRespID = strings.TrimSpace(uf.AsString())
				}
			}
		}

		// 如果 output 用了 total output 兜底，需扣除思考 token
		if output > 0 && reasoning > 0 && output >= reasoning {
			hasField10 := FindProtoField(usageFields, 10, wireVarint) != nil
			if !hasField10 {
				output -= reasoning
			}
		}

		total := input + output + cacheRead + cacheWrite + reasoning
		if total <= 0 {
			continue
		}

		if usageRespID == "" {
			usageRespID = fmt.Sprintf("cli-gen-%d", idx)
		}

		// 提取模型信息（field 19 = responseModel, field 21 = displayName）
		modelID := "gemini-3.8-flash-tiered"
		dispName := ""
		if rf := FindProtoField(chatFields, 19, wireLengthDelim); rf != nil && len(rf.Bytes) > 0 {
			modelID = strings.TrimSpace(rf.AsString())
		}
		if df := FindProtoField(chatFields, 21, wireLengthDelim); df != nil && len(df.Bytes) > 0 {
			dispName = strings.TrimSpace(df.AsString())
		}
		if modelID == "" || modelID == "gemini-3.8-flash-tiered" {
			if runtimeModel := readStringMetadata(chatFields, "model_enum"); runtimeModel != "" {
				modelID = runtimeModel
			}
		}
		if dispName == "" {
			dispName = modelID
		}
		modelID, dispName = ResolveModelIdentity(modelID, dispName)

		// 时间戳提取（严格对齐 CMP SqliteConversationReader.readCreatedAtTimestamp）:
		// 1) 优先从 chatFields[9][4] 提取消息创建绝对时间戳
		// 2) 其次根据 topStepId 从 stepIndex.byUuid 提取
		// 3) 再次根据 idx 从 stepIndex.byStepIdx 提取
		// 4) 兜底采用文件修改时间戳
		epochMillis, iso := readCreatedAtTimestamp(chatFields)
		if epochMillis <= 0 && topStepID != "" {
			if ep, ok := stepIndex.byUuid[topStepID]; ok && ep > 0 {
				epochMillis = ep
			}
		}
		if epochMillis <= 0 {
			if ep, ok := stepIndex.byStepIdx[idx]; ok && ep > 0 {
				epochMillis = ep
			}
		}
		if epochMillis <= 0 {
			epochMillis = fallbackTs
		}
		if iso == "" {
			iso = time.UnixMilli(epochMillis).UTC().Format(time.RFC3339Nano)
		}

		genEntries = append(genEntries, ParsedEntry{
			ResponseID:     usageRespID,
			ConversationID: conversationID,
			AppSource:      resolvedSource,
			ModelID:        modelID,
			DisplayName:    dispName,
			EpochMillis:    epochMillis,
			Timestamp:      iso,
			Input:          input,
			Output:         output,
			CacheRead:      cacheRead,
			CacheWrite:     cacheWrite,
			Reasoning:      reasoning,
			TotalTokens:    total,
		})
	}

	// 3. 合并 gen_metadata 与 steps 记录并进行特征指纹去重（对齐 CMP UsageExtractor.dedupEntries）
	var combined []ParsedEntry
	seenResponseIDs := make(map[string]int)
	seenFingerprints := make(map[string]int)

	for _, entry := range genEntries {
		if entry.ResponseID != "" {
			seenResponseIDs[entry.ResponseID] = len(combined)
		}
		fp := entryFingerprint(entry)
		seenFingerprints[fp] = len(combined)
		combined = append(combined, entry)
	}

	for _, stepEntry := range stepIndex.entries {
		if stepEntry.ResponseID != "" {
			if _, exists := seenResponseIDs[stepEntry.ResponseID]; exists {
				continue // gen_metadata 包含更丰富的模型元数据，优先保留
			}
		}
		fp := entryFingerprint(stepEntry)
		if _, exists := seenFingerprints[fp]; exists {
			continue
		}
		combined = append(combined, stepEntry)
	}

	return combined, title, nil
}
