package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

var hudDOMContextWindowPattern = regexp.MustCompile(`^(\d+(?:\.\d+)?)\s*([kKmM])$`)

const (
	hudAutoInjectStartupDelay = 1500 * time.Millisecond
	hudBridgeActionGetMetrics = "get_metrics"
	hudBridgeActionOptimize   = "optimize_prompt"
)

const hudEligibleActivityWhere = `
	status_code >= 200 AND status_code < 400
	AND coalesce(error_source, '') = ''
	AND coalesce(error_message, '') = ''
	AND is_subagent = 0
	AND lower(coalesce(compression_state, '')) NOT IN (
		'terminal_classifier',
		'title_generation',
		'chapter_title',
		'agent_monitoring',
		'web_search',
		'compression_task'
	)
`

const hudCompletedSuccessWhere = `
	status_code >= 200 AND status_code < 400
	AND coalesce(error_source, '') = ''
	AND coalesce(error_message, '') = ''
`

// NotifyActivityLogged 在网关完成并落盘一条活动日志后由应用组合根调用，异步触发 CDP HUD 指标推送（不暴露为 MyGo RPC）。
func NotifyActivityLogged(s *StudioService, record *model.ActivityLog) {
	if s == nil {
		return
	}
	s.notifyActivityLogged(record)
}

// GetHostCDPStatus 探测并返回 App / IDE / VS Code 三端宿主的 CDP 调试与注入状态。
func (s *StudioService) GetHostCDPStatus() ([]model.HostCDPStatus, error) {
	if s.cdpManager == nil {
		return []model.HostCDPStatus{}, errors.New("CDP 管理器未初始化")
	}
	s.syncHostCustomPaths()
	s.syncCDPCustomPaths()

	ctx, cancel := context.WithTimeout(s.operationContext(), 8*time.Second)
	defer cancel()

	statuses, err := s.cdpManager.ProbeAllHosts(ctx)
	if err != nil {
		return nil, err
	}
	if statuses == nil {
		return []model.HostCDPStatus{}, nil
	}
	return statuses, nil
}

// EnableHostCDPDebug 为 IDE / VS Code 宿主安全写入 argv.json 远程调试配置。
func (s *StudioService) EnableHostCDPDebug(hostType string) error {
	if s.cdpManager == nil {
		return errors.New("CDP 管理器未初始化")
	}
	ht, ok := host.NormalizeCDPHostType(model.HostType(hostType))
	if !ok {
		return fmt.Errorf("不支持的宿主类型 %q，仅支持 app / ide / extension(vscode)", hostType)
	}
	s.syncHostCustomPaths()
	s.syncCDPCustomPaths()

	if err := s.cdpManager.EnableHostDebug(ht); err != nil {
		return err
	}
	s.emitCDPStatusChanged(s.operationContext())
	return nil
}

// InjectHostComposer 启动对指定宿主（空串或 "all" 表示全部就绪宿主）的 CDP Composer HUD 热注入。
func (s *StudioService) InjectHostComposer(hostType string) error {
	if s.cdpManager == nil {
		return errors.New("CDP 管理器未初始化")
	}
	target, err := normalizeCDPOperationTarget(hostType)
	if err != nil {
		return err
	}
	s.syncHostCustomPaths()
	s.syncCDPCustomPaths()

	ctx, cancel := context.WithTimeout(s.operationContext(), 15*time.Second)
	defer cancel()

	if err := s.cdpManager.StartInjection(ctx, target); err != nil {
		s.emitCDPStatusChanged(ctx)
		return err
	}
	s.emitCDPStatusChanged(ctx)
	s.enqueueHUDPush("")
	return nil
}

// StopHostComposer 停止指定宿主（空串或 "all" 表示全部宿主）的 CDP Composer HUD 注入并清理 DOM。
func (s *StudioService) StopHostComposer(hostType string) error {
	if s.cdpManager == nil {
		return errors.New("CDP 管理器未初始化")
	}
	target, err := normalizeCDPOperationTarget(hostType)
	if err != nil {
		return err
	}
	if err := s.cdpManager.StopInjection(target); err != nil {
		return err
	}
	s.emitCDPStatusChanged(s.operationContext())
	return nil
}

// GetComposerConfig 返回标准化后的宿主 Composer HUD 与提示词优化配置。
func (s *StudioService) GetComposerConfig() (model.ComposerHUDConfig, error) {
	if s.configStore == nil {
		return model.NormalizeComposerHUDConfig(model.ComposerHUDConfig{}), nil
	}
	return model.NormalizeComposerHUDConfig(s.configStore.Get().ComposerHUD), nil
}

// SaveComposerConfig 校验、持久化并广播宿主 Composer HUD 配置。
func (s *StudioService) SaveComposerConfig(cfg model.ComposerHUDConfig) error {
	if s.configStore == nil {
		return errors.New("配置存储未初始化")
	}
	normalized := model.NormalizeComposerHUDConfig(cfg)
	if _, err := s.updateConfig(func(draft *model.AppConfig) error {
		draft.ComposerHUD = normalized
		return nil
	}); err != nil {
		return err
	}
	// 配置已提交落盘后，若已有注入页面，异步通知最新默认优化风格（不阻塞 RPC）
	s.enqueueHUDPush("")
	return nil
}

// GetPromptOptimizeModelOptions 返回提示词增强可选模型（官方 Gemini 文本模型按 Flash 极速优先排序，附带已启用的 BYOK 模型）。
func (s *StudioService) GetPromptOptimizeModelOptions() []model.TitleModelOption {
	if s == nil {
		return []model.TitleModelOption{}
	}
	disabledInQuotas := map[string]bool{}
	if s.accountStore != nil {
		for _, snap := range s.accountStore.GetQuotas() {
			for _, q := range snap.Models {
				if q.Disabled && strings.TrimSpace(q.ID) != "" {
					disabledInQuotas[strings.ToLower(strings.TrimSpace(q.ID))] = true
				}
			}
		}
	}

	rawOfficial := s.GetAiTitleModelOptions()
	official := make([]model.TitleModelOption, 0, len(rawOfficial))
	for _, opt := range rawOfficial {
		id := strings.TrimSpace(opt.ID)
		if id == "" || session.IsExcludedOptimizeModel(id) || disabledInQuotas[strings.ToLower(id)] {
			continue
		}
		official = append(official, opt)
	}
	sort.SliceStable(official, func(i, j int) bool {
		si := session.ScoreOptimizeModelCandidate(official[i].ID)
		sj := session.ScoreOptimizeModelCandidate(official[j].ID)
		if si != sj {
			return si > sj
		}
		return official[i].DisplayName < official[j].DisplayName
	})

	options := make([]model.TitleModelOption, 0, len(official)+8)
	seen := make(map[string]struct{}, len(official)+8)
	for _, opt := range official {
		id := strings.TrimSpace(opt.ID)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		options = append(options, opt)
	}

	if s.configStore != nil {
		cfg := s.configStore.Get()
		for _, v := range cfg.ModelRouteVariants {
			if !v.Enabled {
				continue
			}
			id := strings.TrimSpace(model.CatalogKey(v))
			if id == "" {
				id = strings.TrimSpace(v.RuntimeModelID)
			}
			if id == "" {
				continue
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			display := strings.TrimSpace(v.DisplayName)
			if display == "" {
				display = id
			}
			options = append(options, model.TitleModelOption{
				ID:           id,
				DisplayName:  display,
				GroupName:    "BYOK",
				VariantLabel: strings.TrimSpace(v.RuntimeModelID),
			})
		}
		for _, b := range cfg.ProviderModelBindings {
			if !b.Enabled {
				continue
			}
			id := strings.TrimSpace(b.ProviderModelID)
			if id == "" {
				continue
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			display := strings.TrimSpace(b.DisplayName)
			if display == "" {
				display = id
			}
			options = append(options, model.TitleModelOption{
				ID:          id,
				DisplayName: display,
				GroupName:   "BYOK",
			})
		}
	}
	return options
}

// OptimizePrompt 调用官方或本地 BYOK 模型对用户输入提示词进行结构化增强优化。
func (s *StudioService) OptimizePrompt(req model.PromptOptimizeRequest) (*model.PromptOptimizeResult, error) {
	return s.optimizePromptWithEndpoint(s.operationContext(), req, "")
}

func (s *StudioService) isBYOKOptimizeModel(appCfg model.AppConfig, modelID string) bool {
	trimmed := strings.TrimSpace(modelID)
	if trimmed == "" {
		return false
	}
	for _, v := range appCfg.ModelRouteVariants {
		if !v.Enabled {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(model.CatalogKey(v)), trimmed) ||
			strings.EqualFold(strings.TrimSpace(v.CatalogModelID), trimmed) ||
			strings.EqualFold(strings.TrimSpace(v.RuntimeModelID), trimmed) ||
			strings.EqualFold(strings.TrimSpace(v.VariantID), trimmed) {
			return true
		}
	}
	for _, b := range appCfg.ProviderModelBindings {
		if b.Enabled && strings.EqualFold(strings.TrimSpace(b.ProviderModelID), trimmed) {
			return true
		}
	}
	return false
}

func (s *StudioService) optimizePromptWithEndpoint(
	ctx context.Context,
	req model.PromptOptimizeRequest,
	officialEndpoint string,
) (*model.PromptOptimizeResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	rawText := strings.TrimSpace(req.Text)
	if rawText == "" {
		return nil, errors.New("待优化的提示词不能为空")
	}

	var appCfg model.AppConfig
	if s.configStore != nil {
		appCfg = s.configStore.Get()
	}
	composerCfg := model.NormalizeComposerHUDConfig(appCfg.ComposerHUD)

	style := strings.TrimSpace(string(req.Style))
	if style == "" {
		style = string(composerCfg.OptimizeStyle)
	}
	preferredModel := strings.TrimSpace(req.ModelID)
	if preferredModel == "" {
		preferredModel = strings.TrimSpace(composerCfg.OptimizeModel)
	}

	opCtx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()

	account, accounts, quotas, candidates := s.prepareOptimizeAccountAndCandidates(opCtx, appCfg, preferredModel)
	localProxy := s.localProxyBaseURL()
	forceLocalProxy := preferredModel != "" && s.isBYOKOptimizeModel(appCfg, preferredModel)

	var httpClient *http.Client
	if s.clientRegistry != nil {
		if forceLocalProxy && localProxy != "" && strings.TrimSpace(officialEndpoint) == "" {
			httpClient = s.clientRegistry.GlobalAPIClient()
		} else if account != nil {
			httpClient = s.clientRegistry.GetAPIClient(account)
		} else {
			httpClient = s.clientRegistry.GlobalAPIClient()
		}
	}

	convID, convValid := normalizeOptimizeConversationID(req.ConversationID)
	if !convValid {
		return nil, errors.New("会话 ID 格式非法")
	}

	var clientFactory func(*model.AccountInfo) *http.Client
	if s.clientRegistry != nil {
		clientFactory = func(acc *model.AccountInfo) *http.Client {
			if acc != nil {
				return s.clientRegistry.GetAPIClient(acc)
			}
			return s.clientRegistry.GlobalAPIClient()
		}
	}

	out, err := session.OptimizePrompt(opCtx, session.PromptOptimizeRequest{
		Text:              rawText,
		Style:             style,
		ModelID:           preferredModel,
		ConversationID:    convID,
		Account:           account,
		Accounts:          accounts,
		CandidateModels:   candidates,
		Quotas:            quotas,
		HTTPClient:        httpClient,
		ClientForAccount:  clientFactory,
		OfficialEndpoint:  strings.TrimSpace(officialEndpoint),
		LocalProxyBaseURL: localProxy,
		ForceLocalProxy:   forceLocalProxy,
	})
	if err != nil {
		log.Printf("[ComposerHUD] 提示词优化失败 (preferred=%q): %v", preferredModel, err)
		return nil, err
	}
	return out.ToModel(), nil
}

func (s *StudioService) prepareOptimizeAccountAndCandidates(
	ctx context.Context,
	appCfg model.AppConfig,
	preferredModel string,
) (*model.AccountInfo, []model.AccountInfo, map[string]model.AccountQuotaSnapshot, []string) {
	var (
		primary  *model.AccountInfo
		accounts []model.AccountInfo
		quotas   map[string]model.AccountQuotaSnapshot
	)
	if s.accountStore != nil {
		accounts = append([]model.AccountInfo(nil), s.accountStore.GetAccounts()...)
		quotas = s.accountStore.GetQuotas()
		activeID := strings.TrimSpace(s.accountStore.GetActiveAccountID())

		orderedIdx := make([]int, 0, len(accounts))
		seenIdx := make(map[int]bool, len(accounts))
		addIdx := func(i int) {
			if i >= 0 && i < len(accounts) && !seenIdx[i] {
				seenIdx[i] = true
				orderedIdx = append(orderedIdx, i)
			}
		}
		for i := range accounts {
			if accounts[i].ID == activeID {
				addIdx(i)
			}
		}
		for i := range accounts {
			if accounts[i].IsActive {
				addIdx(i)
			}
		}
		for i := range accounts {
			addIdx(i)
		}

		// 最多为前 4 个可用非异常账号预热续签 Token，确保在主号额度耗尽/429 时具备无缝故障转移能力。
		refreshedCount := 0
		for _, idx := range orderedIdx {
			acc := accounts[idx]
			if acc.Status == model.AccountStatusError || acc.Tokens.ExpiryTimestamp < 0 {
				continue
			}
			if snap, ok := quotas[acc.ID]; ok && (snap.IsForbidden || snap.IsError) {
				continue
			}
			access := strings.TrimSpace(acc.Tokens.AccessToken)
			if strings.HasPrefix(access, "host:") {
				access = ""
			}
			hasAccess := access != ""
			hasRefresh := strings.TrimSpace(acc.Tokens.RefreshToken) != ""
			if !hasAccess && !hasRefresh {
				continue
			}
			if (!hasAccess || store.IsOAuthTokenExpired(acc.Tokens)) && hasRefresh {
				if refreshedCount >= 4 {
					continue
				}
				expected := acc.Tokens
				newToken, expiresAt, err := auth.GetDefaultOAuthManager().RefreshAccessTokenContext(ctx, expected.RefreshToken, &acc, s.clientRegistry)
				if err != nil || strings.TrimSpace(newToken) == "" {
					continue
				}
				refreshedCount++
				refreshed := model.OAuthTokens{
					AccessToken:     newToken,
					ExpiryTimestamp: expiresAt,
				}
				committed, err := s.accountStore.UpdateTokensIfUnchanged(acc.ID, expected, refreshed)
				if err != nil {
					log.Printf("[ComposerHUD] 刷新提示词优化凭据保存失败: %v", err)
					continue
				}
				if committed {
					acc.Tokens.AccessToken = newToken
					acc.Tokens.ExpiryTimestamp = expiresAt
				} else if latest, getErr := s.accountStore.GetAccount(ctx, acc.ID); getErr == nil && latest != nil {
					acc = *latest
				}
				accounts[idx] = acc
			}
			if strings.TrimSpace(acc.Tokens.AccessToken) != "" && !store.IsOAuthTokenExpired(acc.Tokens) && primary == nil {
				copyAcc := acc
				primary = &copyAcc
			}
		}
	}

	candidates := make([]string, 0, 10)
	seenModel := make(map[string]struct{}, 10)
	appendCandidate := func(id string, allowUserPreferred bool) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if !allowUserPreferred && session.IsExcludedOptimizeModel(id) {
			return
		}
		if _, dup := seenModel[id]; dup {
			return
		}
		seenModel[id] = struct{}{}
		candidates = append(candidates, id)
	}

	appendCandidate(preferredModel, true)
	for _, opt := range s.GetPromptOptimizeModelOptions() {
		appendCandidate(opt.ID, false)
	}
	for _, id := range s.resolveOfficialTitleModelCandidates(preferredModel) {
		appendCandidate(id, id == preferredModel)
	}
	if preferredModel == "" && len(candidates) == 0 {
		if resolved := s.resolvePreferredAdviceModelID(""); resolved != "" {
			appendCandidate(resolved, false)
		}
	}
	return primary, accounts, quotas, candidates
}

func (s *StudioService) syncCDPCustomPaths() {
	if s == nil || s.cdpManager == nil || s.configStore == nil {
		return
	}
	s.cdpManager.SetCustomPaths(s.configStore.Get().CustomHostPaths)
}

func (s *StudioService) startHUDPushWorkerLocked(ctx context.Context) {
	if s.hudPushCh == nil {
		s.hudPushCh = make(chan string, 16)
	}
	ch := s.hudPushCh
	s.backgroundWG.Add(1)
	go func() {
		defer s.backgroundWG.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case firstID := <-ch:
				// 合并连续推送：精确会话 ID 各自独立推送；仅当队列全为空 ID 时发送配置刷新信标（不附带任何会话遥测）
				queuedIDs := make([]string, 0, 4)
				seenIDs := make(map[string]struct{}, 4)
				hasRefreshSignal := false
				recordQueued := func(raw string) {
					clean, ok := normalizeHUDConversationID(raw)
					if !ok || clean == "" {
						hasRefreshSignal = true
						return
					}
					if _, dup := seenIDs[clean]; !dup {
						seenIDs[clean] = struct{}{}
						queuedIDs = append(queuedIDs, clean)
					}
				}
				recordQueued(firstID)
			drainLoop:
				for {
					select {
					case nextID := <-ch:
						recordQueued(nextID)
					default:
						break drainLoop
					}
				}
				if ctx.Err() != nil || s.cdpManager == nil {
					continue
				}
				if len(queuedIDs) == 0 {
					if hasRefreshSignal {
						refreshPayload, err := json.Marshal(&model.ComposerHUDMetrics{
							RequestRefresh: true,
							OptimizeStyle:  s.currentOptimizeStyle(),
							OptimizeModel:  s.currentOptimizeModel(),
							UpdatedAt:      time.Now().UnixMilli(),
						})
						if err == nil {
							s.cdpManager.BroadcastMetrics(string(refreshPayload))
						}
					}
					continue
				}
				for _, convID := range queuedIDs {
					if ctx.Err() != nil {
						return
					}
					pushCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
					metrics := s.buildComposerHUDMetrics(pushCtx, "", convID, "")
					cancel()
					if metrics == nil {
						continue
					}
					payload, err := json.Marshal(metrics)
					if err != nil {
						continue
					}
					s.cdpManager.BroadcastMetrics(string(payload))
				}
			}
		}
	}()
}

func (s *StudioService) startCDPAutoInjectLocked(ctx context.Context) {
	if s.cdpManager == nil || s.configStore == nil {
		return
	}
	if !model.NormalizeComposerHUDConfig(s.configStore.Get().ComposerHUD).AutoInject {
		return
	}
	s.backgroundWG.Add(1)
	go func() {
		defer s.backgroundWG.Done()
		timer := time.NewTimer(hudAutoInjectStartupDelay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if !model.NormalizeComposerHUDConfig(s.configStore.Get().ComposerHUD).AutoInject {
			return
		}
		s.syncHostCustomPaths()
		s.syncCDPCustomPaths()

		injectCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		defer cancel()
		if err := s.cdpManager.StartInjection(injectCtx, model.HostType("all")); err == nil {
			s.emitCDPStatusChanged(injectCtx)
			s.enqueueHUDPush("")
		}
	}()
}

func (s *StudioService) emitCDPStatusChanged(ctx context.Context) {
	if s == nil || s.cdpManager == nil || s.eventBus == nil {
		return
	}
	if ctx == nil {
		ctx = s.operationContext()
	}
	probeCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	statuses, err := s.cdpManager.ProbeAllHosts(probeCtx)
	if err != nil {
		return
	}
	s.eventBus.EmitHostCDPStatusChanged(statuses)
}

func (s *StudioService) notifyActivityLogged(record *model.ActivityLog) {
	if s == nil || record == nil {
		return
	}
	s.invalidateLocalStepCandidates()
	if s.cdpManager == nil {
		return
	}
	if record.CompressionState != nil && isAuxiliaryHUDCompressionState(*record.CompressionState) {
		return
	}
	rawID := ""
	if record.SessionID != nil {
		rawID = *record.SessionID
	}
	if record.IsSubagent {
		extra := ""
		if record.ExtraMetadataJSON != nil {
			extra = *record.ExtraMetadataJSON
		}
		parentID, _ := s.resolveHUDParentSessionID(rawID, extra)
		if parentID != "" {
			s.enqueueHUDPush(parentID)
			return
		}
		if strings.Contains(rawID, "::") {
			return
		}
	}
	convID, ok := normalizeHUDConversationID(rawID)
	if !ok || convID == "" {
		return
	}
	s.enqueueHUDPush(convID)
}

type hudInFlightPushState struct {
	reqID             string
	phase             model.SessionFlowPhase
	actionKind        string
	toolCallName      string
	actionTarget      string
	routingStrategy   string
	accountID         string
	accountEmail      string
	upstreamModelID   string
	decisionReason    string
	quotaBadge        string
	ttftMs            int64
	ctxTokens         int64
	tokenCount        int64
	tpsDeci           int64
	subagentSig       string
	subagentTokens    int64
	subagentTpsDeci   int64
	pushedAt          time.Time
}

type hudGroupedInFlightSession struct {
	parent   *model.ActiveSessionNodeState
	children []*model.ActiveSessionNodeState
}

func (s *StudioService) notifyInFlightHUD(sessions []model.ActiveSessionNodeState) {
	if s == nil || s.cdpManager == nil || s.hudPushCh == nil {
		return
	}
	now := time.Now()
	grouped := make(map[string]*hudGroupedInFlightSession, len(sessions))
	ensureGroup := func(convID string) *hudGroupedInFlightSession {
		g, ok := grouped[convID]
		if !ok {
			g = &hudGroupedInFlightSession{}
			grouped[convID] = g
		}
		return g
	}

	for i := range sessions {
		sess := &sessions[i]
		if sess.IsRetiring && sess.FlowPhase != model.PhaseCompleted {
			continue
		}
		if sess.IsSubagent || strings.Contains(sess.SessionID, "::") {
			if isAuxiliaryHUDActionKind(sess.ActionKind) {
				continue
			}
			parentID, _ := s.resolveHUDParentSessionID(sess.SessionID, "")
			if parentID != "" {
				g := ensureGroup(parentID)
				g.children = append(g.children, sess)
				continue
			}
			if strings.Contains(sess.SessionID, "::") {
				continue
			}
		}
		convID, ok := normalizeHUDConversationID(sess.SessionID)
		if !ok || convID == "" {
			continue
		}
		g := ensureGroup(convID)
		// 若同一会话同时存在活跃在途与正在退场的旧请求，优先保留活跃在途快照。
		if g.parent == nil || (g.parent.IsRetiring && !sess.IsRetiring) {
			g.parent = sess
		}
	}

	var toPush []string
	s.inFlightHUDMu.Lock()
	if s.inFlightHUDCache == nil {
		s.inFlightHUDCache = make(map[string]hudInFlightPushState)
	}
	for convID, g := range grouped {
		subSig, subTok, subTpsDeci := buildHUDInFlightSubagentDigest(g.children)
		prev, existed := s.inFlightHUDCache[convID]

		nextState := hudInFlightPushState{
			subagentSig:     subSig,
			subagentTokens:  subTok,
			subagentTpsDeci: subTpsDeci,
			pushedAt:        now,
		}
		immediate := !existed || prev.subagentSig != subSig
		throttledDelta := (prev.subagentTokens != subTok || prev.subagentTpsDeci != subTpsDeci) &&
			now.Sub(prev.pushedAt) >= 110*time.Millisecond

		if sess := g.parent; sess != nil {
			tpsDeci := int64(math.Round(sess.TokensPerSecond * 10))
			if prev.reqID != sess.RequestID ||
				prev.phase != sess.FlowPhase ||
				prev.actionKind != sess.ActionKind ||
				prev.toolCallName != sess.ToolCallName ||
				prev.actionTarget != sess.ActionTarget ||
				prev.routingStrategy != sess.RoutingStrategy ||
				prev.accountID != sess.AccountID ||
				prev.accountEmail != sess.AccountEmail ||
				prev.upstreamModelID != sess.UpstreamModelID ||
				prev.decisionReason != sess.DecisionReason ||
				prev.quotaBadge != sess.QuotaBadgeText ||
				(prev.ttftMs == 0 && sess.TimeToFirstTokenMs > 0) ||
				prev.ctxTokens != sess.ContextTokens {
				immediate = true
			}
			if (prev.tokenCount != sess.TokenCount || prev.tpsDeci != tpsDeci) &&
				now.Sub(prev.pushedAt) >= 110*time.Millisecond {
				throttledDelta = true
			}
			nextState.reqID = sess.RequestID
			nextState.phase = sess.FlowPhase
			nextState.actionKind = sess.ActionKind
			nextState.toolCallName = sess.ToolCallName
			nextState.actionTarget = sess.ActionTarget
			nextState.routingStrategy = sess.RoutingStrategy
			nextState.accountID = sess.AccountID
			nextState.accountEmail = sess.AccountEmail
			nextState.upstreamModelID = sess.UpstreamModelID
			nextState.decisionReason = sess.DecisionReason
			nextState.quotaBadge = sess.QuotaBadgeText
			nextState.ttftMs = sess.TimeToFirstTokenMs
			nextState.ctxTokens = sess.ContextTokens
			nextState.tokenCount = sess.TokenCount
			nextState.tpsDeci = tpsDeci
		} else if prev.reqID != "" {
			immediate = true
		}

		if !immediate && !throttledDelta {
			continue
		}
		s.inFlightHUDCache[convID] = nextState
		toPush = append(toPush, convID)
	}
	for convID, prev := range s.inFlightHUDCache {
		if _, ok := grouped[convID]; !ok {
			if prev.reqID != "" || prev.subagentSig != "" {
				toPush = append(toPush, convID)
			}
			delete(s.inFlightHUDCache, convID)
		}
	}
	s.inFlightHUDMu.Unlock()

	for _, convID := range toPush {
		s.enqueueHUDPush(convID)
	}
}

func (s *StudioService) enqueueHUDPush(convID string) {
	if s == nil || s.cdpManager == nil || s.hudPushCh == nil {
		return
	}
	convID = strings.TrimSpace(convID)
	select {
	case s.hudPushCh <- convID:
	default:
		select {
		case <-s.hudPushCh:
		default:
		}
		select {
		case s.hudPushCh <- convID:
		default:
		}
	}
}

func (s *StudioService) handleCDPBridgeRequest(
	ctx context.Context,
	hostType model.HostType,
	_ string,
	payloadJSON string,
) (string, error) {
	var req struct {
		Action              string `json:"action"`
		ConversationID      string `json:"conversationId"`
		ConversationIDAlt   string `json:"conversation_id"`
		DOMContextWindow    string `json:"domContextWindow"`
		DOMContextWindowAlt string `json:"dom_context_window"`
		Text                string `json:"text"`
		Style               string `json:"style"`
		ModelID             string `json:"modelId"`
		ModelIDAlt          string `json:"model_id"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &req); err != nil {
		return "", fmt.Errorf("解析 Bridge 请求失败: %w", err)
	}
	rawConvID := strings.TrimSpace(req.ConversationID)
	if rawConvID == "" {
		rawConvID = strings.TrimSpace(req.ConversationIDAlt)
	}
	domCtxWin := strings.TrimSpace(req.DOMContextWindow)
	if domCtxWin == "" {
		domCtxWin = strings.TrimSpace(req.DOMContextWindowAlt)
	}
	modelID := strings.TrimSpace(req.ModelID)
	if modelID == "" {
		modelID = strings.TrimSpace(req.ModelIDAlt)
	}

	switch strings.TrimSpace(req.Action) {
	case hudBridgeActionGetMetrics:
		convID, ok := normalizeHUDConversationID(rawConvID)
		if !ok {
			return "", errors.New("会话 ID 格式非法")
		}
		metrics := s.buildComposerHUDMetrics(ctx, hostType, convID, domCtxWin)
		raw, err := json.Marshal(metrics)
		if err != nil {
			return "", fmt.Errorf("序列化 HUD 指标失败: %w", err)
		}
		return string(raw), nil
	case hudBridgeActionOptimize:
		out, err := s.optimizePromptWithEndpoint(ctx, model.PromptOptimizeRequest{
			Text:           req.Text,
			Style:          req.Style,
			ModelID:        modelID,
			ConversationID: rawConvID,
		}, "")
		if err != nil {
			return "", err
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return "", fmt.Errorf("序列化提示词优化结果失败: %w", err)
		}
		return string(raw), nil
	default:
		return "", fmt.Errorf("不支持的 Bridge 操作 %q", req.Action)
	}
}

func (s *StudioService) currentOptimizeStyle() model.PromptOptimizeStyle {
	style := model.PromptOptimizeStyleConcise
	if s != nil && s.configStore != nil {
		style = model.NormalizeComposerHUDConfig(s.configStore.Get().ComposerHUD).OptimizeStyle
	}
	return style
}

func (s *StudioService) currentOptimizeModel() string {
	if s == nil || s.configStore == nil {
		return ""
	}
	return model.NormalizeComposerHUDConfig(s.configStore.Get().ComposerHUD).OptimizeModel
}

func (s *StudioService) buildComposerHUDMetrics(
	ctx context.Context,
	hostType model.HostType,
	conversationID string,
	domContextWindow string,
) *model.ComposerHUDMetrics {
	if ctx == nil {
		ctx = context.Background()
	}
	style := s.currentOptimizeStyle()
	optModel := s.currentOptimizeModel()
	nowMs := time.Now().UnixMilli()
	convID, ok := normalizeHUDConversationID(conversationID)
	if !ok || convID == "" {
		out := buildEmptyComposerHUDMetrics("", style, nowMs)
		out.OptimizeModel = optModel
		return out
	}

	domLimit := parseDOMContextWindow(domContextWindow)
	inFlight := s.findActiveInFlightSession(convID)
	base, sessionAgg := s.resolveCommittedComposerHUDMetrics(ctx, hostType, convID, style, domLimit, inFlight != nil && !inFlight.IsRetiring)
	out := base
	if inFlight != nil {
		if inFlight.ActionKind == "local_tool" {
			out = s.applyLocalStepHUDMetrics(base, inFlight, convID, nowMs)
		} else {
			out = s.applyInFlightHUDMetrics(base, sessionAgg, inFlight, convID, style, domLimit, nowMs)
		}
	} else if out != nil {
		var lastTs, lastEndMs int64
		if out.Performance != nil {
			lastTs = out.Performance.Timestamp
			lastEndMs = lastTs
			if out.Performance.DurationMs != nil && *out.Performance.DurationMs > 0 {
				lastEndMs += *out.Performance.DurationMs
			}
		}
		if step, _, _, ok := s.findValidLocalLiveStep(convID, lastTs, lastEndMs, true, nowMs); ok && step != nil {
			actionKind, toolName, actionLabel, actionTarget := resolveLocalStepAction(step)
			localSess := model.ActiveSessionNodeState{
				SessionID:      convID,
				ActionKind:     actionKind,
				ActionLabel:    actionLabel,
				ToolCallName:   toolName,
				ActionTarget:   actionTarget,
				ElapsedSeconds: int(maxInt64(0, nowMs-step.StartedAtMs) / 1000),
			}
			out = s.applyLocalStepHUDMetrics(base, &localSess, convID, nowMs)
		}
	}
	subagents, inFlightSubTokens := s.collectHUDSubagentsSummary(ctx, convID, nowMs)
	out.Subagents = subagents
	if out.Performance != nil && inFlightSubTokens > 0 {
		out.Performance.SessionTotalTokens += inFlightSubTokens
		out.Performance.SessionOutputTokens += inFlightSubTokens
	}
	out.OptimizeModel = optModel
	out.UpdatedAt = nowMs
	return out
}

func (s *StudioService) resolveCommittedComposerHUDMetrics(
	ctx context.Context,
	hostType model.HostType,
	convID string,
	style model.PromptOptimizeStyle,
	domLimit int64,
	skipSlowRPC bool,
) (*model.ComposerHUDMetrics, hudSessionAggregates) {
	// 1. 查询 L1（Gateway activity_logs）与本地 L2b（conversations/<id>.db）头部时间戳，防止在切换直连或停用网关后仍返回过期缓存。
	l1Metrics, l1Agg, l1HasUsage := s.queryHUDGatewaySession(ctx, convID, style, domLimit)
	dbDetail, dbOK := s.readSessionDBHUDDetail(convID)

	var l1EndMs int64
	if l1Metrics != nil && l1Metrics.Performance != nil {
		l1EndMs = l1Metrics.Performance.Timestamp
		if l1Metrics.Performance.DurationMs != nil && *l1Metrics.Performance.DurationMs > 0 {
			l1EndMs += *l1Metrics.Performance.DurationMs
		}
	}

	l1Stale := false
	if l1Metrics != nil && l1Metrics.Performance != nil && dbOK {
		dbAfterL1End := dbDetail.UpdatedAtMs > l1EndMs+8000
		ctxChanged := l1Metrics.Context == nil || dbDetail.LastContextTokens != l1Metrics.Context.UsedTokens
		l1SessTok := l1Metrics.Performance.SessionTotalTokens
		dbHasNewTurnTokens := dbDetail.TotalTokens > l1SessTok+max(int64(512), l1SessTok/20)
		if dbAfterL1End && ctxChanged && dbHasNewTurnTokens {
			l1Stale = true
		}
	}

	dbSteps := 0
	if dbOK {
		if dbDetail.StepCount > 0 {
			dbSteps = dbDetail.StepCount
		} else {
			dbSteps = len(dbDetail.Rows)
		}
		if len(dbDetail.Rows) > l1Agg.RequestCount {
			l1Agg.RequestCount = len(dbDetail.Rows)
		}
	}

	if l1Metrics != nil && l1HasUsage && !l1Stale {
		if l1Metrics.Context != nil && dbOK && (dbDetail.StepCount > 0 || l1Metrics.Context.StepsCount == 0) {
			l1Metrics.Context.StepsCount = dbSteps
		}
		if dbOK {
			applySessionAggregatesToPerf(l1Metrics.Performance, l1Agg, dbSteps)
		}
		return l1Metrics, l1Agg
	}

	// 2. 查询 L2a（宿主语言服务 ConnectRPC GetCascadeTrajectoryGeneratorMetadata）。
	if !skipSlowRPC {
		if l2aMetrics := s.queryHUDCascadeRPCSnapshot(ctx, hostType, convID, style, domLimit); l2aMetrics != nil {
			if l1Metrics != nil && l1HasUsage && isHUDL2aSameLatestTurn(l1Metrics, l2aMetrics) {
				var mergedSteps int
				if dbOK && dbDetail.StepCount > 0 {
					mergedSteps = dbDetail.StepCount
				} else {
					if l2aMetrics.Context != nil && l2aMetrics.Context.StepsCount > 0 {
						mergedSteps = l2aMetrics.Context.StepsCount
					}
					if dbOK && dbSteps > mergedSteps {
						mergedSteps = dbSteps
					}
				}
				if l1Metrics.Context != nil && mergedSteps > 0 && (l1Metrics.Context.StepsCount == 0 || (dbOK && dbDetail.StepCount > 0)) {
					l1Metrics.Context.StepsCount = mergedSteps
				}
				applySessionAggregatesToPerf(l1Metrics.Performance, l1Agg, mergedSteps)
				return l1Metrics, l1Agg
			}
			var l2aSteps int
			if dbOK {
				l2aSteps = dbSteps
			} else if l2aMetrics.Context != nil && l2aMetrics.Context.StepsCount > 0 {
				l2aSteps = l2aMetrics.Context.StepsCount
			}
			if l2aMetrics.Context != nil && l2aSteps > 0 && (l2aMetrics.Context.StepsCount == 0 || (dbOK && dbDetail.StepCount > 0)) {
				l2aMetrics.Context.StepsCount = l2aSteps
			}
			applySessionPerfFallback(l2aMetrics.Performance, l1Agg, false)
			applySessionAggregatesToPerf(l2aMetrics.Performance, l1Agg, l2aSteps)
			if l1Metrics != nil && l1Metrics.Performance != nil && l1Metrics.Performance.Status != "" &&
				l1Metrics.Performance.Status != "ok" && l1Metrics.Performance.Timestamp > dbDetail.UpdatedAtMs &&
				l2aMetrics.Performance != nil && (l2aMetrics.Performance.Status == "" || l2aMetrics.Performance.Status == "ok") {
				l2aMetrics.Performance.Status = l1Metrics.Performance.Status
				l2aMetrics.Performance.ErrorHint = l1Metrics.Performance.ErrorHint
				if l1Metrics.Routing != nil {
					l2aMetrics.Routing = l1Metrics.Routing
				}
			}
			return l2aMetrics, l1Agg
		}
	}

	// 3. 查询 L2b（宿主物理库 conversations/<id>.db）。
	if dbOK {
		if dbMetrics := s.buildHUDMetricsFromSessionDB(convID, dbDetail, style, domLimit); dbMetrics != nil {
			// 宿主库只保存上游回写的响应模型名（如 Magpie 的 raccoon/sn-deepseek-v4-1-flash），
			// 无法反解 Studio 的 BYOK 变体与压缩策略；会话结束后回退到 L2b 时，
			// 沿用同会话网关记录已解析的路由归因与上下文上限，避免误显示为通用 128K。
			if l1Metrics != nil && l1Metrics.Routing != nil && !l1Metrics.Routing.IsOfficial {
				respModel := strings.TrimSpace(l1Metrics.Routing.ResponseModelID)
				upModel := strings.TrimSpace(l1Metrics.Routing.UpstreamModelID)
				matched := dbMetrics.Context != nil && ((respModel != "" && strings.EqualFold(dbMetrics.Context.ModelID, respModel)) ||
					(upModel != "" && strings.EqualFold(dbMetrics.Context.ModelID, upModel)))
				if matched {
					dbMetrics.Routing = l1Metrics.Routing
					studioModel := firstNonEmptyString(l1Metrics.Routing.RequestedModelID, l1Metrics.Routing.RuntimeModelID)
					if dbMetrics.Context != nil {
						if studioModel != "" {
							dbMetrics.Context.ModelID = studioModel
						}
						if l1Metrics.Context != nil && l1Metrics.Context.LimitTokens > 0 {
							ctxMetrics := dbMetrics.Context
							ctxMetrics.LimitTokens = l1Metrics.Context.LimitTokens
							ctxMetrics.PhysicalContextLimit = l1Metrics.Context.PhysicalContextLimit
							ctxMetrics.CompressionThreshold = l1Metrics.Context.CompressionThreshold
							ctxMetrics.LimitKind = l1Metrics.Context.LimitKind
							ctxMetrics.RemainingTokens, ctxMetrics.UsedPercent = computeHUDContextPercent(ctxMetrics.UsedTokens, ctxMetrics.LimitTokens)
						}
					}
					if dbMetrics.Performance != nil && studioModel != "" {
						dbMetrics.Performance.ModelID = studioModel
					}
				}
			}
			applySessionPerfFallback(dbMetrics.Performance, l1Agg, false)
			applySessionAggregatesToPerf(dbMetrics.Performance, l1Agg, dbDetail.StepCount)
			return dbMetrics, l1Agg
		}
	}

	// 若 L1 至少记录了状态（如纯错误/限流轮次），保留该记录。
	if l1Metrics != nil {
		if dbOK {
			applySessionAggregatesToPerf(l1Metrics.Performance, l1Agg, dbDetail.StepCount)
		}
		return l1Metrics, l1Agg
	}

	// 4. 查询 L3（transcript.jsonl 本地文本估算兜底）。
	if l3Metrics := s.buildHUDMetricsFromTranscript(ctx, convID, style, domLimit); l3Metrics != nil {
		return l3Metrics, l1Agg
	}

	// 5. L0：合法会话 ID 但尚无任何持久化记录。
	return buildEmptyComposerHUDMetrics(convID, style, time.Now().UnixMilli()), l1Agg
}

func (s *StudioService) findActiveInFlightSession(convID string) *model.ActiveSessionNodeState {
	if s == nil || s.proxyServer == nil || convID == "" {
		return nil
	}
	reg := s.proxyServer.GetInFlightRegistry()
	if reg == nil {
		return nil
	}
	sessions := reg.GetActiveSessions()
	var retiringMatch *model.ActiveSessionNodeState
	for i := range sessions {
		sess := &sessions[i]
		if sess.IsRetiring && sess.FlowPhase != model.PhaseCompleted {
			continue
		}
		if sess.IsSubagent && strings.Contains(sess.SessionID, "::") {
			continue
		}
		if id, ok := normalizeHUDConversationID(sess.SessionID); ok && id == convID {
			if !sess.IsRetiring {
				copySess := *sess
				return &copySess
			}
			if retiringMatch == nil {
				copySess := *sess
				retiringMatch = &copySess
			}
		}
	}
	return retiringMatch
}

func resolveToolCallActionLabel(toolName string) string {
	return model.ResolveToolActionLabel(toolName)
}

func isAuxiliaryHUDActionKind(kind string) bool {
	return model.IsAuxiliaryActionKind(kind)
}

func resolveHUDLiveAction(sess *model.ActiveSessionNodeState) (kind, label, target string) {
	return model.ResolveSessionActionLabel(sess)
}

func (s *StudioService) applyInFlightHUDMetrics(
	base *model.ComposerHUDMetrics,
	sessionAgg hudSessionAggregates,
	sess *model.ActiveSessionNodeState,
	convID string,
	style model.PromptOptimizeStyle,
	domLimit int64,
	nowMs int64,
) *model.ComposerHUDMetrics {
	if sess == nil {
		base.UpdatedAt = nowMs
		return base
	}
	actionKind, actionLabel, actionTarget := resolveHUDLiveAction(sess)
	isCompletedRetiring := sess.IsRetiring && sess.FlowPhase == model.PhaseCompleted
	isAuxLive := isAuxiliaryHUDActionKind(actionKind)
	if isAuxLive && isCompletedRetiring && base != nil {
		base.UpdatedAt = nowMs
		return base
	}
	if isCompletedRetiring && base != nil && base.SourceKind == "gateway" {
		ctxSynced := sess.ContextTokens <= 0 || (base.Context != nil && base.Context.UsedTokens == sess.ContextTokens)
		outSynced := sess.TokenCount <= 0 || (base.Performance != nil && base.Performance.OutputTokens != nil && int64(*base.Performance.OutputTokens) == sess.TokenCount)
		if ctxSynced && outSynced {
			base.UpdatedAt = nowMs
			return base
		}
	}

	status := "streaming"
	sourceLabel := actionLabel
	if isCompletedRetiring {
		status = "ok"
		sourceLabel = "网关实时"
		actionKind = ""
		actionLabel = ""
		actionTarget = ""
	}

	modelID := firstNonEmptyString(
		sess.RuntimeModelID,
		sess.UpstreamModelID,
		sess.ResponseModelID,
		sess.RequestedModelID,
		sess.ModelName,
	)
	if modelID == "" && base != nil {
		if base.Context != nil && base.Context.ModelID != "" {
			modelID = base.Context.ModelID
		} else if base.Performance != nil && base.Performance.ModelID != "" {
			modelID = base.Performance.ModelID
		}
	}

	var prevCtx *model.ComposerHUDContextMetrics
	var prevPerf *model.ComposerHUDPerfMetrics
	if base != nil {
		prevCtx = base.Context
		prevPerf = base.Performance
	}

	var ctxMetrics *model.ComposerHUDContextMetrics
	if isAuxLive && !isCompletedRetiring && prevCtx != nil {
		copyCtx := *prevCtx
		copyCtx.SourceKind = "gateway"
		copyCtx.SourceLabel = sourceLabel
		ctxMetrics = &copyCtx
	} else if sess.ContextBreakdown != nil || sess.ContextTokens > 0 {
		stepsCount := 0
		if prevCtx != nil {
			stepsCount = prevCtx.StepsCount
		}
		ctxMetrics = s.buildGatewayContextMetrics(modelID, sourceLabel, sess.ContextTokens, sess.ContextBreakdown, stepsCount, domLimit)
	} else if prevCtx != nil {
		copyCtx := *prevCtx
		copyCtx.SourceKind = "gateway"
		copyCtx.SourceLabel = sourceLabel
		if modelID != "" {
			copyCtx.ModelID = modelID
		}
		ctxMetrics = &copyCtx
	}

	var perf model.ComposerHUDPerfMetrics
	if prevPerf != nil {
		perf = *prevPerf
	}
	perf.Scope = "conversation"
	perf.SourceKind = "gateway"
	perf.SourceLabel = sourceLabel
	perf.Status = status
	perf.ActionKind = actionKind
	perf.ActionLabel = actionLabel
	perf.ActionTarget = actionTarget
	perf.ErrorHint = ""
	perf.Timestamp = nowMs
	if modelID != "" {
		perf.ModelID = modelID
	}
	effectiveAgg := sessionAgg
	var prevStepsCount int
	if prevPerf != nil {
		prevStepsCount = prevPerf.SessionStepsCount
		if effectiveAgg.RequestCount == 0 && prevPerf.SessionRequestCount > 0 {
			effectiveAgg.RequestCount = prevPerf.SessionRequestCount
		}
		if effectiveAgg.AvgFirstTokenMs == nil {
			if prevPerf.SessionAvgFirstTokenMs != nil && *prevPerf.SessionAvgFirstTokenMs > 0 {
				v := *prevPerf.SessionAvgFirstTokenMs
				effectiveAgg.AvgFirstTokenMs = &v
			} else if prevPerf.FirstTokenMs != nil && *prevPerf.FirstTokenMs > 0 {
				v := *prevPerf.FirstTokenMs
				effectiveAgg.AvgFirstTokenMs = &v
			}
		}
		if effectiveAgg.AvgDurationMs == nil {
			if prevPerf.SessionAvgDurationMs != nil && *prevPerf.SessionAvgDurationMs > 0 {
				v := *prevPerf.SessionAvgDurationMs
				effectiveAgg.AvgDurationMs = &v
			} else if prevPerf.DurationMs != nil && *prevPerf.DurationMs > 0 {
				v := *prevPerf.DurationMs
				effectiveAgg.AvgDurationMs = &v
			}
		}
		if effectiveAgg.AvgTPS == nil {
			if prevPerf.SessionAvgTokensPerSecond != nil && *prevPerf.SessionAvgTokensPerSecond > 0 {
				v := *prevPerf.SessionAvgTokensPerSecond
				effectiveAgg.AvgTPS = &v
			} else if prevPerf.TokensPerSecond != nil && *prevPerf.TokensPerSecond > 0 {
				v := *prevPerf.TokensPerSecond
				effectiveAgg.AvgTPS = &v
			}
		}
	}
	if prevStepsCount == 0 && prevCtx != nil && prevCtx.StepsCount > 0 {
		prevStepsCount = prevCtx.StepsCount
	}

	if sess.TimeToFirstTokenMs > 0 {
		ttft := sess.TimeToFirstTokenMs
		perf.FirstTokenMs = &ttft
		perf.FirstTokenFallbackUsed = false
	} else {
		perf.FirstTokenMs = nil
		perf.FirstTokenFallbackUsed = false
	}
	var startedAtMs, completedAtMs int64
	var timingOK bool
	if s != nil && s.proxyServer != nil && sess.RequestID != "" {
		if reg := s.proxyServer.GetInFlightRegistry(); reg != nil {
			startedAtMs, completedAtMs, timingOK = reg.GetSessionTimingMillis(sess.RequestID)
		}
	}
	if !isCompletedRetiring {
		if !timingOK || startedAtMs <= 0 {
			if nowMs > 0 {
				if sess.ElapsedSeconds > 0 {
					startedAtMs = nowMs - int64(sess.ElapsedSeconds)*1000
				} else {
					startedAtMs = nowMs
				}
			}
		}
		elapsedMs := int64(0)
		if startedAtMs > 0 && nowMs > startedAtMs {
			elapsedMs = nowMs - startedAtMs
		}
		perf.StartedAtMs = startedAtMs
		perf.DurationMs = &elapsedMs
		perf.DurationFallbackUsed = false
	} else {
		perf.StartedAtMs = 0
		if timingOK && startedAtMs > 0 && completedAtMs >= startedAtMs {
			if completedDurMs := completedAtMs - startedAtMs; completedDurMs > 0 {
				perf.DurationMs = &completedDurMs
				perf.DurationFallbackUsed = false
			} else {
				perf.DurationMs = nil
				perf.DurationFallbackUsed = false
			}
		}
	}
	if sess.TokensPerSecond > 0 {
		tps := math.Round(sess.TokensPerSecond*10) / 10
		perf.TokensPerSecond = &tps
		perf.TpsFallbackUsed = false
	} else {
		perf.TokensPerSecond = nil
		perf.TpsFallbackUsed = false
	}
	if !isCompletedRetiring {
		applySessionPerfFallback(&perf, effectiveAgg, false)
	} else {
		applySessionPerfFallback(&perf, sessionAgg, true)
		if perf.FirstTokenMs == nil || perf.DurationMs == nil || perf.TokensPerSecond == nil {
			applySessionPerfFallback(&perf, effectiveAgg, false)
		}
	}
	applySessionAggregatesToPerf(&perf, effectiveAgg, prevStepsCount)
	if sess.TokenCount > 0 {
		perf.OutputTokens = positiveInt64Ptr(sess.TokenCount)
	}
	if sess.ContextTokens > 0 {
		perf.InputTokens = positiveInt64Ptr(sess.ContextTokens)
	}
	if sess.TokenCount > 0 {
		perf.SessionTotalTokens += sess.TokenCount
		perf.SessionOutputTokens += sess.TokenCount
	}
	if quotaBadge := strings.TrimSpace(sess.QuotaBadgeText); quotaBadge != "" {
		perf.QuotaBadge = quotaBadge
	} else if perf.QuotaBadge == "" {
		if q := s.resolveHUDQuotaBadge(sess.AccountID, sess.AccountEmail, sess.IsOfficial, modelID); q != "" {
			perf.QuotaBadge = q
		}
	}

	var routing *model.ComposerHUDRoutingMetrics
	if isAuxLive && !isCompletedRetiring && base != nil && base.Routing != nil {
		copyRouting := *base.Routing
		routing = &copyRouting
	} else {
		routing = buildComposerHUDRoutingFromSession(sess, perf.QuotaBadge, modelID)
	}

	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		SourceKind:     "gateway",
		SourceLabel:    sourceLabel,
		Context:        ctxMetrics,
		Performance:    &perf,
		Routing:        routing,
		OptimizeStyle:  style,
		UpdatedAt:      nowMs,
	}
}

func firstNonEmptyString(candidates ...string) string {
	for _, s := range candidates {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func hudIntPtrVal(p *int) int64 {
	if p == nil {
		return 0
	}
	return int64(*p)
}

func hudInt64PtrVal(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func hudAbsDiff(a, b int64) int64 {
	if a > b {
		return a - b
	}
	return b - a
}

// isHUDL2aSameLatestTurn 判断 L2a (宿主 RPC) 返回的最新轮次是否与 L1 (网关实时) 指向同一轮生成，
// 防止宿主在轮次结束后延迟落盘 conversations/<id>.db 导致误判 L1 过期并丢失路由与配额信息。
func isHUDL2aSameLatestTurn(l1, l2a *model.ComposerHUDMetrics) bool {
	if l1 == nil || l2a == nil || l1.Performance == nil || l2a.Performance == nil {
		return false
	}
	p1, p2 := l1.Performance, l2a.Performance
	out1, out2 := hudIntPtrVal(p1.OutputTokens), hudIntPtrVal(p2.OutputTokens)
	ttft1, ttft2 := hudInt64PtrVal(p1.FirstTokenMs), hudInt64PtrVal(p2.FirstTokenMs)
	in1, in2 := hudIntPtrVal(p1.InputTokens), hudIntPtrVal(p2.InputTokens)
	var ctx1, ctx2 int64
	if l1.Context != nil {
		ctx1 = l1.Context.UsedTokens
	}
	if l2a.Context != nil {
		ctx2 = l2a.Context.UsedTokens
	}

	outMatch := out1 > 0 && out2 > 0 && hudAbsDiff(out1, out2) <= max(int64(8), out1/50)
	ttftMatch := ttft1 > 0 && ttft2 > 0 && hudAbsDiff(ttft1, ttft2) <= 200
	ctxClose := ctx1 > 0 && ctx2 > 0 && hudAbsDiff(ctx1, ctx2) <= max(int64(64), ctx1/100)
	inClose := in1 > 0 && in2 > 0 && hudAbsDiff(in1, in2) <= max(int64(64), in1/100)

	if outMatch && (ttftMatch || ctxClose || inClose) {
		return true
	}
	if p1.SessionTotalTokens > 0 && p2.SessionTotalTokens > 0 &&
		p2.SessionTotalTokens <= p1.SessionTotalTokens+max(int64(128), p1.SessionTotalTokens/100) &&
		(outMatch || ttftMatch || ctxClose) {
		return true
	}
	return false
}

func stripHUDModelPrefix(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if idx := strings.LastIndex(s, "/models/"); idx >= 0 {
		s = s[idx+len("/models/"):]
	}
	for _, prefix := range []string{
		"official-variant:", "official-binding:", "variant:", "binding:", "catalog:", "runtime:", "models/",
	} {
		s = strings.TrimPrefix(s, prefix)
	}
	return strings.TrimSpace(s)
}

func compactHUDModelLabel(requested, runtime, upstream, response, displayName, fallback string) string {
	return stripHUDModelPrefix(firstNonEmptyString(upstream, response, runtime, requested, displayName, fallback))
}

func formatHUDRoutingStrategyLabel(strategy string, isOfficial bool, providerName, rawReason string) string {
	key := strings.ToUpper(strings.TrimSpace(strategy))
	switch key {
	case "FAILOVER_RELAY", "FAILOVER":
		return "故障转移"
	case "RESET_FIRST":
		return "重置优先"
	case "STICKY_SESSION", "STICKY":
		return "粘性会话"
	case "ROUND_ROBIN", "SWRR":
		return "负载均衡"
	case "MODEL_DISPATCH":
		return "模型优先"
	case "DIRECT_BYPASS":
		return ""
	}
	if !isOfficial && (strings.TrimSpace(providerName) != "" || key == "BYOK") {
		return "BYOK"
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(rawReason)), "relay disabled") {
		return "官方直连"
	}
	if isOfficial {
		return "官方直连"
	}
	return "网关转发"
}

func formatHUDDecisionReason(rawReason, target string, isOfficial bool, providerName string, retryCount int, isRelayed bool) string {
	raw := strings.TrimSpace(rawReason)
	t := strings.TrimSpace(target)
	if t == "" {
		t = strings.TrimSpace(providerName)
	}
	var translated string
	switch raw {
	case "Selected by earliest weekly reset priority":
		translated = "按周额度重置时间优先分配给 " + t
	case "Reused sticky session binding",
		"Reused existing sticky session binding",
		"Auxiliary task reused existing sticky session binding",
		"Auxiliary task reused session binding from another family":
		translated = "沿用当前会话绑定账号：" + t
	case "Bound new sticky session to account":
		translated = "已为当前会话绑定账号：" + t
	case "Selected primary host account":
		translated = "优先使用客户端登录账号：" + t
	case "Relay disabled or single account":
		translated = "单账号或未开启轮换，使用 " + t
	case "Relay disabled; keep host account":
		translated = "未开启账号轮换，直连宿主账号：" + t
	case "Primary unavailable; failover relayed to optimal backup account":
		translated = "主账号暂不可用，切至备用账号：" + t
	case "Keep current relay serving account", "Keep current relay serving account after failure":
		translated = "继续使用当前接力备用账号：" + t
	case "Failover relayed to next optimal backup account":
		translated = "请求异常自动重试，切换至下一备用账号：" + t
	case "Restored primary host account after failure":
		translated = "主账号已恢复可用，切回宿主账号：" + t
	case "Auxiliary task selected without occupying a new session binding":
		translated = "辅助轻量请求，免占绑定分配给 " + t
	case "Fallback to first eligible candidate":
		translated = "按候选顺序分配给可用账号：" + t
	case "Last-gasp fallback while all accounts are cooling down or circuit-open",
		"Last-gasp fallback to host account with remaining 5h quota",
		"Last-gasp fallback to backup with largest remaining 5h quota":
		translated = "全部账号冷却中，启用保底账号：" + t
	default:
		switch {
		case strings.HasPrefix(raw, "Inherited parent sticky session binding: "):
			translated = "继承父会话绑定账号：" + t
		case strings.HasPrefix(raw, "Selected by SWRR after failure"):
			translated = "遇到错误重试，按负载均衡分配给 " + t
		case strings.HasPrefix(raw, "Selected by SWRR"):
			translated = "按负载均衡分配给 " + t
		case raw != "":
			translated = raw
		case !isOfficial && strings.TrimSpace(providerName) != "":
			translated = "已由网关转换并路由至服务商 " + strings.TrimSpace(providerName)
		case isRelayed && t != "":
			translated = "已触发账号池接力，由 " + t + " 承接本轮请求"
		case t != "":
			translated = "由账号 " + t + " 承接本轮请求"
		}
	}
	if retryCount > 0 && translated != "" {
		translated = fmt.Sprintf("%s（已重试 %d 次）", translated, retryCount)
	}
	return translated
}

func buildComposerHUDRoutingFromSession(sess *model.ActiveSessionNodeState, quotaBadge, fallbackModel string) *model.ComposerHUDRoutingMetrics {
	if sess == nil {
		return nil
	}
	reqModel := strings.TrimSpace(sess.RequestedModelID)
	runModel := firstNonEmptyString(sess.RuntimeModelID, sess.ModelName, fallbackModel)
	upModel := strings.TrimSpace(sess.UpstreamModelID)
	respModel := strings.TrimSpace(sess.ResponseModelID)
	if reqModel == "" {
		reqModel = firstNonEmptyString(sess.ModelName, fallbackModel)
	}
	accEmail := strings.TrimSpace(sess.AccountEmail)
	hostEmail := strings.TrimSpace(sess.HostAccountEmail)
	provider := strings.TrimSpace(sess.ProviderName)
	target := firstNonEmptyString(accEmail, provider, hostEmail)
	rawReason := strings.TrimSpace(sess.DecisionReason)
	return &model.ComposerHUDRoutingMetrics{
		Strategy:         strings.TrimSpace(sess.RoutingStrategy),
		StrategyLabel:    formatHUDRoutingStrategyLabel(sess.RoutingStrategy, sess.IsOfficial, provider, rawReason),
		IsOfficial:       sess.IsOfficial,
		IsRelayed:        sess.IsRelayed,
		AccountEmail:     accEmail,
		HostAccountEmail: hostEmail,
		ProviderName:     provider,
		QuotaBadge:       strings.TrimSpace(quotaBadge),
		RequestedModelID: reqModel,
		RuntimeModelID:   runModel,
		UpstreamModelID:  upModel,
		ResponseModelID:  respModel,
		DisplayModel:     compactHUDModelLabel(reqModel, runModel, upModel, respModel, "", fallbackModel),
		DecisionReason:   formatHUDDecisionReason(rawReason, target, sess.IsOfficial, provider, 0, sess.IsRelayed),
		DecisionRaw:      rawReason,
		StatusCode:       sess.StatusCode,
	}
}

func buildPassiveModelHUDRouting(modelID string) *model.ComposerHUDRoutingMetrics {
	m := strings.TrimSpace(modelID)
	if m == "" {
		return nil
	}
	return &model.ComposerHUDRoutingMetrics{
		IsOfficial:       true,
		RequestedModelID: m,
		RuntimeModelID:   m,
		DisplayModel:     compactHUDModelLabel(m, m, "", "", "", m),
	}
}

func (s *StudioService) buildGatewayContextMetrics(
	modelID string,
	sourceLabel string,
	usedTokens int64,
	cb *model.ContextBreakdown,
	stepsCount int,
	domLimit int64,
) *model.ComposerHUDContextMetrics {
	var cbLimit, cbPhysical, cbThreshold int64
	var cbLimitKind string
	breakdownKind := "total_only"
	var sysTok, toolsTok, mcpTok, skillsTok, msgTok int64

	if cb != nil {
		cbLimit = cb.ContextLimit
		cbPhysical = cb.PhysicalContextLimit
		cbThreshold = cb.CompressionThreshold
		cbLimitKind = cb.LimitKind
		cbSum := cb.SystemPromptTokens + cb.ToolsTokens + cb.McpTokens + cb.SkillsTokens + cb.MessagesTokens
		if usedTokens <= 0 && cbSum > 0 {
			usedTokens = cbSum
		}
		if cbSum > 0 {
			breakdownKind = "gateway_5"
			sysTok = cb.SystemPromptTokens
			toolsTok = cb.ToolsTokens
			mcpTok = cb.McpTokens
			skillsTok = cb.SkillsTokens
			msgTok = cb.MessagesTokens
		}
	}

	limitTokens, physicalLimit, compThreshold, limitKind := s.resolveHUDContextProfile(modelID, cbLimit, domLimit)
	if cbPhysical > 0 && (physicalLimit <= 0 || limitKind == "" || limitKind == "host_reported") {
		physicalLimit = cbPhysical
	}
	if compThreshold <= 0 && cbThreshold > 0 {
		compThreshold = cbThreshold
	}
	if cbLimitKind != "" && (limitKind == "" || limitKind == "host_reported") {
		limitKind = cbLimitKind
	}
	if limitTokens <= 0 && physicalLimit > 0 {
		limitTokens = physicalLimit
	}
	remaining, usedPct := computeHUDContextPercent(usedTokens, limitTokens)
	return &model.ComposerHUDContextMetrics{
		UsedTokens:           usedTokens,
		LimitTokens:          limitTokens,
		RemainingTokens:      remaining,
		UsedPercent:          usedPct,
		PhysicalContextLimit: physicalLimit,
		CompressionThreshold: compThreshold,
		LimitKind:            limitKind,
		BreakdownKind:        breakdownKind,
		SourceKind:           "gateway",
		SourceLabel:          sourceLabel,
		SystemPromptTokens:   sysTok,
		McpTokens:            mcpTok,
		SkillsTokens:         skillsTok,
		ToolsTokens:          toolsTok,
		MessagesTokens:       msgTok,
		StepsCount:           stepsCount,
		ModelID:              strings.TrimSpace(modelID),
	}
}

func buildEmptyComposerHUDMetrics(convID string, style model.PromptOptimizeStyle, nowMs int64) *model.ComposerHUDMetrics {
	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		SourceKind:     "empty",
		SourceLabel:    "新会话",
		OptimizeStyle:  style,
		UpdatedAt:      nowMs,
	}
}

type hudActivityRow struct {
	id                string
	ts                int64
	durationMs        int64
	firstTokenMs      sql.NullInt64
	tps               sql.NullFloat64
	inTok             sql.NullInt64
	outTok            sql.NullInt64
	cacheRead         sql.NullInt64
	cacheWrite        sql.NullInt64
	reasoning         sql.NullInt64
	modelID           string
	routedAccID       string
	routedEmail       string
	hostAccEmail      string
	routingStrategy   string
	isRelayed         bool
	providerName      string
	modelIdentityJSON string
	retryCount        int
	isOfficial        bool
	extraJSON         string
	statusCode        int
	errorSource       string
	errorMsg          string
}

type hudModelIdentityPayload struct {
	RequestedModelID string `json:"requested_model_id"`
	CatalogModelID   string `json:"catalog_model_id"`
	RuntimeModelID   string `json:"runtime_model_id"`
	ProviderModelID  string `json:"provider_model_id"`
	UpstreamModelID  string `json:"upstream_model_id"`
	ResponseModelID  string `json:"response_model_id"`
	DisplayName      string `json:"display_name"`
}

type hudExtraMetaPayload struct {
	ContextBreakdown *model.ContextBreakdown `json:"context_breakdown"`
	RequestedModelID string                  `json:"requested_model_id"`
	UpstreamModelID  string                  `json:"upstream_model_id"`
	ResponseModelID  string                  `json:"response_model_id"`
	RoutingStrategy  string                  `json:"routing_strategy"`
	DecisionReason   string                  `json:"decision_reason"`
}

func parseHUDActivityIdentityAndExtra(r hudActivityRow) (hudModelIdentityPayload, hudExtraMetaPayload) {
	var idDoc hudModelIdentityPayload
	if r.modelIdentityJSON != "" {
		_ = json.Unmarshal([]byte(r.modelIdentityJSON), &idDoc)
	}
	var extraDoc hudExtraMetaPayload
	if r.extraJSON != "" {
		_ = json.Unmarshal([]byte(r.extraJSON), &extraDoc)
	}
	return idDoc, extraDoc
}

func (s *StudioService) buildComposerHUDRoutingFromActivity(
	latest hudActivityRow,
	anchor hudActivityRow,
	list []hudActivityRow,
	anchorQuotaBadge string,
) *model.ComposerHUDRoutingMetrics {
	routingRow := latest
	if strings.TrimSpace(routingRow.routedEmail) == "" &&
		strings.TrimSpace(routingRow.providerName) == "" &&
		strings.TrimSpace(routingRow.routingStrategy) == "" {
		if strings.TrimSpace(anchor.routedEmail) != "" || strings.TrimSpace(anchor.providerName) != "" || strings.TrimSpace(anchor.routingStrategy) != "" {
			routingRow = anchor
		} else {
			for i := range list {
				if strings.TrimSpace(list[i].routedEmail) != "" || strings.TrimSpace(list[i].providerName) != "" || strings.TrimSpace(list[i].routingStrategy) != "" {
					routingRow = list[i]
					break
				}
			}
		}
	}

	idDoc, extraDoc := parseHUDActivityIdentityAndExtra(routingRow)
	strategy := firstNonEmptyString(routingRow.routingStrategy, extraDoc.RoutingStrategy)
	accEmail := strings.TrimSpace(routingRow.routedEmail)
	hostEmail := strings.TrimSpace(routingRow.hostAccEmail)
	provider := strings.TrimSpace(routingRow.providerName)
	reqModel := firstNonEmptyString(idDoc.RequestedModelID, extraDoc.RequestedModelID, routingRow.modelID)
	runModel := firstNonEmptyString(idDoc.RuntimeModelID, idDoc.CatalogModelID, routingRow.modelID)
	upModel := firstNonEmptyString(idDoc.UpstreamModelID, extraDoc.UpstreamModelID, idDoc.ProviderModelID)
	respModel := firstNonEmptyString(idDoc.ResponseModelID, extraDoc.ResponseModelID)
	displayModel := compactHUDModelLabel(reqModel, runModel, upModel, respModel, idDoc.DisplayName, routingRow.modelID)
	rawReason := strings.TrimSpace(extraDoc.DecisionReason)
	target := firstNonEmptyString(accEmail, provider, hostEmail)

	quota := anchorQuotaBadge
	if routingRow.id != anchor.id || quota == "" {
		quota = s.resolveHUDQuotaBadge(routingRow.routedAccID, routingRow.routedEmail, routingRow.isOfficial, routingRow.modelID)
	}

	return &model.ComposerHUDRoutingMetrics{
		Strategy:         strategy,
		StrategyLabel:    formatHUDRoutingStrategyLabel(strategy, routingRow.isOfficial, provider, rawReason),
		IsOfficial:       routingRow.isOfficial,
		IsRelayed:        routingRow.isRelayed,
		AccountEmail:     accEmail,
		HostAccountEmail: hostEmail,
		ProviderName:     provider,
		QuotaBadge:       strings.TrimSpace(quota),
		RequestedModelID: reqModel,
		RuntimeModelID:   runModel,
		UpstreamModelID:  upModel,
		ResponseModelID:  respModel,
		DisplayModel:     displayModel,
		DecisionReason:   formatHUDDecisionReason(rawReason, target, routingRow.isOfficial, provider, routingRow.retryCount, routingRow.isRelayed),
		DecisionRaw:      rawReason,
		RetryCount:       routingRow.retryCount,
		StatusCode:       routingRow.statusCode,
	}
}

func (r hudActivityRow) isSuccess() bool {
	return r.statusCode >= 200 && r.statusCode < 400 &&
		strings.TrimSpace(r.errorSource) == "" &&
		strings.TrimSpace(r.errorMsg) == ""
}

func (s *StudioService) queryHUDGatewaySession(
	ctx context.Context,
	convID string,
	style model.PromptOptimizeStyle,
	domLimit int64,
) (*model.ComposerHUDMetrics, hudSessionAggregates, bool) {
	if s == nil || s.activityStore == nil || convID == "" {
		return nil, hudSessionAggregates{}, false
	}
	db := s.activityStore.DB()
	if db == nil {
		return nil, hudSessionAggregates{}, false
	}
	agg := s.queryConversationSessionAggregates(ctx, db, convID)

	rows, err := db.QueryContext(ctx, `
		SELECT id, timestamp, duration_ms, first_token_ms, tokens_per_second,
		       input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, reasoning_tokens,
		       coalesce(model_id, ''), coalesce(routed_account_id, ''), coalesce(routed_account_email, ''),
		       coalesce(host_account_email, ''), coalesce(routing_strategy, ''), is_relayed,
		       coalesce(provider_name, ''), coalesce(model_identity_json, ''), retry_count,
		       is_official_passthrough, coalesce(extra_metadata_json, ''),
		       status_code, coalesce(error_source, ''), coalesce(error_message, '')
		FROM activity_logs
		WHERE session_id = ?
		  AND (
		      is_subagent = 0
		      OR coalesce(json_extract(extra_metadata_json, '$.parent_session_id'), '') = ''
		  )
		  AND lower(coalesce(compression_state, '')) NOT IN (
		      'terminal_classifier',
		      'title_generation',
		      'chapter_title',
		      'agent_monitoring',
		      'web_search',
		      'compression_task'
		  )
		ORDER BY timestamp DESC, rowid DESC
		LIMIT 30
	`, convID)
	if err != nil {
		return nil, agg, false
	}
	defer rows.Close()

	var list []hudActivityRow
	for rows.Next() {
		var r hudActivityRow
		if scanErr := rows.Scan(
			&r.id, &r.ts, &r.durationMs, &r.firstTokenMs, &r.tps,
			&r.inTok, &r.outTok, &r.cacheRead, &r.cacheWrite, &r.reasoning,
			&r.modelID, &r.routedAccID, &r.routedEmail,
			&r.hostAccEmail, &r.routingStrategy, &r.isRelayed,
			&r.providerName, &r.modelIdentityJSON, &r.retryCount,
			&r.isOfficial, &r.extraJSON,
			&r.statusCode, &r.errorSource, &r.errorMsg,
		); scanErr != nil {
			continue
		}
		list = append(list, r)
	}
	if len(list) == 0 {
		return nil, agg, false
	}

	latest := list[0]
	status := "ok"
	errorHint := ""
	if !latest.isSuccess() {
		status = classifyHUDGatewayError(latest.statusCode, latest.errorSource, latest.errorMsg)
		errorHint = truncateHUDErrorText(latest.errorMsg)
		if errorHint == "" {
			errorHint = defaultHUDErrorHint(status, latest.statusCode)
		}
	}

	var successRow *hudActivityRow
	for i := range list {
		if list[i].isSuccess() {
			rowCopy := list[i]
			successRow = &rowCopy
			break
		}
	}

	anchor := latest
	hasUsage := false
	if successRow != nil {
		anchor = *successRow
		hasUsage = true
	}

	inPtr, inVal := nullInt64Ptr(anchor.inTok)
	outPtr, outVal := nullInt64Ptr(anchor.outTok)
	crPtr, crVal := nullInt64Ptr(anchor.cacheRead)
	cwPtr, cwVal := nullInt64Ptr(anchor.cacheWrite)
	reasPtr, reasVal := nullInt64Ptr(anchor.reasoning)

	var durPtr *int64
	if anchor.durationMs > 0 {
		v := anchor.durationMs
		durPtr = &v
	}
	var ttftPtr *int64
	if anchor.firstTokenMs.Valid && anchor.firstTokenMs.Int64 > 0 {
		v := anchor.firstTokenMs.Int64
		ttftPtr = &v
	}
	var tpsPtr *float64
	if anchor.tps.Valid && anchor.tps.Float64 > 0 {
		v := anchor.tps.Float64
		tpsPtr = &v
	}

	costUSD := s.estimateHUDActivityCost(anchor.modelID, anchor.isOfficial, anchor.extraJSON, inVal, outVal, crVal, cwVal, reasVal)
	sessionCostUSD := agg.TotalCostUSD
	sessionTotalTokens := agg.TotalTokens
	if sessionCostUSD == 0 && costUSD > 0 {
		sessionCostUSD = costUSD
	}
	if sessionTotalTokens == 0 {
		sessionTotalTokens = int64(inVal) + int64(outVal) + int64(crVal) + int64(cwVal)
		if agg.InputTokens == 0 && inVal > 0 {
			agg.InputTokens = int64(inVal)
		}
		if agg.OutputTokens == 0 && outVal > 0 {
			agg.OutputTokens = int64(outVal)
		}
		if agg.CacheReadTokens == 0 && crVal > 0 {
			agg.CacheReadTokens = int64(crVal)
		}
		if agg.CacheWriteTokens == 0 && cwVal > 0 {
			agg.CacheWriteTokens = int64(cwVal)
		}
		if agg.ReasoningTokens == 0 && reasVal > 0 {
			agg.ReasoningTokens = int64(reasVal)
		}
	}
	quotaBadge := s.resolveHUDQuotaBadge(anchor.routedAccID, anchor.routedEmail, anchor.isOfficial, anchor.modelID)

	perf := &model.ComposerHUDPerfMetrics{
		FirstTokenMs:       ttftPtr,
		TokensPerSecond:    tpsPtr,
		DurationMs:         durPtr,
		InputTokens:        inPtr,
		OutputTokens:       outPtr,
		CacheReadTokens:    crPtr,
		CacheWriteTokens:   cwPtr,
		ReasoningTokens:    reasPtr,
		EstimatedCostUsd:   costUSD,
		SessionCostUsd:     sessionCostUSD,
		SessionTotalTokens: sessionTotalTokens,
		QuotaBadge:         quotaBadge,
		ModelID:            strings.TrimSpace(anchor.modelID),
		Status:             status,
		ErrorHint:          errorHint,
		Timestamp:          anchor.ts,
		LogID:              anchor.id,
		Scope:              "conversation",
		SourceKind:         "gateway",
		SourceLabel:        "网关实时",
	}
	applySessionPerfFallback(perf, agg, true)
	applySessionAggregatesToPerf(perf, agg, 0)

	var cb *model.ContextBreakdown
	if anchor.extraJSON != "" {
		var meta struct {
			ContextBreakdown *model.ContextBreakdown `json:"context_breakdown"`
		}
		if json.Unmarshal([]byte(anchor.extraJSON), &meta) == nil {
			cb = meta.ContextBreakdown
		}
	}

	usedTokens := int64(inVal) + int64(crVal) + int64(cwVal)

	var stepsCount int
	_ = db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM activity_logs
		WHERE `+hudCompletedSuccessWhere+` AND session_id = ?
	`, convID).Scan(&stepsCount)

	var ctxMetrics *model.ComposerHUDContextMetrics
	if usedTokens > 0 || cb != nil {
		hasUsage = true
		ctxMetrics = s.buildGatewayContextMetrics(strings.TrimSpace(anchor.modelID), "网关实时", usedTokens, cb, stepsCount, domLimit)
	}

	routing := s.buildComposerHUDRoutingFromActivity(latest, anchor, list, quotaBadge)

	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		SourceKind:     "gateway",
		SourceLabel:    "网关实时",
		Context:        ctxMetrics,
		Performance:    perf,
		Routing:        routing,
		OptimizeStyle:  style,
	}, agg, hasUsage
}

func (s *StudioService) queryHUDCascadeRPCSnapshot(
	ctx context.Context,
	hostType model.HostType,
	convID string,
	style model.PromptOptimizeStyle,
	domLimit int64,
) *model.ComposerHUDMetrics {
	if s == nil || s.hostManager == nil {
		return nil
	}
	rpcHandler := s.hostManager.GetConnectRPCHandler()
	if rpcHandler == nil {
		return nil
	}

	rpcCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()

	snap, err := rpcHandler.QueryCascadeGeneratorMetadata(rpcCtx, hostType, convID)
	if err != nil || snap == nil || (len(snap.Turns) == 0 && snap.LatestContextTokens == 0 && snap.Status == "") {
		return nil
	}

	var latestCost, sessionCost float64
	var rpcInTok, rpcOutTok, rpcCacheRead, rpcCacheWrite, rpcReasoning int64
	for i := range snap.Turns {
		t := &snap.Turns[i]
		if t.InputTokens > 0 {
			rpcInTok += t.InputTokens
		}
		if t.OutputTokens > 0 {
			rpcOutTok += t.OutputTokens
		}
		if t.CacheReadTokens > 0 {
			rpcCacheRead += t.CacheReadTokens
		}
		if t.CacheWriteTokens > 0 {
			rpcCacheWrite += t.CacheWriteTokens
		}
		if t.ReasoningTokens > 0 {
			rpcReasoning += t.ReasoningTokens
		}
		c := s.estimateHUDActivityCost(
			t.ModelID,
			true,
			"",
			int(t.InputTokens),
			int(t.OutputTokens),
			int(t.CacheReadTokens),
			int(t.CacheWriteTokens),
			int(t.ReasoningTokens),
		)
		if c > 0 {
			sessionCost += c
			if i == len(snap.Turns)-1 {
				latestCost = c
			}
		}
	}

	limitTokens, physicalLimit, compThreshold, limitKind := s.resolveHUDContextProfile(snap.LatestModelID, snap.MaxContextTokens, domLimit)
	remaining, usedPct := computeHUDContextPercent(snap.LatestContextTokens, limitTokens)
	ctxMetrics := &model.ComposerHUDContextMetrics{
		UsedTokens:           snap.LatestContextTokens,
		LimitTokens:          limitTokens,
		RemainingTokens:      remaining,
		UsedPercent:          usedPct,
		PhysicalContextLimit: physicalLimit,
		CompressionThreshold: compThreshold,
		LimitKind:            limitKind,
		BreakdownKind:        "total_only",
		SourceKind:           "rpc",
		SourceLabel:          "实时同步",
		StepsCount:           snap.StepCount,
		ModelID:              snap.LatestModelID,
	}

	var perf *model.ComposerHUDPerfMetrics
	if len(snap.Turns) > 0 || snap.Status != "" {
		perf = &model.ComposerHUDPerfMetrics{
			FirstTokenMs:           snap.LatestFirstTokenMs,
			FirstTokenFallbackUsed: snap.FirstTokenFallbackUsed,
			TokensPerSecond:        snap.LatestTPS,
			TpsFallbackUsed:        snap.TpsFallbackUsed,
			DurationMs:             snap.LatestDurationMs,
			DurationFallbackUsed:   snap.DurationFallbackUsed,
			InputTokens:            positiveInt64Ptr(snap.LatestInputTokens),
			OutputTokens:       positiveInt64Ptr(snap.LatestOutputTokens),
			CacheReadTokens:    positiveInt64Ptr(snap.LatestCacheRead),
			CacheWriteTokens:   positiveInt64Ptr(snap.LatestCacheWrite),
			ReasoningTokens:    positiveInt64Ptr(snap.LatestReasoning),
			EstimatedCostUsd:   latestCost,
			SessionCostUsd:     sessionCost,
			SessionTotalTokens: snap.TotalTokens,
			ModelID:            snap.LatestModelID,
			Status:             snap.Status,
			ErrorHint:          snap.ErrorHint,
			Timestamp:          time.Now().UnixMilli(),
			Scope:              "conversation",
			SourceKind:         "rpc",
			SourceLabel:        "实时同步",
		}
		rpcAgg := hudSessionAggregates{
			InputTokens:      rpcInTok,
			OutputTokens:     rpcOutTok,
			CacheReadTokens:  rpcCacheRead,
			CacheWriteTokens: rpcCacheWrite,
			ReasoningTokens:  rpcReasoning,
			RequestCount:     len(snap.Turns),
			AvgFirstTokenMs:  snap.AvgFirstTokenMs,
			AvgDurationMs:    snap.AvgDurationMs,
			AvgTPS:           snap.AvgTPS,
		}
		applySessionPerfFallback(perf, rpcAgg, true)
		applySessionAggregatesToPerf(perf, rpcAgg, snap.StepCount)
	}

	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		SourceKind:     "rpc",
		SourceLabel:    "实时同步",
		Context:        ctxMetrics,
		Performance:    perf,
		Routing:        buildPassiveModelHUDRouting(snap.LatestModelID),
		OptimizeStyle:  style,
	}
}

func (s *StudioService) readSessionDBHUDDetail(convID string) (session.SessionDBHUDDetail, bool) {
	if s == nil || convID == "" {
		return session.SessionDBHUDDetail{}, false
	}
	var best session.SessionDBHUDDetail
	found := false
	for _, root := range s.sessionRoots() {
		if root.rootDir == "" {
			continue
		}
		dbPath := filepath.Join(root.rootDir, "conversations", convID+".db")
		detail, ok := session.ReadSessionDBHUDDetail(dbPath)
		if !ok {
			continue
		}
		if !found || detail.UpdatedAtMs > best.UpdatedAtMs || (detail.UpdatedAtMs == best.UpdatedAtMs && len(detail.Rows) > len(best.Rows)) {
			best = detail
			found = true
		}
	}
	return best, found
}

func (s *StudioService) buildHUDMetricsFromSessionDB(
	convID string,
	detail session.SessionDBHUDDetail,
	style model.PromptOptimizeStyle,
	domLimit int64,
) *model.ComposerHUDMetrics {
	if len(detail.Rows) == 0 && detail.StepCount == 0 {
		return nil
	}

	var latestRow session.SessionDBGenRow
	var latestCost, sessionCost float64
	var dbInTok, dbOutTok, dbCacheRead, dbCacheWrite, dbReasoning int64
	for i := range detail.Rows {
		r := detail.Rows[i]
		if r.TotalTokens > 0 || r.ModelID != "" {
			latestRow = r
		}
		if r.InputTokens > 0 {
			dbInTok += r.InputTokens
		}
		if r.OutputTotal > 0 {
			dbOutTok += r.OutputTotal
		}
		if r.CacheRead > 0 {
			dbCacheRead += r.CacheRead
		}
		if r.CacheWrite > 0 {
			dbCacheWrite += r.CacheWrite
		}
		if r.Reasoning > 0 {
			dbReasoning += r.Reasoning
		}
		c := s.estimateHUDActivityCost(
			r.ModelID,
			true,
			"",
			int(r.InputTokens),
			int(r.OutputTotal),
			int(r.CacheRead),
			int(r.CacheWrite),
			int(r.Reasoning),
		)
		if c > 0 {
			sessionCost += c
			latestCost = c
		}
	}

	modelID := strings.TrimSpace(detail.LastModelID)
	if modelID == "" {
		modelID = strings.TrimSpace(latestRow.ModelID)
	}
	usedTokens := detail.LastContextTokens
	limitTokens, physicalLimit, compThreshold, limitKind := s.resolveHUDContextProfile(modelID, 0, domLimit)
	remaining, usedPct := computeHUDContextPercent(usedTokens, limitTokens)
	stepsCount := detail.StepCount
	if stepsCount == 0 {
		stepsCount = len(detail.Rows)
	}

	ctxMetrics := &model.ComposerHUDContextMetrics{
		UsedTokens:           usedTokens,
		LimitTokens:          limitTokens,
		RemainingTokens:      remaining,
		UsedPercent:          usedPct,
		PhysicalContextLimit: physicalLimit,
		CompressionThreshold: compThreshold,
		LimitKind:            limitKind,
		BreakdownKind:        "total_only",
		SourceKind:           "session_db",
		SourceLabel:          "本地记录",
		StepsCount:           stepsCount,
		ModelID:              modelID,
	}

	var perf *model.ComposerHUDPerfMetrics
	if len(detail.Rows) > 0 {
		var ttftPtr, durPtr *int64
		if latestRow.FirstTokenMs > 0 {
			v := latestRow.FirstTokenMs
			ttftPtr = &v
		}
		if latestRow.DurationMs > 0 && latestRow.OutputTotal > 0 {
			v := latestRow.DurationMs
			durPtr = &v
		}
		var tpsPtr *float64
		if latestRow.TokensPerSecond > 0 {
			v := latestRow.TokensPerSecond
			tpsPtr = &v
		}
		perf = &model.ComposerHUDPerfMetrics{
			FirstTokenMs:       ttftPtr,
			TokensPerSecond:    tpsPtr,
			DurationMs:         durPtr,
			InputTokens:        positiveInt64Ptr(latestRow.InputTokens),
			OutputTokens:       positiveInt64Ptr(latestRow.OutputTotal),
			CacheReadTokens:    positiveInt64Ptr(latestRow.CacheRead),
			CacheWriteTokens:   positiveInt64Ptr(latestRow.CacheWrite),
			ReasoningTokens:    positiveInt64Ptr(latestRow.Reasoning),
			EstimatedCostUsd:   latestCost,
			SessionCostUsd:     sessionCost,
			SessionTotalTokens: detail.TotalTokens,
			ModelID:            modelID,
			Status:             "ok",
			Timestamp:          detail.UpdatedAtMs,
			Scope:              "conversation",
			SourceKind:         "session_db",
			SourceLabel:        "本地记录",
		}
		dbAgg := hudSessionAggregates{
			InputTokens:      dbInTok,
			OutputTokens:     dbOutTok,
			CacheReadTokens:  dbCacheRead,
			CacheWriteTokens: dbCacheWrite,
			ReasoningTokens:  dbReasoning,
			RequestCount:     len(detail.Rows),
			AvgFirstTokenMs:  detail.AvgFirstTokenMs,
			AvgDurationMs:    detail.AvgDurationMs,
			AvgTPS:           detail.AvgTPS,
		}
		applySessionPerfFallback(perf, dbAgg, true)
		applySessionAggregatesToPerf(perf, dbAgg, detail.StepCount)
	}

	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		SourceKind:     "session_db",
		SourceLabel:    "本地记录",
		Context:        ctxMetrics,
		Performance:    perf,
		Routing:        buildPassiveModelHUDRouting(modelID),
		OptimizeStyle:  style,
	}
}

func (s *StudioService) buildHUDMetricsFromTranscript(
	ctx context.Context,
	convID string,
	style model.PromptOptimizeStyle,
	domLimit int64,
) *model.ComposerHUDMetrics {
	var breakdown *session.ContextBreakdownResult
	appDataDir := ""
	if s.paths != nil {
		appDataDir = s.paths.SharedRuntimeDir()
	}
	if bd, err := session.AnalyzeSessionContext(ctx, convID, appDataDir); err == nil && hasTranscriptBreakdownData(bd) {
		breakdown = bd
	} else {
		for _, root := range s.sessionRoots() {
			if root.rootDir == "" {
				continue
			}
			transcriptPath := filepath.Join(root.rootDir, "brain", convID, ".system_generated", "logs", "transcript.jsonl")
			if bd, err := session.AnalyzeTranscriptFile(ctx, convID, transcriptPath); err == nil && hasTranscriptBreakdownData(bd) {
				breakdown = bd
				break
			}
		}
	}
	if breakdown == nil {
		return nil
	}

	limitTokens, physicalLimit, compThreshold, limitKind := s.resolveHUDContextProfile(breakdown.ModelID, breakdown.BudgetLimit, domLimit)
	if limitTokens > 0 {
		breakdown.ApplyBudgetLimit(limitTokens)
	}
	ctxMetrics := breakdown.ToHUDContextMetrics()
	ctxMetrics.SourceKind = "transcript"
	ctxMetrics.SourceLabel = "本地估算"
	ctxMetrics.BreakdownKind = "conversation_6"
	ctxMetrics.PhysicalContextLimit = physicalLimit
	ctxMetrics.CompressionThreshold = compThreshold
	ctxMetrics.LimitKind = limitKind

	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		SourceKind:     "transcript",
		SourceLabel:    "本地估算",
		Context:        ctxMetrics,
		Routing:        buildPassiveModelHUDRouting(breakdown.ModelID),
		OptimizeStyle:  style,
	}
}

func hasTranscriptBreakdownData(bd *session.ContextBreakdownResult) bool {
	if bd == nil {
		return false
	}
	return bd.StepsCount > 0 || bd.TotalChars > 0 || bd.TotalTokens > 0 ||
		bd.ReportedContextTokens > 0 || bd.AttachmentCount > 0
}

func (s *StudioService) resolveHUDContextProfile(
	modelID string,
	overrideLimit int64,
	domLimit int64,
) (limitTokens, physicalLimit, compressionThreshold int64, limitKind string) {
	var cfg *model.AppConfig
	if s != nil && s.configStore != nil {
		c := s.configStore.Get()
		cfg = &c
	}
	var probe = s.catalogProbe
	var candidates []string
	if m := strings.TrimSpace(modelID); m != "" {
		candidates = []string{m}
	}
	if len(candidates) > 0 {
		profile := proxy.ResolveModelContextProfile(candidates, cfg, probe)
		limitTokens = profile.WorkingLimit
		physicalLimit = profile.PhysicalLimit
		compressionThreshold = profile.CompressionThreshold
		limitKind = profile.LimitKind
	}
	if overrideLimit > 0 {
		if limitTokens <= 0 {
			limitTokens = overrideLimit
			if limitKind == "" {
				limitKind = "host_reported"
			}
		}
		if physicalLimit <= 0 {
			physicalLimit = overrideLimit
		}
	}
	if limitTokens <= 0 && domLimit > 0 {
		limitTokens = domLimit
		if limitKind == "" {
			limitKind = "dom"
		}
	}
	if limitTokens <= 0 && len(candidates) > 0 {
		limitTokens = session.DefaultModelContextBudget(candidates[0])
		if physicalLimit <= 0 {
			physicalLimit = limitTokens
		}
	}
	if limitTokens <= 0 && physicalLimit > 0 {
		limitTokens = physicalLimit
	}
	return limitTokens, physicalLimit, compressionThreshold, limitKind
}

func computeHUDContextPercent(usedTokens, limitTokens int64) (remaining int64, usedPct float64) {
	if limitTokens <= 0 {
		return 0, 0
	}
	remaining = limitTokens - usedTokens
	if remaining < 0 {
		remaining = 0
	}
	usedPct = math.Round((float64(usedTokens)/float64(limitTokens))*1000) / 10
	if usedPct > 100 {
		usedPct = 100
	}
	return remaining, usedPct
}

type hudSessionAggregates struct {
	TotalCostUSD     float64
	TotalTokens      int64
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	CacheWriteTokens int64
	ReasoningTokens  int64
	RequestCount     int
	AvgFirstTokenMs  *int64
	AvgDurationMs    *int64
	AvgTPS           *float64
}

func applySessionAggregatesToPerf(perf *model.ComposerHUDPerfMetrics, agg hudSessionAggregates, dbStepCount int) {
	if perf == nil {
		return
	}
	if perf.SessionInputTokens == 0 && agg.InputTokens > 0 {
		perf.SessionInputTokens = agg.InputTokens
	}
	if perf.SessionOutputTokens == 0 && agg.OutputTokens > 0 {
		perf.SessionOutputTokens = agg.OutputTokens
	}
	if perf.SessionCacheReadTokens == 0 && agg.CacheReadTokens > 0 {
		perf.SessionCacheReadTokens = agg.CacheReadTokens
	}
	if perf.SessionCacheWriteTokens == 0 && agg.CacheWriteTokens > 0 {
		perf.SessionCacheWriteTokens = agg.CacheWriteTokens
	}
	if perf.SessionReasoningTokens == 0 && agg.ReasoningTokens > 0 {
		perf.SessionReasoningTokens = agg.ReasoningTokens
	}
	if dbStepCount > perf.SessionStepsCount {
		perf.SessionStepsCount = dbStepCount
	}
	if agg.RequestCount > perf.SessionRequestCount {
		perf.SessionRequestCount = agg.RequestCount
	}
	if (perf.SessionAvgFirstTokenMs == nil || *perf.SessionAvgFirstTokenMs <= 0) && agg.AvgFirstTokenMs != nil && *agg.AvgFirstTokenMs > 0 {
		v := *agg.AvgFirstTokenMs
		perf.SessionAvgFirstTokenMs = &v
	}
	if (perf.SessionAvgDurationMs == nil || *perf.SessionAvgDurationMs <= 0) && agg.AvgDurationMs != nil && *agg.AvgDurationMs > 0 {
		v := *agg.AvgDurationMs
		perf.SessionAvgDurationMs = &v
	}
	if (perf.SessionAvgTokensPerSecond == nil || *perf.SessionAvgTokensPerSecond <= 0) && agg.AvgTPS != nil && *agg.AvgTPS > 0 {
		v := *agg.AvgTPS
		perf.SessionAvgTokensPerSecond = &v
	}
}

func applySessionPerfFallback(perf *model.ComposerHUDPerfMetrics, agg hudSessionAggregates, preferSessionAvg bool) {
	if perf == nil {
		return
	}
	if perf.Status == "streaming" {
		if (perf.TokensPerSecond == nil || *perf.TokensPerSecond <= 0) && agg.AvgTPS != nil && *agg.AvgTPS > 0 {
			v := *agg.AvgTPS
			perf.TokensPerSecond = &v
			perf.TpsFallbackUsed = true
		}
		return
	}
	if (preferSessionAvg || perf.FirstTokenMs == nil || *perf.FirstTokenMs <= 0) && agg.AvgFirstTokenMs != nil && *agg.AvgFirstTokenMs > 0 {
		v := *agg.AvgFirstTokenMs
		perf.FirstTokenMs = &v
		perf.FirstTokenFallbackUsed = true
	}
	if (preferSessionAvg || perf.DurationMs == nil || *perf.DurationMs <= 0) && agg.AvgDurationMs != nil && *agg.AvgDurationMs > 0 {
		v := *agg.AvgDurationMs
		perf.DurationMs = &v
		perf.DurationFallbackUsed = true
	}
	if (perf.TokensPerSecond == nil || *perf.TokensPerSecond <= 0) && agg.AvgTPS != nil && *agg.AvgTPS > 0 {
		v := *agg.AvgTPS
		perf.TokensPerSecond = &v
		perf.TpsFallbackUsed = true
	}
}

func (s *StudioService) queryConversationSessionAggregates(ctx context.Context, db *sql.DB, conversationID string) hudSessionAggregates {
	var out hudSessionAggregates
	if db == nil || conversationID == "" {
		return out
	}
	rows, err := db.QueryContext(ctx, `
		SELECT coalesce(session_id, ''), coalesce(is_subagent, 0), coalesce(compression_state, ''),
		       coalesce(model_id, ''), is_official_passthrough, coalesce(extra_metadata_json, ''),
		       coalesce(input_tokens, 0), coalesce(output_tokens, 0),
		       coalesce(cache_read_tokens, 0), coalesce(cache_write_tokens, 0), coalesce(reasoning_tokens, 0),
		       duration_ms, first_token_ms, tokens_per_second
		FROM activity_logs
		WHERE `+hudCompletedSuccessWhere+`
		  AND (session_id = ? OR json_extract(extra_metadata_json, '$.parent_session_id') = ?)
	`, conversationID, conversationID)
	if err != nil {
		return out
	}
	defer rows.Close()

	var (
		ttftSum, durSum     int64
		ttftCount, durCount int
		tpsSum              float64
		tpsCount            int
	)
	for rows.Next() {
		var (
			rowSessionID, compState, modelID, extraJSON string
			isSubagentInt                               int
			isOfficial                                  bool
			inTok, outTok, cacheRead, cacheWrite, reas  int
			durMs, ttftMs                               sql.NullInt64
			tps                                         sql.NullFloat64
		)
		if err := rows.Scan(
			&rowSessionID, &isSubagentInt, &compState,
			&modelID, &isOfficial, &extraJSON,
			&inTok, &outTok, &cacheRead, &cacheWrite, &reas,
			&durMs, &ttftMs, &tps,
		); err != nil {
			continue
		}
		out.TotalCostUSD += s.estimateHUDActivityCost(modelID, isOfficial, extraJSON, inTok, outTok, cacheRead, cacheWrite, reas)
		if inTok > 0 {
			out.InputTokens += int64(inTok)
		}
		if outTok > 0 {
			out.OutputTokens += int64(outTok)
		}
		if cacheRead > 0 {
			out.CacheReadTokens += int64(cacheRead)
		}
		if cacheWrite > 0 {
			out.CacheWriteTokens += int64(cacheWrite)
		}
		if reas > 0 {
			out.ReasoningTokens += int64(reas)
		}
		out.TotalTokens += int64(inTok) + int64(outTok) + int64(cacheRead) + int64(cacheWrite)

		if rowSessionID == conversationID && isSubagentInt == 0 && !isAuxiliaryHUDCompressionState(compState) {
			out.RequestCount++
			if ttftMs.Valid && ttftMs.Int64 > 0 {
				ttftSum += ttftMs.Int64
				ttftCount++
			}
			if durMs.Valid && durMs.Int64 > 0 {
				durSum += durMs.Int64
				durCount++
			}
			if tps.Valid && tps.Float64 > 0 {
				tpsSum += tps.Float64
				tpsCount++
			}
		}
	}
	if ttftCount > 0 {
		v := int64(math.Round(float64(ttftSum) / float64(ttftCount)))
		out.AvgFirstTokenMs = &v
	}
	if durCount > 0 {
		v := int64(math.Round(float64(durSum) / float64(durCount)))
		out.AvgDurationMs = &v
	}
	if tpsCount > 0 {
		v := math.Round((tpsSum/float64(tpsCount))*10) / 10
		out.AvgTPS = &v
	}
	return out
}

func (s *StudioService) resolveHUDQuotaBadge(accountID, accountEmail string, isOfficial bool, modelID string) string {
	if !isOfficial {
		if strings.TrimSpace(accountID) != "" {
			return "BYOK"
		}
		return ""
	}
	if s == nil || s.proxyServer == nil {
		return ""
	}
	return s.proxyServer.ResolveQuotaBadgeText(strings.TrimSpace(accountID), strings.TrimSpace(accountEmail), strings.TrimSpace(modelID))
}

func (s *StudioService) estimateHUDActivityCost(
	modelID string,
	isOfficial bool,
	extraJSON string,
	inTok, outTok, cacheReadTok, cacheWriteTok, reasoningTok int,
) float64 {
	if extraJSON != "" {
		var meta map[string]any
		if json.Unmarshal([]byte(extraJSON), &meta) == nil {
			if rawCost, ok := meta["cost_usd"]; ok {
				if val, ok := rawCost.(float64); ok && val > 0 {
					return val
				}
			}
		}
	}
	trimmedModel := strings.TrimSpace(modelID)
	if trimmedModel == "" || s.pricingCatalog == nil {
		return 0
	}
	snap := s.pricingCatalog.Snapshot()
	if snap == nil {
		return 0
	}
	keys := []string{trimmedModel}
	if isOfficial {
		if officialKeys := store.OfficialUsagePriceKeys(trimmedModel); len(officialKeys) > 0 {
			keys = officialKeys
		}
	}
	for _, key := range keys {
		est := snap.EstimateCost(key, int64(inTok), int64(outTok), int64(cacheReadTok), int64(cacheWriteTok), int64(reasoningTok))
		if est.Matched && est.CostUSD > 0 {
			return est.CostUSD
		}
	}
	return 0
}

func normalizeCDPOperationTarget(raw string) (model.HostType, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "all") {
		return model.HostType("all"), nil
	}
	ht, ok := host.NormalizeCDPHostType(model.HostType(trimmed))
	if !ok {
		return "", fmt.Errorf("不支持的宿主类型 %q，仅支持 all / app / ide / extension(vscode)", raw)
	}
	return ht, nil
}

// normalizeHUDConversationID 严格校验 Composer HUD 传入的会话 ID：
// 空字符串及前端常见占位符视为“新会话（空绑定）”返回 ("", true)；
// 含路径穿越、分隔符或超出合法标识规范的非空值返回 ("", false)。
func normalizeHUDConversationID(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", true
	}
	if isHUDPlaceholderConversationID(trimmed) {
		return "", true
	}
	if !session.IsValidSessionID(trimmed) {
		return "", false
	}
	return trimmed, true
}

func normalizeOptimizeConversationID(raw string) (string, bool) {
	return normalizeHUDConversationID(raw)
}

func isHUDPlaceholderConversationID(id string) bool {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "", "conversation", "new", "new-chat", "new_chat", "default", "placeholder", "null", "undefined":
		return true
	default:
		return false
	}
}

func parseDOMContextWindow(raw string) int64 {
	m := hudDOMContextWindowPattern.FindStringSubmatch(strings.TrimSpace(raw))
	if len(m) != 3 {
		return 0
	}
	val, err := strconv.ParseFloat(m[1], 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) || val <= 0 {
		return 0
	}
	var mult float64
	switch strings.ToLower(m[2]) {
	case "k":
		mult = 1000
	case "m":
		mult = 1000000
	default:
		return 0
	}
	total := math.Round(val * mult)
	if total <= 0 || total > 100_000_000 {
		return 0
	}
	return int64(total)
}

func classifyHUDGatewayError(statusCode int, errorSource, errorMsg string) string {
	return host.ClassifyHUDErrorStatus(statusCode, errorSource, errorMsg)
}

func defaultHUDErrorHint(status string, statusCode int) string {
	switch status {
	case "rate_limited":
		return "请求触发限流 (429)"
	case "context_overflow":
		return "输入超出模型上下文物理上限"
	case "quota_exhausted":
		return "当前账号配额已耗尽"
	case "auth_error":
		return "上游鉴权失败，请检查账号凭据"
	case "service_unavailable":
		return "上游服务暂时过载或不可用"
	case "network_error":
		return "上游网络连接或响应超时"
	case "canceled":
		return "当前请求已被取消"
	default:
		if statusCode >= 400 {
			return fmt.Sprintf("请求异常 (%d)", statusCode)
		}
		return ""
	}
}

func truncateHUDErrorText(s string) string {
	clean := strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if clean == "" {
		return ""
	}
	runes := []rune(clean)
	if len(runes) > 80 {
		return string(runes[:79]) + "…"
	}
	return clean
}

func isAuxiliaryHUDCompressionState(state string) bool {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "terminal_classifier",
		"title_generation",
		"chapter_title",
		"agent_monitoring",
		"web_search",
		"compression_task":
		return true
	default:
		return false
	}
}

func nullInt64Ptr(v sql.NullInt64) (*int, int) {
	if !v.Valid {
		return nil, 0
	}
	iv := int(v.Int64)
	return &iv, iv
}

func positiveInt64Ptr(v int64) *int {
	if v <= 0 {
		return nil
	}
	iv := int(v)
	return &iv
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
