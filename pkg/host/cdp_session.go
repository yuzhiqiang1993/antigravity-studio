package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// -----------------------------------------------------------------------------
// Browser-Level CDP 会话与 Target 附着控制
// -----------------------------------------------------------------------------

type cdpHostSession struct {
	manager  *CDPManager
	hostType model.HostType
	port     int
	ws       *cdpWSConn

	ctx      context.Context
	cancel   context.CancelFunc
	stopOnce sync.Once
	alive    atomic.Bool
	wgMu     sync.Mutex // 保护活跃状态切换与 wg.Add 的并发互斥，避免 WaitGroup.Add 与 Wait 竞态
	wg       sync.WaitGroup

	nextID    atomic.Int64
	pendingMu sync.Mutex
	pending   map[int64]chan cdpRPCResult

	targetsMu       sync.Mutex
	targetsBySess   map[string]*cdpAttachedTarget
	attachedTargets map[string]bool // targetID -> 是否已发出 attach
}

type cdpAttachedTarget struct {
	sessionID     string
	targetID      string
	targetType    string
	url           string
	matched       atomic.Bool
	injected      atomic.Bool
	runtimeOn     bool
	lastContextID int64

	ctx       context.Context
	cancel    context.CancelFunc
	injectMu  sync.Mutex
	autoAtSet bool
}

type cdpRPCRequest struct {
	ID        int64  `json:"id"`
	Method    string `json:"method"`
	Params    any    `json:"params,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
}

type cdpRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *cdpRPCError) Error() string {
	return fmt.Sprintf("CDP 错误 (%d): %s", e.Code, e.Message)
}

type cdpRPCResult struct {
	Result json.RawMessage
	Err    error
}

type cdpWireMessage struct {
	ID        int64           `json:"id,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *cdpRPCError    `json:"error,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
}

type cdpTargetInfo struct {
	TargetID string `json:"targetId"`
	Type     string `json:"type"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Attached bool   `json:"attached"`
}

func newCDPHostSession(manager *CDPManager, parentCtx context.Context, hostType model.HostType, port int, ws *cdpWSConn) *cdpHostSession {
	ctx, cancel := context.WithCancel(parentCtx)
	s := &cdpHostSession{
		manager:         manager,
		hostType:        hostType,
		port:            port,
		ws:              ws,
		ctx:             ctx,
		cancel:          cancel,
		pending:         make(map[int64]chan cdpRPCResult),
		targetsBySess:   make(map[string]*cdpAttachedTarget),
		attachedTargets: make(map[string]bool),
	}
	s.alive.Store(true)
	return s
}

func (s *cdpHostSession) isAlive() bool {
	return s.alive.Load() && s.ctx.Err() == nil
}

func (s *cdpHostSession) tryEnterWG() bool {
	s.wgMu.Lock()
	defer s.wgMu.Unlock()
	if !s.alive.Load() || s.ctx.Err() != nil {
		return false
	}
	s.wg.Add(1)
	return true
}

func (s *cdpHostSession) deactivate() {
	s.wgMu.Lock()
	s.alive.Store(false)
	s.cancel()
	s.wgMu.Unlock()
}

func (s *cdpHostSession) counts() (matched int, injected int) {
	s.targetsMu.Lock()
	defer s.targetsMu.Unlock()
	for _, t := range s.targetsBySess {
		if t.matched.Load() {
			matched++
		}
		if t.injected.Load() {
			injected++
		}
	}
	return matched, injected
}

func (s *cdpHostSession) startReadLoop() {
	if !s.tryEnterWG() {
		return
	}
	go func() {
		defer s.wg.Done()
		defer s.handleDisconnect()

		for {
			raw, err := s.ws.ReadText()
			if err != nil {
				return
			}
			var msg cdpWireMessage
			if err := json.Unmarshal(raw, &msg); err != nil {
				continue
			}

			if msg.ID != 0 {
				s.resolvePending(msg.ID, msg.Result, msg.Error)
				continue
			}

			if msg.Method != "" {
				s.dispatchEvent(msg)
			}
		}
	}()
}

func (s *cdpHostSession) handleDisconnect() {
	s.deactivate()
	s.failAllPending(errors.New("CDP 连接已断开"))
	s.clearAllTargets()
	_ = s.ws.Close()
	s.manager.removeSessionIfSame(s.hostType, s)
}

func (s *cdpHostSession) resolvePending(id int64, result json.RawMessage, rpcErr *cdpRPCError) {
	s.pendingMu.Lock()
	ch := s.pending[id]
	if ch != nil {
		delete(s.pending, id)
	}
	s.pendingMu.Unlock()

	if ch == nil {
		return
	}
	res := cdpRPCResult{Result: result}
	if rpcErr != nil {
		res.Err = rpcErr
	}
	ch <- res
}

func (s *cdpHostSession) failAllPending(err error) {
	s.pendingMu.Lock()
	pending := s.pending
	s.pending = make(map[int64]chan cdpRPCResult)
	s.pendingMu.Unlock()

	for _, ch := range pending {
		ch <- cdpRPCResult{Err: err}
	}
}

func (s *cdpHostSession) clearAllTargets() {
	s.targetsMu.Lock()
	targets := s.targetsBySess
	s.targetsBySess = make(map[string]*cdpAttachedTarget)
	s.attachedTargets = make(map[string]bool)
	s.targetsMu.Unlock()

	for _, t := range targets {
		t.cancel()
	}
}

func (s *cdpHostSession) call(ctx context.Context, sessionID, method string, params any, out any) error {
	if !s.isAlive() {
		return errors.New("CDP 会话未连接或已关闭")
	}
	if ctx == nil {
		ctx = s.ctx
	}
	id := s.nextID.Add(1)
	ch := make(chan cdpRPCResult, 1)

	s.pendingMu.Lock()
	if !s.isAlive() {
		s.pendingMu.Unlock()
		return errors.New("CDP 会话已关闭")
	}
	s.pending[id] = ch
	s.pendingMu.Unlock()

	payload, err := json.Marshal(cdpRPCRequest{
		ID:        id,
		Method:    method,
		Params:    params,
		SessionID: sessionID,
	})
	if err != nil {
		s.pendingMu.Lock()
		delete(s.pending, id)
		s.pendingMu.Unlock()
		return err
	}

	if err := s.ws.WriteText(payload); err != nil {
		s.pendingMu.Lock()
		delete(s.pending, id)
		s.pendingMu.Unlock()
		return err
	}

	select {
	case res := <-ch:
		if res.Err != nil {
			return res.Err
		}
		if out != nil && len(res.Result) > 0 {
			if err := json.Unmarshal(res.Result, out); err != nil {
				return err
			}
		}
		return nil
	case <-ctx.Done():
		s.pendingMu.Lock()
		delete(s.pending, id)
		s.pendingMu.Unlock()
		return ctx.Err()
	case <-s.ctx.Done():
		s.pendingMu.Lock()
		delete(s.pending, id)
		s.pendingMu.Unlock()
		return errors.New("CDP 连接已终止")
	}
}

func (s *cdpHostSession) bootstrap(ctx context.Context) error {
	bootCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	// 1. 开启全局 Target 发现与自动平坦附着（支持穿透 vscode-webview:// 及 OOPIF iframe）
	if err := s.call(bootCtx, "", "Target.setDiscoverTargets", map[string]any{"discover": true}, nil); err != nil {
		return fmt.Errorf("开启 Target.setDiscoverTargets 失败: %w", err)
	}
	if err := s.call(bootCtx, "", "Target.setAutoAttach", map[string]any{
		"autoAttach":             true,
		"waitForDebuggerOnStart": false,
		"flatten":                true,
	}, nil); err != nil {
		return fmt.Errorf("开启 Target.setAutoAttach 失败: %w", err)
	}

	// 2. 主动扫描存量 Target 并补齐附着，防止遗漏打开较早的页面或 webview
	return s.discoverAndAttachExisting(bootCtx)
}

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
		ReqID string `json:"reqId"`
	}
	_ = json.Unmarshal([]byte(payloadJSON), &envelope)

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
			callCtx, cancel := context.WithTimeout(target.ctx, 60*time.Second)
			res, err := handler(callCtx, s.hostType, target.targetID, payloadJSON)
			cancel()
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
		if err := s.call(replyCtx, target.sessionID, "Runtime.evaluate", map[string]any{
			"expression":    expr,
			"returnByValue": true,
		}, nil); err != nil && target.ctx.Err() == nil {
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

func (s *cdpHostSession) broadcastEval(expr string) {
	s.targetsMu.Lock()
	targets := make([]*cdpAttachedTarget, 0, len(s.targetsBySess))
	for _, t := range s.targetsBySess {
		if t.injected.Load() && t.ctx.Err() == nil {
			targets = append(targets, t)
		}
	}
	s.targetsMu.Unlock()

	for _, target := range targets {
		t := target
		s.spawnWorker(func() {
			evalCtx, cancel := context.WithTimeout(t.ctx, 2*time.Second)
			defer cancel()
			_ = s.call(evalCtx, t.sessionID, "Runtime.evaluate", map[string]any{
				"expression":    expr,
				"returnByValue": true,
			}, nil)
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
	s.targetsMu.Lock()
	targets := make([]*cdpAttachedTarget, 0, len(s.targetsBySess))
	for _, t := range s.targetsBySess {
		if t.injected.Load() && t.ctx.Err() == nil {
			targets = append(targets, t)
		}
	}
	s.targetsMu.Unlock()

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
			_ = s.call(ctx, t.sessionID, "Runtime.evaluate", map[string]any{
				"expression":    "typeof window.__studioHudUnmount === 'function' && window.__studioHudUnmount()",
				"returnByValue": true,
			}, nil)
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
