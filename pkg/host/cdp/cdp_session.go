package cdp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// -----------------------------------------------------------------------------
// Browser-Level CDP 会话与 Target 附着控制
// -----------------------------------------------------------------------------

type cdpHostSession struct {
	manager     *CDPManager
	hostType    model.HostType
	port        int
	installRoot string // 连接建立时从宿主安装解析器取得，不从页面或 TargetInfo 推导。
	ws          *cdpWSConn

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
	manualRetryOnce sync.Once
	targetsBySess   map[string]*cdpAttachedTarget
	attachedTargets map[string]string // targetID -> owner sessionID 或主动 attach 的临时占位符。
	discoveryError  atomic.Pointer[string]
	bridgeSem       chan struct{}
}

type cdpAttachedTarget struct {
	sessionID string
	targetID  string

	matched   atomic.Bool
	injected  atomic.Bool
	lastError atomic.Pointer[string]

	runtimeOn      bool
	rootFrameID    string                       // targetsMu：最近由 Page.getFrameTree 确认的根。
	contexts       map[string]cdpDefaultContext // targetsMu：各 frame 的活跃默认世界，本身不授予权限。
	refreshPending bool                         // targetsMu：合并等待 injectMu 的上下文刷新。
	world          *cdpHUDWorld                 // targetsMu；导航或销毁时立即撤销。

	ctx       context.Context
	cancel    context.CancelFunc
	injectMu  sync.Mutex
	autoAtSet bool

	optimizeMu      sync.Mutex
	optimizing      map[cdpBridgeKey]context.CancelFunc
	recentOptimizes []cdpBridgeKey
}

type cdpDefaultContext struct {
	id       int64
	uniqueID string
	origin   string // Runtime 的浏览器元数据，不读取页面的 location.origin。
}

type cdpHUDWorld struct {
	loaderID string // 将已经复验的文档与上下文绑定，不跨 loader 复用。
	id       int64
	uniqueID string         // 跨 renderer 不复用，所有带数据的 evaluate 都指定它。
	install  *cdpHUDInstall // targetsMu；脚本执行期间的首个 metrics 调用需等待注入回包。
	ctx      context.Context
	cancel   context.CancelFunc
}

type cdpHUDInstall struct {
	done chan struct{}
	ok   bool // done 关闭后读取。
}

type cdpBridgeKey struct {
	worldID string
	reqID   string
}

// CDP 区分省略 params、空对象和显式 false。执行脚本时绑定已验证的唯一上下文。
type cdpParams struct {
	Discover           bool    `json:"discover,omitempty"`
	AutoAttach         bool    `json:"autoAttach,omitempty"`
	WaitForDebugger    *bool   `json:"waitForDebuggerOnStart,omitempty"`
	Flatten            bool    `json:"flatten,omitempty"`
	TargetID           string  `json:"targetId,omitempty"`
	SessionID          string  `json:"sessionId,omitempty"`
	Name               string  `json:"name,omitempty"`
	ExecutionContextID *int64  `json:"executionContextId,omitempty"`
	Expression         *string `json:"expression,omitempty"`
	ReturnByValue      bool    `json:"returnByValue,omitempty"`
	UniqueContextID    *string `json:"uniqueContextId,omitempty"`
}

func autoAttachParams() *cdpParams {
	return &cdpParams{AutoAttach: true, WaitForDebugger: new(false), Flatten: true}
}

type cdpRPCRequest struct {
	ID        int64      `json:"id"`
	Method    string     `json:"method"`
	Params    *cdpParams `json:"params,omitempty"`
	SessionID string     `json:"sessionId,omitempty"`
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
		attachedTargets: make(map[string]string),
		bridgeSem:       make(chan struct{}, maxConcurrentBridgeCalls),
	}
	s.alive.Store(true)
	return s
}

// 在读循环中登记，保证下一条 binding（包括立即取消）看到的顺序与页面一致。
func (t *cdpAttachedTarget) beginOptimize(parent context.Context, key cdpBridgeKey) (context.Context, func()) {
	t.optimizeMu.Lock()
	defer t.optimizeMu.Unlock()
	if key.reqID == "" || len(key.reqID) > 128 || t.optimizing[key] != nil || slices.Contains(t.recentOptimizes, key) {
		return nil, nil
	}
	ctx, cancel := context.WithCancel(parent)
	if t.optimizing == nil {
		t.optimizing = make(map[cdpBridgeKey]context.CancelFunc)
	}
	t.optimizing[key] = cancel
	return ctx, func() {
		cancel()
		t.optimizeMu.Lock()
		defer t.optimizeMu.Unlock()
		delete(t.optimizing, key)
		// 快速回包后仍可能收到副本；只保留最近完成的请求标识，不缓存提示词或结果。
		const recentLimit = 32
		if len(t.recentOptimizes) == recentLimit {
			t.recentOptimizes = slices.Delete(t.recentOptimizes, 0, 1)
		}
		t.recentOptimizes = append(t.recentOptimizes, key)
	}
}

func (t *cdpAttachedTarget) cancelOptimize(key cdpBridgeKey) {
	t.optimizeMu.Lock()
	cancel := t.optimizing[key]
	t.optimizeMu.Unlock()
	if cancel != nil {
		cancel()
	}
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

func (s *cdpHostSession) injectionStatus() (matched, injected int, detail string) {
	s.targetsMu.Lock()
	defer s.targetsMu.Unlock()
	var bestKey string
	var bestMsg string
	bestUninjected := false

	for sessID, target := range s.targetsBySess {
		if target.matched.Load() {
			matched++
		}
		uninjected := !target.injected.Load()
		if !uninjected {
			injected++
		}

		ptr := target.lastError.Load()
		if ptr == nil {
			continue
		}
		key := target.targetID + "\x00" + sessID
		if bestMsg == "" || (uninjected && !bestUninjected) || (uninjected == bestUninjected && key < bestKey) {
			bestKey = key
			bestMsg = *ptr
			bestUninjected = uninjected
		}
	}
	if msg := s.discoveryError.Load(); msg != nil {
		return matched, injected, *msg
	}

	return matched, injected, bestMsg
}

// 同一文档内稍后渲染输入框不会触发 Target 事件；自动巡检关闭时只补查已附着的待处理目标。
func (s *cdpHostSession) startManualRetry() {
	s.manualRetryOnce.Do(func() {
		s.spawnWorker(func() {
			ticker := time.NewTicker(3 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-s.ctx.Done():
					return
				case <-ticker.C:
					s.manager.mu.RLock()
					auto := s.manager.autoEnabled
					s.manager.mu.RUnlock()
					if !auto {
						s.retryPendingTargets(s.ctx)
					}
				}
			}
		})
	})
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
	s.attachedTargets = make(map[string]string)
	s.targetsMu.Unlock()

	for _, t := range targets {
		t.cancel()
	}
}

func (s *cdpHostSession) call(ctx context.Context, sessionID, method string, params *cdpParams, out any) error {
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
	if err := s.call(bootCtx, "", "Target.setDiscoverTargets", &cdpParams{Discover: true}, nil); err != nil {
		return fmt.Errorf("开启 Target.setDiscoverTargets 失败: %w", err)
	}
	if err := s.call(bootCtx, "", "Target.setAutoAttach", autoAttachParams(), nil); err != nil {
		return fmt.Errorf("开启 Target.setAutoAttach 失败: %w", err)
	}

	// 2. 主动扫描存量 Target 并补齐附着，防止遗漏打开较早的页面或 webview
	return s.discoverAndAttachExisting(bootCtx)
}
