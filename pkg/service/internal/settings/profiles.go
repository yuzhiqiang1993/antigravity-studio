package settings

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/relay"
)

// ProfileSnapshot 只给原生差异预览提供开关、引用及可读名称，不把完整配置带到 UI。
type ProfileSnapshot struct {
	model.SettingsProfiles
	ConfigRevision              int64
	Current                     model.SettingsProfile
	Blocked                     map[string]error
	ProviderNames, AccountNames map[string]string
}

func checkProfileProxy(p model.SettingsProfile, c *model.AppConfig, gatewayPort int) error {
	out := p.Outbound
	if !out.Valid() || out.Mode == model.OutboundProxyModeManual &&
		(network.IsSelfProxyEndpoint(out.Host, out.Port, gatewayPort) ||
			network.IsSelfProxyEndpoint(out.Host, out.Port, c.EffectiveGoProxyPort())) {
		return model.ErrProfileProxy
	}
	return nil
}

func (s *Service) Profiles(gatewayPort int) (*ProfileSnapshot, error) {
	book, err := s.Config.SettingsProfiles()
	if err != nil {
		return nil, err
	}
	cfg := s.GetConfig()
	v := &ProfileSnapshot{SettingsProfiles: book, ConfigRevision: cfg.ConfigRevision, Current: model.CaptureSettingsProfile(&cfg),
		Blocked: make(map[string]error), ProviderNames: make(map[string]string), AccountNames: make(map[string]string)}
	if !v.Current.Outbound.Valid() {
		return nil, model.ErrProfileProxy
	}
	for name, p := range book.Profiles {
		err := checkProfileProxy(p, &cfg, gatewayPort)
		if err == nil {
			err = p.CheckReferences(v.Current, cfg.OutboundProxy)
		}
		if err != nil {
			v.Blocked[name] = err
		}
	}
	for _, provider := range cfg.Providers {
		v.ProviderNames[provider.ID] = provider.Name
	}
	if s.Accounts != nil {
		for _, account := range s.Accounts.AccountsSnapshotReadOnly() {
			v.AccountNames[account.ID] = account.Profile.Email
		}
	}
	return v, nil
}

func (s *Service) SaveProfile(name string, version [32]byte, revision int64, gatewayPort int) error {
	cfg := s.GetConfig()
	if cfg.ConfigRevision != revision {
		return relay.ErrConfigConflict
	}
	p := model.CaptureSettingsProfile(&cfg)
	if err := checkProfileProxy(p, &cfg, gatewayPort); err != nil {
		return err
	}
	if err := p.CheckReferences(p, cfg.OutboundProxy); err != nil {
		return err
	}
	return s.Config.UpdateSettingsProfile(version, name, &p)
}

// ApplyProfile 重新读取本机方案并校验两份版本，不接受界面回传配置。
// 复用 SaveConfig 的落盘前版本校验、托盘/调度校验以及配置生效通知。
func (s *Service) ApplyProfile(name string, version [32]byte, revision int64, gatewayPort int) error {
	book, err := s.Config.SettingsProfiles()
	if err != nil {
		return err
	}
	p, ok := book.Profiles[name]
	if !ok || book.Revision != version {
		return model.ErrProfileConflict
	}
	cfg := s.GetConfig()
	if cfg.ConfigRevision != revision {
		return relay.ErrConfigConflict
	}
	if err := checkProfileProxy(p, &cfg, gatewayPort); err != nil {
		return err
	}
	if err := p.ApplyTo(&cfg); err != nil {
		return err
	}
	return s.SaveConfig(cfg)
}
