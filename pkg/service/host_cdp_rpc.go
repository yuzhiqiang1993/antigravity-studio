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

// OptimizePrompt 调用官方或本地 BYOK 模型对用户输入提示词进行结构化增强优化。
func (s *StudioService) OptimizePrompt(req model.PromptOptimizeRequest) (*model.PromptOptimizeResult, error) {
	return s.optimizePromptWithEndpoint(s.operationContext(), req, "")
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

	var httpClient *http.Client
	if s.clientRegistry != nil {
		if preferredModel != "" && !isGeminiOptimizeCandidate(preferredModel) && localProxy != "" && strings.TrimSpace(officialEndpoint) == "" {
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
		OfficialEndpoint:  strings.TrimSpace(officialEndpoint),
		LocalProxyBaseURL: localProxy,
	})
	if err != nil {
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

		for _, idx := range orderedIdx {
			acc := accounts[idx]
			if acc.Status == model.AccountStatusError || acc.Tokens.ExpiryTimestamp < 0 {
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
				expected := acc.Tokens
				newToken, expiresAt, err := auth.GetDefaultOAuthManager().RefreshAccessTokenContext(ctx, expected.RefreshToken, &acc, s.clientRegistry)
				if err != nil || strings.TrimSpace(newToken) == "" {
					continue
				}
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
			if strings.TrimSpace(acc.Tokens.AccessToken) != "" && !store.IsOAuthTokenExpired(acc.Tokens) {
				copyAcc := acc
				primary = &copyAcc
				break
			}
		}
	}

	candidates := make([]string, 0, 8)
	seenModel := make(map[string]struct{}, 8)
	appendCandidate := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, dup := seenModel[id]; dup {
			return
		}
		seenModel[id] = struct{}{}
		candidates = append(candidates, id)
	}

	appendCandidate(preferredModel)
	if preferredModel == "" {
		if resolved := s.resolvePreferredAdviceModelID(appCfg.AITitleModel); resolved != "" {
			appendCandidate(resolved)
		}
	}
	for _, id := range s.resolveOfficialTitleModelCandidates(preferredModel) {
		appendCandidate(id)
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
	if s == nil || s.cdpManager == nil || record == nil {
		return
	}
	if record.IsSubagent {
		return
	}
	if record.CompressionState != nil && isAuxiliaryHUDCompressionState(*record.CompressionState) {
		return
	}
	rawID := ""
	if record.SessionID != nil {
		rawID = *record.SessionID
	}
	convID, ok := normalizeHUDConversationID(rawID)
	if !ok || convID == "" {
		return
	}
	s.enqueueHUDPush(convID)
}

type hudInFlightPushState struct {
	reqID      string
	phase      model.SessionFlowPhase
	ttftMs     int64
	ctxTokens  int64
	tokenCount int64
	tpsDeci    int64
	pushedAt   time.Time
}

func (s *StudioService) notifyInFlightHUD(sessions []model.ActiveSessionNodeState) {
	if s == nil || s.cdpManager == nil || s.hudPushCh == nil {
		return
	}
	now := time.Now()
	active := make(map[string]struct{}, len(sessions))
	var toPush []string

	s.inFlightHUDMu.Lock()
	if s.inFlightHUDCache == nil {
		s.inFlightHUDCache = make(map[string]hudInFlightPushState)
	}
	for i := range sessions {
		sess := &sessions[i]
		if sess.IsSubagent {
			continue
		}
		if sess.IsRetiring && sess.FlowPhase != model.PhaseCompleted {
			continue
		}
		convID, ok := normalizeHUDConversationID(sess.SessionID)
		if !ok || convID == "" {
			continue
		}
		active[convID] = struct{}{}

		tpsDeci := int64(math.Round(sess.TokensPerSecond * 10))
		prev, existed := s.inFlightHUDCache[convID]
		immediate := !existed ||
			prev.reqID != sess.RequestID ||
			prev.phase != sess.FlowPhase ||
			(prev.ttftMs == 0 && sess.TimeToFirstTokenMs > 0) ||
			prev.ctxTokens != sess.ContextTokens
		throttledDelta := (prev.tokenCount != sess.TokenCount || prev.tpsDeci != tpsDeci) &&
			now.Sub(prev.pushedAt) >= 250*time.Millisecond
		if !immediate && !throttledDelta {
			continue
		}
		s.inFlightHUDCache[convID] = hudInFlightPushState{
			reqID:      sess.RequestID,
			phase:      sess.FlowPhase,
			ttftMs:     sess.TimeToFirstTokenMs,
			ctxTokens:  sess.ContextTokens,
			tokenCount: sess.TokenCount,
			tpsDeci:    tpsDeci,
			pushedAt:   now,
		}
		toPush = append(toPush, convID)
	}
	for convID := range s.inFlightHUDCache {
		if _, ok := active[convID]; !ok {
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
	nowMs := time.Now().UnixMilli()
	convID, ok := normalizeHUDConversationID(conversationID)
	if !ok || convID == "" {
		return buildEmptyComposerHUDMetrics("", style, nowMs)
	}

	domLimit := parseDOMContextWindow(domContextWindow)
	inFlight := s.findActiveInFlightSession(convID)
	base := s.resolveCommittedComposerHUDMetrics(ctx, hostType, convID, style, domLimit, inFlight != nil && !inFlight.IsRetiring)
	if inFlight != nil {
		return s.applyInFlightHUDMetrics(base, inFlight, convID, style, domLimit, nowMs)
	}
	base.UpdatedAt = nowMs
	return base
}

func (s *StudioService) resolveCommittedComposerHUDMetrics(
	ctx context.Context,
	hostType model.HostType,
	convID string,
	style model.PromptOptimizeStyle,
	domLimit int64,
	skipSlowRPC bool,
) *model.ComposerHUDMetrics {
	// 1. 查询 L1（Gateway activity_logs）与本地 L2b（conversations/<id>.db）头部时间戳，防止在切换直连或停用网关后仍返回过期缓存。
	l1Metrics, l1HasUsage := s.queryHUDGatewaySession(ctx, convID, style, domLimit)
	dbDetail, dbOK := s.readSessionDBHUDDetail(convID)

	l1Stale := false
	if l1Metrics != nil && l1Metrics.Performance != nil && dbOK {
		if dbDetail.UpdatedAtMs > l1Metrics.Performance.Timestamp+2500 &&
			(l1Metrics.Context == nil || dbDetail.LastContextTokens != l1Metrics.Context.UsedTokens) {
			l1Stale = true
		}
	}

	if l1Metrics != nil && l1HasUsage && !l1Stale {
		if l1Metrics.Context != nil && l1Metrics.Context.StepsCount == 0 && dbOK {
			l1Metrics.Context.StepsCount = maxInt(dbDetail.StepCount, len(dbDetail.Rows))
		}
		return l1Metrics
	}

	// 2. 查询 L2a（宿主语言服务 ConnectRPC GetCascadeTrajectoryGeneratorMetadata）。
	if !skipSlowRPC {
		if l2aMetrics := s.queryHUDCascadeRPCSnapshot(ctx, hostType, convID, style, domLimit); l2aMetrics != nil {
			if l2aMetrics.Context != nil && l2aMetrics.Context.StepsCount == 0 && dbOK {
				l2aMetrics.Context.StepsCount = maxInt(dbDetail.StepCount, len(dbDetail.Rows))
			}
			if l1Metrics != nil && l1Metrics.Performance != nil && l1Metrics.Performance.Status != "" &&
				l1Metrics.Performance.Status != "ok" && l1Metrics.Performance.Timestamp > dbDetail.UpdatedAtMs &&
				l2aMetrics.Performance != nil && (l2aMetrics.Performance.Status == "" || l2aMetrics.Performance.Status == "ok") {
				l2aMetrics.Performance.Status = l1Metrics.Performance.Status
				l2aMetrics.Performance.ErrorHint = l1Metrics.Performance.ErrorHint
			}
			return l2aMetrics
		}
	}

	// 3. 查询 L2b（宿主物理库 conversations/<id>.db）。
	if dbOK {
		if dbMetrics := s.buildHUDMetricsFromSessionDB(convID, dbDetail, style, domLimit); dbMetrics != nil {
			return dbMetrics
		}
	}

	// 若 L1 至少记录了状态（如纯错误/限流轮次），保留该记录。
	if l1Metrics != nil {
		return l1Metrics
	}

	// 4. 查询 L3（transcript.jsonl 本地文本估算兜底）。
	if l3Metrics := s.buildHUDMetricsFromTranscript(ctx, convID, style, domLimit); l3Metrics != nil {
		return l3Metrics
	}

	// 5. L0：合法会话 ID 但尚无任何持久化记录。
	return buildEmptyComposerHUDMetrics(convID, style, time.Now().UnixMilli())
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
	for i := range sessions {
		sess := &sessions[i]
		if sess.IsSubagent {
			continue
		}
		if sess.IsRetiring && sess.FlowPhase != model.PhaseCompleted {
			continue
		}
		if id, ok := normalizeHUDConversationID(sess.SessionID); ok && id == convID {
			copySess := *sess
			return &copySess
		}
	}
	return nil
}

func (s *StudioService) applyInFlightHUDMetrics(
	base *model.ComposerHUDMetrics,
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
	isCompletedRetiring := sess.IsRetiring && sess.FlowPhase == model.PhaseCompleted
	if isCompletedRetiring && base != nil && base.SourceKind == "gateway" {
		ctxSynced := sess.ContextTokens <= 0 || (base.Context != nil && base.Context.UsedTokens == sess.ContextTokens)
		outSynced := sess.TokenCount <= 0 || (base.Performance != nil && base.Performance.OutputTokens != nil && int64(*base.Performance.OutputTokens) == sess.TokenCount)
		if ctxSynced && outSynced {
			base.UpdatedAt = nowMs
			return base
		}
	}

	status := "streaming"
	sourceLabel := "生成中"
	if isCompletedRetiring {
		status = "ok"
		sourceLabel = "网关实时"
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
	if sess.ContextBreakdown != nil || sess.ContextTokens > 0 {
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
	perf.ErrorHint = ""
	perf.Timestamp = nowMs
	if modelID != "" {
		perf.ModelID = modelID
	}
	if sess.TimeToFirstTokenMs > 0 {
		ttft := sess.TimeToFirstTokenMs
		perf.FirstTokenMs = &ttft
	} else if !isCompletedRetiring {
		perf.FirstTokenMs = nil
	}
	if sess.TokensPerSecond > 0 {
		tps := math.Round(sess.TokensPerSecond*10) / 10
		perf.TokensPerSecond = &tps
		perf.TpsFallbackUsed = false
	} else if perf.TokensPerSecond != nil && *perf.TokensPerSecond > 0 {
		perf.TpsFallbackUsed = true
	}
	if sess.TokenCount > 0 {
		perf.OutputTokens = positiveInt64Ptr(sess.TokenCount)
	}
	if sess.ContextTokens > 0 {
		perf.InputTokens = positiveInt64Ptr(sess.ContextTokens)
	}
	if sess.TokenCount > 0 {
		perf.SessionTotalTokens += sess.TokenCount
	}
	if quotaBadge := strings.TrimSpace(sess.QuotaBadgeText); quotaBadge != "" {
		perf.QuotaBadge = quotaBadge
	} else if perf.QuotaBadge == "" {
		if q := s.resolveHUDQuotaBadge(sess.AccountID, sess.AccountEmail, sess.IsOfficial, modelID); q != "" {
			perf.QuotaBadge = q
		}
	}

	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		SourceKind:     "gateway",
		SourceLabel:    sourceLabel,
		Context:        ctxMetrics,
		Performance:    &perf,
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
	id           string
	ts           int64
	durationMs   int64
	firstTokenMs sql.NullInt64
	tps          sql.NullFloat64
	inTok        sql.NullInt64
	outTok       sql.NullInt64
	cacheRead    sql.NullInt64
	cacheWrite   sql.NullInt64
	reasoning    sql.NullInt64
	modelID      string
	routedAccID  string
	routedEmail  string
	isOfficial   bool
	extraJSON    string
	statusCode   int
	errorSource  string
	errorMsg     string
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
) (*model.ComposerHUDMetrics, bool) {
	if s == nil || s.activityStore == nil || convID == "" {
		return nil, false
	}
	db := s.activityStore.DB()
	if db == nil {
		return nil, false
	}

	rows, err := db.QueryContext(ctx, `
		SELECT id, timestamp, duration_ms, first_token_ms, tokens_per_second,
		       input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, reasoning_tokens,
		       coalesce(model_id, ''), coalesce(routed_account_id, ''), coalesce(routed_account_email, ''),
		       is_official_passthrough, coalesce(extra_metadata_json, ''),
		       status_code, coalesce(error_source, ''), coalesce(error_message, '')
		FROM activity_logs
		WHERE session_id = ?
		  AND is_subagent = 0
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
		return nil, false
	}
	defer rows.Close()

	var list []hudActivityRow
	for rows.Next() {
		var r hudActivityRow
		if scanErr := rows.Scan(
			&r.id, &r.ts, &r.durationMs, &r.firstTokenMs, &r.tps,
			&r.inTok, &r.outTok, &r.cacheRead, &r.cacheWrite, &r.reasoning,
			&r.modelID, &r.routedAccID, &r.routedEmail, &r.isOfficial, &r.extraJSON,
			&r.statusCode, &r.errorSource, &r.errorMsg,
		); scanErr != nil {
			continue
		}
		list = append(list, r)
	}
	if len(list) == 0 {
		return nil, false
	}

	latest := list[0]
	status := "ok"
	errorHint := ""
	if !latest.isSuccess() {
		status = classifyHUDGatewayError(latest.statusCode, latest.errorSource, latest.errorMsg)
		errorHint = truncateHUDErrorText(latest.errorMsg)
		if errorHint == "" && latest.statusCode == http.StatusTooManyRequests {
			errorHint = "请求触发限流 (429)"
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

	var lastPositiveTPS *float64
	for i := range list {
		if list[i].isSuccess() && list[i].tps.Valid && list[i].tps.Float64 > 0 {
			v := list[i].tps.Float64
			lastPositiveTPS = &v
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
	if anchor.firstTokenMs.Valid {
		v := anchor.firstTokenMs.Int64
		ttftPtr = &v
	}
	var tpsPtr *float64
	tpsFallbackUsed := false
	if anchor.tps.Valid && anchor.tps.Float64 > 0 {
		v := anchor.tps.Float64
		tpsPtr = &v
	} else if lastPositiveTPS != nil {
		v := *lastPositiveTPS
		tpsPtr = &v
		tpsFallbackUsed = true
	}

	costUSD := s.estimateHUDActivityCost(anchor.modelID, anchor.isOfficial, anchor.extraJSON, inVal, outVal, crVal, cwVal, reasVal)
	sessionCostUSD, sessionTotalTokens := s.queryConversationSessionTotals(ctx, db, convID)
	if sessionCostUSD == 0 && costUSD > 0 {
		sessionCostUSD = costUSD
	}
	if sessionTotalTokens == 0 {
		sessionTotalTokens = int64(inVal) + int64(outVal) + int64(crVal) + int64(cwVal)
	}
	quotaBadge := s.resolveHUDQuotaBadge(anchor.routedAccID, anchor.routedEmail, anchor.isOfficial, anchor.modelID)

	perf := &model.ComposerHUDPerfMetrics{
		FirstTokenMs:       ttftPtr,
		TokensPerSecond:    tpsPtr,
		TpsFallbackUsed:    tpsFallbackUsed,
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

	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		SourceKind:     "gateway",
		SourceLabel:    "网关实时",
		Context:        ctxMetrics,
		Performance:    perf,
		OptimizeStyle:  style,
	}, hasUsage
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
	for i := range snap.Turns {
		t := &snap.Turns[i]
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
		SourceLabel:          "宿主 RPC",
		StepsCount:           snap.StepCount,
		ModelID:              snap.LatestModelID,
	}

	var perf *model.ComposerHUDPerfMetrics
	if len(snap.Turns) > 0 || snap.Status != "" {
		perf = &model.ComposerHUDPerfMetrics{
			FirstTokenMs:       snap.LatestFirstTokenMs,
			TokensPerSecond:    snap.LatestTPS,
			TpsFallbackUsed:    snap.TpsFallbackUsed,
			DurationMs:         snap.LatestDurationMs,
			InputTokens:        positiveInt64Ptr(snap.LatestInputTokens),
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
			SourceLabel:        "宿主 RPC",
		}
	}

	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		SourceKind:     "rpc",
		SourceLabel:    "宿主 RPC",
		Context:        ctxMetrics,
		Performance:    perf,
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
	for i := range detail.Rows {
		r := detail.Rows[i]
		if r.TotalTokens > 0 || r.ModelID != "" {
			latestRow = r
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
		SourceLabel:          "物理库",
		StepsCount:           stepsCount,
		ModelID:              modelID,
	}

	var perf *model.ComposerHUDPerfMetrics
	if len(detail.Rows) > 0 {
		perf = &model.ComposerHUDPerfMetrics{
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
			SourceLabel:        "物理库",
		}
	}

	return &model.ComposerHUDMetrics{
		ConversationID: convID,
		SourceKind:     "session_db",
		SourceLabel:    "物理库",
		Context:        ctxMetrics,
		Performance:    perf,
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

func (s *StudioService) queryConversationSessionTotals(ctx context.Context, db *sql.DB, conversationID string) (float64, int64) {
	rows, err := db.QueryContext(ctx, `
		SELECT coalesce(model_id, ''), is_official_passthrough, coalesce(extra_metadata_json, ''),
		       coalesce(input_tokens, 0), coalesce(output_tokens, 0),
		       coalesce(cache_read_tokens, 0), coalesce(cache_write_tokens, 0), coalesce(reasoning_tokens, 0)
		FROM activity_logs
		WHERE `+hudCompletedSuccessWhere+`
		  AND (session_id = ? OR json_extract(extra_metadata_json, '$.parent_session_id') = ?)
	`, conversationID, conversationID)
	if err != nil {
		return 0, 0
	}
	defer rows.Close()

	totalCost := 0.0
	var totalTokens int64
	for rows.Next() {
		var (
			modelID, extraJSON                         string
			isOfficial                                 bool
			inTok, outTok, cacheRead, cacheWrite, reas int
		)
		if err := rows.Scan(&modelID, &isOfficial, &extraJSON, &inTok, &outTok, &cacheRead, &cacheWrite, &reas); err != nil {
			continue
		}
		totalCost += s.estimateHUDActivityCost(modelID, isOfficial, extraJSON, inTok, outTok, cacheRead, cacheWrite, reas)
		totalTokens += int64(inTok) + int64(outTok) + int64(cacheRead) + int64(cacheWrite)
	}
	return totalCost, totalTokens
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
	if statusCode == http.StatusTooManyRequests {
		return "rate_limited"
	}
	combined := strings.ToLower(errorSource + " " + errorMsg)
	if strings.Contains(combined, "429") ||
		strings.Contains(combined, "rate_limit") ||
		strings.Contains(combined, "rate limit") ||
		strings.Contains(combined, "resource_exhausted") ||
		strings.Contains(combined, "quota") {
		return "rate_limited"
	}
	return "error"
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

func isGeminiOptimizeCandidate(modelID string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(modelID)), "gemini")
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
