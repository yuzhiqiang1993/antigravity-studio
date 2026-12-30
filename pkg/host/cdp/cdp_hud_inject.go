package cdp

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
)

func (s *cdpHostSession) injectHUDLocked(ctx context.Context, target *cdpAttachedTarget) {
	if target.ctx.Err() != nil || ctx.Err() != nil || s.stopping.Load() {
		return
	}
	if !target.runtimeOn {
		s.enableTargetRuntime(ctx, target)
		return // 只由匹配的主世界创建事件或后续重试推进注入。
	}

	probeCtx, cancelProbe := context.WithTimeout(ctx, 2*time.Second)
	defer cancelProbe()
	frame, world, ok := s.prepareHUDWorld(probeCtx, target)
	if !ok {
		return
	}

	if target.injected.Load() {
		if target.autoAtSet {
			target.lastError.Store(nil)
		}
		return
	}
	ctx, cancelWorld := context.WithCancel(ctx)
	stop := context.AfterFunc(world.ctx, cancelWorld)
	defer func() { stop(); cancelWorld() }()

	confirmCtx, cancelConfirm := context.WithTimeout(ctx, 2*time.Second)
	defer cancelConfirm()
	if !s.confirmHUDDocument(confirmCtx, target, world, frame) {
		return
	}
	s.installHUDInWorld(ctx, target, world)
}

func (s *cdpHostSession) enableTargetRuntime(ctx context.Context, target *cdpAttachedTarget) {
	rtCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := s.call(rtCtx, target.sessionID, "Runtime.enable", &cdpParams{}, nil); err != nil {
		s.setTargetError(target, fmt.Errorf("Runtime.enable: %w", err))
		return
	}
	target.runtimeOn = true
}

func (s *cdpHostSession) prepareHUDWorld(probeCtx context.Context, target *cdpAttachedTarget) (cdpRootFrame, *cdpHUDWorld, bool) {
	frame, err := s.rootFrame(probeCtx, target.sessionID)
	if err != nil {
		s.setTargetError(target, fmt.Errorf("Page.getFrameTree: %w", err))
		return cdpRootFrame{}, nil, false
	}
	trusted := s.trustedHUDFrame(probeCtx, frame)
	s.targetsMu.Lock()
	defer s.targetsMu.Unlock()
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
		return cdpRootFrame{}, nil, false
	}
	if target.world == nil {
		wctx, cancel := context.WithCancel(target.ctx)
		target.world = &cdpHUDWorld{id: c.id, uniqueID: c.uniqueID, ctx: wctx, cancel: cancel}
	}
	return frame, target.world, true
}

func (s *cdpHostSession) installHUDInWorld(ctx context.Context, target *cdpAttachedTarget, world *cdpHUDWorld) {
	bindCtx, cancelBind := context.WithTimeout(ctx, 3*time.Second)
	err := s.call(bindCtx, target.sessionID, "Runtime.addBinding", &cdpParams{Name: "__studioBridge", ExecutionContextID: &world.id}, nil)
	cancelBind()
	if err != nil {
		s.setTargetError(target, fmt.Errorf("Runtime.addBinding: %w", err))
		return
	}

	evalCtx, cancelEval := context.WithTimeout(ctx, 4*time.Second)
	var evalResp installResult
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
	script, features := s.manager.hudInjectionScriptForHost(s.hostType)
	err = s.evalInHUDWorld(evalCtx, target, world, script, decodeCDP(&evalResp))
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
	target.injectedFeatures = features
	target.injected.Store(true)
	if target.autoAtSet {
		target.lastError.Store(nil)
	}
}

// ensureFeaturesLoaded 在运行期热开启新功能开关时，对缺少对应模块的已注入目标安全触发一次幂等重注。
func (s *cdpHostSession) ensureFeaturesLoaded(want host.ComposerHUDFeatures) {
	if s.stopping.Load() || !s.isAlive() {
		return
	}
	for _, target := range s.activeInjectedTargets() {
		t := target
		s.targetsMu.Lock()
		needs := t.world != nil && t.injected.Load() && t.injectedFeatures.MissingAny(want)
		s.targetsMu.Unlock()
		if !needs {
			continue
		}
		s.spawnWorker(func() {
			t.injectMu.Lock()
			defer t.injectMu.Unlock()
			if s.stopping.Load() || t.ctx.Err() != nil {
				return
			}
			s.targetsMu.Lock()
			world := t.world
			stillNeeds := world != nil && world.ctx.Err() == nil && t.injected.Load() && t.injectedFeatures.MissingAny(want)
			s.targetsMu.Unlock()
			if !stillNeeds {
				return
			}
			ctx, cancelWorld := context.WithCancel(s.ctx)
			stop := context.AfterFunc(world.ctx, cancelWorld)
			defer func() { stop(); cancelWorld() }()
			s.installHUDInWorld(ctx, t, world)
		})
	}
}

func (s *cdpHostSession) confirmHUDDocument(probeCtx context.Context, target *cdpAttachedTarget, world *cdpHUDWorld, frame cdpRootFrame) bool {
	// target 可跨文档复用；初筛时的 URL/DOM 不为导航后的世界授予权限。
	var doc documentResult
	err := s.evalInHUDWorld(probeCtx, target, world, `({hudURL:location.href,hasFooter:!!document.querySelector('.agy-composer-footer,[class~="@container/input-footer"],[data-testid="agent-input-box"]')})`, decodeCDP(&doc))
	if err != nil {
		s.setTargetError(target, fmt.Errorf("确认 HUD 文档: %w", err))
		return false
	}
	// CDP 的 frame.url 不含 fragment；导航发生在两次读取之间则不授权。
	frameURL, _, _ := strings.Cut(frame.URL, "#")
	worldURL, _, _ := strings.Cut(doc.Result.Value.HUDURL, "#")
	if frameURL != worldURL || !doc.Result.Value.HasFooter {
		target.matched.Store(false)
		return false
	}
	// 探测期间可能发生导航；要求浏览器仍报告同一根、loader 和来源。
	confirmed, err := s.rootFrame(probeCtx, target.sessionID)
	if err != nil {
		s.setTargetError(target, fmt.Errorf("复验 HUD 根文档: %w", err))
		return false
	}
	s.targetsMu.Lock()
	current := confirmed == frame && target.world == world && world.ctx.Err() == nil
	if current {
		world.loaderID = frame.LoaderID // 仅记录复验成功的 loader，瞬时不一致不消耗新 context。
		target.matched.Store(true)
	}
	s.targetsMu.Unlock()
	return current
}

func (s *cdpHostSession) evalInHUDWorld(ctx context.Context, target *cdpAttachedTarget, world *cdpHUDWorld, expr string, decode cdpDecoder) error {
	return s.call(ctx, target.sessionID, "Runtime.evaluate", &cdpParams{Expression: &expr, ReturnByValue: true, UniqueContextID: &world.uniqueID}, decode)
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
		unmountWG.Go(func() {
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
		})
	}
	unmountWG.Wait()
}
