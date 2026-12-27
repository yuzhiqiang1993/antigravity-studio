package browsermgr

import (
	"context"
	"net"
	"reflect"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/browser"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 只在用户打开代理选择器时读取可选节点，密码本列表不探测端口。
func (s *Service) PasswordProxyHints() []model.LocalProxyHint {
	return browser.ScanLocalProxyHints(s.Config.ReadOnlySnapshot().OutboundProxy, s.Accounts.AccountsSnapshotReadOnly())
}

type PasswordProxyLabel struct {
	Name, Address string
}

// 密码本按 Profile 批量匹配本地监听名称，不逐行扫描或向界面传递认证信息。
func (s *Service) PasswordProxyLabels() map[string]PasswordProxyLabel {
	hints := browser.ReadClashListenerHints()
	if len(hints) == 0 {
		return nil
	}
	return passwordProxyLabels(s.Config.ReadOnlySnapshot(), s.Accounts.AccountsSnapshotReadOnly(), hints)
}

func passwordProxyLabels(cfg *model.AppConfig, accounts []model.AccountInfo, hints []model.LocalProxyHint) map[string]PasswordProxyLabel {
	byProfile := make(map[string]*model.AccountProxyConfig)
	for _, account := range accounts {
		target := cfg.ExternalBrowser.AccountBindings[account.ID]
		if target.Mode == model.BrowserTargetManagedProfile && !target.NeedsConfirmation {
			byProfile[target.ProfileID] = account.ProxyConfig
		}
	}
	labels := make(map[string]PasswordProxyLabel)
	for _, profile := range cfg.ExternalBrowser.ManagedProfiles {
		proxy := browser.ResolveEffectiveProxy("", profile.ProxyMode, profile.CustomProxy, byProfile[profile.ID], cfg.OutboundProxy)
		if proxy.Status != model.BrowserProxyStatusOK {
			continue
		}
		hint, ok := browser.MatchLocalProxyHint(hints, proxy.Host, proxy.Port)
		if !ok {
			continue
		}
		port := strconv.Itoa(proxy.Port)
		name := strings.TrimSpace(strings.TrimPrefix(hint.Label, port+" · "))
		if name != "" && !strings.Contains(name, "://") && !strings.ContainsAny(name, "@\r\n") {
			labels[profile.ID] = PasswordProxyLabel{Name: name, Address: net.JoinHostPort(proxy.Host, port)}
		}
	}
	return labels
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
