package controlplane

import (
	"fmt"
	"net/netip"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

// 只允许独立的地址字段，代理认证不通过 URL 传入，也不从桌面进程读取环境变量。
func checkProxyInput(host, user, password, env string) error {
	if env != "" {
		return fmt.Errorf("请使用新版 studioctl 或 MCP 在调用端读取代理密码")
	}
	if password != "" && strings.TrimSpace(user) == "" {
		return fmt.Errorf("提供代理密码时也需要用户名")
	}
	h := strings.TrimSpace(host)
	if _, err := netip.ParseAddr(strings.Trim(h, "[]")); err != nil && strings.ContainsAny(h, "@:/?#[]\\ \t\r\n%") {
		return fmt.Errorf("代理主机只能是域名或 IP，端口和认证需单独填写")
	}
	return nil
}

func accountProxyDraft(s *Service, in AccountProxyInput) (*model.AccountProxyConfig, error) {
	if err := checkProxyInput(in.Host, in.Username, in.Password, in.PasswordEnv); err != nil {
		return nil, err
	}
	cfg := &model.AccountProxyConfig{Enabled: true, Protocol: in.Protocol, Host: in.Host, Port: in.Port, Username: &in.Username, Password: &in.Password}
	return network.NormalizeAccountProxyConfig(cfg, s.GatewayPort())
}

// ApplyAccountProxy 设置或清除账号专属代理，并返回脱敏后的账号摘要。
func ApplyAccountProxy(s *Service, in AccountProxyInput) (model.ControlAccountSummary, error) {
	acc, err := findControlAccount(s, in.Target)
	if err != nil {
		return model.ControlAccountSummary{}, err
	}
	var cfg *model.AccountProxyConfig
	var before *model.AccountInfo
	if in.Enabled {
		cfg, err = accountProxyDraft(s, in)
		if err != nil {
			return model.ControlAccountSummary{}, err
		}
		if in.TestBeforeSave {
			if err := verifiedProxy(s.TestAccountProxy(acc.ID, *cfg)); err != nil {
				return model.ControlAccountSummary{}, err
			}
			before = &acc
		}
	} else if in.TestBeforeSave || in.Protocol != "" || in.Host != "" || in.Port != 0 || in.Username != "" || in.Password != "" || in.PasswordEnv != "" {
		return model.ControlAccountSummary{}, fmt.Errorf("清除专属代理时请勿同时指定新的代理参数")
	}
	if err := s.SaveAccountProxy(acc.ID, cfg, before); err != nil {
		return model.ControlAccountSummary{}, err
	}
	return accountSummaryByID(s, acc.ID)
}

// TestAccountProxy 不传代理参数时仅测试该账号已保存的专属代理。
func TestAccountProxy(s *Service, in AccountProxyInput) (*model.OutboundProxyTestResult, error) {
	acc, err := findControlAccount(s, in.Target)
	if err != nil {
		return nil, err
	}
	if in.Host == "" && in.Port == 0 && in.Protocol == "" && in.Username == "" && in.Password == "" && in.PasswordEnv == "" {
		if acc.ProxyConfig == nil || !acc.ProxyConfig.Enabled {
			return nil, fmt.Errorf("此账号使用全局出站设置，没有专属代理")
		}
		return s.TestAccountProxy(acc.ID, *acc.ProxyConfig)
	}
	cfg, err := accountProxyDraft(s, in)
	if err != nil {
		return nil, err
	}
	return s.TestAccountProxy(acc.ID, *cfg)
}

// ApplyOutboundProxy 只在锁内合并传入字段，保存成功后驱逐旧代理连接。
func ApplyOutboundProxy(s *Service, in OutboundProxyInput) (model.OutboundProxyConfig, error) {
	var changed bool
	port := s.GatewayPort()
	var original model.OutboundProxyConfig
	if in.TestBeforeSave {
		original = s.GetConfig().OutboundProxy
		candidate, err := draftOutbound(original, in, port)
		if err != nil {
			return model.OutboundProxyConfig{}, err
		}
		if err := verifiedProxy(s.TestOutboundProxy(candidate)); err != nil {
			return model.OutboundProxyConfig{}, err
		}
	}
	saved, err := s.UpdateConfig(func(c *model.AppConfig) error {
		next, err := draftOutbound(c.OutboundProxy, in, port)
		if err != nil {
			return err
		}
		if in.TestBeforeSave && !original.Equal(c.OutboundProxy) {
			return fmt.Errorf("测试期间代理已变更，请重新检查")
		}
		changed = !c.OutboundProxy.Equal(next)
		c.OutboundProxy = next
		return nil
	})
	if err != nil {
		return model.OutboundProxyConfig{}, err
	}
	if changed && s.Clients != nil {
		s.Clients.InvalidateGlobalPool()
	}
	return saved.OutboundProxy, nil
}

func TestOutboundProxy(s *Service, in OutboundProxyInput) (*model.OutboundProxyTestResult, error) {
	cfg, err := draftOutbound(s.GetConfig().OutboundProxy, in, s.GatewayPort())
	if err != nil {
		return nil, err
	}
	return s.TestOutboundProxy(cfg)
}

func draftOutbound(current model.OutboundProxyConfig, in OutboundProxyInput, gatewayPort int) (model.OutboundProxyConfig, error) {
	next := current
	if err := checkProxyInput(in.Host, in.Username, in.Password, in.PasswordEnv); err != nil {
		return current, err
	}
	if in.Mode != "" {
		next.Mode = strings.ToLower(strings.TrimSpace(in.Mode))
	}
	switch next.Mode {
	case model.OutboundProxyModeAuto, model.OutboundProxyModeSystem, model.OutboundProxyModeDirect, model.OutboundProxyModeManual:
	default:
		return current, fmt.Errorf("代理模式应为 auto、system、direct 或 manual")
	}
	if in.Protocol != "" {
		next.Protocol = strings.ToLower(strings.TrimSpace(in.Protocol))
	}
	if in.Host != "" {
		next.Host = strings.TrimSpace(in.Host)
	}
	if in.Port != 0 {
		next.Port = in.Port
	}
	if in.Fallback != nil {
		next.FallbackToDirect = *in.Fallback
	}
	if next.Mode == model.OutboundProxyModeManual || in.Protocol != "" || in.Host != "" || in.Port != 0 {
		if next.Protocol == "" {
			next.Protocol = model.OutboundProxyProtocolHTTP
		}
		if _, err := network.NormalizeAccountProxyConfig(&model.AccountProxyConfig{Enabled: true, Protocol: next.Protocol, Host: next.Host, Port: next.Port}, gatewayPort); err != nil {
			return current, err
		}
	}
	if (in.Host != "" || in.Port != 0 || in.Protocol != "") && next.Mode != model.OutboundProxyModeManual {
		return current, fmt.Errorf("填写地址时需要指定手动模式 manual")
	}
	if in.ClearAuth && (in.Username != "" || in.Password != "") {
		return current, fmt.Errorf("不能同时清除和设置代理认证")
	}
	if in.ClearAuth || !strings.EqualFold(current.Host, next.Host) || current.Port != next.Port || current.Protocol != next.Protocol {
		next.Auth = nil
	}
	if user := strings.TrimSpace(in.Username); user != "" {
		if next.Mode != model.OutboundProxyModeManual {
			return current, fmt.Errorf("请先指定手动代理地址")
		}
		next.Auth = &model.ProxyAuth{Username: user, Password: in.Password}
	}
	return next, nil
}

// 验证和落盘分开，网络请求不占用配置写锁。
func verifiedProxy(result *model.OutboundProxyTestResult, err error) error {
	if err != nil || result == nil || !result.Success || result.FellBackToDirect {
		return fmt.Errorf("指定线路测试未通过，原代理设置未更改")
	}
	if !result.SessionVerified {
		return fmt.Errorf("线路可达但未验证账号会话，原代理设置未更改")
	}
	return nil
}
