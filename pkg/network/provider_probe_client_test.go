package network_test

import (
	"context"
	"errors"

	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

type probeTransport func(*http.Request) (*http.Response, error)

func (f probeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestProviderProbeRedirectPolicy(t *testing.T) {
	request := func(target string) *http.Request {
		r, err := http.NewRequest(http.MethodGet, target, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	first := request("https://catalog.invalid/start")
	via := []*http.Request{first}
	same := request("https://CATALOG.invalid:443/next")
	other := request("https://catalog.invalid:8443/next")
	key, path := "fixture", "unused-fixture-file"
	for _, p := range []model.Provider{{APIKey: &key}, {CredentialsFile: &path}, {Headers: map[string]string{"X-Tenant": key}}, {HeaderOverrides: map[string]string{"X-Tenant": key}}} {
		client := network.ProviderProbeClient(nil, time.Second, p)
		if client.Transport != nil || client.CheckRedirect(same, via) != nil || client.CheckRedirect(other, via) == nil ||
			client.CheckRedirect(request("http://catalog.invalid/next"), via) == nil || client.CheckRedirect(request("https://elsewhere.invalid/next"), via) == nil {
			t.Fatal("unexpected origin policy on default transport")
		}
	}
	anonymous := network.ProviderProbeClient(nil, time.Second, model.Provider{})
	if anonymous.CheckRedirect(other, via) != nil || anonymous.CheckRedirect(same, make([]*http.Request, 10)) == nil {
		t.Fatal("anonymous redirects or default redirect limit changed")
	}
	base := &http.Client{Timeout: time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	client := network.ProviderProbeClient(base, time.Second, model.Provider{APIKey: &key})
	if base.Timeout != time.Minute || client.Timeout != time.Second || client.CheckRedirect(same, via) != http.ErrUseLastResponse {
		t.Fatal("caller policy or timeout lost")
	}
}

func TestProviderProbeClientsGuardEachHop(t *testing.T) {
	p := model.Provider{BaseURL: "https://provider.invalid/v1", Headers: map[string]string{"X-Tenant": "fixture"}}
	for name, probe := range map[string]func(*http.Client) string{
		"catalog": func(client *http.Client) string {
			return catalog.FetchProviderModelsWithClient(context.Background(), p, client).ErrorMessage
		},
		"inline": func(client *http.Client) string {
			return network.TestProviderModelWithClient(context.Background(), p, "fixture", client).Error
		},
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			base := &http.Client{Transport: probeTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Host != "provider.invalid" || calls > 2 || r.Header.Get("X-Tenant") != "fixture" {
					return nil, errors.New("unexpected probe dispatch")
				}
				next := "/next"
				if calls == 2 {
					next = "https://other.invalid/final"
				}
				return &http.Response{StatusCode: http.StatusTemporaryRedirect, Header: http.Header{"Location": {next}}, Body: http.NoBody}, nil
			})}
			if message := probe(base); calls != 2 || !strings.Contains(message, "跨源重定向") || base.CheckRedirect != nil {
				t.Fatalf("calls=%d, error=%q", calls, message)
			}
		})
	}
}
