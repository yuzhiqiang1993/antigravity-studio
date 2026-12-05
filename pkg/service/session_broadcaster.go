package service

import (
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service/internal/sessionstate"
)

// SessionBroadcaster 在途会话拓扑状态广播器（转发至内部 sessionstate 子包）。
type SessionBroadcaster = sessionstate.SessionBroadcaster

// NewSessionBroadcaster 创建与 EventBus 拓扑事件绑定的在途会话广播器。
func NewSessionBroadcaster(registry *inflight.Registry, bus *EventBus) *SessionBroadcaster {
	var emit func([]model.ActiveSessionNodeState)
	if bus != nil {
		emit = func(sessions []model.ActiveSessionNodeState) {
			bus.Emit(EventTopology, sessions)
		}
	}
	return sessionstate.NewSessionBroadcaster(registry, emit)
}
