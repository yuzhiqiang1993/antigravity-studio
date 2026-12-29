package service

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/relay"
)

var (
	ErrConfigConflict                = relay.ErrConfigConflict
	ErrRelayRequiresMultipleAccounts = relay.ErrRelayRequiresMultipleAccounts
	ErrRelayPoolEmpty                = relay.ErrRelayPoolEmpty
	ErrRelayHostOnlyPool             = relay.ErrRelayHostOnlyPool
)

func (s *StudioService) relay() *relay.Coordinator {
	if s == nil {
		return nil
	}
	if s.relaySvc != nil {
		return s.relaySvc
	}
	return s.buildRelayCoordinator()
}

func (s *StudioService) buildRelayCoordinator() *relay.Coordinator {
	if s == nil {
		return nil
	}
	r := &relay.Coordinator{
		Accounts: s.accountStore, Config: s.configStore, Pool: s.accountPool, Hosts: s.hostAccountSync,
		Poller: s.quotaPoller, Update: s.updateConfigWithAccounts,
	}
	if s.eventBus != nil {
		r.Emit = s.eventBus.EmitAccountPoolServingChanged
	}
	return r
}

func (s *StudioService) enforceRelayAccountCountGuard() { s.relay().Enforce() }

// EligibleRelayMember 对脱敏后的账号判断成员资格，手动排除名单由当前配置或界面草稿决定。
func EligibleRelayMember(account model.AccountInfo, snap *model.AccountQuotaSnapshot) bool {
	return relay.EligibleMember(account, snap)
}

// SetRelayConfig 按读取时的配置版本更新调度策略，拒绝覆盖已提交的新配置。
func (s *StudioService) SetRelayConfig(config model.AccountPoolRelayConfig, expectedRevision int64) error {
	return s.relay().SetRelayConfig(config, expectedRevision)
}
