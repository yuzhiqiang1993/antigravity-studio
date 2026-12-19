package catalog

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

func TestProbeUserAgentProviderResolvedForEveryRequest(t *testing.T) {
	t.Setenv(network.EnvCloudCodeURL, "")
	var headers []string
	calls := 0
	provider := func() string {
		calls++
		return network.CloudCodeUserAgent(fmt.Sprintf("2.25.%d", calls), "hub")
	}
	probe := NewProbeWithHTTPDoer(nil, httpDoerFunc(func(req *http.Request) (*http.Response, error) {
		headers = append(headers, req.Header.Get("User-Agent"))
		if len(headers) == 1 {
			return probeResponse(http.StatusUnauthorized, `{}`), nil
		}
		if strings.HasSuffix(req.URL.Path, "loadCodeAssist") {
			return probeResponse(http.StatusOK, `{"cloudaicompanionProject":"test-project-1"}`), nil
		}
		return probeResponse(http.StatusOK, `{"models":{"argon":{"displayName":"Argon"}}}`), nil
	}), provider)
	if calls != 0 {
		t.Fatal("constructor must not snapshot the provider")
	}
	_, err := probe.Fetch(context.Background(), FetchOptions{
		AccessToken: "old", RefreshToken: "refresh", ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
		TokenRefresh: func(context.Context, string) (string, error) { return "new", nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		network.CloudCodeUserAgent("2.25.1", "hub"),
		network.CloudCodeUserAgent("2.25.2", "hub"),
		network.CloudCodeUserAgent("2.25.3", "hub"),
	}
	if calls != 3 || !reflect.DeepEqual(headers, want) {
		t.Fatalf("provider calls = %d; headers = %q, want %q", calls, headers, want)
	}

	// A debug/custom HTTP doer must see the same live header as the real client.
	if _, _, err := probe.postJSON(context.Background(), "https://example.invalid/debug", "token", `{}`); err != nil {
		t.Fatal(err)
	}
	if got := headers[3]; got != network.CloudCodeUserAgent("2.25.4", "hub") {
		t.Fatalf("debug request UA = %q", got)
	}
}

func TestProbeUserAgentFallbackAndSanitization(t *testing.T) {
	for _, tt := range []struct {
		name     string
		provider []func() string
		want     string
	}{
		// 无宿主证据必须拒绝请求，不能借用其他实例的安装快照。
		{"omitted", nil, ""},
		{"nil", []func() string{nil}, ""},
		{"empty", []func() string{func() string { return " \r\n " }}, ""},
		{"sanitize", []func() string{func() string { return "antigravity/hub/2.25.0\r\nX-Evil: yes" }}, "antigravity/hub/2.25.0 X-Evil: yes"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			probe := NewProbeWithHTTPDoer(nil, httpDoerFunc(func(req *http.Request) (*http.Response, error) {
				if got := req.Header.Get("User-Agent"); got != tt.want || strings.ContainsAny(got, "\r\n") {
					t.Fatalf("request UA = %q, want %q", got, tt.want)
				}
				return probeResponse(http.StatusOK, `{}`), nil
			}), tt.provider...)
			_, _, err := probe.postJSON(context.Background(), "https://example.invalid", "token", `{}`)
			if tt.want == "" {
				if !errors.Is(err, network.ErrCloudCodeUserAgentUnavailable) {
					t.Fatalf("missing UA: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := network.ResolveCloudCodeUserAgentStrict(NewProbe(network.NewRegistry(), tt.provider...).userAgentProvider)
			if err != nil || got != tt.want {
				t.Fatalf("default-client constructor UA = %q, want %q, err=%v", got, tt.want, err)
			}
		})
	}
}
