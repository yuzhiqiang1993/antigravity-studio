package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
	_ "modernc.org/sqlite"
)

// =========================================================================
// 5. 会话管理大盘 (Sessions Roaming)
// =========================================================================

// sessionCustomMeta 会话 brain 目录下 custom-meta.json 的增强元数据。
type sessionCustomMeta struct {
	Title      string
	Workspace  string
	IsPinned   bool
	HostClient string
	HostDetail string
	IsSubagent bool
}

// readSessionCustomMeta 目标根优先，再按列表既有顺序回退；同时保留原始 JSON 供旧元数据迁移。
func (s *StudioService) readSessionCustomMeta(sessionID string, root sessionRoot) (sessionCustomMeta, []byte) {
	for _, candidate := range append([]sessionRoot{root}, s.sessionRoots()...) {
		if custom, raw := readSessionCustomMetaFromBrainDir(filepath.Join(candidate.rootDir, "brain", sessionID)); raw != nil {
			return custom, raw
		}
	}
	return sessionCustomMeta{}, nil
}

// readSessionCustomMetaFromBrainDir 读取指定 brain 目录下的 custom-meta.json。
func readSessionCustomMetaFromBrainDir(bDir string) (sessionCustomMeta, []byte) {
	customMetaFile := filepath.Join(bDir, "custom-meta.json")
	data, err := os.ReadFile(customMetaFile)
	if err != nil || len(data) == 0 {
		return sessionCustomMeta{}, nil
	}
	var meta struct {
		CustomTitle string `json:"customTitle"`
		Title       string `json:"title"`
		Workspace   string `json:"workspacePath"`
		IsPinned    bool   `json:"isPinned"`
		HostClient  string `json:"hostClient"`
		HostDetail  string `json:"hostDetail"`
		IsSubagent  bool   `json:"isSubagent"`
	}
	if json.Unmarshal(data, &meta) != nil {
		return sessionCustomMeta{}, nil
	}
	custom := sessionCustomMeta{
		Workspace:  meta.Workspace,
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
	return custom, data
}

// updateSessionCustomMeta 原子更新会话 brain 目录下的 custom-meta.json
func (s *StudioService) updateSessionCustomMeta(root sessionRoot, sessionID string, transform func(map[string]json.RawMessage) error) error {
	if !session.IsValidSessionID(sessionID) {
		return fmt.Errorf("无效会话 ID: %q", sessionID)
	}
	customMetaPath := filepath.Join(root.rootDir, "brain", sessionID, "custom-meta.json")
	if err := checkSessionWritePath(root.rootDir, customMetaPath); err != nil {
		return err
	}
	dataMap := make(map[string]json.RawMessage)
	raw, err := os.ReadFile(customMetaPath)
	if os.IsNotExist(err) {
		// 旧版固定写 App 根；只在目标缺失时继承当前生效的完整 JSON，不改旧文件。
		_, raw = s.readSessionCustomMeta(sessionID, root)
		if raw == nil {
			raw = []byte("{}")
		}
	} else if err != nil {
		return fmt.Errorf("读取会话元数据: %w", err)
	}
	if err := json.Unmarshal(raw, &dataMap); err != nil {
		return fmt.Errorf("解析会话元数据 %s: %w", customMetaPath, err)
	}
	if dataMap == nil {
		return fmt.Errorf("会话元数据必须为 JSON 对象: %s", customMetaPath)
	}
	if err := transform(dataMap); err != nil {
		return err
	}
	dataMap["updatedAt"] = json.RawMessage(fmt.Sprintf("%d", time.Now().UnixMilli()))
	data, err := json.MarshalIndent(dataMap, "", "  ")
	if err != nil {
		return fmt.Errorf("编码会话元数据: %w", err)
	}
	if err := store.WriteFileAtomically(customMetaPath, data, true); err != nil {
		return fmt.Errorf("写入会话元数据: %w", err)
	}
	return nil
}

// 根目录由 sessionRoots 提供；不允许其下的符号链接将写入或删除引向外部。
func checkSessionWritePath(rootDir, path string) error {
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

// TogglePinSession 切换会话置顶状态
func (s *StudioService) TogglePinSession(sessionID string) error {
	root, _, err := s.sessionMutationTarget(sessionID)
	if err != nil {
		return err
	}
	return s.updateSessionCustomMeta(root, sessionID, func(meta map[string]json.RawMessage) error {
		var current bool
		if raw, ok := meta["isPinned"]; ok {
			if err := json.Unmarshal(raw, &current); err != nil {
				return fmt.Errorf("解析会话置顶状态: %w", err)
			}
		}
		meta["isPinned"] = json.RawMessage(fmt.Sprintf("%t", !current))
		return nil
	})
}

// GetSessions 条件筛选并返回跨端会话列表
//
// 数据底座对齐 CMP：三端物理根目录独立扫描后合并，已剔除子代理、删除墓碑与幽灵行。
func (s *StudioService) GetSessions(filter model.SessionFilter) ([]model.SessionItem, error) {
	items := s.buildSessionCatalog()

	var filtered []model.SessionItem
	qLower := strings.ToLower(strings.TrimSpace(filter.Query))
	for _, it := range items {
		if filter.SourceType != nil && *filter.SourceType != "" && *filter.SourceType != "all" {
			if it.SourceType != *filter.SourceType {
				continue
			}
		}
		if filter.SelectedWorkspace != nil && *filter.SelectedWorkspace != "" {
			if it.WorkspaceName != *filter.SelectedWorkspace && it.WorkspacePath != *filter.SelectedWorkspace {
				continue
			}
		}
		if qLower != "" {
			match := strings.Contains(strings.ToLower(it.Title), qLower) ||
				strings.Contains(strings.ToLower(it.ID), qLower) ||
				strings.Contains(strings.ToLower(it.WorkspaceName), qLower)
			if !match {
				continue
			}
		}
		filtered = append(filtered, it)
	}

	// 排序：置顶会话一律排在最前
	switch filter.SortOrder {
	case model.SessionSortOrderInteractions:
		sort.Slice(filtered, func(i, j int) bool {
			if filtered[i].IsPinned != filtered[j].IsPinned {
				return filtered[i].IsPinned
			}
			return filtered[i].StepCount > filtered[j].StepCount
		})
	case model.SessionSortOrderTitle:
		sort.Slice(filtered, func(i, j int) bool {
			if filtered[i].IsPinned != filtered[j].IsPinned {
				return filtered[i].IsPinned
			}
			return filtered[i].Title < filtered[j].Title
		})
	default: // Recent
		sort.Slice(filtered, func(i, j int) bool {
			if filtered[i].IsPinned != filtered[j].IsPinned {
				return filtered[i].IsPinned
			}
			return filtered[i].UpdatedAtEpochMillis > filtered[j].UpdatedAtEpochMillis
		})
	}

	return filtered, nil
}

// GenerateSessionTitles 根据会话内容自动生成候选标题。
//
// 上下文不再只取第一条 prompt：按时间收集用户诉求（近期预算更大），
// 再把工程名、涉及文件、提交信息、文档标题作为辅助参考交给模型，
// 这样标题才跟会话真正相关，而不是复述某个局部动作。
func (s *StudioService) GenerateSessionTitles(sessionID string, rejectedTitles []string) ([]string, error) {
	root, hasRoot := s.sessionRootFor(sessionID)
	if !hasRoot {
		return nil, fmt.Errorf("未找到会话 %s 所属的数据目录", sessionID)
	}

	cfg := s.configStore.Get()
	isZh := !strings.HasPrefix(strings.ToLower(strings.TrimSpace(cfg.Language)), "en")

	brainDir := filepath.Join(root.rootDir, "brain", sessionID)
	cliHistory := filepath.Join(filepath.Dir(root.rootDir), "antigravity-cli", "history.jsonl")

	contextText := session.ExtractTitleContext(session.TitleContextOptions{
		TranscriptPath:     resolveTranscriptPath(brainDir),
		TranscriptFullPath: filepath.Join(brainDir, ".system_generated", "logs", "transcript_full.jsonl"),
		TaskPath:           filepath.Join(brainDir, "task.md"),
		PlanPath:           filepath.Join(brainDir, "implementation_plan.md"),
		WalkthroughPath:    filepath.Join(brainDir, "walkthrough.md"),
		CLIHistoryPath:     cliHistory,
		SessionID:          sessionID,
		WorkspaceName:      s.sessionWorkspaceName(sessionID, root),
		CurrentTitle:       s.sessionCurrentTitle(sessionID, root),
		IsZh:               isZh,
	})

	// 转录不可用时退回旧口径：steps 里的 user_prompt / 汇总库预览
	if strings.TrimSpace(contextText) == "" {
		contextText = s.fallbackSessionPrompt(sessionID)
	}
	if strings.TrimSpace(contextText) == "" {
		if local := session.LocalSemanticRefine(""); len(local) > 0 {
			return local, nil
		}
		return nil, fmt.Errorf("没有可用于生成标题的会话内容")
	}

	currentTitle := s.sessionCurrentTitle(sessionID, root)
	if active := s.firstUsableAccount(); active != nil {
		var client *http.Client
		if s.clientRegistry != nil {
			client = s.clientRegistry.GetAPIClient(active)
		}

		request := session.TitleRequest{
			Conversation:   contextText,
			CurrentTitle:   currentTitle,
			RejectedTitles: rejectedTitles,
			RequestedCount: 4,
		}
		if len(rejectedTitles) > 0 {
			request.RetryInstruction = "上一批候选已被拒绝，请补充 4 个新候选。已拒绝项已加入 rejectedTitles，请严格遵守长度、语言与排除规则。"
		}

		// 选中的模型决定走哪条链路：
		// Gemini 走官方 CloudCode 原生端点；其它供应商（BYOK 等）只能由本地代理按配置路由。
		if isGeminiModel(cfg.AITitleModel) {
			for _, modelID := range titleModelCandidates(cfg.AITitleModel) {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				titles, err := session.GenerateTitlesWithGemini(ctx, active, modelID, request, isZh, client)
				cancel()
				if err == nil && len(titles) > 0 {
					return titles, nil
				}
				if err != nil {
					log.Printf("[Title] 模型 %s 生成失败: %v", modelID, err)
				}
			}
		} else if baseURL := s.localProxyBaseURL(); baseURL != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			titles, err := session.GenerateTitlesViaChatCompletions(
				ctx, baseURL, cfg.AITitleModel, session.BuildTitlePrompt(isZh, request.RequestedCount), request, isZh, client,
			)
			cancel()
			if err == nil && len(titles) > 0 {
				return titles, nil
			}
			log.Printf("[Title] 模型 %s 经本地代理生成失败: %v", cfg.AITitleModel, err)
		} else {
			log.Printf("[Title] 模型 %s 需要本地代理路由，但代理端口不可用", cfg.AITitleModel)
		}
	}

	// 云端不可用时仍给真实内容派生的候选，绝不返回固定假数据
	return session.LocalSemanticRefine(contextText), nil
}

// sessionRootFor 定位会话所在的物理根目录（App / IDE / CLI）。
func (s *StudioService) sessionRootFor(sessionID string) (sessionRoot, bool) {
	root, _, err := s.sessionMutationTarget(sessionID)
	return root, err == nil
}

// sessionCurrentTitle 读取会话当前标题（自定义标题优先）。
func (s *StudioService) sessionCurrentTitle(sessionID string, root sessionRoot) string {
	if custom, _ := s.readSessionCustomMeta(sessionID, root); strings.TrimSpace(custom.Title) != "" {
		return strings.TrimSpace(custom.Title)
	}
	dbPath := filepath.Join(root.rootDir, "conversation_summaries.db")
	if !fileExists(dbPath) {
		return ""
	}
	db, err := sql.Open("sqlite", fmt.Sprintf("%s?_pragma=busy_timeout(2000)&_pragma=mode(ro)", dbPath))
	if err != nil {
		return ""
	}
	defer db.Close()

	var title string
	if err := db.QueryRow("SELECT title FROM conversation_summaries WHERE conversation_id = ? LIMIT 1", sessionID).Scan(&title); err != nil {
		return ""
	}
	return strings.TrimSpace(title)
}

// sessionWorkspaceName 读取会话所属工程名（用于标题上下文里的辅助定位）。
func (s *StudioService) sessionWorkspaceName(sessionID string, root sessionRoot) string {
	if custom, _ := s.readSessionCustomMeta(sessionID, root); strings.TrimSpace(custom.Workspace) != "" {
		return filepath.Base(custom.Workspace)
	}
	if workspace := session.ReadSessionDBWorkspace(filepath.Join(root.rootDir, "conversations", sessionID+".db")); workspace != "" {
		return filepath.Base(workspace)
	}
	return ""
}

// fallbackSessionPrompt 旧口径兜底：steps 里的 user_prompt 或汇总库预览。
func (s *StudioService) fallbackSessionPrompt(sessionID string) string {
	stepsDir := filepath.Join(s.paths.SharedRuntimeDir(), "brain", sessionID, ".system_generated", "steps")
	if entries, err := os.ReadDir(stepsDir); err == nil {
		for _, entry := range entries {
			if !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			raw, readErr := os.ReadFile(filepath.Join(stepsDir, entry.Name()))
			if readErr != nil {
				continue
			}
			var step map[string]any
			if json.Unmarshal(raw, &step) == nil {
				if prompt, ok := step["user_prompt"].(string); ok && strings.TrimSpace(prompt) != "" {
					return prompt
				}
			}
		}
	}

	dbPath := filepath.Join(s.paths.SharedRuntimeDir(), "conversation_summaries.db")
	if !fileExists(dbPath) {
		return ""
	}
	db, err := sql.Open("sqlite", fmt.Sprintf("%s?_pragma=busy_timeout(2000)&_pragma=mode(ro)", dbPath))
	if err != nil {
		return ""
	}
	defer db.Close()

	var preview, title string
	if err := db.QueryRow("SELECT preview, title FROM conversation_summaries WHERE conversation_id = ?", sessionID).Scan(&preview, &title); err != nil {
		return ""
	}
	if strings.TrimSpace(preview) != "" {
		return preview
	}
	return title
}

// isGeminiModel 判断模型是否可走官方 CloudCode 的 Gemini 原生端点。
func isGeminiModel(modelID string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(modelID)), "gemini")
}

// localProxyBaseURL 返回本地代理的基址（未启动时返回空串）。
func (s *StudioService) localProxyBaseURL() string {
	if s.proxyServer == nil {
		return ""
	}
	port := s.proxyServer.GetActualPort()
	if port <= 0 {
		return ""
	}
	return fmt.Sprintf("http://127.0.0.1:%d", port)
}

// titleModelCandidates 标题生成的模型梯队：配置项优先，其余为官方 Gemini 兜底。
func titleModelCandidates(preferred string) []string {
	ladder := []string{"gemini-3.8-flash-high", "gemini-3.8-flash-medium", "gemini-2.5-flash"}
	cleaned := strings.TrimSpace(preferred)
	if cleaned == "" {
		return ladder
	}
	result := []string{cleaned}
	for _, model := range ladder {
		if model != cleaned {
			result = append(result, model)
		}
	}
	return result
}

// firstUsableAccount 取当前可用的账号（活跃优先，其次任意有凭据的账号）。
func (s *StudioService) firstUsableAccount() *model.AccountInfo {
	accounts := s.accountStore.GetAccounts()
	for i := range accounts {
		if accounts[i].Status == model.AccountStatusActive || accounts[i].IsActive {
			if accounts[i].Tokens.AccessToken != "" {
				return &accounts[i]
			}
		}
	}
	for i := range accounts {
		if accounts[i].Tokens.AccessToken != "" {
			return &accounts[i]
		}
	}
	return nil
}

// RenameSession 重命名会话标题并更新 SQLite 数据库，同时回写宿主物理索引。
func (s *StudioService) RenameSession(sessionID string, newTitle string) error {
	root, sourceType, err := s.sessionMutationTarget(sessionID)
	if err != nil {
		return err
	}
	if err := s.updateSessionCustomMeta(root, sessionID, func(meta map[string]json.RawMessage) error {
		meta["customTitle"], _ = json.Marshal(newTitle)
		return nil
	}); err != nil {
		return err
	}
	if _, err := execSessionSummary(root.rootDir, "UPDATE conversation_summaries SET title = ? WHERE conversation_id = ?", newTitle, sessionID); err != nil {
		return fmt.Errorf("会话 %s 本地标题已提交，但汇总库更新失败: %w", sessionID, err)
	}
	s.syncHostSessionRename(sourceType, sessionID, newTitle)
	return nil
}

// DeleteSession 从数据库与物理磁盘彻底删除会话，并清理各宿主索引。
func (s *StudioService) DeleteSession(sessionID string) error {
	if !session.IsValidSessionID(sessionID) {
		return fmt.Errorf("无效会话 ID: %q", sessionID)
	}
	_, err := s.DeleteSessions([]string{sessionID})
	return err
}

// DeleteSessions 逐项清理各物理根目录与宿主索引，返回本地确认删除的会话数。
// 文件、汇总库和墓碑不构成跨资源事务；部分失败返回已提交数量及错误，不回滚本地。
// 宿主同步仅为 best-effort；本地成功不代表所有宿主同步成功。
func (s *StudioService) DeleteSessions(sessionIDs []string) (int, error) {
	cleaned := validSessionIDs(sessionIDs)
	if len(cleaned) == 0 {
		return 0, nil
	}

	results := make(map[string]sessionDeleteResult, len(cleaned))
	for _, root := range s.sessionRoots() {
		local, rootErr := deleteSessionsFromRoot(root.rootDir, cleaned)
		for _, id := range cleaned {
			result := results[id]
			result.found = result.found || local[id].found
			if err := errors.Join(rootErr, local[id].err); err != nil {
				result.err = errors.Join(result.err, fmt.Errorf("%s: %w", root.rootDir, err))
			}
			results[id] = result
		}
	}
	deleted := 0
	var failures []error
	for _, id := range cleaned {
		result := results[id]
		if result.err != nil {
			failures = append(failures, fmt.Errorf("会话 %s 本地删除未完成（可能已部分清理）: %w", id, result.err))
			continue
		}
		if result.found {
			deleted++
		}
		s.syncHostSessionDelete(id)
	}
	if err := errors.Join(failures...); err != nil {
		return deleted, fmt.Errorf("批量删除部分失败，本地确认成功 %d/%d 个会话: %w", deleted, len(cleaned), err)
	}
	return deleted, nil
}

type sessionDeleteResult struct {
	found bool
	err   error
}

// 每根只提交一次汇总库事务、一次墓碑；文件错误逐 ID 保留，不阻断其他会话。
func deleteSessionsFromRoot(rootDir string, sessionIDs []string) (map[string]sessionDeleteResult, error) {
	results := make(map[string]sessionDeleteResult, len(sessionIDs))
	if _, err := os.Stat(rootDir); os.IsNotExist(err) {
		return results, nil
	} else if err != nil {
		return results, err
	}
	for _, path := range []string{
		filepath.Join(rootDir, "conversations"),
		filepath.Join(rootDir, ".trash", "deleted_sessions.txt"),
	} {
		if err := checkSessionWritePath(rootDir, path); err != nil {
			return results, err
		}
	}
	db, err := openSessionSummary(rootDir)
	if err != nil {
		return results, fmt.Errorf("打开汇总库: %w", err)
	}
	if db != nil {
		defer db.Close()
		tx, err := db.Begin()
		if err != nil {
			return results, fmt.Errorf("开始汇总库事务: %w", err)
		}
		defer tx.Rollback()
		for _, id := range sessionIDs {
			result, err := tx.Exec("DELETE FROM conversation_summaries WHERE conversation_id = ?", id)
			if err != nil {
				return results, fmt.Errorf("删除汇总库行 %s: %w", id, err)
			}
			rows, err := result.RowsAffected()
			if err != nil {
				return results, err
			}
			results[id] = sessionDeleteResult{found: rows > 0}
		}
		if err := tx.Commit(); err != nil {
			return results, fmt.Errorf("提交汇总库删除: %w", err)
		}
	}
	var completed []string
	for _, id := range sessionIDs {
		result := results[id]
		found, err := deleteSessionFiles(rootDir, id)
		result.found, result.err = result.found || found, err
		results[id] = result
		if err == nil {
			completed = append(completed, id)
		}
	}
	if len(completed) > 0 {
		if err := markSessionsDeleted(rootDir, completed); err != nil {
			for _, id := range completed {
				result := results[id]
				result.err = fmt.Errorf("写入删除墓碑: %w", err)
				results[id] = result
			}
		}
	}
	return results, nil
}

func deleteSessionFiles(rootDir, sessionID string) (bool, error) {
	if err := checkSessionWritePath(rootDir, filepath.Join(rootDir, "brain", sessionID)); err != nil {
		return false, err
	}
	found := false
	for _, suffix := range []string{".db", ".db-wal", ".db-shm", ".pb"} {
		if err := os.Remove(filepath.Join(rootDir, "conversations", sessionID+suffix)); err == nil {
			found = true
		} else if !os.IsNotExist(err) {
			return found, fmt.Errorf("删除会话文件: %w", err)
		}
	}
	brainDir := filepath.Join(rootDir, "brain", sessionID)
	if _, err := os.Lstat(brainDir); err == nil {
		found = true
	} else if !os.IsNotExist(err) {
		return found, err
	}
	if err := os.RemoveAll(brainDir); err != nil {
		return found, fmt.Errorf("删除会话 brain: %w", err)
	}
	return found, nil
}

// 缺少汇总库是正常情况；已存在但不可读、损坏或执行失败必须向上传播。
func openSessionSummary(rootDir string) (*sql.DB, error) {
	dbPath := filepath.Join(rootDir, "conversation_summaries.db")
	if err := checkSessionWritePath(rootDir, dbPath); err != nil {
		return nil, err
	}
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return sql.Open("sqlite", fmt.Sprintf("%s?_pragma=busy_timeout(5000)", dbPath))
}

func execSessionSummary(rootDir, query string, args ...any) (int64, error) {
	db, err := openSessionSummary(rootDir)
	if err != nil || db == nil {
		return 0, err
	}
	defer db.Close()
	result, err := db.Exec(query, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// markSessionsDeleted 写入删除墓碑（对齐 CMP markSessionsAsDeleted），
// 防止宿主索引或 brain 目录残留导致会话在下次扫描时死灰复然。
func markSessionsDeleted(rootDir string, sessionIDs []string) error {
	markerPath := filepath.Join(rootDir, ".trash", "deleted_sessions.txt")
	raw, err := os.ReadFile(markerPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	existing := make(map[string]bool)
	for _, line := range strings.Split(string(raw), "\n") {
		if id := strings.TrimSpace(line); id != "" {
			existing[id] = true
		}
	}

	var builder strings.Builder
	for id := range existing {
		builder.WriteString(id)
		builder.WriteString("\n")
	}
	for _, id := range sessionIDs {
		if existing[id] {
			continue
		}
		existing[id] = true
		builder.WriteString(id)
		builder.WriteString("\n")
	}
	return store.WriteFileAtomically(markerPath, []byte(builder.String()), true)
}

func validSessionIDs(sessionIDs []string) []string {
	seen := make(map[string]struct{}, len(sessionIDs))
	out := make([]string, 0, len(sessionIDs))
	for _, raw := range sessionIDs {
		id := strings.TrimSpace(raw)
		if !session.IsValidSessionID(id) {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// MoveSessionWorkspace 变更会话归属的工作区，并回写宿主物理索引。
func (s *StudioService) MoveSessionWorkspace(sessionID string, newWorkspace string) error {
	root, sourceType, err := s.sessionMutationTarget(sessionID)
	if err != nil {
		return err
	}
	if err := s.updateSessionCustomMeta(root, sessionID, func(meta map[string]json.RawMessage) error {
		meta["workspacePath"], _ = json.Marshal(newWorkspace)
		return nil
	}); err != nil {
		return err
	}
	workspaceURIs, _ := json.Marshal([]string{newWorkspace})
	if _, err := execSessionSummary(root.rootDir, "UPDATE conversation_summaries SET workspace_uris = ? WHERE conversation_id = ?", string(workspaceURIs), sessionID); err != nil {
		return fmt.Errorf("会话 %s 本地工作区已提交，但汇总库更新失败: %w", sessionID, err)
	}
	s.syncHostSessionWorkspace(sourceType, sessionID, newWorkspace)
	return nil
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

// 宿主同步保持 best-effort：bool false 也可能表示无匹配项，不能据此判定 RPC 失败。
// 本地成功不代表所有宿主同步成功；可观测的后台广播错误仅记录日志。
func (s *StudioService) syncHostSessionRename(sourceType model.SessionSourceType, sessionID string, newTitle string) {
	home, _ := os.UserHomeDir()
	stateDB, _ := host.ResolveStateDbPath(model.HostTypeIDE)
	host.SyncHostSessionRename(sourceType, sessionID, newTitle, home, stateDB)

	if s.hostManager == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(s.operationContext(), 5*time.Second)
		defer cancel()
		if _, err := s.hostManager.GetConnectRPCHandler().BroadcastConversationAnnotations(ctx, sessionID, newTitle); err != nil {
			log.Printf("[Session] broadcast rename %s: %v", sessionID, err)
		}
	}()
}

func (s *StudioService) syncHostSessionDelete(sessionID string) {
	home, _ := os.UserHomeDir()
	stateDB, _ := host.ResolveStateDbPath(model.HostTypeIDE)
	host.PurgeHostSession(sessionID, home, stateDB)

	if s.hostManager == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(s.operationContext(), 5*time.Second)
		defer cancel()
		if _, err := s.hostManager.GetConnectRPCHandler().BroadcastDeleteCascade(ctx, sessionID); err != nil {
			log.Printf("[Session] broadcast delete %s: %v", sessionID, err)
		}
	}()
}

func (s *StudioService) syncHostSessionWorkspace(sourceType model.SessionSourceType, sessionID string, newWorkspace string) {
	home, _ := os.UserHomeDir()
	stateDB, _ := host.ResolveStateDbPath(model.HostTypeIDE)
	host.SyncHostSessionWorkspace(sourceType, sessionID, newWorkspace, home, stateDB)
}

// sessionPhysicalSize 统计会话物理占用，口径对齐 CMP SessionDataSource：
// conversation db + wal + pb + 当前 transcript 文件，不递归 brain 目录。
func sessionPhysicalSize(runtimeDir, sessionID string) int64 {
	if strings.TrimSpace(sessionID) == "" || filepath.Base(sessionID) != sessionID {
		return 0
	}
	conversationsDir := filepath.Join(runtimeDir, "conversations")
	var total int64
	paths := []string{
		filepath.Join(conversationsDir, sessionID+".db"),
		filepath.Join(conversationsDir, sessionID+".db-wal"),
		filepath.Join(conversationsDir, sessionID+".pb"),
		filepath.Join(runtimeDir, "brain", sessionID, ".system_generated", "logs", "transcript.jsonl"),
	}
	// CMP 优先读 transcript.jsonl，仅在其缺失或为空时回退 transcript_full.jsonl。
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
