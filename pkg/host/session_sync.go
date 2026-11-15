package host

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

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
		annotationsDir := appAnnotationsDir(home)
		pbtxtOK := updatePbtxtTitle(annotationsDir, filepath.Join(annotationsDir, sessionID+".pbtxt"), newTitle)
		return pbOK || pbtxtOK
	case model.SessionSourceIDE:
		dbOK := syncIdeStateDBTitle(sessionID, newTitle, stateDbFile, home)
		annotationsDir := ideAnnotationsDir(home)
		pbtxtOK := updatePbtxtTitle(annotationsDir, filepath.Join(annotationsDir, sessionID+".pbtxt"), newTitle)
		return dbOK || pbtxtOK
	case model.SessionSourceCLI:
		return updateCLIHistoryLine(home, sessionID, "display", newTitle)
	default:
		// IntelliJ / Xcode / Zed 等宿主没有可写的本地会话索引。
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

func rewriteAppPB(sessionID string, home string, transform func(entryFields []sessionProtoField) entryRewrite) bool {
	path := appPBPath(home)
	raw, ok := readSessionFile(path)
	if !ok {
		return false
	}
	rewritten, changed, err := rewriteTopEntries(raw, sessionID, transform)
	if err != nil || !changed {
		return false
	}
	return store.WriteFileAtomically(path, rewritten, true) == nil
}

func syncAppPBTitle(sessionID string, newTitle string, home string) bool {
	return rewriteAppPB(sessionID, home, func(entryFields []sessionProtoField) entryRewrite {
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
}

func deleteAppPBSummary(sessionID string, home string) bool {
	return rewriteAppPB(sessionID, home, func([]sessionProtoField) entryRewrite {
		return entryRewrite{action: entryActionDelete}
	})
}

// ──────────────────────────────────────────────────────────────────────────────
// IDE 物理存储：state.vscdb ItemTable + annotations
// ──────────────────────────────────────────────────────────────────────────────

func mutateIdeStateDBSummaries(
	stateDbFile string,
	home string,
	collectKeys func(*sql.DB) []string,
	transform func(raw string) (string, bool),
) bool {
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
	for _, key := range collectKeys(db) {
		raw, ok := readItemTableValue(db, key)
		if !ok || strings.TrimSpace(raw) == "" {
			continue
		}
		updated, changed := transform(raw)
		if !changed || updated == raw {
			continue
		}
		if _, err := db.Exec("UPDATE ItemTable SET value = ? WHERE key = ?", updated, key); err == nil {
			anyUpdated = true
		}
	}
	return anyUpdated
}

func syncIdeStateDBTitle(sessionID string, newTitle string, stateDbFile string, home string) bool {
	return mutateIdeStateDBSummaries(
		stateDbFile,
		home,
		func(*sql.DB) []string { return ideTrajectorySummariesKeys },
		func(raw string) (string, bool) {
			return updateTrajectorySummariesBase64(raw, sessionID, newTitle)
		},
	)
}

func deleteIdeStateDBSummary(sessionID string, stateDbFile string, home string) bool {
	return mutateIdeStateDBSummaries(
		stateDbFile,
		home,
		collectTrajectorySummaryKeys,
		func(raw string) (string, bool) {
			return deleteTrajectorySummaryFromBase64(raw, sessionID)
		},
	)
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
	if err := scopedCheckDBFile(path); err != nil {
		return nil, err
	}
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
		if ref, ok := strings.CutPrefix(head, "ref: refs/heads/"); ok {
			branch = ref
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
// 通用文件工具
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
