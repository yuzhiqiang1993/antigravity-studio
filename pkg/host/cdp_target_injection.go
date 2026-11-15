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
)

func (s *cdpHostSession) discoverAndAttachExisting(ctx context.Context) error {
	var resp struct {
		TargetInfos []cdpTargetInfo `json:"targetInfos"`
	}
	if err := s.call(ctx, "", "Target.getTargets", map[string]any{}, &resp); err != nil {
		return fmt.Errorf("获取现有 CDP Targets 失败: %w", err)
	}
	for _, info := range resp.TargetInfos {
		if !isCDPDocumentTarget(info.Type, info.URL) {
			continue
		}
		s.ensureTargetAttached(ctx, info)
	}
	return nil
}

func (s *cdpHostSession) ensureTargetAttached(ctx context.Context, info cdpTargetInfo) {
	if info.TargetID == "" || !isCDPDocumentTarget(info.Type, info.URL) {
		return
	}

	s.targetsMu.Lock()
	already := s.attachedTargets[info.TargetID]
	if !already {
		s.attachedTargets[info.TargetID] = true
	}
	s.targetsMu.Unlock()
	if already {
		return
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
	if err != nil {
		s.targetsMu.Lock()
		delete(s.attachedTargets, info.TargetID)
		s.targetsMu.Unlock()
		return
	}
	if attachResp.SessionID != "" {
		s.registerAndProcessTarget(attachResp.SessionID, info)
	}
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

func (s *cdpHostSession) processTarget(target *cdpAttachedTarget) {
	target.injectMu.Lock()
	defer target.injectMu.Unlock()

	if target.ctx.Err() != nil {
		return
	}

	// 1. 穿透嵌套容器（例如 VS Code Workbench -> vscode-webview:// -> jetski-frame iframe）
	if !target.autoAtSet {
		target.autoAtSet = true
		autoCtx, cancel := context.WithTimeout(target.ctx, 2*time.Second)
		_ = s.call(autoCtx, target.sessionID, "Target.setAutoAttach", map[string]any{
			"autoAttach":             true,
			"waitForDebuggerOnStart": false,
			"flatten":                true,
		}, nil)
		cancel()
	}

	if target.ctx.Err() != nil {
		return
	}

	// 2. 判断是否匹配注入规则：URL 匹配 ^https?://127\.0\.0\.1:\d+/ 或 DOM 包含三端兼容的 Composer Footer
	if !target.matched.Load() {
		s.targetsMu.Lock()
		currentURL := target.url
		s.targetsMu.Unlock()
		if cdpJetskiURLRegex.MatchString(currentURL) {
			target.matched.Store(true)
		} else if !isIgnorableProbeURL(currentURL) && s.probeTargetHasComposerFooter(target) {
			target.matched.Store(true)
		}
	}

	if !target.matched.Load() || target.injected.Load() {
		return
	}

	s.injectHUDLocked(target)
}

func (s *cdpHostSession) probeTargetHasComposerFooter(target *cdpAttachedTarget) bool {
	probeCtx, cancel := context.WithTimeout(target.ctx, 2*time.Second)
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
		return false
	}
	matched, _ := evalResp.Result.Value.(bool)
	return matched
}

func (s *cdpHostSession) injectHUDLocked(target *cdpAttachedTarget) {
	if target.ctx.Err() != nil {
		return
	}

	if !target.runtimeOn {
		rtCtx, cancel := context.WithTimeout(target.ctx, 3*time.Second)
		err := s.call(rtCtx, target.sessionID, "Runtime.enable", map[string]any{}, nil)
		cancel()
		if err == nil {
			target.runtimeOn = true
		}
	}

	bindCtx, cancelBind := context.WithTimeout(target.ctx, 3*time.Second)
	err := s.call(bindCtx, target.sessionID, "Runtime.addBinding", map[string]any{
		"name": "__studioBridge",
	}, nil)
	cancelBind()
	if err != nil {
		log.Printf("[CDP] 注册 __studioBridge 失败 (%s/%s): %v", s.hostType, target.targetID, err)
		return
	}

	evalCtx, cancelEval := context.WithTimeout(target.ctx, 4*time.Second)
	var evalResp struct {
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	err = s.call(evalCtx, target.sessionID, "Runtime.evaluate", map[string]any{
		"expression":    s.manager.hudScript,
		"returnByValue": true,
		"awaitPromise":  false,
	}, &evalResp)
	cancelEval()
	if err != nil {
		log.Printf("[CDP] 注入 Composer HUD 脚本失败 (%s/%s): %v", s.hostType, target.targetID, err)
		return
	}
	if evalResp.ExceptionDetails != nil {
		log.Printf("[CDP] 执行 Composer HUD 脚本异常 (%s/%s): %s", s.hostType, target.targetID, evalResp.ExceptionDetails.Text)
		return
	}

	target.injected.Store(true)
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

		if !target.matched.Load() || target.ctx.Err() != nil {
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
		s.injectHUDLocked(target)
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
			resJSON = encodeBridgeErrorJSON(errors.New("Studio Bridge 处理器未就绪"))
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
		if unmountDOM && s.isAlive() {
			s.unmountAllInjected()
		}
		s.deactivate()
		s.failAllPending(errors.New("CDP 注入已停止"))
		s.clearAllTargets()
		_ = s.ws.Close()
		s.wg.Wait()
	})
}

func (s *cdpHostSession) unmountAllInjected() {
	targets := s.activeInjectedTargets()
	if len(targets) == 0 {
		return
	}

	var unmountWG sync.WaitGroup
	for _, target := range targets {
		t := target
		unmountWG.Add(1)
		go func() {
			defer unmountWG.Done()
			ctx, cancel := context.WithTimeout(s.ctx, 1200*time.Millisecond)
			defer cancel()
			_ = s.evalJS(ctx, t.sessionID, "typeof window.__studioHudUnmount === 'function' && window.__studioHudUnmount()")
		}()
	}
	unmountWG.Wait()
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
