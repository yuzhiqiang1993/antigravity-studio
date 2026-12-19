// Package lifecycle 协调桌面服务的取消、后台任务登记与退出等待。
package lifecycle

import (
	"context"
	"sync"
)

// Group 管理服务的启动、关闭、父上下文和在途任务。零值可直接使用。
type Group struct {
	mu        sync.Mutex
	ctx       context.Context
	cancel    context.CancelFunc
	started   bool
	closed    bool
	closeDone chan struct{}
	wg        sync.WaitGroup
}

func (l *Group) BeginStart() (context.Context, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.started || l.closed {
		return nil, false
	}
	if l.ctx == nil {
		l.ctx, l.cancel = context.WithCancel(context.Background())
	}
	l.started = true
	return l.ctx, true
}

// BeginClose 原子切换到关闭态。若已完成过关闭，waitCh 非空且 first 为 false，调用方等待 waitCh 即可。
func (l *Group) BeginClose() (cancel context.CancelFunc, done chan struct{}, first bool) {
	l.mu.Lock()
	if l.closeDone == nil {
		l.closeDone = make(chan struct{})
	}
	done = l.closeDone
	if l.closed {
		l.mu.Unlock()
		return nil, done, false
	}
	l.closed = true
	cancel = l.cancel
	l.mu.Unlock()
	return cancel, done, true
}

func (l *Group) IsClosed() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.closed
}

func (l *Group) IsClosedAndContext() (bool, context.Context) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.closed, l.ctx
}

func (l *Group) OperationContext() context.Context {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ctx != nil {
		return l.ctx
	}
	return context.Background()
}

// GoTracked 登记已持有上下文的后台任务，与 BeginClose 串行，排空后禁止追加新任务。
func (l *Group) GoTracked(fn func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.closed {
		l.wg.Go(fn)
	}
}

// Spawn 在受管生命周期内派生后台协程并纳入 WaitGroup 退出等待。
// requireStarted=true 时要求服务已 StartStudioService；
// fallbackToBackground=true 时允许在未初始化 lifecycleCtx 的单元测试中降级使用 Background()。
func (l *Group) Spawn(requireStarted bool, fallbackToBackground bool, fn func(context.Context)) bool {
	if fn == nil {
		return false
	}
	l.mu.Lock()
	if l.closed || (requireStarted && !l.started) {
		l.mu.Unlock()
		return false
	}
	ctx := l.ctx
	if ctx == nil {
		if !fallbackToBackground {
			l.mu.Unlock()
			return false
		}
		ctx = context.Background()
	}
	l.wg.Go(func() { fn(ctx) })
	l.mu.Unlock()
	return true
}

// AcquireForeground 为需要被 Close 等待的同步前台关键操作（如切号）获取上下文与释放句柄。
func (l *Group) AcquireForeground() (context.Context, func(), bool) {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return nil, nil, false
	}
	if l.ctx == nil {
		l.ctx, l.cancel = context.WithCancel(context.Background())
	}
	ctx := l.ctx
	l.wg.Add(1)
	l.mu.Unlock()
	return ctx, l.wg.Done, true
}

func (l *Group) Wait() {
	l.wg.Wait()
}
