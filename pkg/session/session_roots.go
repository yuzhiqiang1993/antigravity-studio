package session

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 会话来源、索引和历史文件的读写共用同一份物理文件名。
const (
	SummaryDBName      = "conversation_summaries.db"
	CLIHistoryName     = "history.jsonl"
	AppSummaryName     = "agyhub_summaries_proto.pb"
	CustomMetaName     = "custom-meta.json"
	TranscriptName     = "transcript.jsonl"
	FullTranscriptName = "transcript_full.jsonl"
	MembersFileName    = "members.json"
)

// AtomicWriteFunc 注入原子写入实现（由上层传入 store.WriteFileAtomically，避免 pkg/session 反向依赖 pkg/store）。
type AtomicWriteFunc func(targetPath string, data []byte, disallowSymlinks bool) error

// Root 会话物理存储根目录。
type Root struct {
	SourceType model.SessionSourceType
	RootDir    string
}

// DefaultRoots 根据 SharedRuntimeDir 返回三端物理根目录（App / IDE / CLI）。
func DefaultRoots(sharedRuntimeDir string) []Root {
	baseDir := filepath.Dir(sharedRuntimeDir)
	return []Root{
		{SourceType: model.SessionSourceStandaloneApp, RootDir: sharedRuntimeDir},
		{SourceType: model.SessionSourceIDE, RootDir: filepath.Join(baseDir, model.IDEDataDirName)},
		{SourceType: model.SessionSourceCLI, RootDir: filepath.Join(baseDir, model.CLIDataDirName)},
	}
}

// CustomMeta 会话 brain 目录下 custom-meta.json 的增强元数据。
type CustomMeta struct {
	Title          string
	TitleUpdatedAt int64
	Workspace      string
	ProjectID      string
	IsPinned       bool
	HostClient     string
	HostDetail     string
	IsSubagent     bool
}

// ConversationStoreFilePath 返回 conversations/<id><suffix> 路径。
func ConversationStoreFilePath(rootDir, sessionID, suffix string) string {
	return filepath.Join(rootDir, "conversations", sessionID+suffix)
}

// ConversationDBPath 返回 conversations/<id>.db 路径。
func ConversationDBPath(rootDir, sessionID string) string {
	return ConversationStoreFilePath(rootDir, sessionID, ".db")
}

// HasConversationStoreFile 检查 conversations/<id>.db 或 .pb 是否存在（跟随符号链接）。
func HasConversationStoreFile(rootDir, sessionID string) bool {
	return FileExists(ConversationDBPath(rootDir, sessionID)) ||
		FileExists(ConversationStoreFilePath(rootDir, sessionID, ".pb"))
}

// HasConversationStoreFileLstat 使用 Lstat 检查 conversations/<id>.db 或 .pb 是否存在。
func HasConversationStoreFileLstat(rootDir, sessionID string) bool {
	for _, suffix := range []string{".db", ".pb"} {
		if entry, err := os.Lstat(ConversationStoreFilePath(rootDir, sessionID, suffix)); err == nil && !entry.IsDir() {
			return true
		}
	}
	return false
}

// JetboxSummariesProtoPath 返回根目录对应的摘要 protobuf 索引路径。
func JetboxSummariesProtoPath(rootDir string, sourceType model.SessionSourceType) string {
	if sourceType == model.SessionSourceCLI {
		if jetbox := filepath.Join(rootDir, "jetbox_summaries_proto.pb"); FileExists(jetbox) {
			return jetbox
		}
	}
	return filepath.Join(rootDir, AppSummaryName)
}

// FileExists 判断普通文件是否存在。
func FileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// DirExists 判断目录是否存在。
func DirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// LatestFileModTimeMillis 返回给定路径中最新的修改时间毫秒值；均不存在时返回 0。
func LatestFileModTimeMillis(paths ...string) int64 {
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

// ListConversationSessionIDs 列出 conversations 目录下的会话 ID（.db / .pb）。
func ListConversationSessionIDs(conversationsDir string) ([]string, error) {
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

// ResolveTranscriptPath 优先 transcript.jsonl，缺失或为空时回退 transcript_full.jsonl。
func ResolveTranscriptPath(brainDir string) string {
	path, _ := ResolveTranscriptPathWithStatus(brainDir)
	return path
}

// ResolveTranscriptPathWithStatus 返回有效的转录路径及非 NotExist 的 stat 错误。
func ResolveTranscriptPathWithStatus(brainDir string) (string, error) {
	logsDir := filepath.Join(brainDir, ".system_generated", "logs")
	var statErr error
	for _, name := range []string{TranscriptName, FullTranscriptName} {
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

// TranscriptHasSubagentMarker 检查转录前 5 行是否带有子代理特征。
func TranscriptHasSubagentMarker(transcript io.Reader) bool {
	reader := bufio.NewReader(transcript)
	for i := 0; i < 5; i++ {
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return false
		}
		if i == 0 && (strings.Contains(line, `When you are done, call the finish tool with your result.\n</USER_REQUEST>`) ||
			strings.Contains(line, "When you are done, call the finish tool with your result.\n</USER_REQUEST>")) {
			return true
		}
		if strings.Contains(line, "reply to your parent") ||
			strings.Contains(line, "You are a specialized") ||
			strings.Contains(line, "You are an agent") ||
			strings.Contains(line, "pipeline coordinator") ||
			(strings.Contains(line, "**Task**:") && strings.Contains(line, "**Additional Context**:")) {
			return true
		}
		if err != nil {
			return false
		}
	}
	return false
}

// TranscriptHasSubagentMarkerFile 检查指定转录文件前 5 行是否带有子代理特征。
func TranscriptHasSubagentMarkerFile(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	return TranscriptHasSubagentMarker(file)
}

// ReadTaskMarkdownTitle 从 brain/task.md 首行提炼标题。
func ReadTaskMarkdownTitle(brainDir string) string {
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
				return TruncateRunes(cleaned, 36) + "..."
			}
			return strings.Clone(cleaned)
		}
		if err != nil {
			return ""
		}
	}
}

// ReadFirstStepUserPrompt 读取 brain/<id>/.system_generated/steps/*.json 中首个非空 user_prompt。
func ReadFirstStepUserPrompt(brainDir string) string {
	stepsDir := filepath.Join(brainDir, ".system_generated", "steps")
	entries, err := os.ReadDir(stepsDir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, exceeded, readErr := limitio.ReadFile(filepath.Join(stepsDir, entry.Name()), 4<<20)
		if readErr != nil || exceeded {
			continue
		}
		var step struct {
			UserPrompt string `json:"user_prompt"`
		}
		if json.Unmarshal(raw, &step) == nil {
			if prompt := step.UserPrompt; strings.TrimSpace(prompt) != "" {
				return prompt
			}
		}
	}
	return ""
}

// SessionPhysicalSizeWithTranscript 使用已解析的 transcriptPath 统计会话物理占用，避免重复定位转录文件。
func SessionPhysicalSizeWithTranscript(runtimeDir, sessionID, transcriptPath string) int64 {
	if strings.TrimSpace(sessionID) == "" || filepath.Base(sessionID) != sessionID {
		return 0
	}
	var total int64
	paths := []string{
		ConversationDBPath(runtimeDir, sessionID),
		ConversationStoreFilePath(runtimeDir, sessionID, ".db-wal"),
		ConversationStoreFilePath(runtimeDir, sessionID, ".pb"),
		transcriptPath,
	}
	for _, path := range paths {
		if path == "" {
			continue
		}
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
	}
	return total
}

// HasSessionPresenceInRoot 检查会话在指定根目录中是否存在物理库或 brain 目录。
func HasSessionPresenceInRoot(rootDir, sessionID string) bool {
	if rootDir == "" || !IsValidSessionID(sessionID) {
		return false
	}
	if FileExists(ConversationDBPath(rootDir, sessionID)) ||
		FileExists(ConversationStoreFilePath(rootDir, sessionID, ".pb")) {
		return true
	}
	_, err := os.Stat(filepath.Join(rootDir, "brain", sessionID))
	return err == nil
}

// CheckSessionWritePath 确认目标路径位于 rootDir 内，且路径链上不包含任何符号链接。
func CheckSessionWritePath(rootDir, path string) error {
	rel, err := filepath.Rel(rootDir, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("会话路径超出数据目录: %s", path)
	}
	current := rootDir
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("会话写入路径不能为符号链接: %s", current)
		}
	}
	return nil
}

// ReadCustomMetaFromBrainDir 读取指定 brain 目录下的 custom-meta.json。
func ReadCustomMetaFromBrainDir(bDir string) (CustomMeta, []byte) {
	customMetaFile := filepath.Join(bDir, CustomMetaName)
	data, err := os.ReadFile(customMetaFile)
	if err != nil || len(data) == 0 {
		return CustomMeta{}, nil
	}
	var meta struct {
		CustomTitle    string `json:"customTitle"`
		Title          string `json:"title"`
		TitleUpdatedAt int64  `json:"titleUpdatedAt"`
		UpdatedAt      int64  `json:"updatedAt"`
		Workspace      string `json:"workspacePath"`
		ProjectID      string `json:"workspaceProjectId"`
		IsPinned       bool   `json:"isPinned"`
		HostClient     string `json:"hostClient"`
		HostDetail     string `json:"hostDetail"`
		IsSubagent     bool   `json:"isSubagent"`
	}
	if json.Unmarshal(data, &meta) != nil {
		return CustomMeta{}, nil
	}
	custom := CustomMeta{
		Workspace:  meta.Workspace,
		ProjectID:  meta.ProjectID,
		IsPinned:   meta.IsPinned,
		HostClient: meta.HostClient,
		HostDetail: meta.HostDetail,
		IsSubagent: meta.IsSubagent,
	}
	if meta.CustomTitle != "" {
		custom.Title = meta.CustomTitle
	} else if meta.Title != "" {
		custom.Title = meta.Title
	}
	if meta.TitleUpdatedAt > 0 {
		custom.TitleUpdatedAt = meta.TitleUpdatedAt
	} else if meta.UpdatedAt > 0 {
		custom.TitleUpdatedAt = meta.UpdatedAt
	}
	return custom, data
}

// ReadCustomMeta 目标根优先，再按 roots 既有顺序回退读取 custom-meta.json。
func ReadCustomMeta(sessionID string, primary Root, roots []Root) (CustomMeta, []byte) {
	if primary.RootDir != "" {
		if custom, raw := ReadCustomMetaFromBrainDir(filepath.Join(primary.RootDir, "brain", sessionID)); raw != nil {
			return custom, raw
		}
	}
	for _, candidate := range roots {
		if candidate.RootDir == primary.RootDir {
			continue
		}
		if custom, raw := ReadCustomMetaFromBrainDir(filepath.Join(candidate.RootDir, "brain", sessionID)); raw != nil {
			return custom, raw
		}
	}
	return CustomMeta{}, nil
}

// UpdateCustomMeta 原子更新会话 brain 目录下的 custom-meta.json。
func UpdateCustomMeta(
	root Root,
	roots []Root,
	sessionID string,
	transform func(map[string]json.RawMessage) error,
	writeAtomic AtomicWriteFunc,
) error {
	if !IsValidSessionID(sessionID) {
		return fmt.Errorf("无效会话 ID: %q", sessionID)
	}
	if writeAtomic == nil {
		return fmt.Errorf("missing atomic write callback")
	}
	customMetaPath := filepath.Join(root.RootDir, "brain", sessionID, CustomMetaName)
	if err := CheckSessionWritePath(root.RootDir, customMetaPath); err != nil {
		return err
	}
	if info, err := os.Lstat(customMetaPath); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("会话元数据不是普通文件: %s", customMetaPath)
	}
	dataMap := make(map[string]json.RawMessage)
	raw, err := os.ReadFile(customMetaPath)
	if os.IsNotExist(err) {
		_, raw = ReadCustomMeta(sessionID, root, roots)
	} else if err != nil {
		return fmt.Errorf("读取会话元数据: %w", err)
	}
	if len(raw) > 0 {
		if json.Unmarshal(raw, &dataMap) != nil || dataMap == nil {
			dataMap = make(map[string]json.RawMessage)
		}
	}
	if _, hasTitle := dataMap["customTitle"]; hasTitle {
		if _, hasTitleTs := dataMap["titleUpdatedAt"]; !hasTitleTs {
			if prevUpdated, ok := dataMap["updatedAt"]; ok {
				dataMap["titleUpdatedAt"] = prevUpdated
			}
		}
	}
	if err := transform(dataMap); err != nil {
		return err
	}
	dataMap["updatedAt"] = json.RawMessage(fmt.Sprintf("%d", time.Now().UnixMilli()))
	data, err := json.MarshalIndent(dataMap, "", "  ")
	if err != nil {
		return fmt.Errorf("编码会话元数据: %w", err)
	}
	if err := writeAtomic(customMetaPath, data, true); err != nil {
		return fmt.Errorf("写入会话元数据: %w", err)
	}
	return nil
}

// HasBrainDirLstat 使用 Lstat 检查 brain/<id> 目录是否存在。
func HasBrainDirLstat(rootDir, sessionID string) bool {
	if rootDir == "" || !IsValidSessionID(sessionID) {
		return false
	}
	entry, err := os.Lstat(filepath.Join(rootDir, "brain", sessionID))
	return err == nil && entry.IsDir()
}

// CheckReadableDir 检查目录是否存在且可读。
func CheckReadableDir(dir string) (exists bool, readable bool) {
	fi, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false, false
	}
	if err != nil || !fi.IsDir() {
		return true, false
	}
	if _, err := os.ReadDir(dir); err != nil {
		return true, false
	}
	return true, true
}

// RootDirs 提取各会话根目录的物理路径切片。
func RootDirs(roots []Root) []string {
	dirs := make([]string, 0, len(roots))
	for _, root := range roots {
		if root.RootDir != "" {
			dirs = append(dirs, root.RootDir)
		}
	}
	return dirs
}
