package catalog_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

type probeTransport func(*http.Request) (*http.Response, error)

func (f probeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestProviderProbeClientsGuardEachHop(t *testing.T) {
	p := model.Provider{BaseURL: "https://provider.invalid/v1", Headers: map[string]string{"X-Tenant": "fixture"}}
	for name, probe := range map[string]func(*network.Registry) string{
		"catalog": func(client *network.Registry) string {
			return catalog.FetchProviderModels(context.Background(), p, client).ErrorMessage
		},
		"inline": func(client *network.Registry) string {
			return network.TestProviderModelWithClient(context.Background(), client, p, "fixture", network.ProviderModelProbeOptions{}).Error
		},
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			clients := network.NewRegistry()
			t.Cleanup(clients.Close)
			base := clients.GlobalAPIClient()
			base.Transport = probeTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Host != "provider.invalid" || calls > 2 || r.Header.Get("X-Tenant") != "fixture" {
					return nil, errors.New("unexpected probe dispatch")
				}
				next := "/next"
				if calls == 2 {
					next = "https://other.invalid/final"
				}
				return &http.Response{StatusCode: http.StatusTemporaryRedirect, Header: http.Header{"Location": {next}}, Body: http.NoBody}, nil
			})
			if message := probe(clients); calls != 2 || !strings.Contains(message, "跨源重定向") || base.CheckRedirect != nil {
				t.Fatalf("calls=%d, error=%q", calls, message)
			}
		})
	}
}
