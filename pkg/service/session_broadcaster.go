package service

import (
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
)

// SessionBroadcaster 以固定频率检查在途会话指标，与即时通知共用 registry 的去重出口。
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
	// 独立构造时也连接即时与周期出口，不依赖 StudioService 的装配顺序。
	if registry != nil && bus != nil {
		registry.SetBroadcasterIfUnset(func(sessions []model.ActiveSessionNodeState) {
			bus.Emit(EventTopology, sessions)
		})
	}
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
