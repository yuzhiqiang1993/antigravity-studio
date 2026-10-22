package service

import (
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
)

// SessionBroadcaster 以固定频率广播在途会话快照。
//
// 中枢拓扑的请求/响应光球依赖实时阶段（DISPATCHING → THINKING → STREAMING_BACK）；
// 仅靠 5s 汇总轮询会让光球错过发球窗口、阶段滞后。
// 这里补齐事件驱动链路（对齐 CMP 的 active sessions 推送）。
type SessionBroadcaster struct {
	registry *proxy.InFlightRegistry
	bus      *EventBus
	interval time.Duration

	mu       sync.Mutex
	stopCh   chan struct{}
	doneCh   chan struct{}
	stopping bool
}

// NewSessionBroadcaster 创建广播器。
func NewSessionBroadcaster(registry *proxy.InFlightRegistry, bus *EventBus) *SessionBroadcaster {
	return &SessionBroadcaster{
		registry: registry,
		bus:      bus,
		interval: 400 * time.Millisecond,
	}
}

// Start 启动广播。
func (b *SessionBroadcaster) Start() {
	if b == nil || b.registry == nil || b.bus == nil {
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
		lastCount := 0
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				sessions := b.registry.GetActiveSessions()
				// 空闲且上一轮也空闲时不广播，避免无意义的 IPC 唤醒
				if len(sessions) == 0 && lastCount == 0 {
					continue
				}
				lastCount = len(sessions)
				b.bus.Emit(EventTopology, sessions)
			}
		}
	}()
}

// Stop 停止广播。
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
