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

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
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

// Unknown declarations must not be mistaken for an absent hostClient.
const unknownSessionHostClient = "unknown-host-client"

// 删除需要完整的引用检查；其他写操作仍按物理根定位。
func (s *StudioService) checkSessionAmbiguity(ids []string, requireComplete bool) (map[string]sessionRoot, sessionReferences, error) {
	refs := s.collectSessionReferences()
	if requireComplete && refs.incomplete {
		return nil, refs, fmt.Errorf("会话宿主引用检查不完整，已拒绝删除")
	}
	for _, id := range ids {
		for _, root := range s.sessionRoots() {
			path := filepath.Join(root.rootDir, "brain", id, "custom-meta.json")
			if err := checkSessionWritePath(root.rootDir, path); err != nil {
				return nil, refs, fmt.Errorf("检查会话元数据 %s: %w", path, err)
			}
			info, err := os.Lstat(path)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil || !info.Mode().IsRegular() {
				return nil, refs, fmt.Errorf("检查会话元数据 %s: 不是可读取的普通文件: %v", path, err)
			}
			raw, err := os.ReadFile(path)
			var meta map[string]json.RawMessage
			if err != nil || json.Unmarshal(raw, &meta) != nil || meta == nil {
				return nil, refs, fmt.Errorf("读取或解析会话元数据失败: %s: %v", path, err)
			}
			if value, ok := meta["hostClient"]; ok {
				var client string
				if err := json.Unmarshal(value, &client); err != nil {
					return nil, refs, fmt.Errorf("解析会话宿主声明 %s: %w", path, err)
				}
				if source := declaredSessionSource(client); source != "" {
					refs.add(id, source)
				} else if strings.TrimSpace(client) != "" || strings.TrimSpace(string(value)) == "null" {
					refs.add(id, unknownSessionHostClient)
				}
			}
		}
		if len(refs.byID[id]) > 1 {
			return nil, refs, fmt.Errorf("会话 %s 存在多个宿主引用或声明，归属有歧义", id)
		}
	}
	physical := make(map[string]os.FileInfo, len(ids))
	roots := make(map[string]sessionRoot, len(ids))
	for _, root := range s.sessionRoots() {
		info, err := os.Stat(root.rootDir)
		if errors.Is(err, os.ErrNotExist) {
			if requireComplete {
				if _, linkErr := os.Lstat(root.rootDir); linkErr == nil || !errors.Is(linkErr, os.ErrNotExist) {
					return nil, refs, fmt.Errorf("检查会话物理根 %s: %w", root.rootDir, errors.Join(err, linkErr))
				}
			}
			continue
		}
		if err != nil {
			return nil, refs, fmt.Errorf("检查会话物理根 %s: %w", root.rootDir, err)
		}
		var deleted map[string]bool
		if requireComplete {
			for _, dir := range []string{"conversations", "brain"} {
				if err := checkSessionWritePath(root.rootDir, filepath.Join(root.rootDir, dir)); err != nil {
					return nil, refs, fmt.Errorf("检查会话物理目录: %w", err)
				}
			}
			marker := filepath.Join(root.rootDir, ".trash", "deleted_sessions.txt")
			if err := checkSessionWritePath(root.rootDir, marker); err != nil {
				return nil, refs, fmt.Errorf("检查会话墓碑: %w", err)
			}
			info, err := os.Lstat(marker)
			if err != nil && !os.IsNotExist(err) {
				return nil, refs, fmt.Errorf("检查会话墓碑: %w", err)
			}
			if err == nil {
				if !info.Mode().IsRegular() {
					return nil, refs, fmt.Errorf("会话墓碑不是普通文件: %s", marker)
				}
				raw, err := os.ReadFile(marker)
				if err != nil {
					return nil, refs, fmt.Errorf("读取会话墓碑: %w", err)
				}
				deleted = make(map[string]bool)
				for _, line := range strings.Split(string(raw), "\n") {
					if id := strings.TrimSpace(line); id != "" {
						deleted[id] = true
					}
				}
			}
		}
		for _, id := range ids {
			if deleted[id] {
				continue
			}
			found := false
			for _, suffix := range []string{".db", ".pb"} {
				path := filepath.Join(root.rootDir, "conversations", id+suffix)
				entry, err := os.Lstat(path)
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				if err != nil {
					return nil, refs, fmt.Errorf("检查会话物理文件 %s: %w", path, err)
				}
				if entry.Mode()&os.ModeSymlink != 0 {
					return nil, refs, fmt.Errorf("会话物理文件不能为符号链接: %s", path)
				}
				if !entry.IsDir() {
					if err := checkExactSessionEntry(path); err != nil {
						return nil, refs, err
					}
					found = true
				}
			}
			brain := filepath.Join(root.rootDir, "brain", id)
			entry, err := os.Lstat(brain)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, refs, fmt.Errorf("检查会话 brain %s: %w", brain, err)
			}
			if err == nil {
				if entry.Mode()&os.ModeSymlink != 0 {
					return nil, refs, fmt.Errorf("会话 brain 不能为符号链接: %s", brain)
				}
				if entry.IsDir() {
					if err := checkExactSessionEntry(brain); err != nil {
						return nil, refs, err
					}
					transcript, err := resolveTranscriptPathWithStatus(brain)
					if err != nil {
						return nil, refs, fmt.Errorf("检查会话转录 %s: %w", brain, err)
					}
					found = found || transcript != ""
				}
			}
			if !found {
				continue
			}
			if previous := physical[id]; previous != nil {
				if !os.SameFile(previous, info) {
					return nil, refs, fmt.Errorf("会话 %s 在多个物理根目录存在，归属有歧义", id)
				}
				continue
			}
			physical[id] = info
			roots[id] = root
		}
	}
	return roots, refs, nil
}

func checkExactSessionEntry(path string) error {
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() == filepath.Base(path) {
			return nil
		}
	}
	return fmt.Errorf("会话路径的实际名称与请求大小写不一致: %s", path)
}

func (s *StudioService) safeSessionMutationTarget(id string) (sessionRoot, *host.ScopedSessionIndex, model.HostType, error) {
	if !session.IsValidSessionID(id) {
		return sessionRoot{}, nil, "", fmt.Errorf("无效会话 ID: %q", id)
	}
	physical, refs, err := s.checkSessionAmbiguity([]string{id}, false)
	if err != nil {
		return sessionRoot{}, nil, "", err
	}
	root, _, err := s.sessionMutationTarget(id)
	if err != nil {
		return root, nil, "", err
	}
	if target, ok := physical[id]; ok && filepath.Clean(target.rootDir) != filepath.Clean(root.rootDir) {
		return sessionRoot{}, nil, "", fmt.Errorf("会话 %s 的候选与物理根不一致", id)
	}
	structured := s.collectSessionReferences()
	sharedIDE := root.sourceType == model.SessionSourceStandaloneApp && !structured.incomplete &&
		len(structured.byID[id]) == 1 && structured.byID[id][model.SessionSourceIDE] &&
		len(refs.byID[id]) == 1 && refs.byID[id][model.SessionSourceIDE]
	for source := range refs.byID[id] {
		if source != unknownSessionHostClient && !sessionSourceCompatible(source, root.sourceType) && !(sharedIDE && source == model.SessionSourceIDE) {
			return sessionRoot{}, nil, "", fmt.Errorf("会话 %s 的宿主证据 %s 与物理根 %s 不兼容", id, source, root.sourceType)
		}
	}
	target := confirmedSessionRenameHost(id, refs, structured)
	if target == "" {
		if matched, _ := confirmedAppSummaryReference(root, id, physical, refs, structured); matched {
			target = model.HostTypeApp
		}
	}
	if sharedIDE {
		scope, err := s.sharedIDESessionScope(id)
		if err != nil {
			return sessionRoot{}, nil, "", err
		}
		return root, scope, target, nil
	}
	return root, nil, target, nil
}

// The shared App index is only a notification reference when both scans have
// no competing host evidence and a matching physical target exists.
func confirmedAppSummaryReference(root sessionRoot, id string, physical map[string]sessionRoot, refs, structured sessionReferences) (bool, error) {
	actual, ok := physical[id]
	if root.sourceType != model.SessionSourceStandaloneApp || !ok || actual.sourceType != model.SessionSourceStandaloneApp || filepath.Clean(actual.rootDir) != filepath.Clean(root.rootDir) ||
		refs.incomplete || structured.incomplete || len(refs.byID[id]) != 0 || len(structured.byID[id]) != 0 {
		return false, nil
	}
	scope, err := sessionIndexScope(root)
	if err != nil {
		return false, err
	}
	return host.HasScopedAppSessionSummary(scope, id)
}

// An incomplete or changed reference scan cannot establish a unique notification target.
func confirmedSessionRenameHost(id string, refs, structured sessionReferences) model.HostType {
	if refs.incomplete || structured.incomplete || len(refs.byID[id]) != 1 {
		return ""
	}
	for source := range structured.byID[id] {
		if !refs.byID[id][source] {
			return ""
		}
	}
	switch {
	case refs.byID[id][model.SessionSourceStandaloneApp]:
		return model.HostTypeApp
	case refs.byID[id][model.SessionSourceIDE]:
		return model.HostTypeIDE
	case refs.byID[id][model.SessionSourceVSCode]:
		return model.HostTypeExtension
	case refs.byID[id][model.SessionSourceCLI]:
		return model.HostTypeCLI
	default:
		return ""
	}
}

// TogglePinSession 切换会话置顶状态
func (s *StudioService) TogglePinSession(sessionID string) error {
	root, _, _, err := s.safeSessionMutationTarget(sessionID)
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
	return filterSessions(s.buildSessionCatalog(), filter), nil
}

// GetSessionsWithStatus 返回筛选结果及同一次来源扫描的完整性状态。
func (s *StudioService) GetSessionsWithStatus(filter model.SessionFilter) (model.SessionCatalogResult, error) {
	items, incomplete := s.buildSessionCatalogWithStatus()
	filtered := filterSessions(items, filter)
	if filtered == nil {
		filtered = []model.SessionItem{}
	}
	return model.SessionCatalogResult{Items: filtered, SourceDetectionIncomplete: incomplete}, nil
}

func filterSessions(items []model.SessionItem, filter model.SessionFilter) []model.SessionItem {
	var filtered []model.SessionItem
	qLower := strings.ToLower(strings.TrimSpace(filter.Query))
	for _, it := range items {
		if filter.SourceType != nil && *filter.SourceType != "" && *filter.SourceType != "all" {
			matched := false
			for _, source := range it.SourceHosts {
				if source == *filter.SourceType {
					matched = true
					break
				}
			}
			if !matched {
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

	return filtered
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

		// 若当前账号持有 RefreshToken 且 AccessToken 已过期或缺失，则预先完成刷新续期
		if store.IsOAuthTokenExpired(active.Tokens) && strings.TrimSpace(active.Tokens.RefreshToken) != "" {
			if newToken, expiresAt, err := auth.GetDefaultOAuthManager().RefreshAccessTokenContext(context.Background(), active.Tokens.RefreshToken, active, s.clientRegistry); err == nil && newToken != "" {
				active.Tokens.AccessToken = newToken
				active.Tokens.ExpiryTimestamp = expiresAt
				if s.accountStore != nil {
					_ = s.accountStore.UpdateTokens(active.Profile.Email, active.Tokens, "", "")
				}
			}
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

		var lastErr error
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
					lastErr = err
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
			lastErr = err
			log.Printf("[Title] 模型 %s 经本地代理生成失败: %v", cfg.AITitleModel, err)
		} else {
			lastErr = fmt.Errorf("模型 %s 需要本地代理路由，但代理端口不可用", cfg.AITitleModel)
			log.Printf("[Title] %v", lastErr)
		}

		if lastErr != nil {
			log.Printf("[Title] 云端大模型标题生成未就绪 (最近错误: %v)，平滑降级至本地语义提炼", lastErr)
		}
	}

	// 云端不可用时仍给真实内容派生的候选，绝不返回固定假数据，且保证候选数量充盈完整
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

// allSessionRootsFor 查找包含指定会话物理数据或索引的所有物理根目录。
func (s *StudioService) allSessionRootsFor(sessionID string) []sessionRoot {
	var matched []sessionRoot
	seenPaths := make(map[string]bool)
	for _, root := range s.sessionRoots() {
		cleanRoot := filepath.Clean(root.rootDir)
		if seenPaths[cleanRoot] {
			continue
		}
		found := false
		for _, suffix := range []string{".db", ".pb"} {
			path := filepath.Join(root.rootDir, "conversations", sessionID+suffix)
			if entry, err := os.Lstat(path); err == nil && !entry.IsDir() {
				found = true
				break
			}
		}
		if !found {
			brain := filepath.Join(root.rootDir, "brain", sessionID)
			if entry, err := os.Lstat(brain); err == nil && entry.IsDir() {
				found = true
			}
		}
		if !found {
			if db, err := openSessionSummary(root.rootDir); err == nil && db != nil {
				var count int
				if err := db.QueryRow("SELECT COUNT(1) FROM conversation_summaries WHERE conversation_id = ?", sessionID).Scan(&count); err == nil && count > 0 {
					found = true
				}
				_ = db.Close()
			}
		}
		if found {
			seenPaths[cleanRoot] = true
			matched = append(matched, root)
		}
	}
	return matched
}

// RenameSession 重命名会话标题并更新 SQLite 数据库，同时回写宿主物理索引。
// 若会话在多个物理根目录存在（归属有歧义），不阻止修改标题，而是将所有存在的物理位置及其宿主索引全部更新。
func (s *StudioService) RenameSession(sessionID string, newTitle string) error {
	if !session.IsValidSessionID(sessionID) {
		return fmt.Errorf("无效会话 ID: %q", sessionID)
	}

	// 1. 尝试常规单一安全目标
	root, ideScope, target, err := s.safeSessionMutationTarget(sessionID)
	if err == nil {
		if err := s.updateSessionCustomMeta(root, sessionID, func(meta map[string]json.RawMessage) error {
			meta["customTitle"], _ = json.Marshal(newTitle)
			return nil
		}); err != nil {
			return err
		}
		if _, err := execSessionSummary(root.rootDir, "UPDATE conversation_summaries SET title = ? WHERE conversation_id = ?", newTitle, sessionID); err != nil {
			return fmt.Errorf("会话 %s 本地标题已提交，但汇总库更新失败: %w", sessionID, err)
		}
		if err := s.syncHostSessionRename(root, ideScope, target, sessionID, newTitle); err != nil {
			return fmt.Errorf("会话 %s 本地标题已提交，但宿主索引更新失败: %w", sessionID, err)
		}
		return nil
	}

	// 2. 若报错并非多个物理根目录歧义，直接返回具体错误
	if !strings.Contains(err.Error(), "在多个物理根目录存在") {
		return err
	}

	// 3. 归属有歧义时：不应阻止修改标题，而是将所有存在的物理位置全部更新
	matchedRoots := s.allSessionRootsFor(sessionID)
	if len(matchedRoots) == 0 {
		return err
	}

	updatedCount := 0
	var updateErrors []error
	for _, r := range matchedRoots {
		if metaErr := s.updateSessionCustomMeta(r, sessionID, func(meta map[string]json.RawMessage) error {
			meta["customTitle"], _ = json.Marshal(newTitle)
			return nil
		}); metaErr != nil {
			updateErrors = append(updateErrors, metaErr)
			continue
		}
		_, _ = execSessionSummary(r.rootDir, "UPDATE conversation_summaries SET title = ? WHERE conversation_id = ?", newTitle, sessionID)

		targetHost := model.HostType("")
		var ideSc *host.ScopedSessionIndex
		switch r.sourceType {
		case model.SessionSourceStandaloneApp:
			targetHost = model.HostTypeApp
		case model.SessionSourceIDE:
			targetHost = model.HostTypeIDE
			if sc, scErr := sessionIndexScope(r); scErr == nil {
				ideSc = &sc
			}
		case model.SessionSourceCLI:
			targetHost = model.HostTypeCLI
		}
		_ = s.syncHostSessionRename(r, ideSc, targetHost, sessionID, newTitle)
		updatedCount++
	}

	if updatedCount == 0 && len(updateErrors) > 0 {
		return errors.Join(updateErrors...)
	}
	return nil
}

// DeleteSession 删除会话所属物理根中的数据，并定向清理宿主索引。
func (s *StudioService) DeleteSession(sessionID string) error {
	if !session.IsValidSessionID(sessionID) {
		return fmt.Errorf("无效会话 ID: %q", sessionID)
	}
	_, err := s.DeleteSessions([]string{sessionID})
	return err
}

// DeleteSessions 在变更前检查整批歧义，仅清理各会话所属的物理根。
// 文件、汇总库、墓碑和宿主索引不构成跨资源事务，失败时报告本地已提交数量。
func (s *StudioService) DeleteSessions(sessionIDs []string) (int, error) {
	cleaned := validSessionIDs(sessionIDs)
	if len(cleaned) == 0 {
		if len(sessionIDs) > 0 {
			return 0, fmt.Errorf("没有有效的会话 ID，未删除")
		}
		return 0, nil
	}

	structured := s.collectSessionReferences()
	if structured.incomplete {
		return 0, fmt.Errorf("会话宿主引用检查不完整，已拒绝删除")
	}
	physical, refs, err := s.checkSessionAmbiguity(cleaned, true)
	if err != nil {
		return 0, err
	}
	ideReferences := make(map[string]bool, len(cleaned))
	for _, id := range cleaned {
		ideReferences[id] = len(structured.byID[id]) == 1 && structured.byID[id][model.SessionSourceIDE]
	}
	candidates, incomplete := s.collectSessionCandidatesWithStatus(refs)
	if incomplete {
		return 0, fmt.Errorf("会话候选检查不完整，已拒绝删除")
	}
	subagents, subagentIncomplete := s.sessionCandidateSubagentsWithStatus(candidates)
	if subagentIncomplete {
		return 0, fmt.Errorf("会话子代理检查不完整，已拒绝删除")
	}
	wanted := make(map[string]bool, len(cleaned))
	for _, id := range cleaned {
		wanted[id] = true
	}
	type deleteTarget struct {
		root     sessionRoot
		physical bool
		host     model.HostType
		ideScope *host.ScopedSessionIndex
	}
	targets := make(map[string]deleteTarget, len(cleaned))
	vsCodeHelper := host.GetDefaultVsCodeSessionHelper()
	for _, candidate := range candidates {
		if !wanted[candidate.id] {
			continue
		}
		if _, err := resolveTranscriptPathWithStatus(filepath.Join(candidate.root.rootDir, "brain", candidate.id)); err != nil {
			return 0, fmt.Errorf("会话 %s 候选检查不完整: %w", candidate.id, err)
		}
		_, hasPhysical, ok := s.resolveSessionCandidate(candidate, subagents, vsCodeHelper, nil)
		if !ok {
			continue
		}
		previous, exists := targets[candidate.id]
		if !exists || (hasPhysical && !previous.physical) {
			targets[candidate.id] = deleteTarget{root: candidate.root, physical: hasPhysical}
		}
	}
	byRoot := make(map[sessionRoot][]string)
	var failures []error
	var sharedIDEIDs []string
	for _, id := range cleaned {
		target, ok := targets[id]
		if !ok {
			return 0, fmt.Errorf("会话 %s 无可确定的列表目标，已拒绝整批删除", id)
		}
		if root, ok := physical[id]; ok && filepath.Clean(root.rootDir) != filepath.Clean(target.root.rootDir) {
			return 0, fmt.Errorf("会话 %s 的列表候选与物理根不一致，已拒绝整批删除", id)
		}
		sharedIDE := target.root.sourceType == model.SessionSourceStandaloneApp && ideReferences[id] &&
			len(refs.byID[id]) == 1 && refs.byID[id][model.SessionSourceIDE]
		for source := range refs.byID[id] {
			if source != unknownSessionHostClient && !sessionSourceCompatible(source, target.root.sourceType) && !(sharedIDE && source == model.SessionSourceIDE) {
				return 0, fmt.Errorf("会话 %s 的宿主证据 %s 与物理根 %s 不兼容，已拒绝删除", id, source, target.root.sourceType)
			}
		}
		if sharedIDE {
			target.ideScope, err = s.sharedIDESessionScope(id)
			if err != nil {
				return 0, err
			}
			target.host = model.HostTypeIDE
			sharedIDEIDs = append(sharedIDEIDs, id)
		} else {
			target.host = confirmedSessionDeleteHost(target.root, id, refs.byID[id])
			if target.host != confirmedSessionRenameHost(id, refs, structured) {
				target.host = ""
			}
			if target.host == "" {
				matched, matchErr := confirmedAppSummaryReference(target.root, id, physical, refs, structured)
				if matchErr != nil && s.hostManager != nil {
					return 0, fmt.Errorf("会话 %s 删除通知目标未确认，检查 App 摘要失败，已拒绝整批删除: %w", id, matchErr)
				}
				if matched {
					target.host = model.HostTypeApp
				}
			}
		}
		if s.hostManager != nil && target.host == "" {
			return 0, fmt.Errorf("会话 %s 删除通知目标未确认或证据冲突，已拒绝整批删除", id)
		}
		targets[id] = target
		byRoot[target.root] = append(byRoot[target.root], id)
	}
	if len(sharedIDEIDs) > 0 {
		// IDE 索引会被清理；即使另一份物理副本已有墓碑，也不能把它当成同一会话。
		_, currentRefs, err := s.checkSessionAmbiguity(sharedIDEIDs, false)
		if err != nil {
			return 0, fmt.Errorf("检查共享 IDE 会话副本: %w", err)
		}
		if currentRefs.incomplete {
			return 0, fmt.Errorf("共享 IDE 会话宿主引用检查不完整，已拒绝删除")
		}
		currentStructured := s.collectSessionReferences()
		if currentStructured.incomplete {
			return 0, fmt.Errorf("共享 IDE 会话宿主引用检查不完整，已拒绝删除")
		}
		for _, id := range sharedIDEIDs {
			if len(currentRefs.byID[id]) != 1 || !currentRefs.byID[id][model.SessionSourceIDE] || len(currentStructured.byID[id]) != 1 || !currentStructured.byID[id][model.SessionSourceIDE] {
				return 0, fmt.Errorf("会话 %s 的 IDE 引用已变化，已拒绝删除", id)
			}
		}
	}
	results := make(map[string]sessionDeleteResult, len(cleaned))
	for root, ids := range byRoot {
		local, rootErr := deleteSessionsFromRoot(root.rootDir, ids)
		for _, id := range ids {
			result := results[id]
			result.found = result.found || local[id].found
			if err := errors.Join(rootErr, local[id].err); err != nil {
				result.err = errors.Join(result.err, fmt.Errorf("%s: %w", root.rootDir, err))
			}
			results[id] = result
		}
	}
	deleted := 0
	for _, id := range cleaned {
		result := results[id]
		if result.err != nil {
			failures = append(failures, fmt.Errorf("会话 %s 本地删除未完成（可能已部分清理）: %w", id, result.err))
			continue
		}
		if result.found {
			deleted++
			if err := s.syncHostSessionDelete(targets[id].root, id, targets[id].host, targets[id].ideScope); err != nil {
				failures = append(failures, fmt.Errorf("会话 %s 本地已删除，但宿主同步未完成: %w", id, err))
			}
		} else if _, ok := targets[id]; ok {
			failures = append(failures, fmt.Errorf("会话 %s 未发现可删除的本地数据", id))
		}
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
	root, ideScope, _, err := s.safeSessionMutationTarget(sessionID)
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
	if err := s.syncHostSessionWorkspace(root, ideScope, sessionID, newWorkspace); err != nil {
		return fmt.Errorf("会话 %s 本地工作区已提交，但宿主索引更新失败: %w", sessionID, err)
	}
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

func sessionIndexScope(root sessionRoot) (host.ScopedSessionIndex, error) {
	rootDir, err := filepath.Abs(root.rootDir)
	if err != nil {
		return host.ScopedSessionIndex{}, err
	}
	scope := host.ScopedSessionIndex{Source: root.sourceType, RootDir: filepath.Clean(rootDir)}
	if root.sourceType == model.SessionSourceIDE {
		scope.IDEStateDB, err = host.ResolveStateDbPath(model.HostTypeIDE)
	}
	return scope, err
}

func (s *StudioService) syncHostSessionRename(root sessionRoot, ideScope *host.ScopedSessionIndex, target model.HostType, sessionID string, newTitle string) error {
	scope, err := sessionIndexScope(root)
	if err != nil {
		return err
	}
	_, indexErr := host.RenameScopedSessionIndex(scope, sessionID, newTitle)
	if ideScope != nil {
		_, err := host.RenameScopedSessionIndex(*ideScope, sessionID, newTitle)
		indexErr = errors.Join(indexErr, err)
	}
	if indexErr != nil {
		return indexErr
	}
	if s.hostManager != nil && target != "" {
		go func() {
			ctx, cancel := context.WithTimeout(s.operationContext(), 5*time.Second)
			defer cancel()
			if _, err := s.hostManager.GetConnectRPCHandler().BroadcastConversationAnnotationsForHost(ctx, sessionID, newTitle, target); err != nil {
				log.Printf("[Session] broadcast rename %s to %s: %v", sessionID, target, err)
			}
		}()
	}
	return nil
}

func (s *StudioService) syncHostSessionDelete(root sessionRoot, sessionID string, target model.HostType, ideScope *host.ScopedSessionIndex) error {
	if s.hostManager != nil && target == "" {
		return fmt.Errorf("删除通知目标未确认或证据冲突，已跳过实时删除通知")
	}
	scope, indexErr := sessionIndexScope(root)
	if indexErr == nil {
		_, indexErr = host.DeleteScopedSessionIndex(scope, sessionID)
	}
	if indexErr != nil {
		indexErr = fmt.Errorf("宿主索引更新失败: %w", indexErr)
	}
	if ideScope != nil {
		if _, err := host.DeleteScopedSessionIndex(*ideScope, sessionID); err != nil {
			indexErr = errors.Join(indexErr, fmt.Errorf("IDE 宿主索引更新失败: %w", err))
		}
	}
	if s.hostManager == nil {
		return indexErr
	}
	ctx, cancel := context.WithTimeout(s.operationContext(), 5*time.Second)
	defer cancel()
	if delivered, err := s.hostManager.GetConnectRPCHandler().BroadcastDeleteCascadeForHost(ctx, sessionID, target); err != nil {
		return errors.Join(indexErr, fmt.Errorf("实时删除通知尽力发送未完成，%d 个端点确认成功: %w", delivered, err))
	}
	return indexErr
}

func (s *StudioService) sharedIDESessionScope(id string) (*host.ScopedSessionIndex, error) {
	var result *host.ScopedSessionIndex
	for _, root := range s.sessionRoots() {
		if root.sourceType != model.SessionSourceIDE {
			continue
		}
		if result != nil {
			return nil, fmt.Errorf("会话 %s 存在多个 IDE 索引目录，归属有歧义", id)
		}
		scope, err := sessionIndexScope(root)
		if err != nil {
			return nil, fmt.Errorf("解析 IDE 会话索引: %w", err)
		}
		result = &scope
	}
	if result == nil {
		return nil, fmt.Errorf("会话 %s 缺少 IDE 索引目录", id)
	}
	return result, nil
}

// A reference or explicit metadata is evidence; the shared App root alone is not.
func confirmedSessionDeleteHost(root sessionRoot, sessionID string, references map[string]bool) model.HostType {
	var source model.SessionSourceType
	for _, candidate := range []model.SessionSourceType{model.SessionSourceStandaloneApp, model.SessionSourceIDE, model.SessionSourceVSCode, model.SessionSourceCLI} {
		if references[candidate] {
			if source != "" {
				return ""
			}
			source = candidate
		}
	}
	custom, _ := readSessionCustomMetaFromBrainDir(filepath.Join(root.rootDir, "brain", sessionID))
	declared := declaredSessionSource(custom.HostClient)
	if strings.TrimSpace(custom.HostClient) != "" && declared == "" {
		return ""
	}
	if source != "" && declared != "" && source != declared {
		return ""
	}
	if source == "" {
		source = declared
	}
	if !sessionSourceCompatible(source, root.sourceType) {
		return ""
	}
	switch source {
	case model.SessionSourceStandaloneApp:
		return model.HostTypeApp
	case model.SessionSourceIDE:
		return model.HostTypeIDE
	case model.SessionSourceVSCode:
		return model.HostTypeExtension
	case model.SessionSourceCLI:
		return model.HostTypeCLI
	}
	return ""
}

func (s *StudioService) syncHostSessionWorkspace(root sessionRoot, ideScope *host.ScopedSessionIndex, sessionID string, newWorkspace string) error {
	scope, err := sessionIndexScope(root)
	if err != nil {
		return err
	}
	_, indexErr := host.MoveScopedSessionIndexWorkspace(scope, sessionID, newWorkspace)
	if ideScope != nil {
		_, err := host.MoveScopedSessionIndexWorkspace(*ideScope, sessionID, newWorkspace)
		indexErr = errors.Join(indexErr, err)
	}
	return indexErr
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
