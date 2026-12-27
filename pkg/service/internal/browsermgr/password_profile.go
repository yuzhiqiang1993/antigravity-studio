package browsermgr

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/browser"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var errPasswordProfile = errors.New("select an available matching browser profile")

// 只读选择器不认领共享目录、不修改账号绑定、不探测代理。校验和启动共用一份配置。
func (s *Service) passwordEnvironment(ctx context.Context, cfg model.AppConfig) (model.BrowserEnvironmentSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return model.BrowserEnvironmentSnapshot{}, err
	}
	root := strings.TrimSpace(cfg.ExternalBrowser.ProfilesRootDir)
	if root == "" {
		root = s.defaultProfilesRoot()
	}
	return s.environment(ctx, false, filepath.Clean(root), cfg)
}

func (s *Service) PasswordProfiles(ctx context.Context) (model.BrowserEnvironmentSnapshot, error) {
	return s.passwordEnvironment(ctx, s.Config.Get())
}

// PasswordProfile 只接受现存的托管或系统 Profile。没有账号关联时也不隐式继承其他账号的代理。
func PasswordProfile(env model.BrowserEnvironmentSnapshot, email, accountID string, profile model.BrowserLaunchTarget) (model.BrowserLaunchTarget, bool) {
	if profile.Mode == "" && accountID != "" {
		profile = env.AccountBindings[accountID]
	}
	if normalized, err := model.NormalizeBrowserLaunchTarget(profile); profile.NeedsConfirmation || err != nil || normalized != profile {
		return profile, false
	}
	for id, bound := range env.AccountBindings {
		unconfirmed := bound.NeedsConfirmation
		bound.NeedsConfirmation = false
		if bound == profile && (id != accountID || unconfirmed) {
			return profile, false
		}
	}
	matches := func(detected string) bool {
		return strings.TrimSpace(detected) == "" || strings.EqualFold(strings.TrimSpace(detected), email)
	}
	switch profile.Mode {
	case model.BrowserTargetManagedProfile:
		for _, p := range env.ManagedProfiles {
			if p.ID == profile.ProfileID && p.ID != "" && p.BrowserAvailable && !p.NeedsBrowser && matches(p.DetectedEmail) {
				return profile, true
			}
		}
	case model.BrowserTargetSystemProfile:
		for _, p := range env.SystemProfiles {
			if p.BrowserID == profile.BrowserID && p.ProfileDirectory == profile.ProfileDirectory && p.ProfileDirectory != "" && matches(p.DetectedEmail) {
				return profile, true
			}
		}
	}
	return profile, false
}

func passwordLaunch(env model.BrowserEnvironmentSnapshot, cfg model.AppConfig, accounts []model.AccountInfo, email, accountID string, profile, expected model.BrowserLaunchTarget) (browser.OpenOptions, error) {
	target, ok := PasswordProfile(env, email, accountID, profile)
	if !ok || target != expected {
		return browser.OpenOptions{}, errPasswordProfile
	}
	opts := browser.OpenOptions{Config: cfg.ExternalBrowser, ProfilesRoot: env.ProfilesRootDir, ExplicitTarget: &target,
		AccountID: accountID, GlobalOutbound: cfg.OutboundProxy, DisableFallbk: true}
	if accountID == "" {
		return opts, nil
	}
	for _, a := range accounts {
		if a.ID == accountID && strings.EqualFold(strings.TrimSpace(a.Profile.Email), email) {
			opts.AccountProxy, opts.AccountEmail = a.ProxyConfig, strings.TrimSpace(a.Profile.Email)
			return opts, nil
		}
	}
	return browser.OpenOptions{}, errPasswordProfile
}

func (s *Service) OpenPasswordProfile(ctx context.Context, email, accountID string, profile, expected model.BrowserLaunchTarget) error {
	cfg := s.Config.Get()
	env, err := s.passwordEnvironment(ctx, cfg)
	if err != nil {
		return errPasswordProfile
	}
	opts, err := passwordLaunch(env, cfg, s.Accounts.AccountsSnapshotReadOnly(), email, accountID, profile, expected)
	if err != nil || ctx.Err() != nil {
		return errPasswordProfile
	}
	opts.FingerprintDaemons = s.Coord.DaemonRegistry()
	result, err := browser.OpenURL(ctx, "https://accounts.google.com/", opts)
	if err != nil || !result.Opened || result.UsedFallback {
		return errPasswordProfile
	}
	return nil
}
