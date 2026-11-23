package service

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

// resolveSessionSource 判定会话真实宿主来源。
func resolveSessionSource(
	root sessionRoot,
	custom sessionCustomMeta,
	id string,
	vsCodeHelper *host.VsCodeSessionStorageHelper,
) (model.SessionSourceType, string) {
	sourceType := root.sourceType
	hostDetail := sessionSourceDisplayName(sourceType)

	if custom.HostClient != "" {
		parsed := sessionSourceTypeFromClientMeta(custom.HostClient)
		if parsed != "" && sessionSourceCompatible(parsed, root.sourceType) {
			sourceType = parsed
			hostDetail = firstNonEmpty(custom.HostDetail, sessionSourceDisplayName(parsed))
		} else {
			hostDetail = firstNonEmpty(custom.HostDetail, sessionSourceDisplayName(root.sourceType))
		}
	}

	// App 根目录上的 VS Code 指纹覆盖。
	if root.sourceType == model.SessionSourceStandaloneApp {
		if strings.EqualFold(custom.HostClient, "vscode") ||
			(sourceType != model.SessionSourceVSCode && vsCodeHelper != nil && vsCodeHelper.IsKnownVsCodeSession(id)) {
			sourceType = model.SessionSourceVSCode
			hostDetail = firstNonEmpty(custom.HostDetail, sessionSourceDisplayName(model.SessionSourceVSCode))
		}
	}
	return sourceType, hostDetail
}

// sessionSourceCompatible 判定宿主声明是否与物理存储根目录兼容。
func sessionSourceCompatible(declared, physical model.SessionSourceType) bool {
	switch physical {
	case model.SessionSourceStandaloneApp:
		return declared == model.SessionSourceStandaloneApp || declared == model.SessionSourceVSCode
	case model.SessionSourceIDE:
		return declared == model.SessionSourceIDE
	case model.SessionSourceCLI:
		return declared == model.SessionSourceCLI
	default:
		return declared == physical
	}
}

// declaredSessionSource accepts known host declarations, not the legacy parser's
// default-to-IDE fallback for unrecognized strings.
func declaredSessionSource(raw string) model.SessionSourceType {
	normalized := strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(raw))), "_")
	normalized = strings.ReplaceAll(normalized, "-", "_")
	switch normalized {
	case "standalone_app", "standalone", "app", "antigravity", "antigravity_2.0", "antigravity2.0", "antigravity_2", "antigravity2", "antigravity_2_0", "antigravity_app", "antigravityapp", "agyhub", "agy_hub", "hub",
		"cli", "antigravity_cli", "antigravitycli", "agy", "terminal", "cortex_trajectory_source_cli",
		"vscode", "vs_code", "visual_studio_code", "visual_studio", "visualstudio", "extension", "vscode_extension", "code",
		"ide", "antigravity_ide", "antigravityide", "cockpit", "cockpit_plugin", "plugin", "cortex_trajectory_source_ide":
		return sessionSourceTypeFromDB(normalized)
	default:
		return ""
	}
}

// sessionSourceTypeFromClientMeta 解析 custom-meta 中的宿主声明。
func sessionSourceTypeFromClientMeta(raw string) model.SessionSourceType {
	normalized := strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(raw))), "_")
	normalized = strings.ReplaceAll(normalized, "-", "_")
	switch normalized {
	case "", "unknown":
		return ""
	}
	return sessionSourceTypeFromDB(normalized)
}

func sessionSourceTypeFromDB(source string) model.SessionSourceType {
	normalized := strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(source))), "_")
	normalized = strings.ReplaceAll(normalized, "-", "_")
	switch normalized {
	case "standalone_app", "standalone", "app", "antigravity", "antigravity_2.0", "antigravity2.0", "antigravity_2", "antigravity2", "antigravity_2_0", "antigravity_app", "antigravityapp", "agyhub", "agy_hub", "hub", "":
		return model.SessionSourceStandaloneApp
	case "cli", "antigravity_cli", "antigravitycli", "agy", "terminal", "cortex_trajectory_source_cli":
		return model.SessionSourceCLI
	case "vscode", "vs_code", "visual_studio_code", "visual_studio", "visualstudio", "extension", "vscode_extension", "cursor", "windsurf", "vscodium", "codium", "code":
		return model.SessionSourceVSCode
	case "android_studio", "androidstudio", "as":
		return model.SessionSourceAndroidStudio
	case "intellij", "idea", "intellij_idea", "intellijidea":
		return model.SessionSourceIntelliJ
	case "xcode", "xcode_app", "xcodeapp":
		return model.SessionSourceXcode
	case "zed", "zed_editor", "zededitor":
		return model.SessionSourceZed
	case "jetbrains", "jet_brains", "webstorm", "pycharm", "clion", "goland", "rider", "rubymine", "appcode", "fleet", "rustrover", "rust_rover", "datagrip", "data_grip", "phpstorm", "php_storm", "aqua":
		return model.SessionSourceJetBrains
	case "ide", "antigravity_ide", "antigravityide", "cockpit", "cockpit_plugin", "plugin", "cortex_trajectory_source_ide":
		return model.SessionSourceIDE
	default:
		return model.SessionSourceIDE
	}
}

// sessionSourceDisplayName 宿主来源品牌展示名。
func sessionSourceDisplayName(sourceType model.SessionSourceType) string {
	switch sourceType {
	case model.SessionSourceStandaloneApp:
		return "Antigravity App"
	case model.SessionSourceIDE:
		return "Antigravity IDE"
	case model.SessionSourceCLI:
		return "Antigravity CLI"
	case model.SessionSourceVSCode:
		return "VS Code"
	case model.SessionSourceIntelliJ:
		return "IntelliJ IDEA"
	case model.SessionSourceAndroidStudio:
		return "Android Studio"
	case model.SessionSourceXcode:
		return "Xcode"
	case model.SessionSourceZed:
		return "Zed"
	case model.SessionSourceJetBrains:
		return "JetBrains"
	default:
		return sourceType
	}
}

// openReadOnlySQLite 以规范转义的 file URI 只读打开宿主 SQLite 数据库。
func openReadOnlySQLite(dbPath string) (*sql.DB, error) {
	uri := url.URL{
		Scheme:   "file",
		Path:     "/" + strings.TrimPrefix(filepath.ToSlash(dbPath), "/"),
		RawQuery: "mode=ro&_pragma=busy_timeout(2000)&_pragma=query_only(true)",
	}
	return sql.Open("sqlite", uri.String())
}

// openReadWriteSQLite 以规范转义的 file URI 读写打开宿主 SQLite 数据库。
func openReadWriteSQLite(dbPath string) (*sql.DB, error) {
	uri := url.URL{
		Scheme:   "file",
		Path:     "/" + strings.TrimPrefix(filepath.ToSlash(dbPath), "/"),
		RawQuery: "_pragma=busy_timeout(5000)",
	}
	return sql.Open("sqlite", uri.String())
}

// loadAppSessionRows 读取 App 端 conversation_summaries.db 作为解析兜底。
func (s *StudioService) loadAppSessionRows(dbPath string) (map[string]appSessionRow, error) {
	rows := make(map[string]appSessionRow)
	info, err := os.Stat(dbPath)
	if errors.Is(err, os.ErrNotExist) {
		return rows, nil
	}
	if err != nil {
		return rows, err
	}
	if !info.Mode().IsRegular() {
		return rows, fmt.Errorf("invalid App summary database")
	}
	db, err := openReadOnlySQLite(dbPath)
	if err != nil {
		return rows, err
	}
	defer db.Close()

	result, err := db.Query(`SELECT conversation_id, title, preview, step_count, last_modified_time, workspace_uris, source
	                         FROM conversation_summaries`)
	if err != nil {
		return rows, err
	}
	defer result.Close()

	invalid := false
	for result.Next() {
		var id string
		var title, preview, lastMod, urisJSON, source sql.NullString
		var stepCount sql.NullInt64
		if err := result.Scan(&id, &title, &preview, &stepCount, &lastMod, &urisJSON, &source); err != nil {
			invalid = true
			continue
		}
		row := appSessionRow{title: title.String, preview: preview.String, source: source.String, stepCount: int(stepCount.Int64), lastModTime: lastMod.String}
		var uris []string
		if json.Unmarshal([]byte(urisJSON.String), &uris) == nil {
			for _, uri := range uris {
				if cleaned := session.SanitizeWorkspacePath(uri); cleaned != "" {
					row.workspaces = append(row.workspaces, cleaned)
				}
			}
		}
		rows[id] = row
	}
	if err := result.Err(); err != nil {
		return rows, err
	}
	if invalid {
		return rows, fmt.Errorf("invalid App summary row")
	}
	return rows, nil
}

func (s *StudioService) sessionCandidateSubagents(candidates []sessionCandidate) map[string]bool {
	children, _ := s.sessionCandidateSubagentsWithStatus(candidates)
	return children
}

// sessionCandidateSubagentsWithStatus 预扫描各根的子代理元数据。
func (s *StudioService) sessionCandidateSubagentsWithStatus(candidates []sessionCandidate) (map[string]bool, bool) {
	children := make(map[string]bool)
	incomplete := false
	for _, candidate := range candidates {
		if candidate.index != nil && candidate.index.IsSubagent {
			children[candidate.id] = true
		}
	}
	for _, root := range s.sessionRoots() {
		brainDir := filepath.Join(root.rootDir, "brain")
		entries, err := os.ReadDir(brainDir)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				incomplete = true
			}
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			sysDir := filepath.Join(brainDir, entry.Name(), ".system_generated")
			for _, member := range parseHUDSubagentSwarmMembers(filepath.Join(sysDir, "swarm", "members.json")) {
				if cid := strings.TrimSpace(member.cid); cid != "" {
					children[cid] = true
				}
			}
			subagentDir := filepath.Join(sysDir, "subagents")
			files, err := os.ReadDir(subagentDir)
			if err != nil {
				if !errors.Is(err, os.ErrNotExist) {
					incomplete = true
				}
				continue
			}
			for _, file := range files {
				if file.IsDir() {
					continue
				}
				if id, ok := strings.CutSuffix(file.Name(), ".json"); ok {
					children[id] = true
				}
			}
		}
	}
	return children, incomplete
}

// listConversationSessionIDs 列出 conversations 目录下的会话 ID（.db / .pb）。
func listConversationSessionIDs(conversationsDir string) ([]string, error) {
	entries, err := os.ReadDir(conversationsDir)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if id, ok := strings.CutSuffix(name, ".db"); ok {
			ids = append(ids, id)
		} else if id, ok := strings.CutSuffix(name, ".pb"); ok {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// loadDeletedSessionIDs 读取根目录下的删除墓碑清单。
func loadDeletedSessionIDs(rootDir string) map[string]bool {
	deleted := make(map[string]bool)
	raw, err := os.ReadFile(filepath.Join(rootDir, ".trash", "deleted_sessions.txt"))
	if err != nil || len(raw) == 0 {
		return deleted
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if id := strings.TrimSpace(line); id != "" {
			deleted[id] = true
		}
	}
	return deleted
}

// resolveTranscriptPath 优先 transcript.jsonl，缺失或为空时回退 transcript_full.jsonl。
func resolveTranscriptPath(brainDir string) string {
	path, _ := resolveTranscriptPathWithStatus(brainDir)
	return path
}

func resolveTranscriptPathWithStatus(brainDir string) (string, error) {
	logsDir := filepath.Join(brainDir, ".system_generated", "logs")
	var statErr error
	for _, name := range []string{"transcript.jsonl", "transcript_full.jsonl"} {
		path := filepath.Join(logsDir, name)
		info, err := os.Stat(path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				statErr = errors.Join(statErr, err)
			}
			continue
		}
		if !info.IsDir() && info.Size() > 0 {
			return path, statErr
		}
	}
	return "", statErr
}

// transcriptHasSubagentMarkerFile 检查转录前 5 行是否带有子代理特征。
func transcriptHasSubagentMarkerFile(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	return transcriptHasSubagentMarker(file)
}

// readTaskMarkdownTitle 从 brain/task.md 首行提炼标题。
func readTaskMarkdownTitle(brainDir string) string {
	file, err := os.Open(filepath.Join(brainDir, "task.md"))
	if err != nil {
		return ""
	}
	defer file.Close()

	reader := bufio.NewReader(file)
	for {
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return ""
		}
		cleaned := strings.TrimSpace(strings.TrimLeft(line, "#"))
		if cleaned != "" {
			if len([]rune(cleaned)) > 36 {
				return session.TruncateRunes(cleaned, 36) + "..."
			}
			return strings.Clone(cleaned)
		}
		if err != nil {
			return ""
		}
	}
}

func selectSessionAuthoritativeTitle(
	custom sessionCustomMeta,
	annotationTitle string, annotationModMs int64,
	indexTitle string, indexModMs int64,
	rowTitle string, rowModMs int64,
) string {
	customTitle := strings.TrimSpace(custom.Title)
	if customTitle == "" {
		return firstNonEmpty(annotationTitle, indexTitle, rowTitle)
	}
	if custom.TitleUpdatedAt > 0 {
		for _, candidate := range []struct {
			title string
			modMs int64
		}{
			{annotationTitle, annotationModMs},
			{indexTitle, indexModMs},
			{rowTitle, rowModMs},
		} {
			if t := strings.TrimSpace(candidate.title); t != "" && t != customTitle && candidate.modMs > custom.TitleUpdatedAt {
				return t
			}
		}
	}
	return customTitle
}

func sessionCLITitle(candidate sessionCandidate) string {
	if candidate.cli != nil && strings.TrimSpace(candidate.cli.Title) != "" {
		return candidate.cli.Title
	}
	return ""
}

func transcriptMetaTitle(meta *session.TranscriptMeta) string {
	if meta == nil {
		return ""
	}
	return meta.Title
}

func sessionRowTitle(row *appSessionRow) string {
	if row == nil {
		return ""
	}
	return firstNonEmpty(row.title, row.preview)
}

// cleanSessionDisplayTitle 剔除 XML 残留与换行，保证主列表标题干净。
func cleanSessionDisplayTitle(raw string) string {
	title := strings.TrimSpace(session.SanitizeUTF8(raw))
	if title == "" {
		return ""
	}
	if strings.ContainsAny(title, "<>") {
		title = strings.TrimSpace(session.CleanRawPrompt(title))
	}
	title = strings.TrimSpace(strings.SplitN(title, "\n", 2)[0])
	return title
}

func dedupeSessionPaths(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, path)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func parseSessionTimestampMillis(raw string) int64 {
	if strings.TrimSpace(raw) == "" {
		return 0
	}
	layouts := []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05"}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed.UnixMilli()
		}
	}
	return 0
}

func shortSessionID(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:8]
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func conversationStoreFilePath(rootDir, sessionID, suffix string) string {
	return filepath.Join(rootDir, "conversations", sessionID+suffix)
}

func conversationDBPath(rootDir, sessionID string) string {
	return conversationStoreFilePath(rootDir, sessionID, ".db")
}

func hasConversationStoreFile(rootDir, sessionID string) bool {
	return fileExists(conversationDBPath(rootDir, sessionID)) ||
		fileExists(conversationStoreFilePath(rootDir, sessionID, ".pb"))
}

func hasConversationStoreFileLstat(rootDir, sessionID string) bool {
	for _, suffix := range []string{".db", ".pb"} {
		if entry, err := os.Lstat(conversationStoreFilePath(rootDir, sessionID, suffix)); err == nil && !entry.IsDir() {
			return true
		}
	}
	return false
}

func jetboxSummariesProtoPath(root sessionRoot) string {
	if root.sourceType == model.SessionSourceCLI {
		if jetbox := filepath.Join(root.rootDir, "jetbox_summaries_proto.pb"); fileExists(jetbox) {
			return jetbox
		}
	}
	return filepath.Join(root.rootDir, "agyhub_summaries_proto.pb")
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// latestFileModTimeMillis 返回给定路径中最新的修改时间；均不存在时返回 0。
func latestFileModTimeMillis(paths ...string) int64 {
	var latest int64
	for _, path := range paths {
		if path == "" {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if modified := info.ModTime().UnixMilli(); modified > latest {
			latest = modified
		}
	}
	return latest
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// sessionPhysicalSize 统计会话物理占用：
// conversation db + wal + pb + 当前 transcript 文件，不递归 brain 目录。
func sessionPhysicalSize(runtimeDir, sessionID string) int64 {
	if strings.TrimSpace(sessionID) == "" || filepath.Base(sessionID) != sessionID {
		return 0
	}
	var total int64
	paths := []string{
		conversationDBPath(runtimeDir, sessionID),
		conversationStoreFilePath(runtimeDir, sessionID, ".db-wal"),
		conversationStoreFilePath(runtimeDir, sessionID, ".pb"),
		filepath.Join(runtimeDir, "brain", sessionID, ".system_generated", "logs", "transcript.jsonl"),
	}
	// 优先读 transcript.jsonl，仅在其缺失或为空时回退 transcript_full.jsonl。
	transcript := paths[len(paths)-1]
	if info, err := os.Stat(transcript); err != nil || info.Size() == 0 {
		paths[len(paths)-1] = filepath.Join(runtimeDir, "brain", sessionID, ".system_generated", "logs", "transcript_full.jsonl")
	}
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
	}
	return total
}
