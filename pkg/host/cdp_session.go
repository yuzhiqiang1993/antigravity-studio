package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	stopping atomic.Bool // 卸载期间保留读循环处理 CDP 回包，但禁止新的业务 worker。
	wgMu     sync.Mutex  // 保护活跃状态切换与 wg.Add 的并发互斥，避免 WaitGroup.Add 与 Wait 竞态
	wg       sync.WaitGroup

	nextID    atomic.Int64
	pendingMu sync.Mutex
	pending   map[int64]chan cdpRPCResult

	targetsMu       sync.Mutex
	targetsBySess   map[string]*cdpAttachedTarget
	attachedTargets map[string]bool // targetID -> 是否已发出 attach
	discoveryError  atomic.Pointer[string]

	bridgeMu      sync.Mutex
	bridgeCancels map[string]context.CancelFunc
}

type cdpAttachedTarget struct {
	sessionID       string
	targetID        string
	targetType      string
	url             string
	matched         atomic.Bool
	injected        atomic.Bool
	lastError       atomic.Pointer[string]
	injectAttempted bool // injectMu 保护：evaluate 已发送但回包未知时也必须尝试卸载。
	runtimeOn       bool
	lastContextID   int64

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
		bridgeCancels:   make(map[string]context.CancelFunc),
	}
	s.alive.Store(true)
	return s
}

func (s *cdpHostSession) registerBridgeCancel(reqID string, cancel context.CancelFunc) {
	if reqID == "" || cancel == nil {
		return
	}
	s.bridgeMu.Lock()
	s.bridgeCancels[reqID] = cancel
	s.bridgeMu.Unlock()
}

func (s *cdpHostSession) unregisterBridgeCancel(reqID string) {
	if reqID == "" {
		return
	}
	s.bridgeMu.Lock()
	delete(s.bridgeCancels, reqID)
	s.bridgeMu.Unlock()
}

func (s *cdpHostSession) cancelBridgeCall(reqID string) bool {
	if reqID == "" {
		return false
	}
	s.bridgeMu.Lock()
	cancel := s.bridgeCancels[reqID]
	delete(s.bridgeCancels, reqID)
	s.bridgeMu.Unlock()
	if cancel != nil {
		cancel()
		return true
	}
	return false
}

func (s *cdpHostSession) isAlive() bool {
	return s.alive.Load() && s.ctx.Err() == nil
}

func (s *cdpHostSession) tryEnterWG() bool {
	s.wgMu.Lock()
	defer s.wgMu.Unlock()
	if !s.alive.Load() || s.stopping.Load() || s.ctx.Err() != nil {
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

func (s *cdpHostSession) targetError() string {
	if msg := s.discoveryError.Load(); msg != nil {
		return *msg
	}
	s.targetsMu.Lock()
	defer s.targetsMu.Unlock()
	var bestKey string
	var bestMsg string
	bestUninjected := false
	for sessID, target := range s.targetsBySess {
		ptr := target.lastError.Load()
		if ptr == nil {
			continue
		}
		uninjected := !target.injected.Load()
		key := target.targetID + "\x00" + sessID
		if bestMsg == "" || (uninjected && !bestUninjected) || (uninjected == bestUninjected && key < bestKey) {
			bestKey = key
			bestMsg = *ptr
			bestUninjected = uninjected
		}
	}
	return bestMsg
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
	if err := ctx.Err(); err != nil {
		return err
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
