package browsermgr

import (
	"context"
	"reflect"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/browser"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 只在用户打开代理选择器时读取可选节点，密码本列表不探测端口。
func (s *Service) PasswordProxyHints() []model.LocalProxyHint {
	return browser.ScanLocalProxyHints(s.Config.ReadOnlySnapshot().OutboundProxy, s.Accounts.AccountsSnapshotReadOnly())
}

// 复用登录时的身份核对，再单独提交目标 Profile 的代理字段。不会切换运行中的浏览器。
func (s *Service) SetPasswordProxy(ctx context.Context, email, accountID string, target model.BrowserLaunchTarget, expected model.ManagedBrowserProfile, mode string, custom *model.BrowserCustomProxy) error {
	cfg := s.Config.Get()
	env, err := s.passwordEnvironment(ctx, cfg)
	if err != nil {
		return errPasswordProfile
	}
	if err = validatePasswordProxy(env, s.Accounts.AccountsSnapshotReadOnly(), email, accountID, target, expected.ID); err != nil {
		return err
	}
	return s.saveBrowserConfig(func(current *model.ExternalBrowserConfig) error {
		if ctx.Err() != nil || !reflect.DeepEqual(current.AccountBindings, cfg.ExternalBrowser.AccountBindings) {
			return errPasswordProfile
		}
		return setProfileProxy(current, expected, mode, custom)
	})
}

func validatePasswordProxy(env model.BrowserEnvironmentSnapshot, accounts []model.AccountInfo, email, id string, target model.BrowserLaunchTarget, profileID string) error {
	expected := model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: profileID}
	if _, err := passwordLaunch(env, model.AppConfig{}, accounts, email, id, target, expected); err != nil {
		return err
	}
	for _, p := range env.ManagedProfiles {
		if p.ID == profileID && p.BrowserEngine == model.BrowserEngineChromium {
			return nil
		}
	}
	return errPasswordProfile
}

func setProfileProxy(cfg *model.ExternalBrowserConfig, expected model.ManagedBrowserProfile, mode string, custom *model.BrowserCustomProxy) error {
	idx := findManagedProfileIndex(cfg.ManagedProfiles, expected.ID)
	if idx < 0 || !reflect.DeepEqual(cfg.ManagedProfiles[idx], expected) || model.NormalizeBrowserProxyMode(mode) != mode {
		return errPasswordProfile
	}
	next, cp, err := normalizeProxyInput(mode, custom)
	if err != nil {
		return errPasswordProfile
	}
	p := &cfg.ManagedProfiles[idx]
	p.ProxyMode, p.CustomProxy, p.UpdatedAt = next, cp, nowMillis()
	return nil
}
