package sessionstate

import (
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/inflight"
)

// SessionBroadcaster 以固定频率检查在途会话指标，与即时通知共用 registry 的去重出口。
type SessionBroadcaster struct {
	registry *inflight.Registry
	hasSink  bool
	interval time.Duration

	mu       sync.Mutex
	stopCh   chan struct{}
	doneCh   chan struct{}
	stopping bool
}

// NewSessionBroadcaster 创建在途会话状态广播器。
func NewSessionBroadcaster(registry *inflight.Registry, emit func([]model.ActiveSessionNodeState)) *SessionBroadcaster {
	hasSink := emit != nil
	if registry != nil && emit != nil {
		registry.SetBroadcasterIfUnset(emit)
	}
	return &SessionBroadcaster{
		registry: registry,
		hasSink:  hasSink,
		interval: 400 * time.Millisecond,
	}
}

// Start 启动周期性活跃会话快照广播。
func (b *SessionBroadcaster) Start() {
	if b == nil || b.registry == nil || !b.hasSink {
		return
	}
	b.mu.Lock()
	if b.stopCh != nil || b.stopping {
		b.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	b.stopCh = stop
	b.doneCh = done
	b.mu.Unlock()

	go func() {
		defer close(done)
		ticker := time.NewTicker(b.interval)
		defer ticker.Stop()

		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				b.registry.BroadcastActiveSessions()
			}
		}
	}()
}

// Stop 停止广播并等待后台协程退出。
func (b *SessionBroadcaster) Stop() {
	if b == nil {
		return
	}
	b.mu.Lock()
	if b.stopCh == nil {
		done := b.doneCh
		b.mu.Unlock()
		if done != nil {
			<-done
		}
		return
	}
	stop := b.stopCh
	done := b.doneCh
	b.stopCh = nil
	b.stopping = true
	close(stop)
	b.mu.Unlock()

	<-done
	b.mu.Lock()
	if b.doneCh == done {
		b.doneCh = nil
		b.stopping = false
	}
	b.mu.Unlock()
}
