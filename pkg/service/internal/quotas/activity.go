package quotas

import (
	"maps"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/inflight"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const idleTrafficWindow = 30 * time.Minute

func (s *Service) activeIDs(accounts []model.AccountInfo) map[string]bool {
	if s.proxyServer == nil {
		return nil
	}
	reg := s.proxyServer.GetInFlightRegistry()
	if reg == nil {
		return nil
	}
	return reg.AccountActivity().IDs(accounts)
}

// PollingAccounts 仅在轮询实际需要账号凭据时复制匹配的账号，保持仓储顺序。
func (s *Service) PollingAccounts() []model.AccountInfo {
	accounts := s.accountStore.AccountsSnapshotReadOnly()
	ids := s.activeIDs(accounts)
	if len(ids) == 0 {
		return nil
	}
	active := make([]model.AccountInfo, 0, len(ids))
	for i := range accounts {
		if id := accounts[i].ID; ids[id] {
			active = append(active, store.SnapshotAccount(accounts[i]))
			delete(ids, id)
		}
	}
	return active
}

func (s *Service) BackgroundIdle(visible func() bool) bool {
	// 未绑定窗口桥接时不进入挂机降频。
	if s.proxyServer == nil || visible == nil || visible() {
		return false
	}
	if len(s.activeIDs(s.accountStore.AccountsSnapshotReadOnly())) != 0 {
		return false
	}
	last := s.proxyServer.LastTrafficTime()
	return !last.IsZero() && time.Since(last) >= idleTrafficWindow
}

// ActivityObserver 由在途注册表串行调用。仅在活跃账号集合变化时重排刷新时间。
func (s *Service) ActivityObserver() func([]model.ActiveSessionNodeState, func()) {
	var previous map[string]bool
	return func(sessions []model.ActiveSessionNodeState, wake func()) {
		active := inflight.SessionActivity(sessions).IDs(s.accountStore.AccountsSnapshotReadOnly())
		if maps.Equal(active, previous) {
			return
		}
		for id := range previous {
			if !active[id] {
				s.EmitQuotaRefreshState(id)
			}
		}
		for id := range active {
			if !previous[id] {
				s.EmitQuotaRefreshState(id)
			}
		}
		previous = active
		wake()
	}
}
