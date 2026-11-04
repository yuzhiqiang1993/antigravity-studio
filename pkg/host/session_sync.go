package host

import (
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
	_ "modernc.org/sqlite"
)

// IDE state.vscdb 中可能存放会话摘要的 key。
//
// 对齐 CMP HostSessionFileStore.IDE_TRAJECTORY_SUMMARIES_KEYS。
var ideTrajectorySummariesKeys = []string{
	"antigravityIdeUnifiedStateSync.trajectorySummaries",
	"antigravityUnifiedStateSync.trajectorySummaries",
	"antigravity.trajectorySummaries",
	"jetsam.trajectorySummaries",
	"antigravity.prioritizedTrajectories",
}

var pbtxtTitleRegex = regexp.MustCompile(`title:\s*"(?:\\.|[^"\\])*"`)

// SyncHostSessionRename 把会话标题同步到对应宿主的物理索引。
//
// 对齐 CMP SessionHostSyncService.syncRename：
//   - App / VS Code：agyhub_summaries_proto.pb + annotations/<id>.pbtxt
//   - IDE：state.vscdb + annotations/<id>.pbtxt
//   - CLI：history.jsonl
//
// 返回值表示至少有一处物理写入成功；调用方不应因为返回 false 就回滚本地数据库。
func SyncHostSessionRename(
	sourceType model.SessionSourceType,
	sessionID string,
	newTitle string,
	userHome string,
	stateDbFile string,
) bool {
	home := resolveSessionHome(userHome)
	if home == "" || strings.TrimSpace(sessionID) == "" {
		return false
	}

	switch sourceType {
	case model.SessionSourceStandaloneApp, model.SessionSourceVSCode:
		pbOK := syncAppPBTitle(sessionID, newTitle, home)
		pbtxtOK := syncAppPBTxtTitle(sessionID, newTitle, home)
		return pbOK || pbtxtOK
	case model.SessionSourceIDE:
		dbOK := syncIdeStateDBTitle(sessionID, newTitle, stateDbFile, home)
		pbtxtOK := syncIdePBTxtTitle(sessionID, newTitle, home)
		return dbOK || pbtxtOK
	case model.SessionSourceCLI:
		return syncCLIHistoryTitle(sessionID, newTitle, home)
	default:
		// IntelliJ / Xcode / Zed 等宿主没有可写的本地会话索引。
		return true
	}
}

// SyncHostSessionWorkspace 把会话工作区同步到对应宿主的物理索引。
func SyncHostSessionWorkspace(
	sourceType model.SessionSourceType,
	sessionID string,
	newWorkspacePath string,
	userHome string,
	stateDbFile string,
) bool {
	home := resolveSessionHome(userHome)
	if home == "" || strings.TrimSpace(sessionID) == "" {
		return false
	}

	switch sourceType {
	case model.SessionSourceStandaloneApp, model.SessionSourceVSCode:
		return syncAppPBWorkspace(sessionID, newWorkspacePath, home)
	case model.SessionSourceIDE:
		return syncIdeStateDBWorkspace(sessionID, newWorkspacePath, stateDbFile, home)
	case model.SessionSourceCLI:
		return syncCLIHistoryWorkspace(sessionID, newWorkspacePath, home)
	default:
		return true
	}
}

// PurgeHostSession 从所有宿主索引中彻底移除会话，并删除 annotations 注解。
//
// 对齐 CMP SessionHostSyncService.purgeHostSession：无论会话来自哪个宿主，
// 都尝试清理 App pb、IDE state.vscdb、CLI history 与两端 pbtxt。
func PurgeHostSession(sessionID string, userHome string, stateDbFile string) bool {
	home := resolveSessionHome(userHome)
	if home == "" || strings.TrimSpace(sessionID) == "" {
		return false
	}

	appOK := deleteAppPBSummary(sessionID, home)
	ideOK := deleteIdeStateDBSummary(sessionID, stateDbFile, home)
	cliOK := deleteCLIHistoryEntry(sessionID, home)
	annoOK := deleteHostAnnotations(sessionID, home)
	return appOK || ideOK || cliOK || annoOK
}

// ──────────────────────────────────────────────────────────────────────────────
// App 物理存储：~/.gemini/antigravity/agyhub_summaries_proto.pb + annotations
// ──────────────────────────────────────────────────────────────────────────────

func appPBPath(home string) string {
	return filepath.Join(home, ".gemini", "antigravity", "agyhub_summaries_proto.pb")
}

func appAnnotationsDir(home string) string {
	return filepath.Join(home, ".gemini", "antigravity", "annotations")
}

func ideAnnotationsDir(home string) string {
	return filepath.Join(home, ".gemini", "antigravity-ide", "annotations")
}

func cliHistoryPath(home string) string {
	return filepath.Join(home, ".gemini", "antigravity-cli", "history.jsonl")
}

func syncAppPBTitle(sessionID string, newTitle string, home string) bool {
	path := appPBPath(home)
	raw, ok := readSessionFile(path)
	if !ok {
		return false
	}

	rewritten, changed, err := rewriteTopEntries(raw, sessionID, func(entryFields []sessionProtoField) entryRewrite {
		summaryField := findSessionField(entryFields, 2, 2)
		if summaryField == nil {
			return entryRewrite{action: entryActionKeep}
		}
		summaryFields, err := readSessionProtoFields(summaryField.bytes)
		if err != nil {
			return entryRewrite{action: entryActionKeep}
		}
		newSummary, err := replaceTitleInFieldsStrict(summaryFields, newTitle)
		if err != nil {
			return entryRewrite{action: entryActionKeep}
		}
		return entryRewrite{
			action: entryActionReplace,
			bytes:  replaceField2(entryFields, newSummary),
		}
	})
	if err != nil || !changed {
		return false
	}
	return store.WriteFileAtomically(path, rewritten, true) == nil
}

func syncAppPBTxtTitle(sessionID string, newTitle string, home string) bool {
	return updatePbtxtTitle(appAnnotationsDir(home), filepath.Join(appAnnotationsDir(home), sessionID+".pbtxt"), newTitle)
}

func deleteAppPBSummary(sessionID string, home string) bool {
	path := appPBPath(home)
	raw, ok := readSessionFile(path)
	if !ok {
		return false
	}

	rewritten, changed, err := rewriteTopEntries(raw, sessionID, func([]sessionProtoField) entryRewrite {
		return entryRewrite{action: entryActionDelete}
	})
	if err != nil || !changed {
		return false
	}
	return store.WriteFileAtomically(path, rewritten, true) == nil
}

func syncAppPBWorkspace(sessionID string, newWorkspacePath string, home string) bool {
	path := appPBPath(home)
	raw, ok := readSessionFile(path)
	if !ok {
		return false
	}

	cleanPath := sanitizeSessionWorkspacePath(newWorkspacePath)
	newURI := toWorkspaceFileURI(cleanPath)
	dir := existingDirectory(cleanPath)

	rewritten, changed, err := rewriteTopEntries(raw, sessionID, func(entryFields []sessionProtoField) entryRewrite {
		summaryField := findSessionField(entryFields, 2, 2)
		if summaryField == nil {
			return entryRewrite{action: entryActionKeep}
		}
		summaryFields, err := readSessionProtoFields(summaryField.bytes)
		if err != nil {
			return entryRewrite{action: entryActionKeep}
		}
		newSummary := replaceWorkspaceInFields(summaryFields, newURI, dir)
		return entryRewrite{
			action: entryActionReplace,
			bytes:  replaceField2(entryFields, newSummary),
		}
	})
	if err != nil || !changed {
		return false
	}
	return store.WriteFileAtomically(path, rewritten, true) == nil
}

// ──────────────────────────────────────────────────────────────────────────────
// IDE 物理存储：state.vscdb ItemTable + annotations
// ──────────────────────────────────────────────────────────────────────────────

func syncIdeStateDBTitle(sessionID string, newTitle string, stateDbFile string, home string) bool {
	path := resolveIDEStateDBPath(stateDbFile, home)
	if path == "" {
		return false
	}

	db, err := openStateDB(path)
	if err != nil {
		return false
	}
	defer db.Close()

	anyUpdated := false
	for _, key := range ideTrajectorySummariesKeys {
		raw, ok := readItemTableValue(db, key)
		if !ok || strings.TrimSpace(raw) == "" {
			continue
		}
		updated, changed := updateTrajectorySummariesBase64(raw, sessionID, newTitle)
		if !changed || updated == raw {
			continue
		}
		if _, err := db.Exec("UPDATE ItemTable SET value = ? WHERE key = ?", updated, key); err == nil {
			anyUpdated = true
		}
	}
	return anyUpdated
}

func syncIdePBTxtTitle(sessionID string, newTitle string, home string) bool {
	return updatePbtxtTitle(ideAnnotationsDir(home), filepath.Join(ideAnnotationsDir(home), sessionID+".pbtxt"), newTitle)
}

func deleteIdeStateDBSummary(sessionID string, stateDbFile string, home string) bool {
	path := resolveIDEStateDBPath(stateDbFile, home)
	if path == "" {
		return false
	}

	db, err := openStateDB(path)
	if err != nil {
		return false
	}
	defer db.Close()

	keys := collectTrajectorySummaryKeys(db)
	anyUpdated := false
	for _, key := range keys {
		raw, ok := readItemTableValue(db, key)
		if !ok || strings.TrimSpace(raw) == "" {
			continue
		}
		updated, changed := deleteTrajectorySummaryFromBase64(raw, sessionID)
		if !changed || updated == raw {
			continue
		}
		if _, err := db.Exec("UPDATE ItemTable SET value = ? WHERE key = ?", updated, key); err == nil {
			anyUpdated = true
		}
	}
	return anyUpdated
}

func syncIdeStateDBWorkspace(sessionID string, newWorkspacePath string, stateDbFile string, home string) bool {
	path := resolveIDEStateDBPath(stateDbFile, home)
	if path == "" {
		return false
	}

	cleanPath := sanitizeSessionWorkspacePath(newWorkspacePath)
	newURI := toWorkspaceFileURI(cleanPath)
	dir := existingDirectory(cleanPath)

	db, err := openStateDB(path)
	if err != nil {
		return false
	}
	defer db.Close()

	keys := collectTrajectorySummaryKeys(db)
	anyUpdated := false
	for _, key := range keys {
		raw, ok := readItemTableValue(db, key)
		if !ok || strings.TrimSpace(raw) == "" {
			continue
		}
		updated, changed := updateTrajectorySummariesWorkspaceBase64(raw, sessionID, newURI, dir)
		if !changed || updated == raw {
			continue
		}
		if _, err := db.Exec("UPDATE ItemTable SET value = ? WHERE key = ?", updated, key); err == nil {
			anyUpdated = true
		}
	}
	return anyUpdated
}

func resolveIDEStateDBPath(stateDbFile string, home string) string {
	if strings.TrimSpace(stateDbFile) != "" {
		if fi, err := os.Stat(stateDbFile); err == nil && !fi.IsDir() {
			return stateDbFile
		}
		return ""
	}
	path, err := ResolveStateDbPath(model.HostTypeIDE)
	if err != nil {
		return ""
	}
	if fi, err := os.Stat(path); err != nil || fi.IsDir() {
		return ""
	}
	return path
}

func openStateDB(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(3000)")
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec("PRAGMA busy_timeout = 3000;"); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func readItemTableValue(db *sql.DB, key string) (string, bool) {
	var raw any
	if err := db.QueryRow("SELECT value FROM ItemTable WHERE key = ?", key).Scan(&raw); err != nil {
		return "", false
	}
	switch value := raw.(type) {
	case string:
		return value, true
	case []byte:
		return string(value), true
	default:
		return "", false
	}
}

func collectTrajectorySummaryKeys(db *sql.DB) []string {
	keys := append([]string(nil), ideTrajectorySummariesKeys...)
	rows, err := db.Query("SELECT key FROM ItemTable WHERE key LIKE '%trajectorySummaries%' OR key LIKE '%prioritizedTrajectories%'")
	if err != nil {
		return keys
	}
	defer rows.Close()

	seen := make(map[string]bool, len(keys))
	for _, key := range keys {
		seen[key] = true
	}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err == nil && strings.TrimSpace(key) != "" && !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	return keys
}

// ──────────────────────────────────────────────────────────────────────────────
// CLI 物理存储：~/.gemini/antigravity-cli/history.jsonl
// ──────────────────────────────────────────────────────────────────────────────

func syncCLIHistoryTitle(sessionID string, newTitle string, home string) bool {
	return updateCLIHistoryLine(home, sessionID, "display", newTitle)
}

func syncCLIHistoryWorkspace(sessionID string, newWorkspacePath string, home string) bool {
	return updateCLIHistoryLine(home, sessionID, "workspace", sanitizeSessionWorkspacePath(newWorkspacePath))
}

func updateCLIHistoryLine(home string, sessionID string, field string, value string) bool {
	path := cliHistoryPath(home)
	lines, ok := readSessionLines(path)
	if !ok {
		return false
	}

	changed := false
	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || !strings.Contains(trimmed, sessionID) {
			continue
		}
		var object map[string]json.RawMessage
		if !session.DecodeCLIHistoryLine(trimmed, &object) {
			continue
		}
		var lineID string
		if err := json.Unmarshal(object["conversationId"], &lineID); err != nil || lineID != sessionID {
			continue
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			continue
		}
		object[field] = encoded
		updated, err := json.Marshal(object)
		if err != nil {
			continue
		}
		lines[index] = string(updated)
		changed = true
	}
	if !changed {
		return false
	}
	return store.WriteFileAtomically(path, []byte(strings.Join(lines, "\n")+"\n"), true) == nil
}

func deleteCLIHistoryEntry(sessionID string, home string) bool {
	path := cliHistoryPath(home)
	lines, ok := readSessionLines(path)
	if !ok {
		return false
	}

	remaining := make([]string, 0, len(lines))
	changed := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && strings.Contains(trimmed, sessionID) {
			var object map[string]json.RawMessage
			if session.DecodeCLIHistoryLine(trimmed, &object) {
				var lineID string
				if err := json.Unmarshal(object["conversationId"], &lineID); err == nil && lineID == sessionID {
					changed = true
					continue
				}
			}
		}
		remaining = append(remaining, line)
	}
	if !changed {
		return false
	}
	content := strings.Join(remaining, "\n")
	if len(remaining) > 0 {
		content += "\n"
	}
	return store.WriteFileAtomically(path, []byte(content), true) == nil
}

func readSessionLines(path string) ([]string, bool) {
	data, ok := readSessionFile(path)
	if !ok {
		return nil, false
	}
	normalized := strings.ReplaceAll(string(data), "\r\n", "\n")
	normalized = strings.TrimSuffix(normalized, "\n")
	if normalized == "" {
		return nil, true
	}
	return strings.Split(normalized, "\n"), true
}

// ──────────────────────────────────────────────────────────────────────────────
// pbtxt 注解
// ──────────────────────────────────────────────────────────────────────────────

func deleteHostAnnotations(sessionID string, home string) bool {
	anyDeleted := false
	for _, path := range []string{
		filepath.Join(appAnnotationsDir(home), sessionID+".pbtxt"),
		filepath.Join(ideAnnotationsDir(home), sessionID+".pbtxt"),
	} {
		if err := os.Remove(path); err == nil {
			anyDeleted = true
		}
	}
	return anyDeleted
}

func updatePbtxtTitle(annotationsDir string, pbtxtFile string, newTitle string) bool {
	if err := os.MkdirAll(annotationsDir, 0o755); err != nil {
		return false
	}
	existing := ""
	if data, err := os.ReadFile(pbtxtFile); err == nil {
		existing = string(data)
	}

	escaped := strings.NewReplacer(
		"\\", "\\\\",
		"\"", "\\\"",
		"\n", "\\n",
	).Replace(newTitle)
	newToken := fmt.Sprintf("title: \"%s\"", escaped)

	var updated string
	if pbtxtTitleRegex.MatchString(existing) {
		updated = pbtxtTitleRegex.ReplaceAllString(existing, newToken)
	} else if strings.TrimSpace(existing) == "" {
		updated = newToken + "\n"
	} else {
		updated = newToken + "\n" + strings.TrimSpace(existing) + "\n"
	}

	if store.WriteFileAtomically(pbtxtFile, []byte(updated), true) != nil {
		return false
	}
	now := time.Now()
	_ = os.Chtimes(pbtxtFile, now, now)
	return true
}

// ──────────────────────────────────────────────────────────────────────────────
// Protobuf 无损改写
// ──────────────────────────────────────────────────────────────────────────────

type sessionProtoField struct {
	number   int
	wireType int
	raw      []byte
	bytes    []byte
	varint   uint64
}

type entryAction int

const (
	entryActionKeep entryAction = iota
	entryActionDelete
	entryActionReplace
)

type entryRewrite struct {
	action entryAction
	bytes  []byte
}

func readSessionProtoFields(buffer []byte) ([]sessionProtoField, error) {
	readVarint := func(offset int) (uint64, int, error) {
		value, n := binary.Uvarint(buffer[offset:])
		if n <= 0 {
			return 0, offset, fmt.Errorf("invalid protobuf varint at offset %d", offset)
		}
		return value, offset + n, nil
	}
	fields := make([]sessionProtoField, 0, 8)
	offset := 0
	for offset < len(buffer) {
		start := offset
		tag, next, err := readVarint(offset)
		if err != nil {
			return nil, err
		}
		offset = next
		number := int(tag >> 3)
		wireType := int(tag & 0x7)
		if tag>>3 == 0 || tag>>3 > (1<<29)-1 {
			return nil, fmt.Errorf("invalid protobuf field number: %d", tag>>3)
		}

		switch wireType {
		case 0:
			value, next, err := readVarint(offset)
			if err != nil {
				return nil, err
			}
			offset = next
			fields = append(fields, sessionProtoField{
				number:   number,
				wireType: wireType,
				raw:      buffer[start:offset],
				varint:   value,
			})
		case 2:
			length, next, err := readVarint(offset)
			if err != nil {
				return nil, err
			}
			if length > uint64(len(buffer)-next) {
				return nil, fmt.Errorf("length-delimited field %d exceeds remaining buffer", number)
			}
			end := next + int(length)
			fields = append(fields, sessionProtoField{
				number:   number,
				wireType: wireType,
				raw:      buffer[start:end],
				bytes:    buffer[next:end],
			})
			offset = end
		case 5:
			if offset+4 > len(buffer) {
				return nil, fmt.Errorf("unexpected EOF in 32-bit field %d", number)
			}
			offset += 4
			fields = append(fields, sessionProtoField{
				number:   number,
				wireType: wireType,
				raw:      buffer[start:offset],
			})
		case 1:
			if offset+8 > len(buffer) {
				return nil, fmt.Errorf("unexpected EOF in 64-bit field %d", number)
			}
			offset += 8
			fields = append(fields, sessionProtoField{
				number:   number,
				wireType: wireType,
				raw:      buffer[start:offset],
			})
		default:
			return nil, fmt.Errorf("unsupported protobuf wire type: %d", wireType)
		}
	}
	return fields, nil
}

func findSessionField(fields []sessionProtoField, number int, wireType int) *sessionProtoField {
	for index := range fields {
		field := &fields[index]
		if field.number == number && field.wireType == wireType {
			return field
		}
	}
	return nil
}

func rewriteTopEntries(
	raw []byte,
	targetSessionID string,
	transform func(entryFields []sessionProtoField) entryRewrite,
) ([]byte, bool, error) {
	topFields, err := readSessionProtoFields(raw)
	if err != nil {
		return nil, false, err
	}

	changed := false
	result := make([]byte, 0, len(raw))
	for _, field := range topFields {
		if field.number != 1 || field.wireType != 2 {
			result = append(result, field.raw...)
			continue
		}
		entryFields, err := readSessionProtoFields(field.bytes)
		if err != nil {
			result = append(result, field.raw...)
			continue
		}
		idField := findSessionField(entryFields, 1, 2)
		if idField == nil || string(idField.bytes) != targetSessionID {
			result = append(result, field.raw...)
			continue
		}

		rewrite := transform(entryFields)
		switch rewrite.action {
		case entryActionDelete:
			changed = true
		case entryActionReplace:
			codec := &ProtobufCodec{}
			result = append(result, codec.EncodeLengthDelimited(1, rewrite.bytes)...)
			changed = true
		default:
			result = append(result, field.raw...)
		}
	}
	if !changed {
		return raw, false, nil
	}
	return result, true, nil
}

func replaceField2(entryFields []sessionProtoField, newField2 []byte) []byte {
	codec := &ProtobufCodec{}
	result := make([]byte, 0, len(newField2)+32)
	replaced := false
	for _, field := range entryFields {
		if field.number == 2 && field.wireType == 2 {
			if !replaced {
				result = append(result, codec.EncodeLengthDelimited(2, newField2)...)
				replaced = true
			}
			continue
		}
		result = append(result, field.raw...)
	}
	return result
}

// RewriteSessionRawSummaryTitle 改写 raw_summary 的原生标题；空 blob 保持为空。
// 损坏的 protobuf 或 annotations 返回错误，不提供可写入的替代数据。
func RewriteSessionRawSummaryTitle(rawSummary []byte, title string) ([]byte, error) {
	if len(rawSummary) == 0 {
		return nil, nil
	}
	fields, err := readSessionProtoFields(rawSummary)
	if err != nil {
		return nil, fmt.Errorf("invalid raw summary protobuf: %w", err)
	}
	return replaceTitleInFieldsStrict(fields, title)
}

// 兼容无 error 的旧调用；校验失败时原样保留，需要报告错误的调用使用 strict helper。
func replaceTitleInFields(fields []sessionProtoField, newTitle string) []byte {
	result, err := replaceTitleInFieldsStrict(fields, newTitle)
	if err != nil {
		for _, field := range fields {
			result = append(result, field.raw...)
		}
	}
	return result
}

func replaceTitleInFieldsStrict(fields []sessionProtoField, newTitle string) ([]byte, error) {
	if !utf8.ValidString(newTitle) {
		return nil, fmt.Errorf("invalid UTF-8 title")
	}
	codec := &ProtobufCodec{}
	annotations := codec.EncodeStringField(1, newTitle)
	for _, field := range fields {
		if field.number == 1 && (field.wireType != 2 || !utf8.Valid(field.bytes)) {
			return nil, fmt.Errorf("invalid summary field 1")
		}
		if field.number != 15 {
			continue
		}
		if field.wireType != 2 {
			return nil, fmt.Errorf("invalid annotations wire type: %d", field.wireType)
		}
		nested, err := readSessionProtoFields(field.bytes)
		if err != nil {
			return nil, fmt.Errorf("invalid annotations protobuf: %w", err)
		}
		for _, annotation := range nested {
			if annotation.number == 1 {
				if annotation.wireType != 2 || !utf8.Valid(annotation.bytes) {
					return nil, fmt.Errorf("invalid annotations title")
				}
				continue
			}
			annotations = append(annotations, annotation.raw...)
		}
	}

	result := make([]byte, 0, len(newTitle)+len(annotations)+32)
	titleReplaced, annotationsReplaced := false, false
	for _, field := range fields {
		switch field.number {
		case 1:
			if !titleReplaced {
				result = append(result, codec.EncodeStringField(1, newTitle)...)
				titleReplaced = true
			}
		case 15:
			if !annotationsReplaced {
				result = append(result, codec.EncodeLengthDelimited(15, annotations)...)
				annotationsReplaced = true
			}
		default:
			result = append(result, field.raw...)
		}
	}
	if !titleReplaced {
		result = append(codec.EncodeStringField(1, newTitle), result...)
	}
	if !annotationsReplaced {
		result = append(result, codec.EncodeLengthDelimited(15, annotations)...)
	}
	return result, nil
}

func replaceWorkspaceInFields(fields []sessionProtoField, newURI string, dir string) []byte {
	codec := &ProtobufCodec{}
	workspaceInfo := buildWorkspaceInfoBytes(newURI, dir)
	result := make([]byte, 0, len(fields)*8+len(workspaceInfo))
	field9Replaced := false
	field17Replaced := false

	for _, field := range fields {
		switch {
		case field.number == 9 && field.wireType == 2:
			if !field9Replaced {
				result = append(result, codec.EncodeLengthDelimited(9, workspaceInfo)...)
				field9Replaced = true
			}
		case field.number == 17 && field.wireType == 2:
			if !field17Replaced {
				updated := updateTrajectoryMetadataBlob(field.bytes, newURI, dir)
				result = append(result, codec.EncodeLengthDelimited(17, updated)...)
				field17Replaced = true
			}
		default:
			result = append(result, field.raw...)
		}
	}
	if !field9Replaced {
		result = append(result, codec.EncodeLengthDelimited(9, workspaceInfo)...)
	}
	if !field17Replaced {
		updated := updateTrajectoryMetadataBlob(nil, newURI, dir)
		result = append(result, codec.EncodeLengthDelimited(17, updated)...)
	}
	return result
}

func updateIdeSummaryEntry(
	entryFields []sessionProtoField,
	transform func(innerFields []sessionProtoField) ([]byte, error),
) ([]byte, bool) {
	rowField := findSessionField(entryFields, 2, 2)
	if rowField == nil {
		return nil, false
	}
	rowFields, err := readSessionProtoFields(rowField.bytes)
	if err != nil {
		return nil, false
	}
	base64Field := findSessionField(rowFields, 1, 2)
	if base64Field == nil {
		return nil, false
	}
	innerBytes, err := decodeSessionBase64Lenient(string(base64Field.bytes))
	if err != nil {
		return nil, false
	}
	innerFields, err := readSessionProtoFields(innerBytes)
	if err != nil {
		return nil, false
	}

	newInner, err := transform(innerFields)
	if err != nil {
		return nil, false
	}
	codec := &ProtobufCodec{}
	newRow := codec.EncodeStringField(1, base64.StdEncoding.EncodeToString(newInner))
	return replaceField2(entryFields, newRow), true
}

func updateTrajectorySummariesBase64(rawBase64 string, sessionID string, newTitle string) (string, bool) {
	raw, err := decodeSessionBase64Lenient(rawBase64)
	if err != nil {
		return "", false
	}
	rewritten, changed, err := rewriteTopEntries(raw, sessionID, func(entryFields []sessionProtoField) entryRewrite {
		updated, ok := updateIdeSummaryEntry(entryFields, func(innerFields []sessionProtoField) ([]byte, error) {
			return replaceTitleInFieldsStrict(innerFields, newTitle)
		})
		if !ok {
			return entryRewrite{action: entryActionKeep}
		}
		return entryRewrite{action: entryActionReplace, bytes: updated}
	})
	if err != nil || !changed {
		return "", false
	}
	return base64.StdEncoding.EncodeToString(rewritten), true
}

func deleteTrajectorySummaryFromBase64(rawBase64 string, sessionID string) (string, bool) {
	raw, err := decodeSessionBase64Lenient(rawBase64)
	if err != nil {
		return "", false
	}
	rewritten, changed, err := rewriteTopEntries(raw, sessionID, func([]sessionProtoField) entryRewrite {
		return entryRewrite{action: entryActionDelete}
	})
	if err != nil || !changed {
		return "", false
	}
	return base64.StdEncoding.EncodeToString(rewritten), true
}

func updateTrajectorySummariesWorkspaceBase64(
	rawBase64 string,
	sessionID string,
	newURI string,
	dir string,
) (string, bool) {
	raw, err := decodeSessionBase64Lenient(rawBase64)
	if err != nil {
		return "", false
	}
	rewritten, changed, err := rewriteTopEntries(raw, sessionID, func(entryFields []sessionProtoField) entryRewrite {
		updated, ok := updateIdeSummaryEntry(entryFields, func(innerFields []sessionProtoField) ([]byte, error) {
			return replaceWorkspaceInFields(innerFields, newURI, dir), nil
		})
		if !ok {
			return entryRewrite{action: entryActionKeep}
		}
		return entryRewrite{action: entryActionReplace, bytes: updated}
	})
	if err != nil || !changed {
		return "", false
	}
	return base64.StdEncoding.EncodeToString(rewritten), true
}

// ──────────────────────────────────────────────────────────────────────────────
// 工作区 URI / Git 元数据
// ──────────────────────────────────────────────────────────────────────────────

type sessionGitMetadata struct {
	repoName  string
	remoteURL string
	branch    string
}

func buildWorkspaceInfoBytes(workspaceURI string, dir string) []byte {
	codec := &ProtobufCodec{}
	result := make([]byte, 0, 128)
	result = append(result, codec.EncodeStringField(1, workspaceURI)...)
	result = append(result, codec.EncodeStringField(2, workspaceURI)...)

	git := resolveSessionGitMetadata(dir)
	if git != nil {
		gitBytes := make([]byte, 0, 96)
		if git.repoName != "" {
			gitBytes = append(gitBytes, codec.EncodeStringField(1, git.repoName)...)
		}
		if git.remoteURL != "" {
			gitBytes = append(gitBytes, codec.EncodeStringField(2, git.remoteURL)...)
		}
		if len(gitBytes) > 0 {
			result = append(result, codec.EncodeLengthDelimited(3, gitBytes)...)
		}
		if git.branch != "" {
			result = append(result, codec.EncodeStringField(4, git.branch)...)
		}
	}
	return result
}

func updateTrajectoryMetadataBlob(data []byte, newURI string, dir string) []byte {
	codec := &ProtobufCodec{}
	workspaceInfo := buildWorkspaceInfoBytes(newURI, dir)
	fields, err := readSessionProtoFields(data)
	if err != nil {
		fields = nil
	}

	result := make([]byte, 0, len(data)+len(workspaceInfo)+32)
	field1Replaced := false
	field7Replaced := false
	for _, field := range fields {
		switch {
		case field.number == 1 && field.wireType == 2:
			if !field1Replaced {
				result = append(result, codec.EncodeLengthDelimited(1, workspaceInfo)...)
				field1Replaced = true
			}
		case field.number == 7 && field.wireType == 2:
			if !field7Replaced {
				result = append(result, codec.EncodeStringField(7, newURI)...)
				field7Replaced = true
			}
		case field.number == 18 && field.wireType == 2 && string(field.bytes) == "outside-of-project":
			// 迁移到有效工作区时移除旧的游离标记
			continue
		default:
			result = append(result, field.raw...)
		}
	}
	if !field1Replaced {
		prefix := codec.EncodeLengthDelimited(1, workspaceInfo)
		result = append(prefix, result...)
	}
	if !field7Replaced {
		result = append(result, codec.EncodeStringField(7, newURI)...)
	}
	return result
}

func resolveSessionGitMetadata(dir string) *sessionGitMetadata {
	if dir == "" {
		return nil
	}
	gitPath := filepath.Join(dir, ".git")
	fi, err := os.Stat(gitPath)
	if err != nil {
		return nil
	}

	actualGitDir := gitPath
	if fi.Mode().IsRegular() {
		data, err := os.ReadFile(gitPath)
		if err != nil {
			return nil
		}
		line := strings.TrimSpace(string(data))
		if !strings.HasPrefix(strings.ToLower(line), "gitdir:") {
			return nil
		}
		target := strings.TrimSpace(line[len("gitdir:"):])
		if filepath.IsAbs(target) {
			actualGitDir = target
		} else {
			actualGitDir = filepath.Join(dir, target)
		}
	}

	branch := ""
	if data, err := os.ReadFile(filepath.Join(actualGitDir, "HEAD")); err == nil {
		head := strings.TrimSpace(string(data))
		if strings.HasPrefix(head, "ref: refs/heads/") {
			branch = strings.TrimPrefix(head, "ref: refs/heads/")
		} else if len(head) > 8 {
			branch = head[:8]
		} else {
			branch = head
		}
	}

	remoteURL := ""
	if data, err := os.ReadFile(filepath.Join(actualGitDir, "config")); err == nil {
		inOrigin := false
		for _, line := range strings.Split(string(data), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
				inOrigin = strings.EqualFold(trimmed, `[remote "origin"]`)
				continue
			}
			if inOrigin && strings.HasPrefix(strings.ToLower(trimmed), "url") && strings.Contains(trimmed, "=") {
				remoteURL = strings.TrimSpace(strings.SplitN(trimmed, "=", 2)[1])
				break
			}
		}
	}

	repoName := ""
	if remoteURL != "" {
		cleaned := strings.TrimSuffix(remoteURL, ".git")
		if strings.Contains(cleaned, ":") {
			repoName = cleaned[strings.LastIndex(cleaned, ":")+1:]
		} else if parts := strings.Split(cleaned, "/"); len(parts) >= 2 {
			repoName = parts[len(parts)-2] + "/" + parts[len(parts)-1]
		} else {
			repoName = cleaned
		}
	}

	return &sessionGitMetadata{repoName: repoName, remoteURL: remoteURL, branch: branch}
}

func sanitizeSessionWorkspacePath(raw string) string {
	path := strings.TrimSpace(raw)
	path = strings.TrimPrefix(path, "file://")
	path = strings.TrimRight(path, "/")
	if path == "/" {
		return ""
	}
	return path
}

func toWorkspaceFileURI(path string) string {
	clean := sanitizeSessionWorkspacePath(path)
	if clean == "" {
		return ""
	}
	slash := filepath.ToSlash(clean)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	return (&url.URL{Scheme: "file", Path: slash}).String()
}

func existingDirectory(path string) string {
	if path == "" {
		return ""
	}
	if fi, err := os.Stat(path); err == nil && fi.IsDir() {
		return path
	}
	return ""
}

// ──────────────────────────────────────────────────────────────────────────────
// 通用文件 / Base64 工具
// ──────────────────────────────────────────────────────────────────────────────

func resolveSessionHome(userHome string) string {
	if strings.TrimSpace(userHome) != "" {
		return userHome
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}

func readSessionFile(path string) ([]byte, bool) {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() || fi.Size() == 0 {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	return data, true
}

func decodeSessionBase64Lenient(raw string) ([]byte, error) {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.Trim(cleaned, "\"")
	cleaned = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, cleaned)
	if cleaned == "" {
		return nil, fmt.Errorf("empty base64 payload")
	}

	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	var lastErr error
	for _, encoding := range encodings {
		if decoded, err := encoding.DecodeString(cleaned); err == nil {
			return decoded, nil
		} else {
			lastErr = err
		}
	}
	return nil, lastErr
}
