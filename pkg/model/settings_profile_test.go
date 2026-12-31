package model

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestSettingsProfileRoundTripIsSelective(t *testing.T) {
	cfg := AppConfig{
		OutboundProxy: OutboundProxyConfig{Mode: OutboundProxyModeManual, Protocol: OutboundProxyProtocolHTTP,
			Host: "proxy.example.test", Port: 1024, Auth: &ProxyAuth{"private-user", "private-pass"}},
		AccountPoolRelayConfig:          DefaultAccountPoolRelayConfig(),
		Providers:                       []Provider{{ID: "p", Protocol: "openai", BaseURL: "https://private-host", APIKey: new("private-key"), Headers: map[string]string{"x": "private-header"}, Enabled: true}},
		ProviderModelBindings:           []ProviderModelBinding{{BindingID: "b", ProviderConfigID: "p", ProviderModelID: "alpha", Enabled: true}},
		ModelRouteVariants:              []ModelRouteVariant{{VariantID: "v", BindingID: new("b"), CatalogModelID: "alpha", Enabled: true}},
		DisabledOfficialCatalogModelIDs: []string{"beta"}, ReduceMotion: true,
	}
	cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"a"}
	p := CaptureSettingsProfile(&cfg)
	data, err := json.Marshal(p)
	if err != nil || strings.Contains(string(data), "private-") {
		t.Fatal("profile contains secrets or cannot be encoded")
	}
	var saved SettingsProfile
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	cfg.OutboundProxy.Mode = OutboundProxyModeDirect
	cfg.OutboundProxy.Auth.Password = "rotated"
	cfg.ActivityRetentionDays = 23
	cfg.DisabledOfficialCatalogModelIDs[0] = "gamma"
	cfg.AccountPoolRelayConfig.ExcludedAccountIDs[0] = "z"
	cfg.Providers[0].Enabled = false
	cfg.ProviderModelBindings[0].Enabled = false
	cfg.ModelRouteVariants[0].Enabled = false
	cfg.Providers = append(cfg.Providers, Provider{ID: "new", Enabled: true})
	cfg.ReduceMotion = false
	if p.DisabledOfficial[0] != "beta" || p.Relay.ExcludedAccountIDs[0] != "a" {
		t.Fatal("snapshot aliases live settings")
	}
	if err := saved.ApplyTo(&cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.OutboundProxy.Mode != OutboundProxyModeManual || cfg.OutboundProxy.Auth.Password != "rotated" || cfg.ActivityRetentionDays != 23 ||
		!cfg.ReduceMotion || !cfg.Providers[0].Enabled || !cfg.Providers[1].Enabled || !cfg.ProviderModelBindings[0].Enabled || !cfg.ModelRouteVariants[0].Enabled {
		t.Fatal("failed to restore the saved flags or clobbered unrelated changes")
	}
	saved.Relay.ExcludedAccountIDs[0] = "modified"
	saved.DisabledOfficial[0] = "modified"
	if cfg.DisabledOfficialCatalogModelIDs[0] != "beta" || cfg.AccountPoolRelayConfig.ExcludedAccountIDs[0] != "a" {
		t.Fatal("restored config aliases profile")
	}
}

func TestSettingsProfileStaleReferencesFailBeforeMutation(t *testing.T) {
	cfg := AppConfig{
		OutboundProxy:         OutboundProxyConfig{Mode: OutboundProxyModeManual, Protocol: OutboundProxyProtocolSOCKS5, Host: "::1", Port: 1080, Auth: &ProxyAuth{Username: "user"}},
		ProviderModelBindings: []ProviderModelBinding{{BindingID: "binding", ProviderConfigID: "one", ProviderModelID: "model"}},
	}
	p := CaptureSettingsProfile(&cfg)
	p.Lightweight = true
	cfg.ProviderModelBindings[0].ProviderConfigID = "two"
	if err := p.ApplyTo(&cfg); !errors.Is(err, ErrProfileReference) || cfg.LightweightMode {
		t.Fatal("rebound model was accepted", err)
	}
	cfg.ProviderModelBindings = nil
	if err := p.ApplyTo(&cfg); !errors.Is(err, ErrProfileReference) || cfg.LightweightMode {
		t.Fatal("removed model was accepted", err)
	}
	p.Bindings = nil
	cfg.OutboundProxy.Host = "different.test"
	if err := p.ApplyTo(&cfg); !errors.Is(err, ErrProfileProxy) || cfg.LightweightMode {
		t.Fatal("attempted to reuse authentication elsewhere", err)
	}
	cfg.OutboundProxy.Auth = nil
	if err := p.ApplyTo(&cfg); !errors.Is(err, ErrProfileProxy) || cfg.LightweightMode {
		t.Fatal("lost required authentication", err)
	}
	p.Outbound.RequiresAuth = false
	for _, host := range []string{"user:pass@example.test", "http://example.test", "site.test/path", "host?token", "a b", "[::1", ""} {
		p.Outbound.Host = host
		if err := p.ApplyTo(&cfg); !errors.Is(err, ErrProfileProxy) || cfg.LightweightMode {
			t.Fatal("invalid proxy accepted", err)
		}
	}
}
