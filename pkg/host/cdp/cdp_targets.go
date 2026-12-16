package cdp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"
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
	if _, already := s.attachedTargets[info.TargetID]; already {
		s.targetsMu.Unlock()
		return nil
	}
	// 区分前后两次主动 attach：owner 已经脱离时，迟到的旧回包不能占用下一轮 rediscovery 的位置。
	reservation := fmt.Sprintf("pending:%d", s.nextID.Add(1))
	s.attachedTargets[info.TargetID] = reservation
	s.targetsMu.Unlock()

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
		if s.attachedTargets[info.TargetID] != reservation { // 事件或后续发现已接管。
			s.targetsMu.Unlock()
			return nil
		}
		delete(s.attachedTargets, info.TargetID)
		s.targetsMu.Unlock()
		err = fmt.Errorf("%s/%s: Target.attachToTarget: %w", s.hostType, info.TargetID, err)
		s.setDiscoveryError(err)
		return err
	}
	s.registerTargetOnSession("", attachResp.SessionID, info, reservation)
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
			s.registerTargetOnSession(msg.SessionID, params.SessionID, params.TargetInfo, "")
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
	case "Runtime.executionContextCreated", "Runtime.executionContextDestroyed", "Runtime.executionContextsCleared", "Runtime.bindingCalled":
		s.dispatchRuntimeEvent(msg)
	}
}

func (s *cdpHostSession) dispatchRuntimeEvent(msg cdpWireMessage) {
	switch msg.Method {
	case "Runtime.executionContextCreated":
		if msg.SessionID == "" {
			return
		}
		var params struct {
			Context struct {
				ID       int64  `json:"id"`
				UniqueID string `json:"uniqueId"`
				Origin   string `json:"origin"`
				AuxData  *struct {
					FrameID   string `json:"frameId"`
					IsDefault bool   `json:"isDefault"`
				} `json:"auxData"`
			} `json:"context"`
		}
		if json.Unmarshal(msg.Params, &params) == nil && params.Context.ID > 0 {
			c := params.Context
			var frameID string
			if c.AuxData != nil && c.AuxData.IsDefault && c.UniqueID != "" {
				frameID = c.AuxData.FrameID
			}
			s.handleExecutionContextCreated(msg.SessionID, frameID, cdpDefaultContext{c.ID, c.UniqueID, c.Origin})
		}

	case "Runtime.executionContextDestroyed", "Runtime.executionContextsCleared":
		var p struct {
			ID       int64  `json:"executionContextId"`
			UniqueID string `json:"executionContextUniqueId"`
		}
		clearAll := msg.Method == "Runtime.executionContextsCleared"
		if !clearAll && json.Unmarshal(msg.Params, &p) != nil {
			return
		}
		s.targetsMu.Lock()
		if t := s.targetsBySess[msg.SessionID]; t != nil {
			for frameID, c := range t.contexts {
				if clearAll || (c.id == p.ID && (p.UniqueID == "" || c.uniqueID == p.UniqueID)) {
					delete(t.contexts, frameID)
					if frameID == t.rootFrameID {
						t.revokeWorldLocked()
					}
				}
			}
		}
		s.targetsMu.Unlock()

	case "Runtime.bindingCalled":
		if msg.SessionID == "" {
			return
		}
		var params struct {
			Name               string `json:"name"`
			Payload            string `json:"payload"`
			ExecutionContextID int64  `json:"executionContextId"`
		}
		if json.Unmarshal(msg.Params, &params) == nil && params.Name == "__studioBridge" {
			s.handleBridgeCall(msg.SessionID, params.ExecutionContextID, params.Payload)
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

func (s *cdpHostSession) registerTargetOnSession(parentSessionID, sessionID string, info cdpTargetInfo, reservation string) {
	if sessionID == "" {
		return
	}
	if !isCDPDocumentTarget(info.Type, info.URL) {
		s.detachDuplicateSession(parentSessionID, sessionID)
		return
	}

	s.targetsMu.Lock()
	if s.stopping.Load() || !s.isAlive() {
		s.targetsMu.Unlock()
		return
	}
	// 主动 attach 的响应和 attachedToTarget 事件可以报告同一 session，不能 detach owner。
	if s.targetsBySess[sessionID] != nil {
		s.targetsMu.Unlock()
		return
	}
	current := s.attachedTargets[info.TargetID]
	owner := s.targetsBySess[current]
	if (owner != nil && owner.targetID == info.TargetID) || (reservation != "" && current != reservation) {
		s.targetsMu.Unlock()
		s.detachDuplicateSession(parentSessionID, sessionID)
		return
	}
	tCtx, tCancel := context.WithCancel(s.ctx)
	target := &cdpAttachedTarget{
		sessionID: sessionID,
		targetID:  info.TargetID,

		ctx:    tCtx,
		cancel: tCancel,
	}
	s.targetsBySess[sessionID] = target
	if info.TargetID != "" {
		s.attachedTargets[info.TargetID] = sessionID
	}
	s.targetsMu.Unlock()

	s.spawnWorker(func() {
		s.processTarget(target)
	})
}

// detach 必须发给创建重复 session 的父 session（浏览器根为 ""），而不是发给子 session 自身。
func (s *cdpHostSession) detachDuplicateSession(parentSessionID, sessionID string) {
	s.spawnWorker(func() {
		ctx, cancel := context.WithTimeout(s.ctx, 2*time.Second)
		defer cancel()
		// 事件和回包也可能分别报告同一个副本；已经脱离不影响 owner 或发现状态。
		_ = s.call(ctx, parentSessionID, "Target.detachFromTarget", map[string]string{"sessionId": sessionID}, nil)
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

	if !target.injected.Load() || target.lastError.Load() != nil {
		s.injectHUDLocked(ctx, target)
	}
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

func (s *cdpHostSession) handleTargetInfoChanged(info cdpTargetInfo) {
	if !isCDPDocumentTarget(info.Type, info.URL) {
		return
	}
	s.targetsMu.Lock()
	var target *cdpAttachedTarget
	for _, t := range s.targetsBySess {
		if t.targetID == info.TargetID {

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

	if target.injected.Load() && target.lastError.Load() == nil {
		return
	}
	s.targetsMu.Lock()
	if target.refreshPending {
		s.targetsMu.Unlock()
		return
	}
	target.refreshPending = true
	s.targetsMu.Unlock()

	s.spawnWorker(func() {
		target.injectMu.Lock()
		defer target.injectMu.Unlock()
		s.targetsMu.Lock()
		target.refreshPending = false
		s.targetsMu.Unlock()
		s.processTargetLocked(target.ctx, target)
	})
}

func (s *cdpHostSession) handleExecutionContextCreated(sessionID, frameID string, c cdpDefaultContext) {
	s.targetsMu.Lock()
	t := s.targetsBySess[sessionID]
	if t == nil || t.ctx.Err() != nil {
		s.targetsMu.Unlock()
		return
	}
	// bindingCalled 只有数值 ID；即使新世界不是默认世界，也不能把复用的 ID 留给旧授权。
	for f, previous := range t.contexts {
		if previous.id == c.id && (f != frameID || previous != c) {
			delete(t.contexts, f)
			if f == t.rootFrameID {
				t.revokeWorldLocked()
			}
		}
	}
	if frameID == "" || t.contexts[frameID] == c {
		s.targetsMu.Unlock()
		return
	}
	if t.contexts == nil {
		t.contexts = make(map[string]cdpDefaultContext)
	}
	t.contexts[frameID] = c
	if t.rootFrameID == frameID {
		t.revokeWorldLocked()
	}
	if t.refreshPending {
		s.targetsMu.Unlock()
		return
	}
	t.refreshPending = true
	s.targetsMu.Unlock()
	s.spawnWorker(func() {
		t.injectMu.Lock()
		defer t.injectMu.Unlock()
		s.targetsMu.Lock()
		t.refreshPending = false
		s.targetsMu.Unlock()
		s.injectHUDLocked(t.ctx, t)
	})
}

func (s *cdpHostSession) removeTargetBySession(sessionID string) {
	s.targetsMu.Lock()
	t := s.targetsBySess[sessionID]
	if t != nil {
		delete(s.targetsBySess, sessionID)
		delete(s.attachedTargets, t.targetID)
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

func (s *cdpHostSession) hasActiveInjectedTargets() bool {
	s.targetsMu.Lock()
	defer s.targetsMu.Unlock()
	for _, t := range s.targetsBySess {
		if t.injected.Load() && t.ctx.Err() == nil {
			return true
		}
	}
	return false
}
