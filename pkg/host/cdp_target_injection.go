package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func (s *cdpHostSession) discoverAndAttachExisting(ctx context.Context) error {
	var resp struct {
		TargetInfos []cdpTargetInfo `json:"targetInfos"`
	}
	if err := s.call(ctx, "", "Target.getTargets", map[string]any{}, &resp); err != nil {
		err = fmt.Errorf("获取现有 CDP Targets 失败: %w", err)
		s.setDiscoveryError(err)
		return err
	}
	var errs []error
	for _, info := range resp.TargetInfos {
		if !isCDPDocumentTarget(info.Type, info.URL) {
			continue
		}
		if err := s.ensureTargetAttached(ctx, info); err != nil {
			errs = append(errs, err)
		}
	}
	// 单个 target 附着失败不能拆掉已工作的会话；保留错误并在下一轮重新发现。
	s.setDiscoveryError(errors.Join(errs...))
	return nil
}

func (s *cdpHostSession) setDiscoveryError(err error) {
	if err == nil {
		s.discoveryError.Store(nil)
		return
	}
	msg := err.Error()
	s.discoveryError.Store(&msg)
}

func (s *cdpHostSession) ensureTargetAttached(ctx context.Context, info cdpTargetInfo) error {
	if info.TargetID == "" || !isCDPDocumentTarget(info.Type, info.URL) {
		return nil
	}

	s.targetsMu.Lock()
	already := s.attachedTargets[info.TargetID]
	if !already {
		s.attachedTargets[info.TargetID] = true
	}
	s.targetsMu.Unlock()
	if already {
		return nil
	}

	var attachResp struct {
		SessionID string `json:"sessionId"`
	}
	callCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	err := s.call(callCtx, "", "Target.attachToTarget", map[string]any{
		"targetId": info.TargetID,
		"flatten":  true,
	}, &attachResp)
	if err == nil && attachResp.SessionID == "" {
		err = errors.New("未返回 sessionId")
	}
	if err != nil {
		s.targetsMu.Lock()
		delete(s.attachedTargets, info.TargetID)
		s.targetsMu.Unlock()
		err = fmt.Errorf("%s/%s: Target.attachToTarget: %w", s.hostType, info.TargetID, err)
		s.setDiscoveryError(err)
		return err
	}
	s.registerAndProcessTarget(attachResp.SessionID, info)
	return nil
}

// dispatchEvent 在读循环内非阻塞分派 CDP 事件，绝不在 readLoop 中同步发送 CDP 命令以避免死锁。
func (s *cdpHostSession) dispatchEvent(msg cdpWireMessage) {
	switch msg.Method {
	case "Target.attachedToTarget":
		var params struct {
			SessionID  string        `json:"sessionId"`
			TargetInfo cdpTargetInfo `json:"targetInfo"`
		}
		if json.Unmarshal(msg.Params, &params) == nil && params.SessionID != "" {
			s.registerAndProcessTarget(params.SessionID, params.TargetInfo)
		}

	case "Target.detachedFromTarget":
		var params struct {
			SessionID string `json:"sessionId"`
		}
		if json.Unmarshal(msg.Params, &params) == nil && params.SessionID != "" {
			s.removeTargetBySession(params.SessionID)
		}

	case "Target.targetDestroyed":
		var params struct {
			TargetID string `json:"targetId"`
		}
		if json.Unmarshal(msg.Params, &params) == nil && params.TargetID != "" {
			s.removeTargetByID(params.TargetID)
		}

	case "Target.targetCreated":
		var params struct {
			TargetInfo cdpTargetInfo `json:"targetInfo"`
		}
		if json.Unmarshal(msg.Params, &params) == nil && isCDPDocumentTarget(params.TargetInfo.Type, params.TargetInfo.URL) {
			info := params.TargetInfo
			s.spawnWorker(func() {
				callCtx, cancel := context.WithTimeout(s.ctx, 4*time.Second)
				defer cancel()
				s.ensureTargetAttached(callCtx, info)
			})
		}

	case "Target.targetInfoChanged":
		var params struct {
			TargetInfo cdpTargetInfo `json:"targetInfo"`
		}
		if json.Unmarshal(msg.Params, &params) == nil {
			s.handleTargetInfoChanged(params.TargetInfo)
		}

	case "Runtime.executionContextCreated":
		if msg.SessionID == "" {
			return
		}
		var params struct {
			Context struct {
				ID      int64 `json:"id"`
				AuxData *struct {
					IsDefault bool `json:"isDefault"`
				} `json:"auxData"`
			} `json:"context"`
		}
		if json.Unmarshal(msg.Params, &params) == nil && params.Context.ID != 0 {
			isDefault := params.Context.AuxData == nil || params.Context.AuxData.IsDefault
			if isDefault {
				s.handleExecutionContextCreated(msg.SessionID, params.Context.ID)
			}
		}

	case "Runtime.bindingCalled":
		if msg.SessionID == "" {
			return
		}
		var params struct {
			Name    string `json:"name"`
			Payload string `json:"payload"`
		}
		if json.Unmarshal(msg.Params, &params) == nil && params.Name == "__studioBridge" {
			s.handleBridgeCall(msg.SessionID, params.Payload)
		}
	}
}

func (s *cdpHostSession) spawnWorker(fn func()) {
	if !s.tryEnterWG() {
		return
	}
	go func() {
		defer s.wg.Done()
		if s.ctx.Err() != nil {
			return
		}
		fn()
	}()
}

func (s *cdpHostSession) registerAndProcessTarget(sessionID string, info cdpTargetInfo) {
	if !isCDPDocumentTarget(info.Type, info.URL) {
		return
	}

	s.targetsMu.Lock()
	if s.stopping.Load() || !s.isAlive() {
		s.targetsMu.Unlock()
		return
	}
	if _, exists := s.targetsBySess[sessionID]; exists {
		s.targetsMu.Unlock()
		return
	}
	tCtx, tCancel := context.WithCancel(s.ctx)
	target := &cdpAttachedTarget{
		sessionID:  sessionID,
		targetID:   info.TargetID,
		targetType: info.Type,
		url:        info.URL,
		ctx:        tCtx,
		cancel:     tCancel,
	}
	s.targetsBySess[sessionID] = target
	if info.TargetID != "" {
		s.attachedTargets[info.TargetID] = true
	}
	s.targetsMu.Unlock()

	s.spawnWorker(func() {
		s.processTarget(target)
	})
}

// retryPendingTargets 每轮只尝试一次未完成 target；不排队等待在途注入，也不重注入成功页面。
func (s *cdpHostSession) retryPendingTargets(ctx context.Context) {
	s.targetsMu.Lock()
	targets := make([]*cdpAttachedTarget, 0, len(s.targetsBySess))
	for _, target := range s.targetsBySess {
		if !target.injected.Load() || target.lastError.Load() != nil {
			targets = append(targets, target)
		}
	}
	s.targetsMu.Unlock()
	for _, target := range targets {
		if ctx.Err() != nil || s.stopping.Load() {
			return
		}
		if !target.injectMu.TryLock() {
			continue
		}
		retryCtx, cancel := context.WithCancel(ctx)
		stop := context.AfterFunc(target.ctx, cancel)
		s.processTargetLocked(retryCtx, target)
		stop()
		cancel()
		target.injectMu.Unlock()
	}
}

func (s *cdpHostSession) processTarget(target *cdpAttachedTarget) {
	target.injectMu.Lock()
	defer target.injectMu.Unlock()
	s.processTargetLocked(target.ctx, target)
}

func (s *cdpHostSession) processTargetLocked(ctx context.Context, target *cdpAttachedTarget) {
	if target.ctx.Err() != nil || ctx.Err() != nil || s.stopping.Load() {
		return
	}

	// 1. 穿透嵌套容器（例如 VS Code Workbench -> vscode-webview:// -> jetski-frame iframe）
	if !target.autoAtSet {
		autoCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err := s.call(autoCtx, target.sessionID, "Target.setAutoAttach", map[string]any{
			"autoAttach":             true,
			"waitForDebuggerOnStart": false,
			"flatten":                true,
		}, nil)
		cancel()
		if err != nil {
			if isCDPUnsupportedMethodError(err) {
				// 叶子或不支持嵌套附着的目标不再每轮重试，也不将其降级为持久阻断错误。
				target.autoAtSet = true
				log.Printf("[CDP] %s/%s 跳过不支持的 Target.setAutoAttach: %v", s.hostType, target.targetID, err)
			} else {
				// 递归附着是可选能力，暂时性失败不阻断已附着当前页面的 Runtime 注入。
				s.setTargetError(target, fmt.Errorf("Target.setAutoAttach: %w", err))
			}
		} else {
			target.autoAtSet = true
		}
	}

	if target.ctx.Err() != nil || ctx.Err() != nil || s.stopping.Load() {
		return
	}

	if target.injected.Load() {
		if target.autoAtSet {
			target.lastError.Store(nil)
		}
		return
	}

	// 2. 判断是否匹配注入规则：URL 匹配 ^https?://127\.0\.0\.1:\d+/ 或 DOM 包含三端兼容的 Composer Footer
	if !target.matched.Load() {
		s.targetsMu.Lock()
		currentURL := target.url
		s.targetsMu.Unlock()
		if cdpJetskiURLRegex.MatchString(currentURL) {
			target.matched.Store(true)
		} else if !isIgnorableProbeURL(currentURL) && s.probeTargetHasComposerFooter(ctx, target) {
			target.matched.Store(true)
		}
	}

	if !target.matched.Load() || target.injected.Load() {
		return
	}

	s.injectHUDLocked(ctx, target)
}

func (s *cdpHostSession) probeTargetHasComposerFooter(ctx context.Context, target *cdpAttachedTarget) bool {
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	var evalResp struct {
		Result struct {
			Value any `json:"value"`
		} `json:"result"`
	}
	err := s.call(probeCtx, target.sessionID, "Runtime.evaluate", map[string]any{
		"expression":    "typeof document !== 'undefined' && Boolean(document.querySelector('.agy-composer-footer') || document.querySelector('[class~=\"@container/input-footer\"]') || document.querySelector('[data-testid=\"agent-input-box\"]'))",
		"returnByValue": true,
	}, &evalResp)
	if err != nil {
		s.setTargetError(target, fmt.Errorf("探测 Composer DOM: %w", err))
		return false
	}
	if target.autoAtSet {
		target.lastError.Store(nil)
	}
	matched, _ := evalResp.Result.Value.(bool)
	return matched
}

func (s *cdpHostSession) setTargetError(target *cdpAttachedTarget, err error) {
	if target.ctx.Err() != nil || s.stopping.Load() {
		return
	}
	msg := fmt.Sprintf("%s/%s: %v", s.hostType, target.targetID, err)
	previous := target.lastError.Swap(&msg)
	if previous == nil || *previous != msg {
		log.Printf("[CDP] %s", msg)
	}
}

func (s *cdpHostSession) injectHUDLocked(ctx context.Context, target *cdpAttachedTarget) {
	if target.ctx.Err() != nil || ctx.Err() != nil || s.stopping.Load() {
		return
	}

	if !target.runtimeOn {
		rtCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := s.call(rtCtx, target.sessionID, "Runtime.enable", map[string]any{}, nil)
		cancel()
		if err != nil {
			s.setTargetError(target, fmt.Errorf("Runtime.enable: %w", err))
			return
		}
		target.runtimeOn = true
	}

	bindCtx, cancelBind := context.WithTimeout(ctx, 3*time.Second)
	err := s.call(bindCtx, target.sessionID, "Runtime.addBinding", map[string]any{
		"name": "__studioBridge",
	}, nil)
	cancelBind()
	if err != nil {
		s.setTargetError(target, fmt.Errorf("Runtime.addBinding: %w", err))
		return
	}

	evalCtx, cancelEval := context.WithTimeout(ctx, 4*time.Second)
	var evalResp struct {
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	target.injectAttempted = true
	err = s.call(evalCtx, target.sessionID, "Runtime.evaluate", map[string]any{
		"expression":    s.manager.hudInjectionScript(),
		"returnByValue": true,
		"awaitPromise":  false,
	}, &evalResp)
	cancelEval()
	if err != nil {
		s.setTargetError(target, fmt.Errorf("Runtime.evaluate: %w", err))
		return
	}
	if evalResp.ExceptionDetails != nil {
		s.setTargetError(target, fmt.Errorf("Runtime.evaluate 脚本异常: %s", evalResp.ExceptionDetails.Text))
		return
	}

	target.injected.Store(true)
	if target.autoAtSet {
		target.lastError.Store(nil)
	}
}

func (s *cdpHostSession) handleTargetInfoChanged(info cdpTargetInfo) {
	if !isCDPDocumentTarget(info.Type, info.URL) {
		return
	}
	s.targetsMu.Lock()
	var target *cdpAttachedTarget
	for _, t := range s.targetsBySess {
		if t.targetID == info.TargetID {
			t.url = info.URL
			target = t
			break
		}
	}
	s.targetsMu.Unlock()

	if target == nil {
		s.spawnWorker(func() {
			callCtx, cancel := context.WithTimeout(s.ctx, 4*time.Second)
			defer cancel()
			s.ensureTargetAttached(callCtx, info)
		})
		return
	}

	s.spawnWorker(func() {
		s.processTarget(target)
	})
}

func (s *cdpHostSession) handleExecutionContextCreated(sessionID string, contextID int64) {
	s.targetsMu.Lock()
	target := s.targetsBySess[sessionID]
	s.targetsMu.Unlock()
	if target == nil {
		return
	}

	s.spawnWorker(func() {
		target.injectMu.Lock()
		defer target.injectMu.Unlock()

		if !target.matched.Load() || target.ctx.Err() != nil || s.stopping.Load() {
			return
		}
		// 首次启用 Runtime.enable 后，宿主会立即上报初始主上下文 ID；此时若已完成首次注入，只记录 ID 而不重复注入。
		if target.lastContextID == 0 && target.injected.Load() {
			target.lastContextID = contextID
			return
		}
		if target.lastContextID == contextID && target.injected.Load() {
			return
		}
		target.lastContextID = contextID
		target.injected.Store(false)
		s.injectHUDLocked(target.ctx, target)
	})
}

func (s *cdpHostSession) handleBridgeCall(sessionID, payloadJSON string) {
	s.targetsMu.Lock()
	target := s.targetsBySess[sessionID]
	s.targetsMu.Unlock()
	if target == nil {
		return
	}

	var envelope struct {
		ReqID       string `json:"reqId"`
		Action      string `json:"action"`
		TargetReqID string `json:"targetReqId"`
	}
	_ = json.Unmarshal([]byte(payloadJSON), &envelope)

	if strings.TrimSpace(envelope.Action) == "cancel_optimize" {
		_ = s.cancelBridgeCall(strings.TrimSpace(envelope.TargetReqID))
		return
	}

	s.spawnWorker(func() {
		if target.ctx.Err() != nil {
			return
		}
		s.manager.mu.RLock()
		handler := s.manager.bridgeHandler
		s.manager.mu.RUnlock()

		var resJSON string
		if handler == nil {
			if model.IsEnglishLanguage(s.manager.hudLanguage()) {
				resJSON = encodeBridgeErrorJSON(errors.New("Studio Bridge handler is not ready"))
			} else {
				resJSON = encodeBridgeErrorJSON(errors.New("Studio Bridge 处理器未就绪"))
			}
		} else {
			callTimeout := 60 * time.Second
			if strings.TrimSpace(envelope.Action) == "optimize_prompt" {
				callTimeout = 30 * time.Second
			}
			callCtx, cancel := context.WithTimeout(target.ctx, callTimeout)
			s.registerBridgeCancel(envelope.ReqID, cancel)
			res, err := handler(callCtx, s.hostType, target.targetID, payloadJSON)
			// 必须在调用本地 cancel() 清理资源之前判定是否被用户主动取消，否则 cancel() 自身会把 callCtx.Err() 置为 Canceled
			userCancelled := errors.Is(callCtx.Err(), context.Canceled) && target.ctx.Err() == nil
			s.unregisterBridgeCancel(envelope.ReqID)
			cancel()
			if userCancelled {
				return
			}
			if err != nil {
				resJSON = encodeBridgeErrorJSON(err)
			} else if strings.TrimSpace(res) == "" {
				resJSON = "{}"
			} else {
				resJSON = res
			}
		}

		if target.ctx.Err() != nil || envelope.ReqID == "" {
			return
		}

		reqLit, err1 := json.Marshal(envelope.ReqID)
		resLit, err2 := json.Marshal(resJSON)
		if err1 != nil || err2 != nil {
			return
		}
		expr := fmt.Sprintf("typeof window.__studioOnBridgeReply === 'function' && window.__studioOnBridgeReply(%s, %s)", reqLit, resLit)

		replyCtx, cancelReply := context.WithTimeout(target.ctx, 3*time.Second)
		defer cancelReply()
		if err := s.evalJS(replyCtx, target.sessionID, expr); err != nil && target.ctx.Err() == nil {
			log.Printf("[CDP] 回传 __studioOnBridgeReply 失败 (%s/%s): %v", s.hostType, target.targetID, err)
		}
	})
}

func (s *cdpHostSession) removeTargetBySession(sessionID string) {
	s.targetsMu.Lock()
	t := s.targetsBySess[sessionID]
	if t != nil {
		delete(s.targetsBySess, sessionID)
		if t.targetID != "" {
			stillExists := false
			for _, other := range s.targetsBySess {
				if other.targetID == t.targetID {
					stillExists = true
					break
				}
			}
			if !stillExists {
				delete(s.attachedTargets, t.targetID)
			}
		}
	}
	s.targetsMu.Unlock()

	if t != nil {
		t.cancel()
	}
}

func (s *cdpHostSession) removeTargetByID(targetID string) {
	s.targetsMu.Lock()
	var removed []*cdpAttachedTarget
	for sessID, t := range s.targetsBySess {
		if t.targetID == targetID {
			removed = append(removed, t)
			delete(s.targetsBySess, sessID)
		}
	}
	delete(s.attachedTargets, targetID)
	s.targetsMu.Unlock()

	for _, t := range removed {
		t.cancel()
	}
}

func (s *cdpHostSession) activeInjectedTargets() []*cdpAttachedTarget {
	s.targetsMu.Lock()
	defer s.targetsMu.Unlock()
	targets := make([]*cdpAttachedTarget, 0, len(s.targetsBySess))
	for _, t := range s.targetsBySess {
		if t.injected.Load() && t.ctx.Err() == nil {
			targets = append(targets, t)
		}
	}
	return targets
}

func (s *cdpHostSession) evalJS(ctx context.Context, sessionID, expr string) error {
	return s.call(ctx, sessionID, "Runtime.evaluate", map[string]any{
		"expression":    expr,
		"returnByValue": true,
	}, nil)
}

func (s *cdpHostSession) broadcastEval(expr string) {
	for _, target := range s.activeInjectedTargets() {
		t := target
		s.spawnWorker(func() {
			evalCtx, cancel := context.WithTimeout(t.ctx, 2*time.Second)
			defer cancel()
			_ = s.evalJS(evalCtx, t.sessionID, expr)
		})
	}
}

func (s *cdpHostSession) stop(unmountDOM bool) {
	s.stopOnce.Do(func() {
		s.wgMu.Lock()
		s.stopping.Store(true)
		s.wgMu.Unlock()
		s.targetsMu.Lock()
		targets := make([]*cdpAttachedTarget, 0, len(s.targetsBySess))
		for _, target := range s.targetsBySess {
			target.cancel()
			targets = append(targets, target)
		}
		s.targetsMu.Unlock()
		if unmountDOM && s.isAlive() {
			s.unmountPossiblyInjected(targets)
		}
		s.deactivate()
		s.failAllPending(errors.New("CDP 注入已停止"))
		s.clearAllTargets()
		_ = s.ws.Close()
		s.wg.Wait()
	})
}

func (s *cdpHostSession) unmountPossiblyInjected(targets []*cdpAttachedTarget) {
	if len(targets) == 0 {
		return
	}

	var unmountWG sync.WaitGroup
	for _, target := range targets {
		t := target
		unmountWG.Add(1)
		go func() {
			defer unmountWG.Done()
			// 等待在途注入退出，保证卸载命令排在可能已执行、但未收到回包的 evaluate 之后。
			t.injectMu.Lock()
			defer t.injectMu.Unlock()
			if !t.injectAttempted {
				return
			}
			ctx, cancel := context.WithTimeout(s.ctx, 1200*time.Millisecond)
			defer cancel()
			if err := s.evalJS(ctx, t.sessionID, "typeof window.__studioHudUnmount === 'function' && window.__studioHudUnmount()"); err != nil {
				log.Printf("[CDP] 卸载 HUD 失败 (%s/%s): %v", s.hostType, t.targetID, err)
			}
		}()
	}
	unmountWG.Wait()
}

func isCDPUnsupportedMethodError(err error) bool {
	var rpcErr *cdpRPCError
	if !errors.As(err, &rpcErr) {
		return false
	}
	if rpcErr.Code == -32601 {
		return true
	}
	msg := strings.ToLower(rpcErr.Message)
	return strings.Contains(msg, "wasn't found") ||
		strings.Contains(msg, "unsupported") ||
		strings.Contains(msg, "not supported") ||
		strings.Contains(msg, "not implemented") ||
		strings.Contains(msg, "not allowed")
}

func isCDPDocumentTarget(targetType, rawURL string) bool {
	lowerType := strings.ToLower(strings.TrimSpace(targetType))
	switch lowerType {
	case "", "page", "iframe", "webview":
	default:
		return false
	}
	lowerURL := strings.ToLower(strings.TrimSpace(rawURL))
	if strings.HasPrefix(lowerURL, "devtools://") ||
		strings.HasPrefix(lowerURL, "chrome-devtools://") ||
		strings.HasPrefix(lowerURL, "chrome://") {
		return false
	}
	return true
}

func isIgnorableProbeURL(rawURL string) bool {
	lower := strings.ToLower(strings.TrimSpace(rawURL))
	return lower == "" || lower == "about:blank" || strings.HasPrefix(lower, "data:")
}

func encodeBridgeErrorJSON(err error) string {
	b, _ := json.Marshal(map[string]any{
		"ok":    false,
		"error": err.Error(),
	})
	return string(b)
}
