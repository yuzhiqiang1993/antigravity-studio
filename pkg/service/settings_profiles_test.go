package service

import (
	"errors"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func profileView(t *testing.T, s *StudioService) *DesktopSettingsProfileSnapshot {
	t.Helper()
	v, err := DesktopSettingsProfiles(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestDesktopProfilesGuardBothVersionsAndUseLiveConfig(t *testing.T) {
	s, paths := newRelayConfigService(t)
	if _, err := s.updateConfig(func(c *model.AppConfig) error {
		c.OutboundProxy.Mode = model.OutboundProxyModeDirect
		c.AccountPoolRelayConfig.Strategy = model.StrategyResetFirst
		c.ReduceMotion = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	original := profileView(t, s)
	if err := SaveDesktopSettingsProfile(s, "home", original); err != nil {
		t.Fatal(err)
	}
	saved := profileView(t, s)
	if saved.ConfigRevision != original.ConfigRevision {
		t.Fatal("saving a profile changed live settings")
	}
	if _, err := s.updateConfig(func(c *model.AppConfig) error {
		c.OutboundProxy.Mode = model.OutboundProxyModeSystem
		c.AccountPoolRelayConfig.Strategy = model.StrategyRoundRobin
		c.ReduceMotion = false
		c.ActivityRetentionDays = 14
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ApplyDesktopSettingsProfile(s, "home", saved); !errors.Is(err, ErrConfigConflict) {
		t.Fatal("stale preview", err)
	}
	if err := SaveDesktopSettingsProfile(s, "office", saved); !errors.Is(err, ErrConfigConflict) {
		t.Fatal("stale capture", err)
	}
	before := profileView(t, s)
	if err := SaveDesktopSettingsProfile(s, "office", before); err != nil {
		t.Fatal(err)
	}
	if err := ApplyDesktopSettingsProfile(s, "home", before); !errors.Is(err, model.ErrProfileConflict) {
		t.Fatal("changed file", err)
	}
	current := profileView(t, s)
	delete(current.Profiles, "home") // 服务端以磁盘内容为准。
	if err := ApplyDesktopSettingsProfile(s, "home", current); err != nil {
		t.Fatal(err)
	}
	disk, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	c := disk.Get()
	if c.OutboundProxy.Mode != model.OutboundProxyModeDirect || c.AccountPoolRelayConfig.Strategy != model.StrategyResetFirst ||
		!c.ReduceMotion || c.ActivityRetentionDays != 14 || c.ConfigRevision != current.ConfigRevision+1 {
		t.Fatal("failed to commit only profile fields once")
	}
	if err := DeleteDesktopSettingsProfile(s, "home", current); err != nil {
		t.Fatal(err)
	}
	if _, ok := profileView(t, s).Profiles["home"]; ok {
		t.Fatal("profile survived deletion")
	}
}

func TestDesktopProfilesRejectProxyLoopAndUnavailablePool(t *testing.T) {
	s, _ := newRelayConfigService(t)
	v := profileView(t, s)
	dst := v.Current
	dst.Outbound = model.ProfileOutbound{Mode: model.OutboundProxyModeManual, Host: "127.0.0.1", Protocol: model.OutboundProxyProtocolHTTP, Port: s.gatewayPort()}
	if err := s.configStore.UpdateSettingsProfile(v.Revision, "loop", &dst); err != nil {
		t.Fatal(err)
	}
	v = profileView(t, s)
	if !errors.Is(v.Blocked["loop"], model.ErrProfileProxy) {
		t.Fatal("loop not reported before apply")
	}
	if err := ApplyDesktopSettingsProfile(s, "loop", v); !errors.Is(err, model.ErrProfileProxy) {
		t.Fatal("loop accepted", err)
	}
	dst = v.Current
	dst.Relay.Enabled = true
	dst.Relay.ExcludedAccountIDs = []string{"account-a", "account-b"}
	dst.ReduceMotion = !dst.ReduceMotion
	if err := s.configStore.UpdateSettingsProfile(v.Revision, "empty", &dst); err != nil {
		t.Fatal(err)
	}
	if err := ApplyDesktopSettingsProfile(s, "empty", profileView(t, s)); !errors.Is(err, ErrRelayPoolEmpty) {
		t.Fatal("relay guard", err)
	}
	if s.GetConfig().ConfigRevision != v.ConfigRevision {
		t.Fatal("rejected draft changed config")
	}
}
