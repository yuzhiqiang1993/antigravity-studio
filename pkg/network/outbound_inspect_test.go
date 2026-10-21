package network

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestInspectOutboundProxyRoutes(t *testing.T) {
	env := map[string]string{
		"HTTPS_PROXY": "http://127.0.0.1:7890",
	}
	auto := InspectOutboundProxy(model.OutboundProxyConfig{
		Mode: model.OutboundProxyModeAuto, FallbackToDirect: true,
	}, env, 0)
	if auto.EnvironmentProxy == nil || auto.EnvironmentProxy.Port != 7890 || !auto.DirectEnabled {
		t.Fatalf("auto inspection = %+v", auto)
	}

	systemBlocked := InspectOutboundProxy(model.OutboundProxyConfig{
		Mode: model.OutboundProxyModeSystem, FallbackToDirect: false,
	}, env, 0)
	if systemBlocked.DirectEnabled {
		t.Fatalf("system without fallback must not claim direct: %+v", systemBlocked)
	}

	direct := InspectOutboundProxy(model.OutboundProxyConfig{
		Mode: model.OutboundProxyModeDirect,
	}, env, 0)
	if !direct.DirectEnabled || len(direct.EffectiveProxies) != 0 {
		t.Fatalf("direct inspection = %+v", direct)
	}
}

func TestInspectOutboundProxyManualAndSocks(t *testing.T) {
	inspection := InspectOutboundProxy(model.OutboundProxyConfig{
		Mode: model.OutboundProxyModeManual, Protocol: model.OutboundProxyProtocolSOCKS5,
		Host: "127.0.0.1", Port: 1080, FallbackToDirect: true,
	}, map[string]string{"ALL_PROXY": "socks5://127.0.0.1:1080"}, 0)
	if len(inspection.EffectiveProxies) != 1 {
		t.Fatalf("effective proxies = %+v", inspection.EffectiveProxies)
	}
	got := inspection.EffectiveProxies[0]
	if got.Protocol != model.OutboundProxyProtocolSOCKS5 || got.Port != 1080 {
		t.Fatalf("manual endpoint = %+v", got)
	}
	if !inspection.DirectEnabled {
		t.Fatal("manual fallback should keep direct enabled")
	}
}

func TestInspectOutboundProxyExcludesStudioSelfProxy(t *testing.T) {
	environment := map[string]string{
		"HTTPS_PROXY": "http://127.0.0.1:8345",
	}
	inspection := inspectOutboundProxy(model.OutboundProxyConfig{
		Mode: model.OutboundProxyModeAuto, FallbackToDirect: true,
	}, environment, 8345, func() []model.NetworkProxyEndpoint { return nil })

	if inspection.EnvironmentProxy != nil {
		t.Fatalf("self environment proxy must be excluded: %+v", inspection.EnvironmentProxy)
	}
	if len(inspection.EffectiveProxies) != 0 {
		t.Fatalf("self proxy must not remain effective: %+v", inspection.EffectiveProxies)
	}
	if !inspection.DirectEnabled {
		t.Fatal("auto mode must keep direct available")
	}
}

func TestInspectOutboundProxyKeepsDifferentPortOnLoopback(t *testing.T) {
	inspection := inspectOutboundProxy(model.OutboundProxyConfig{
		Mode: model.OutboundProxyModeSystem, FallbackToDirect: false,
	}, map[string]string{
		"HTTPS_PROXY": "http://127.0.0.1:7890",
	}, 8345, func() []model.NetworkProxyEndpoint { return nil })

	if inspection.EnvironmentProxy == nil || inspection.EnvironmentProxy.Port != 7890 {
		t.Fatalf("non-self proxy must remain available: %+v", inspection)
	}
	if len(inspection.EffectiveProxies) != 0 {
		t.Fatalf("system mode must not consume environment proxy: %+v", inspection.EffectiveProxies)
	}
}

func TestParseMacSystemProxies(t *testing.T) {
	output := `<dictionary> {
  HTTPEnable : 1
  HTTPPort : 7890
  HTTPProxy : 127.0.0.1
  HTTPSEnable : 1
  HTTPSPort : 7890
  HTTPSProxy : 127.0.0.1
  SOCKSEnable : 1
  SOCKSPort : 1080
  SOCKSProxy : 127.0.0.1
}`
	got := parseMacSystemProxies(output)
	if len(got) != 2 {
		t.Fatalf("mac endpoints = %+v", got)
	}
	if got[0].Protocol != model.OutboundProxyProtocolHTTP || got[0].Port != 7890 {
		t.Fatalf("mac http endpoint = %+v", got[0])
	}
	if got[1].Protocol != model.OutboundProxyProtocolSOCKS5 || got[1].Port != 1080 {
		t.Fatalf("mac socks endpoint = %+v", got[1])
	}
}

func TestParseWindowsSystemProxies(t *testing.T) {
	output := `HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Internet Settings
    ProxyEnable    REG_DWORD    0x1
    ProxyServer    REG_SZ       http=127.0.0.1:7890;socks=127.0.0.1:1080`
	got := parseWindowsSystemProxies(output)
	if len(got) != 2 || got[0].Port != 7890 || got[1].Protocol != model.OutboundProxyProtocolSOCKS5 {
		t.Fatalf("windows endpoints = %+v", got)
	}
}

func TestParseWindowsSystemProxySingleHostPort(t *testing.T) {
	output := `HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Internet Settings
    ProxyEnable    REG_DWORD    0x1
    ProxyServer    REG_SZ       127.0.0.1:7890`
	got := parseWindowsSystemProxies(output)
	if len(got) != 1 || got[0].Host != "127.0.0.1" || got[0].Port != 7890 {
		t.Fatalf("windows host endpoint = %+v", got)
	}
}
