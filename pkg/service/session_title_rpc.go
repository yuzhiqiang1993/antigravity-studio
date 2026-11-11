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
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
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
		// 未指定模型或选中 Gemini 时走官方 CloudCode 原生端点（按动态目录候选依次尝试）；
		// 明确指定非 Gemini（如 BYOK）模型时，经由本地代理按配置路由。
		if strings.TrimSpace(cfg.AITitleModel) == "" || isGeminiModel(cfg.AITitleModel) {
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
			candidates := s.resolveOfficialTitleModelCandidates(cfg.AITitleModel)
			if len(candidates) == 0 {
				lastErr = fmt.Errorf("尚未同步可用官方模型，请先刷新账号额度或同步模型目录")
			}
			for _, modelID := range candidates {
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

var titleCandidateVersionRegex = regexp.MustCompile(`(\d+)(?:[._-](\d+))?`)

const maxTitleFallbackCandidates = 4

type scoredTitleCandidate struct {
	id            string
	score         int
	sortOrder     int64
	isRecommended bool
}

func (s *StudioService) learnStoredAccountQuotas() {
	if s == nil || s.accountStore == nil {
		return
	}
	reg := store.DefaultOfficialIdentityRegistry()
	if reg == nil {
		return
	}
	quotas := s.accountStore.GetQuotas()
	if len(quotas) == 0 {
		return
	}
	keys := make([]string, 0, len(quotas))
	for k := range quotas {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		reg.LearnFromQuotaSnapshot(quotas[k])
	}
}

func (s *StudioService) effectiveOfficialCatalogSnapshot() model.OfficialCatalogSnapshot {
	if s == nil {
		return model.OfficialCatalogSnapshot{}
	}
	if s.catalogProbe != nil && s.catalogProbe.HasData() {
		return s.catalogProbe.Snapshot()
	}
	if s.paths != nil {
		if data, err := os.ReadFile(s.paths.OfficialCatalogCacheFile()); err == nil && len(data) > 0 {
			if snap, parseErr := catalog.ParseCatalogSnapshot(string(data)); parseErr == nil {
				return snap
			}
		}
	}
	return model.OfficialCatalogSnapshot{}
}

func (s *StudioService) quotaDerivedOfficialTitleModels() []model.OfficialCatalogModel {
	if s == nil || s.accountStore == nil {
		return nil
	}
	quotas := s.accountStore.GetQuotas()
	if len(quotas) == 0 {
		return nil
	}
	reg := store.DefaultOfficialIdentityRegistry()
	accountIDs := make([]string, 0, len(quotas))
	for id := range quotas {
		accountIDs = append(accountIDs, id)
	}
	sort.Strings(accountIDs)

	seen := make(map[string]struct{})
	out := make([]model.OfficialCatalogModel, 0)
	for _, accountID := range accountIDs {
		snap := quotas[accountID]
		for _, q := range snap.Models {
			if q.Disabled {
				continue
			}
			canonical := resolveQuotaModelCanonical(q, reg)
			if canonical == "" || isPlaceholderOrInternalTitleID(canonical) {
				continue
			}
			if isArgonTitleCandidate(canonical, reg) {
				continue
			}
			family := ""
			if q.Family != nil {
				family = strings.ToLower(strings.TrimSpace(*q.Family))
			}
			if family != "gemini" && !isGeminiModel(canonical) && !isGeminiModel(q.DisplayName) {
				continue
			}
			if model.HasNonTextTitleModality(canonical, q.DisplayName) {
				continue
			}
			if _, exists := seen[canonical]; exists {
				continue
			}
			seen[canonical] = struct{}{}
			displayName := ""
			if reg != nil {
				displayName = strings.TrimSpace(reg.ResolveCanonicalDisplayName(canonical))
			}
			if displayName == "" {
				displayName = strings.TrimSpace(q.DisplayName)
			}
			if displayName == "" {
				displayName = store.FormatOfficialDisplayName(canonical)
			}
			out = append(out, model.OfficialCatalogModel{
				CatalogModelID:   canonical,
				CanonicalModelID: canonical,
				DisplayName:      displayName,
				IsRecommended:    true,
				Roles:            []string{"agent"},
			})
		}
	}
	return out
}

func (s *StudioService) effectiveOfficialTitleCatalogModels() []model.OfficialCatalogModel {
	if snap := s.effectiveOfficialCatalogSnapshot(); len(snap.Models) > 0 {
		return snap.Models
	}
	return s.quotaDerivedOfficialTitleModels()
}

// resolveOfficialTitleModelCandidates 按动态目录与通用算法算分组装官方 Gemini 候选序列。
// preferred 非空时优先排在首位；目录与配额快照均为空时返回仅含 preferred（若非空）或空切片。
func (s *StudioService) resolveOfficialTitleModelCandidates(preferred string) []string {
	cleaned := strings.TrimSpace(preferred)
	result := make([]string, 0, maxTitleFallbackCandidates)
	seen := make(map[string]struct{}, maxTitleFallbackCandidates)
	if cleaned != "" {
		result = append(result, cleaned)
		seen[cleaned] = struct{}{}
	}

	reg := store.DefaultOfficialIdentityRegistry()
	snap := s.effectiveOfficialCatalogSnapshot()
	catalogByID := make(map[string]model.OfficialCatalogModel, len(snap.Models))
	for _, m := range snap.Models {
		if m.CatalogModelID != "" {
			catalogByID[m.CatalogModelID] = m
		}
	}

	pool := make([]scoredTitleCandidate, 0, len(snap.Models)+4)
	poolSeen := make(map[string]struct{})
	addCandidate := func(id string, m *model.OfficialCatalogModel) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, dup := poolSeen[id]; dup {
			return
		}
		if isPlaceholderOrInternalTitleID(id) || isArgonTitleCandidate(id, reg) {
			return
		}
		display := ""
		apiProvider := ""
		isRecommended := false
		var sortOrder int64 = 1<<62 - 1
		if m != nil {
			if m.IsDeprecated {
				return
			}
			display = m.DisplayName
			apiProvider = m.CatalogAPIProvider
			isRecommended = m.IsRecommended
			if m.AgentSortOrder != nil {
				sortOrder = *m.AgentSortOrder
			}
		}
		if !isGeminiModel(id) && !isGeminiModel(display) && !isGeminiModel(apiProvider) {
			return
		}
		if model.HasNonTextTitleModality(id, display) {
			return
		}
		poolSeen[id] = struct{}{}
		pool = append(pool, scoredTitleCandidate{
			id:            id,
			score:         scoreOfficialTitleCandidate(id, m, snap.DefaultAgentModelID),
			sortOrder:     sortOrder,
			isRecommended: isRecommended,
		})
	}

	for _, opt := range model.DeriveTitleModelOptions(snap.Models) {
		var meta *model.OfficialCatalogModel
		if m, ok := catalogByID[opt.ID]; ok {
			copyM := m
			meta = &copyM
		}
		addCandidate(opt.ID, meta)
	}
	if len(pool) == 0 && len(snap.Models) > 0 {
		for i := range snap.Models {
			m := snap.Models[i]
			addCandidate(m.CatalogModelID, &m)
		}
	}
	if snap.DefaultAgentModelID != "" {
		var meta *model.OfficialCatalogModel
		if m, ok := catalogByID[snap.DefaultAgentModelID]; ok {
			copyM := m
			meta = &copyM
		}
		addCandidate(snap.DefaultAgentModelID, meta)
	}
	for _, groupIDs := range snap.TierGroups {
		for _, id := range groupIDs {
			var meta *model.OfficialCatalogModel
			if m, ok := catalogByID[id]; ok {
				copyM := m
				meta = &copyM
			}
			addCandidate(id, meta)
		}
	}

	if len(pool) == 0 {
		quotaModels := s.quotaDerivedOfficialTitleModels()
		quotaByID := make(map[string]model.OfficialCatalogModel, len(quotaModels))
		for _, m := range quotaModels {
			quotaByID[m.CatalogModelID] = m
		}
		for _, opt := range model.DeriveTitleModelOptions(quotaModels) {
			var meta *model.OfficialCatalogModel
			if m, ok := quotaByID[opt.ID]; ok {
				copyM := m
				meta = &copyM
			}
			addCandidate(opt.ID, meta)
		}
	}

	sort.SliceStable(pool, func(i, j int) bool {
		if pool[i].score != pool[j].score {
			return pool[i].score > pool[j].score
		}
		if pool[i].sortOrder != pool[j].sortOrder {
			return pool[i].sortOrder < pool[j].sortOrder
		}
		return pool[i].id < pool[j].id
	})

	for _, c := range pool {
		if len(result) >= maxTitleFallbackCandidates {
			break
		}
		if _, exists := seen[c.id]; exists {
			continue
		}
		seen[c.id] = struct{}{}
		result = append(result, c.id)
	}
	return result
}

// resolvePreferredAdviceModelID 动态选取网络诊断 AI 建议使用的模型，无可用模型时返回空串。
func (s *StudioService) resolvePreferredAdviceModelID(preferred string) string {
	if cleaned := strings.TrimSpace(preferred); cleaned != "" {
		return cleaned
	}
	if candidates := s.resolveOfficialTitleModelCandidates(""); len(candidates) > 0 {
		return candidates[0]
	}
	if s != nil && s.configStore != nil {
		cfg := s.configStore.Get()
		for _, variant := range cfg.ModelRouteVariants {
			if !variant.Enabled {
				continue
			}
			if key := strings.TrimSpace(model.CatalogKey(variant)); key != "" {
				return key
			}
			if runtimeID := strings.TrimSpace(variant.RuntimeModelID); runtimeID != "" {
				return runtimeID
			}
		}
		for _, binding := range cfg.ProviderModelBindings {
			if binding.Enabled && strings.TrimSpace(binding.ProviderModelID) != "" {
				return strings.TrimSpace(binding.ProviderModelID)
			}
		}
	}
	return ""
}

func resolveQuotaModelCanonical(q model.ModelQuotaInfo, reg *store.OfficialIdentityRegistry) string {
	for _, raw := range []string{q.ID, q.RuntimeModelID} {
		norm := model.NormalizeModelID(raw)
		if norm == "" {
			continue
		}
		if reg != nil {
			if canonical, ok := reg.LookupPlaceholder(norm); ok && canonical != "" {
				return canonical
			}
		}
		if !isPlaceholderOrInternalTitleID(norm) {
			return norm
		}
	}
	return ""
}

func isPlaceholderOrInternalTitleID(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(model.NormalizeModelID(id)))
	if lower == "" || strings.HasPrefix(lower, "model_placeholder_") ||
		strings.HasPrefix(lower, "tab_") || strings.HasPrefix(lower, "chat_") ||
		strings.HasPrefix(lower, "byok-") || strings.HasSuffix(lower, "-trial") {
		return true
	}
	return model.IsShortPlaceholderModelID(lower)
}

func isArgonTitleCandidate(id string, reg *store.OfficialIdentityRegistry) bool {
	lower := strings.ToLower(strings.TrimSpace(id))
	if strings.Contains(lower, "argon") {
		return true
	}
	return reg != nil && reg.IsArgonIdentifier(id)
}

func scoreOfficialTitleCandidate(id string, m *model.OfficialCatalogModel, defaultAgentID string) int {
	lower := strings.ToLower(strings.TrimSpace(id))
	score := extractVersionScore(lower)
	tokens := strings.FieldsFunc(lower, func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.')
	})
	hasFlash := false
	hasLite := false
	tierBonus := 15
	for _, tok := range tokens {
		switch tok {
		case "flash":
			hasFlash = true
		case "lite":
			hasLite = true
		case "high":
			tierBonus = 30
		case "medium", "med":
			tierBonus = 20
		case "low":
			tierBonus = 10
		case "minimal":
			tierBonus = 5
		}
	}
	if hasFlash {
		score += 2000
	} else if hasLite {
		score += 1500
	}
	score += tierBonus
	if defaultAgentID != "" && strings.EqualFold(id, defaultAgentID) {
		score += 25
	}
	if m != nil && m.IsRecommended {
		score += 5
	}
	return score
}

func extractVersionScore(lowerID string) int {
	matches := titleCandidateVersionRegex.FindAllStringSubmatch(lowerID, -1)
	best := 0
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		major, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		minor := 0
		if len(m) >= 3 && m[2] != "" {
			if parsedMinor, err := strconv.Atoi(m[2]); err == nil {
				minor = parsedMinor
			}
		}
		val := major*100 + minor*10
		if val > best {
			best = val
		}
	}
	return best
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
