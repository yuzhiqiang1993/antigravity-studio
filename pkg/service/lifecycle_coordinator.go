package service

import (
	"context"
	"sync"
	"sync/atomic"
)

var autoBackgroundTasksDisabled atomic.Bool

// disableAutoBackgroundTasksForTest 在测试进程中关闭无人值守后台任务（官方目录预热、用量预热、远端计价/汇率轮询、CDP 自动注入），
// 替代生产代码里散落的 flag.Lookup("test.v")。
func disableAutoBackgroundTasksForTest() {
	autoBackgroundTasksDisabled.Store(true)
}

func shouldSkipAutoBackgroundTasks() bool {
	return autoBackgroundTasksDisabled.Load()
}

// serviceLifecycle 集中管理 StudioService 的启动、关闭、父上下文与后台协程计数，
// 消除分散在各 RPC/同步文件中的重复锁+WaitGroup 样板。
type serviceLifecycle struct {
	mu           sync.Mutex
	ctx          context.Context
	cancel       context.CancelFunc
	started      bool
	closed       bool
	closeDone    chan struct{}
	wg           sync.WaitGroup
	prunerStopCh chan struct{}
}

func (l *serviceLifecycle) beginStart() (context.Context, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.started || l.closed {
		return nil, false
	}
	if l.ctx == nil {
		l.ctx, l.cancel = context.WithCancel(context.Background())
	}
	if l.prunerStopCh == nil {
		l.prunerStopCh = make(chan struct{})
	}
	l.started = true
	return l.ctx, true
}

// beginClose 原子切换到关闭态。若已完成过关闭，waitCh 非空且 first 为 false，调用方等待 waitCh 即可。
func (l *serviceLifecycle) beginClose() (cancel context.CancelFunc, done chan struct{}, first bool) {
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
	if l.prunerStopCh != nil {
		close(l.prunerStopCh)
	}
	l.mu.Unlock()
	return cancel, done, true
}

func (l *serviceLifecycle) isClosed() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.closed
}

func (l *serviceLifecycle) isClosedAndContext() (bool, context.Context) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.closed, l.ctx
}

func (l *serviceLifecycle) operationContext() context.Context {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ctx != nil {
		return l.ctx
	}
	return context.Background()
}

func (l *serviceLifecycle) prunerStop() <-chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.prunerStopCh == nil {
		l.prunerStopCh = make(chan struct{})
	}
	return l.prunerStopCh
}

// addTrackedDirect 仅供 start() 持有或启动阶段直接受管后台循环使用。
func (l *serviceLifecycle) goTracked(fn func()) {
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		fn()
	}()
}

// spawn 在受管生命周期内派生后台协程并纳入 WaitGroup 退出等待。
// requireStarted=true 时要求服务已 StartStudioService；
// fallbackToBackground=true 时允许在未初始化 lifecycleCtx 的单元测试中降级使用 Background()。
func (l *serviceLifecycle) spawn(requireStarted bool, fallbackToBackground bool, fn func(context.Context)) bool {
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
	l.wg.Add(1)
	l.mu.Unlock()

	go func() {
		defer l.wg.Done()
		fn(ctx)
	}()
	return true
}

// acquireForeground 为需要被 Close 等待的同步前台关键操作（如切号）获取上下文与释放句柄。
func (l *serviceLifecycle) acquireForeground() (context.Context, func(), bool) {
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

func (l *serviceLifecycle) wait() {
	l.wg.Wait()
}
