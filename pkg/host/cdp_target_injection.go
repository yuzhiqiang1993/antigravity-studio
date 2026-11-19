package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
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
		if json.Unmarshal(msg.Params, &params) == nil {
			c := params.Context
			if c.ID > 0 {
				var frameID string
				if c.AuxData != nil && c.AuxData.IsDefault && c.UniqueID != "" {
					frameID = c.AuxData.FrameID
				}
				s.handleExecutionContextCreated(msg.SessionID, frameID, cdpDefaultContext{c.ID, c.UniqueID, c.Origin})
			}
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
	if sessionID == "" || !isCDPDocumentTarget(info.Type, info.URL) {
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

type cdpRootFrame struct {
	ID             string `json:"id"`
	URL            string `json:"url"`
	LoaderID       string `json:"loaderId"`
	SecurityOrigin string `json:"securityOrigin"`
	UnreachableURL string `json:"unreachableUrl"`
}

func (s *cdpHostSession) rootFrame(ctx context.Context, sessionID string) (cdpRootFrame, error) {
	var tree struct {
		FrameTree struct {
			Frame cdpRootFrame `json:"frame"`
		} `json:"frameTree"`
	}
	err := s.call(ctx, sessionID, "Page.getFrameTree", nil, &tree)
	if err == nil && tree.FrameTree.Frame.ID == "" {
		err = errors.New("缺少根 frame ID")
	}
	return tree.FrameTree.Frame, err
}

func (s *cdpHostSession) injectHUDLocked(ctx context.Context, target *cdpAttachedTarget) {
	if target.ctx.Err() != nil || ctx.Err() != nil || s.stopping.Load() {
		return
	}

	if !target.runtimeOn {
		rtCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		err := s.call(rtCtx, target.sessionID, "Runtime.enable", map[string]any{}, nil)
		if err != nil {
			s.setTargetError(target, fmt.Errorf("Runtime.enable: %w", err))
			return
		}
		target.runtimeOn = true
		return // 只由匹配的主世界创建事件或后续重试推进注入。
	}

	probeCtx, cancelProbe := context.WithTimeout(ctx, 2*time.Second)
	defer cancelProbe()
	frame, err := s.rootFrame(probeCtx, target.sessionID)
	if err != nil {
		s.setTargetError(target, fmt.Errorf("Page.getFrameTree: %w", err))
		return
	}
	trusted := s.trustedHUDFrame(probeCtx, frame)
	s.targetsMu.Lock()
	if target.rootFrameID != frame.ID {
		target.revokeWorldLocked()
		target.rootFrameID = frame.ID
	}
	if w := target.world; w != nil && w.loaderID != "" && w.loaderID != frame.LoaderID {
		// 已绑定旧 loader 的 context 不能用于新文档；等待其自己的创建事件。
		delete(target.contexts, frame.ID)
		target.revokeWorldLocked()
	}
	c, known := target.contexts[frame.ID]

	if !trusted || !known || c.origin != frame.SecurityOrigin {
		target.revokeWorldLocked()
		s.targetsMu.Unlock()
		return
	}
	if target.world == nil {
		wctx, cancel := context.WithCancel(target.ctx)
		target.world = &cdpHUDWorld{id: c.id, uniqueID: c.uniqueID, ctx: wctx, cancel: cancel}
	}
	world := target.world
	s.targetsMu.Unlock()

	if target.injected.Load() {
		if target.autoAtSet {
			target.lastError.Store(nil)
		}
		return
	}
	ctx, cancelWorld := context.WithCancel(ctx)
	stop := context.AfterFunc(world.ctx, cancelWorld)
	defer func() { stop(); cancelWorld() }()

	// target 可跨文档复用；初筛时的 URL/DOM 不为导航后的世界授予权限。
	var doc struct {
		Result struct {
			Value struct {
				HUDURL    string `json:"hudURL"`
				HasFooter bool   `json:"hasFooter"`
			} `json:"value"`
		} `json:"result"`
	}
	err = s.evalInHUDWorld(probeCtx, target, world, `({hudURL:location.href,hasFooter:!!document.querySelector('.agy-composer-footer,[class~="@container/input-footer"],[data-testid="agent-input-box"]')})`, &doc)
	if err != nil {
		s.setTargetError(target, fmt.Errorf("确认 HUD 文档: %w", err))
		return
	}
	// CDP 的 frame.url 不含 fragment；导航发生在两次读取之间则不授权。
	frameURL, _, _ := strings.Cut(frame.URL, "#")
	worldURL, _, _ := strings.Cut(doc.Result.Value.HUDURL, "#")
	if frameURL != worldURL || !doc.Result.Value.HasFooter {
		target.matched.Store(false)
		return
	}
	// 探测期间可能发生导航；要求浏览器仍报告同一根、loader 和来源。
	confirmed, err := s.rootFrame(probeCtx, target.sessionID)
	if err != nil {
		s.setTargetError(target, fmt.Errorf("复验 HUD 根文档: %w", err))
		return
	}
	s.targetsMu.Lock()
	current := confirmed == frame && target.world == world && world.ctx.Err() == nil
	if current {
		world.loaderID = frame.LoaderID // 仅记录复验成功的 loader，瞬时不一致不消耗新 context。
		target.matched.Store(true)
	}
	s.targetsMu.Unlock()
	if !current {
		return
	}
	bindCtx, cancelBind := context.WithTimeout(ctx, 3*time.Second)
	err = s.call(bindCtx, target.sessionID, "Runtime.addBinding", map[string]any{
		"name": "__studioBridge", "executionContextId": world.id,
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
	install := &cdpHUDInstall{done: make(chan struct{})}
	s.targetsMu.Lock()
	if target.world != world {
		s.targetsMu.Unlock()
		cancelEval()
		return
	}
	world.install = install
	s.targetsMu.Unlock()
	defer close(install.done)
	err = s.evalInHUDWorld(evalCtx, target, world, s.manager.hudInjectionScript(), &evalResp)
	cancelEval()
	if err != nil {
		s.setTargetError(target, fmt.Errorf("Runtime.evaluate: %w", err))
		return
	}
	if evalResp.ExceptionDetails != nil {
		s.setTargetError(target, fmt.Errorf("Runtime.evaluate 脚本异常: %s", evalResp.ExceptionDetails.Text))
		return
	}

	s.targetsMu.Lock()
	defer s.targetsMu.Unlock()
	if target.world != world || world.ctx.Err() != nil {
		return
	}
	install.ok = true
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

func (t *cdpAttachedTarget) revokeWorldLocked() {
	if t.world != nil {
		t.world.cancel()
		t.world = nil
	}
	t.matched.Store(false)
	t.injected.Store(false)
}

// App 和内嵌 extensionView 共用宿主的回环服务；URL 仅作初筛，不能单独授予 Bridge。
func composerLoopbackPort(raw string) int {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() != "127.0.0.1" || u.User != nil {
		return 0
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil {
		return 0
	}
	return int(port)
}

func (s *cdpHostSession) trustedHUDFrame(ctx context.Context, frame cdpRootFrame) bool {
	if frame.ID == "" || frame.LoaderID == "" || frame.UnreachableURL != "" {
		return false
	}
	u, err := url.Parse(frame.URL)
	if err != nil || frame.SecurityOrigin != u.Scheme+"://"+u.Host {
		return false
	}
	if port := composerLoopbackPort(frame.URL); port != 0 {
		return s.manager != nil && s.manager.ownsHUDPort != nil && s.manager.ownsHUDPort(ctx, s.hostType, port)
	}
	packaged := u.Scheme == "file" && u.Host == "" || u.Scheme == "vscode-file" && u.Host == "vscode-app"
	if !packaged || !filepath.IsAbs(s.installRoot) || u.User != nil || u.Opaque != "" || strings.ContainsAny(u.Path, "\x00\\") || !strings.HasSuffix(u.Path, ".html") {
		return false
	}
	// 先按已知安装路径收窄范围，不对页面给出的任意绝对路径做文件探测。
	base := filepath.ToSlash(s.installRoot)
	if !strings.HasPrefix(base, "/") {
		base = "/" + base
	} // Windows 的 file URL 在盘符前有额外的斜杠。
	for _, layout := range []string{"resources", "_/resources", "Contents/Resources"} {
		for _, pkg := range []string{"app", "app.asar"} {
			rel, ok := strings.CutPrefix(u.Path, base+"/"+layout+"/"+pkg+"/")
			if !ok {
				continue
			}
			local, err := filepath.Localize(rel)
			if err != nil || strings.Contains(rel, ":") {
				return false
			}
			for part := range strings.SplitSeq(rel, "/") {
				if strings.TrimRight(part, " .") != part {
					return false
				}
			}
			physical := filepath.Join(s.installRoot, layout, pkg)
			if pkg == "app" {
				physical = filepath.Join(physical, local)
			}
			canonical, err := filepath.EvalSymlinks(physical)
			if err != nil || canonical != physical {
				return false
			}
			st, err := os.Stat(physical)
			return err == nil && st.Mode().IsRegular()
		}
	}
	return false
}

func (s *cdpHostSession) handleBridgeCall(sessionID string, contextID int64, payloadJSON string) {
	s.targetsMu.Lock()
	target := s.targetsBySess[sessionID]
	if target == nil || target.world == nil || target.world.id != contextID || target.world.install == nil {
		s.targetsMu.Unlock()
		return
	}
	world, install := target.world, target.world.install
	s.targetsMu.Unlock()

	var envelope struct {
		ReqID       string `json:"reqId"`
		Action      string `json:"action"`
		TargetReqID string `json:"targetReqId"`
	}
	if json.Unmarshal([]byte(payloadJSON), &envelope) != nil {
		return
	}

	action := strings.TrimSpace(envelope.Action)
	if action == "cancel_optimize" {
		target.cancelOptimize(cdpBridgeKey{world.uniqueID, envelope.TargetReqID})
		return
	}
	if !s.tryEnterWG() {
		return
	}
	reqCtx := world.ctx
	var finish func()
	if action == "optimize_prompt" {
		reqCtx, finish = target.beginOptimize(world.ctx, cdpBridgeKey{world.uniqueID, envelope.ReqID})
		if finish == nil {
			s.wg.Done()
			return
		}
	}
	go func() {
		defer s.wg.Done()
		if finish != nil {
			defer finish()
		}
		select {
		case <-reqCtx.Done():
			return
		case <-install.done:
		}
		if !install.ok || reqCtx.Err() != nil {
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
			if action == "optimize_prompt" {
				callTimeout = model.PromptOptimizeTimeout
			}
			callCtx, cancel := context.WithTimeout(reqCtx, callTimeout)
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

		if reqCtx.Err() != nil || envelope.ReqID == "" {
			return
		}

		reqLit, err1 := json.Marshal(envelope.ReqID)
		resLit, err2 := json.Marshal(resJSON)
		if err1 != nil || err2 != nil {
			return
		}
		expr := fmt.Sprintf("typeof window.__studioOnBridgeReply === 'function' && window.__studioOnBridgeReply(%s, %s)", reqLit, resLit)

		replyCtx, cancelReply := context.WithTimeout(reqCtx, 3*time.Second)
		defer cancelReply()
		if err := s.evalInHUDWorld(replyCtx, target, world, expr, nil); err != nil && reqCtx.Err() == nil {
			log.Printf("[CDP] 回传 __studioOnBridgeReply 失败 (%s/%s): %v", s.hostType, target.targetID, err)
		}
	}()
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

func (s *cdpHostSession) evalInHUDWorld(ctx context.Context, target *cdpAttachedTarget, world *cdpHUDWorld, expr string, out any) error {
	return s.call(ctx, target.sessionID, "Runtime.evaluate", map[string]any{
		"expression": expr, "returnByValue": true, "uniqueContextId": world.uniqueID,
	}, out)
}

func (s *cdpHostSession) broadcastEval(expr string) {
	for _, target := range s.activeInjectedTargets() {
		t := target
		s.targetsMu.Lock()
		world := t.world
		authorized := world != nil && t.injected.Load()
		s.targetsMu.Unlock()
		if !authorized {
			continue
		}
		s.spawnWorker(func() {
			evalCtx, cancel := context.WithTimeout(world.ctx, 2*time.Second)
			defer cancel()
			_ = s.evalInHUDWorld(evalCtx, t, world, expr, nil)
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
			s.targetsMu.Lock()
			world := t.world
			attempted := world != nil && world.install != nil
			s.targetsMu.Unlock()
			if !attempted {
				return
			}
			ctx, cancel := context.WithTimeout(s.ctx, 1200*time.Millisecond)
			defer cancel()
			if err := s.evalInHUDWorld(ctx, t, world, "typeof window.__studioHudUnmount === 'function' && window.__studioHudUnmount()", nil); err != nil {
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

func encodeBridgeErrorJSON(err error) string {
	b, _ := json.Marshal(map[string]any{
		"ok":    false,
		"error": err.Error(),
	})
	return string(b)
}
