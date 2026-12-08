package network

import (
	"context"
	"net"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestParseMultiClientSystemLaunchProxies(t *testing.T) {
	t.Run("macOS scutil split HTTP and HTTPS ports", func(t *testing.T) {
		scutil := `
<dictionary> {
  HTTPEnable : 1
  HTTPProxy : 127.0.0.1
  HTTPPort : 8001
  HTTPSEnable : 1
  HTTPSProxy : 127.0.0.1
  HTTPSPort : 8002
  SOCKSEnable : 1
  SOCKSProxy : 127.0.0.1
  SOCKSPort : 6153
}`
		ep := parseMacLaunchProxyEndpoints(scutil)
		if ep.httpEndpoint == nil || ep.httpEndpoint.Port != 8001 {
			t.Fatalf("unexpected mac HTTP endpoint: %+v", ep.httpEndpoint)
		}
		if ep.httpsEndpoint == nil || ep.httpsEndpoint.Port != 8002 {
			t.Fatalf("unexpected mac HTTPS endpoint: %+v", ep.httpsEndpoint)
		}
	})

	t.Run("macOS scutil HTTPS-only does not invent HTTP port", func(t *testing.T) {
		scutil := `
<dictionary> {
  HTTPEnable : 0
  HTTPProxy : 127.0.0.1
  HTTPPort : 7890
  HTTPSEnable : 1
  HTTPSProxy : 127.0.0.1
  HTTPSPort : 10809
}`
		ep := parseMacLaunchProxyEndpoints(scutil)
		if ep.httpEndpoint != nil {
			t.Fatalf("disabled HTTP proxy must be nil, got %+v", ep.httpEndpoint)
		}
		if ep.httpsEndpoint == nil || ep.httpsEndpoint.Port != 10809 {
			t.Fatalf("unexpected mac HTTPS endpoint: %+v", ep.httpsEndpoint)
		}
	})

	t.Run("Windows registry with scheme prefix, ftp and split ports", func(t *testing.T) {
		reg := `
HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Internet Settings
    ProxyEnable    REG_DWORD    0x1
    ProxyServer    REG_SZ    ftp=127.0.0.1:2121;http=127.0.0.1:8001;https=http://127.0.0.1:8002;socks=127.0.0.1:10808
`
		ep := parseWindowsLaunchProxyEndpoints(reg)
		if ep.httpEndpoint == nil || ep.httpEndpoint.Port != 8001 {
			t.Fatalf("unexpected windows HTTP endpoint: %+v", ep.httpEndpoint)
		}
		if ep.httpsEndpoint == nil || ep.httpsEndpoint.Port != 8002 {
			t.Fatalf("unexpected windows HTTPS endpoint: %+v", ep.httpsEndpoint)
		}

		// 同时验证 parseWindowsSystemProxies 不会把 ftp= 当成 HTTP 代理。
		systemList := parseWindowsSystemProxies(reg)
		for _, item := range systemList {
			if item.Port == 2121 {
				t.Fatalf("ftp proxy port must not be parsed into system proxy list: %+v", systemList)
			}
		}
	})

	t.Run("Windows unified http:// prefix and disabled registry", func(t *testing.T) {
		regUnified := `
    ProxyEnable    REG_DWORD    0x1
    ProxyServer    REG_SZ    http://127.0.0.1:10809
`
		ep := parseWindowsLaunchProxyEndpoints(regUnified)
		if ep.httpEndpoint == nil || ep.httpEndpoint.Port != 10809 || ep.httpsEndpoint == nil || ep.httpsEndpoint.Port != 10809 {
			t.Fatalf("unexpected unified windows endpoints: %+v", ep)
		}

		regDisabled := `
    ProxyEnable    REG_DWORD    0x0
    ProxyServer    REG_SZ    127.0.0.1:10809
`
		if disabled := parseWindowsLaunchProxyEndpoints(regDisabled); disabled.httpEndpoint != nil || disabled.httpsEndpoint != nil {
			t.Fatalf("disabled windows proxy must be empty: %+v", disabled)
		}
	})

	t.Run("Linux gsettings manual vs none", func(t *testing.T) {
		manual := `
org.gnome.system.proxy mode 'manual'
org.gnome.system.proxy.http host '127.0.0.1'
org.gnome.system.proxy.http port 6152
org.gnome.system.proxy.https host '127.0.0.1'
org.gnome.system.proxy.https port 6153
`
		ep := parseLinuxLaunchProxyEndpoints(manual)
		if ep.httpEndpoint == nil || ep.httpEndpoint.Port != 6152 || ep.httpsEndpoint == nil || ep.httpsEndpoint.Port != 6153 {
			t.Fatalf("unexpected linux endpoints: %+v", ep)
		}
	})
}

func TestResolveHostLaunchProxyTargetsNeverFallsBackToDefault7890(t *testing.T) {
	ctx := context.Background()
	alwaysReachable := func(context.Context, string) bool { return true }
	noSystem := func() nativeLaunchProxyEndpoints { return nativeLaunchProxyEndpoints{} }

	// 默认配置在 auto 模式下即使保留了 Host=127.0.0.1 Port=7890，在无系统/环境代理时绝不能注入 7890。
	autoDefaultCfg := model.OutboundProxyConfig{
		Mode:     model.OutboundProxyModeAuto,
		Protocol: model.OutboundProxyProtocolHTTP,
		Host:     "127.0.0.1",
		Port:     7890,
	}
	gotEmpty := resolveHostLaunchProxyTargets(ctx, autoDefaultCfg, nil, 8321, noSystem, alwaysReachable)
	if gotEmpty.Status != HostLaunchProxyStatusUnavailable || gotEmpty.HTTPProxyURL != "" || gotEmpty.HTTPSProxyURL != "" {
		t.Fatalf("auto mode must never fall back to default 7890, got %+v", gotEmpty)
	}

	// 系统代理为 Surge 6152 时必须读取 6152，而不是 7890。
	surgeNative := func() nativeLaunchProxyEndpoints {
		return nativeLaunchProxyEndpoints{
			httpEndpoint:  &model.NetworkProxyEndpoint{Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 6152},
			httpsEndpoint: &model.NetworkProxyEndpoint{Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 6152},
		}
	}
	gotSurge := resolveHostLaunchProxyTargets(ctx, autoDefaultCfg, nil, 8321, surgeNative, alwaysReachable)
	if gotSurge.Status != HostLaunchProxyStatusInjected || gotSurge.HTTPProxyURL != "http://127.0.0.1:6152" || gotSurge.HTTPSProxyURL != "http://127.0.0.1:6152" {
		t.Fatalf("expected Surge port 6152, got %+v", gotSurge)
	}
}

func TestResolveHostLaunchProxyTargetsSafetyGuardsAndProbe(t *testing.T) {
	ctx := context.Background()
	alwaysReachable := func(context.Context, string) bool { return true }
	noSystem := func() nativeLaunchProxyEndpoints { return nativeLaunchProxyEndpoints{} }

	// direct 模式直接跳过
	if got := resolveHostLaunchProxyTargets(ctx, model.OutboundProxyConfig{Mode: model.OutboundProxyModeDirect}, nil, 8321, noSystem, alwaysReachable); got.Status != HostLaunchProxyStatusDirect {
		t.Fatalf("expected direct skip, got %+v", got)
	}

	// 手动代理带账密直接跳过
	authCfg := model.OutboundProxyConfig{
		Mode:     model.OutboundProxyModeManual,
		Protocol: model.OutboundProxyProtocolHTTP,
		Host:     "127.0.0.1",
		Port:     10809,
		Auth:     &model.ProxyAuth{Username: "u", Password: "p"},
	}
	if got := resolveHostLaunchProxyTargets(ctx, authCfg, nil, 8321, noSystem, alwaysReachable); got.Status != HostLaunchProxyStatusAuthSkipped {
		t.Fatalf("expected auth_skipped, got %+v", got)
	}

	// 环境代理带账密不剥离认证伪装为无认证代理
	authEnv := map[string]string{"HTTPS_PROXY": "http://user:pass@127.0.0.1:10809"}
	if got := resolveHostLaunchProxyTargets(ctx, model.OutboundProxyConfig{Mode: model.OutboundProxyModeAuto}, authEnv, 8321, noSystem, alwaysReachable); got.Status != HostLaunchProxyStatusUnavailable {
		t.Fatalf("authenticated env proxy must be skipped, got %+v", got)
	}

	// 真实 loopback TCP 探活（存活放行、关闭跳过）
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen loopback: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	manualCfg := model.OutboundProxyConfig{
		Mode:     model.OutboundProxyModeManual,
		Protocol: model.OutboundProxyProtocolHTTP,
		Host:     "127.0.0.1",
		Port:     port,
	}
	want := "http://" + ln.Addr().String()
	gotLive := resolveHostLaunchProxyTargets(ctx, manualCfg, nil, 8321, noSystem, probeProxyEndpointReachable)
	if gotLive.Status != HostLaunchProxyStatusInjected || gotLive.HTTPProxyURL != want || gotLive.HTTPSProxyURL != want {
		_ = ln.Close()
		t.Fatalf("expected live proxy %q, got %+v", want, gotLive)
	}
	_ = ln.Close()
	gotDead := resolveHostLaunchProxyTargets(ctx, manualCfg, nil, 8321, noSystem, probeProxyEndpointReachable)
	if gotDead.Status != HostLaunchProxyStatusUnavailable || gotDead.HTTPProxyURL != "" || gotDead.HTTPSProxyURL != "" {
		t.Fatalf("expected dead proxy skipped, got %+v", gotDead)
	}
}
