package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/cdp"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const (
	hudAutoInjectStartupDelay = 1500 * time.Millisecond
	hudAutoInjectInterval     = 5 * time.Second
	hudBridgeActionGetMetrics = "get_metrics"
	hudBridgeActionOptimize   = "optimize_prompt"
)

// GetHostCDPStatus 探测并返回 App / IDE / VS Code 三端宿主的 CDP 调试与注入状态。
func (s *StudioService) GetHostCDPStatus() ([]model.HostCDPStatus, error) {
	if s.cdpManager == nil {
		return []model.HostCDPStatus{}, errors.New("CDP 管理器未初始化")
	}
	syncHostCustomPaths(s)
	syncCDPCustomPaths(s.cdpManager, s.configStore)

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
	syncHostCustomPaths(s)
	syncCDPCustomPaths(s.cdpManager, s.configStore)

	if err := s.cdpManager.EnableHostDebug(ht); err != nil {
		return err
	}
	emitCDPStatusChanged(s, s.operationContext())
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
	syncHostCustomPaths(s)
	syncCDPCustomPaths(s.cdpManager, s.configStore)

	ctx, cancel := context.WithTimeout(s.operationContext(), 15*time.Second)
	defer cancel()

	if err := s.cdpManager.StartInjection(ctx, target); err != nil {
		emitCDPStatusChanged(s, ctx)
		return err
	}
	emitCDPStatusChanged(s, ctx)
	s.hud.enqueuePush(s.cdpManager, "")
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
	emitCDPStatusChanged(s, s.operationContext())
	return nil
}

// GetComposerConfig 返回标准化后的宿主 Composer HUD 与提示词优化配置。
func (s *StudioService) GetComposerConfig() (model.ComposerHUDConfig, error) {
	if s.configStore == nil {
		return model.NormalizeComposerHUDConfig(model.ComposerHUDConfig{}), nil
	}
	return model.NormalizeComposerHUDConfig(s.configStore.GetComposerConfig()), nil
}

// SaveComposerConfig 校验、持久化并广播宿主 Composer HUD 配置。
func (s *StudioService) SaveComposerConfig(cfg model.ComposerHUDConfig) error {
	if s.configStore == nil {
		return errors.New("配置存储未初始化")
	}
	normalized := model.NormalizeComposerHUDConfig(cfg)
	current := s.configStore.Get()
	// 只校验新选择；旧型号下架不能阻止用户单独关闭 HUD。
	if normalized.OptimizeModel != "" && normalized.OptimizeModel != current.ComposerHUD.OptimizeModel {
		if _, err := selectedOptimizeOption(s, current, normalized.OptimizeModel); err != nil {
			return err
		}
	}
	if _, err := s.updateConfig(func(draft *model.AppConfig) error {
		draft.ComposerHUD = normalized
		return nil
	}); err != nil {
		return err
	}
	s.hud.enqueuePush(s.cdpManager, "")
	return nil
}

func syncCDPCustomPaths(cdpManager *cdp.CDPManager, configStore *store.ConfigStore) {
	if cdpManager == nil || configStore == nil {
		return
	}
	cdpManager.SetCustomPaths(configStore.Get().CustomHostPaths)
}

func startCDPAutoInject(s *StudioService, ctx context.Context) {
	if s == nil || s.cdpManager == nil || s.configStore == nil {
		return
	}
	s.hud.ensureChannels()
	wakeCh := s.hud.autoWakeCh
	s.lifecycle.goTracked(func() {
		startupPending := true
		var timer *time.Timer
		stopTimer := func() {
			if timer == nil {
				return
			}
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer = nil
		}
		defer stopTimer()

		for {
			autoEnabled := model.NormalizeComposerHUDConfig(s.configStore.GetComposerConfig()).AutoInject
			var timerCh <-chan time.Time
			if autoEnabled {
				delay := hudAutoInjectInterval
				if startupPending {
					delay = hudAutoInjectStartupDelay
				}
				if timer == nil {
					timer = time.NewTimer(delay)
				} else {
					if !timer.Stop() {
						select {
						case <-timer.C:
						default:
						}
					}
					timer.Reset(delay)
				}
				timerCh = timer.C
			} else {
				stopTimer()
			}
			startupPending = false

			select {
			case <-ctx.Done():
				return
			case <-wakeCh:
			case <-timerCh:
			}
			if ctx.Err() != nil {
				return
			}
			if !model.NormalizeComposerHUDConfig(s.configStore.GetComposerConfig()).AutoInject {
				continue
			}
			syncHostCustomPaths(s)
			syncCDPCustomPaths(s.cdpManager, s.configStore)
			injectCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
			started, statuses, err := s.cdpManager.ReconcileAutoInjectionWithStatus(injectCtx)
			cancel()
			if err != nil && len(statuses) == 0 {
				emitCDPStatusChanged(s, ctx)
			} else if len(statuses) > 0 {
				s.hud.publishCDPStatuses(statuses, false, s.desktopHostBridge(), s.eventBus)
			}
			if started {
				s.hud.enqueuePush(s.cdpManager, "")
			}
		}
	})
}

func emitCDPStatusChanged(s *StudioService, ctx context.Context) {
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
	s.hud.publishCDPStatuses(statuses, true, s.desktopHostBridge(), s.eventBus)
}

func (h *composerHUDCoordinator) publishCDPStatuses(statuses []model.HostCDPStatus, force bool, bridge DesktopHostBridge, eventBus *EventBus) bool {
	if h == nil || eventBus == nil {
		return false
	}
	cloned := slices.Clone(statuses)
	h.statusMu.Lock()
	unchanged := !force && h.hasStatuses && slices.Equal(h.lastStatuses, cloned)
	if !unchanged {
		h.lastStatuses = cloned
		h.hasStatuses = true
	}
	h.statusMu.Unlock()
	if unchanged {
		return false
	}
	if hook := bridge.SyncSessionBroadcaster; hook != nil {
		hook()
	}
	eventBus.EmitHostCDPStatusChanged(statuses)
	return true
}

func handleCDPBridgeRequest(
	s *StudioService,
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
		DOMModelLabel       string `json:"domModelLabel"`
		DOMModelLabelAlt    string `json:"dom_model_label"`
		Text                string `json:"text"`
		Style               string `json:"style"`
		ModelID             string `json:"modelId"`
		ModelIDAlt          string `json:"model_id"`
	}
	if err := json.Unmarshal([]byte(payloadJSON), &req); err != nil {
		return "", fmt.Errorf("解析 Bridge 请求失败: %w", err)
	}
	rawConvID := model.FirstNonEmptyTrimmed(req.ConversationID, req.ConversationIDAlt)
	domCtxWin := model.FirstNonEmptyTrimmed(req.DOMContextWindow, req.DOMContextWindowAlt)
	domModelLabel := model.FirstNonEmptyTrimmed(req.DOMModelLabel, req.DOMModelLabelAlt)
	modelID := model.FirstNonEmptyTrimmed(req.ModelID, req.ModelIDAlt)

	var cfgStore *store.ConfigStore
	if s != nil {
		cfgStore = s.configStore
	}

	switch strings.TrimSpace(req.Action) {
	case hudBridgeActionGetMetrics:
		convID, ok := normalizeHUDConversationID(rawConvID)
		if !ok {
			return "", hudLocalizedError(cfgStore, "会话 ID 格式非法", "Invalid conversation ID")
		}
		metrics := buildComposerHUDMetrics(s, ctx, hostType, convID, domCtxWin, domModelLabel)
		raw, err := json.Marshal(metrics)
		if err != nil {
			return "", fmt.Errorf("序列化 HUD 指标失败: %w", err)
		}
		return string(raw), nil

	case hudBridgeActionOptimize:
		ctx = context.WithValue(ctx, promptOptimizeHostKey{}, hostType)
		out, err := optimizePromptWithEndpoint(s, ctx, model.PromptOptimizeRequest{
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
		return "", hudLocalizedError(
			cfgStore,
			fmt.Sprintf("不支持的 Bridge 操作 %q", req.Action),
			fmt.Sprintf("Unsupported bridge action %q", req.Action),
		)
	}
}

func currentHUDLanguage(configStore *store.ConfigStore) string {
	if configStore == nil {
		return "zh-CN"
	}
	if snap := configStore.ReadOnlySnapshot(); snap != nil {
		return model.NormalizeHUDLanguage(snap.Language)
	}
	return "zh-CN"
}

func hudLocalizedError(configStore *store.ConfigStore, zh, en string) error {
	if model.IsEnglishLanguage(currentHUDLanguage(configStore)) {
		return errors.New(en)
	}
	return errors.New(zh)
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
	if trimmed == "" || isHUDPlaceholderConversationID(trimmed) {
		return "", true
	}
	if !session.IsValidSessionID(trimmed) {
		return "", false
	}
	return trimmed, true
}

func childHUDConversationID(rawID, parentID string) (string, bool) {
	cid := strings.TrimSpace(rawID)
	if parent, child, found := strings.Cut(cid, "::"); found && parent == parentID {
		cid = strings.TrimSpace(child)
	}
	norm, ok := normalizeHUDConversationID(cid)
	if !ok || norm == "" || norm == parentID {
		return "", false
	}
	return norm, true
}

func isHUDPlaceholderConversationID(id string) bool {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "", "conversation", "new", "new-chat", "new_chat", "default", "placeholder", "null", "undefined":
		return true
	default:
		return false
	}
}
