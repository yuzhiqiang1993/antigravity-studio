package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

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

		var lastErr error
		// 选中的模型决定走哪条链路：
		// Gemini 走官方 CloudCode 原生端点；其它供应商（BYOK 等）只能由本地代理按配置路由。
		if isGeminiModel(cfg.AITitleModel) {
			// 续签可能与重新授权或删除并发；旧结果只能在条件提交成功后使用。
			if store.IsOAuthTokenExpired(active.Tokens) && strings.TrimSpace(active.Tokens.RefreshToken) != "" {
				expected := active.Tokens
				newToken, expiresAt, err := auth.GetDefaultOAuthManager().RefreshAccessTokenContext(context.Background(), expected.RefreshToken, active, s.clientRegistry)
				refreshed := model.OAuthTokens{AccessToken: newToken, ExpiryTimestamp: expiresAt}
				if err != nil || !usableTitleAccessToken(refreshed) {
					return session.LocalSemanticRefine(contextText), nil
				}
				committed, err := s.accountStore.UpdateTokensIfUnchanged(active.ID, expected, refreshed)
				if err != nil {
					log.Printf("[Title] 刷新账号凭据保存失败: %v", err)
					return session.LocalSemanticRefine(contextText), nil
				}
				if committed {
					active.Tokens.AccessToken = newToken
					active.Tokens.ExpiryTimestamp = expiresAt
				} else {
					accounts := s.accountStore.GetAccounts()
					var latest *model.AccountInfo
					for i := range accounts {
						if active.ID != "" && accounts[i].ID == active.ID {
							latest = &accounts[i]
							break
						}
					}
					if latest == nil || !usableTitleAccessToken(latest.Tokens) {
						log.Printf("[Title] 账号已删除或没有有效的最新凭据，放弃过期的续签结果")
						return session.LocalSemanticRefine(contextText), nil
					}
					active = latest
					if s.clientRegistry != nil {
						client = s.clientRegistry.GetAPIClient(active)
					}
				}
			}
			if !usableTitleAccessToken(active.Tokens) {
				return session.LocalSemanticRefine(contextText), nil
			}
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

// sessionCurrentTitle 读取会话当前标题（结合宿主实时注解/索引与自定义标题更新时间裁决）。
func (s *StudioService) sessionCurrentTitle(sessionID string, root sessionRoot) string {
	custom, _ := s.readSessionCustomMeta(sessionID, root)
	annotationTitle, annotationModMs := session.ReadAnnotationTitle(root.rootDir, sessionID)

	var rowTitle string
	var rowModMs int64
	dbPath := filepath.Join(root.rootDir, "conversation_summaries.db")
	if fileExists(dbPath) {
		rowModMs = latestFileModTimeMillis(dbPath, dbPath+"-wal")
		u := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(dbPath), "/"), RawQuery: "mode=ro&_pragma=busy_timeout(2000)"}
		if db, err := sql.Open("sqlite", u.String()); err == nil {
			defer db.Close()
			var title sql.NullString
			if err := db.QueryRow("SELECT title FROM conversation_summaries WHERE conversation_id = ? LIMIT 1", sessionID).Scan(&title); err == nil && title.Valid {
				rowTitle = strings.TrimSpace(title.String)
			}
		}
	}

	var indexTitle string
	var indexModMs int64
	pbPath := filepath.Join(root.rootDir, "agyhub_summaries_proto.pb")
	if root.sourceType == model.SessionSourceCLI {
		if jetbox := filepath.Join(root.rootDir, "jetbox_summaries_proto.pb"); fileExists(jetbox) {
			pbPath = jetbox
		}
	}
	if fileExists(pbPath) {
		indexModMs = latestFileModTimeMillis(pbPath)
		indexTitle = strings.TrimSpace(session.DecodeAgyHubSummaries(pbPath)[sessionID].Title)
	}

	if title := selectSessionAuthoritativeTitle(custom, annotationTitle, annotationModMs, indexTitle, indexModMs, rowTitle, rowModMs); title != "" {
		return title
	}
	if root.sourceType == model.SessionSourceCLI {
		return strings.TrimSpace(session.ReadCliHistory(filepath.Join(root.rootDir, "history.jsonl"))[sessionID].Title)
	}
	return ""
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

func usableTitleAccessToken(tokens model.OAuthTokens) bool {
	access := strings.TrimSpace(tokens.AccessToken)
	return access != "" && !strings.HasPrefix(access, "host:") && tokens.ExpiryTimestamp >= 0 && !store.IsOAuthTokenExpired(tokens)
}

// isGeminiModel 判断模型是否可走官方 CloudCode 的 Gemini 原生端点。
func isGeminiModel(modelID string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(modelID)), "gemini")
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

// firstUsableAccount 沿用 access token 优先顺序，无可选账号时再尝试仅有 refresh token 的账号。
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
	var refreshOnly *model.AccountInfo
	for i := range accounts {
		if strings.TrimSpace(accounts[i].Tokens.RefreshToken) == "" {
			continue
		}
		if accounts[i].Status == model.AccountStatusActive || accounts[i].IsActive {
			return &accounts[i]
		}
		if refreshOnly == nil {
			refreshOnly = &accounts[i]
		}
	}
	return refreshOnly
}
