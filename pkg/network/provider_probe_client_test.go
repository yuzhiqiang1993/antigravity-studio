package network_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

func TestProviderProbeRedirectPolicy(t *testing.T) {
	request := func(target string) *http.Request {
		r, err := http.NewRequest(http.MethodGet, target, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	registry := network.NewRegistry()
	defer registry.Close()
	first := request("https://catalog.invalid/start")
	via := []*http.Request{first}
	same := request("https://CATALOG.invalid:443/next")
	other := request("https://catalog.invalid:8443/next")
	key, path := "fixture", "unused-fixture-file"
	for _, p := range []model.Provider{{APIKey: &key}, {CredentialsFile: &path}, {Headers: map[string]string{"X-Tenant": key}}, {HeaderOverrides: map[string]string{"X-Tenant": key}}} {
		client := network.ProviderProbeClient(registry.GlobalAPIClient(), time.Second, p)
		if client.Transport == nil || client.CheckRedirect(same, via) != nil || client.CheckRedirect(other, via) == nil ||
			client.CheckRedirect(request("http://catalog.invalid/next"), via) == nil || client.CheckRedirect(request("https://elsewhere.invalid/next"), via) == nil {
			t.Fatal("missing registry transport or unexpected origin policy")
		}
	}
	anonymous := network.ProviderProbeClient(registry.GlobalAPIClient(), time.Second, model.Provider{})
	if anonymous.CheckRedirect(other, via) != nil || anonymous.CheckRedirect(same, make([]*http.Request, 10)) == nil {
		t.Fatal("anonymous redirects or default redirect limit changed")
	}
	base := &http.Client{Timeout: time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	client := network.ProviderProbeClient(base, time.Second, model.Provider{APIKey: &key})
	if base.Timeout != time.Minute || client.Timeout != time.Second || client.CheckRedirect(same, via) != http.ErrUseLastResponse {
		t.Fatal("caller policy or timeout lost")
	}
}
