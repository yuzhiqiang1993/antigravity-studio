package catalog

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) Do(req *http.Request) (*http.Response, error) {
	return f(req)
}

func makeCatalogPayload(count int) string {
	var b strings.Builder
	b.WriteString(`{"models":{`)
	for i := 0; i < count; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `"gemini-model-%d":{"displayName":"Gemini %d","model":"MODEL_PLACEHOLDER_M%d"}`, i+1, i+1, 100+i)
	}
	b.WriteString(`}}`)
	return b.String()
}

func TestProbeFetchDetectsIneligibleLocationAndProxyInterception(t *testing.T) {
	t.Run("loadCodeAssist_ineligible_location", func(t *testing.T) {
		probe := NewProbeWithHTTPDoer(roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body: io.NopCloser(strings.NewReader(
					`{"ineligibleTiers":[{"tierId":"free-tier","reasonCode":"UNSUPPORTED_LOCATION","reasonMessage":"User location is not supported for the API use."}]}`,
				)),
			}, nil
		}), func() string { return "antigravity/1.18.4 darwin/arm64" })

		_, err := probe.Fetch(context.Background(), FetchOptions{
			AccessToken: "tok",
			Source:      Source{Host: "app", AccountID: "acc-1", Generation: 1},
		})
		nodeErr, ok := network.AsUpstreamNodeError(err)
		if !ok || nodeErr.Kind != model.UpstreamHealthLocationUnsupported {
			t.Fatalf("want location_unsupported UpstreamNodeError, got err=%v", err)
		}
	})

	t.Run("fetchAvailableModels_html_intercept", func(t *testing.T) {
		probe := NewProbeWithHTTPDoer(roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`<html><body>Proxy Login Required</body></html>`)),
			}, nil
		}), func() string { return "antigravity/1.18.4 darwin/arm64" })

		_, err := probe.Fetch(context.Background(), FetchOptions{
			AccessToken: "tok",
			ProjectID:   "proj-1",
			Source:      Source{Host: "app", AccountID: "acc-1", Generation: 1},
		})
		nodeErr, ok := network.AsUpstreamNodeError(err)
		if !ok || nodeErr.Kind != model.UpstreamHealthProxyIntercepted {
			t.Fatalf("want proxy_intercepted UpstreamNodeError, got err=%v", err)
		}
	})
}

func TestProbeCompletenessShieldPreservesHealthyCacheOnDegradedCatalog(t *testing.T) {
	src := Source{Host: "app", AccountID: "acc-1", Generation: 1}
	bodyToServe := makeCatalogPayload(6)

	probe := NewProbeWithHTTPDoer(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(bodyToServe)),
		}, nil
	}), func() string { return "antigravity/1.18.4 darwin/arm64" })
	probe.SetSourceProvider(func() Source { return src })

	// 1. 首次健康拉取（6 个模型）建立基线
	res, err := probe.Fetch(context.Background(), FetchOptions{
		AccessToken: "tok",
		ProjectID:   "proj-1",
		Source:      src,
	})
	if err != nil || len(res.Models) != 6 {
		t.Fatalf("initial fetch failed: res=%v err=%v", res, err)
	}
	if probe.LastOnlineSyncAt(src).IsZero() || probe.IsFromDiskCache(src) {
		t.Fatalf("expected online sync timestamp set and fromDiskCache=false")
	}

	// 2. 劣质节点返回残缺目录（仅 2 个模型 < 50% 且减少 >= 3），应拒绝覆盖并保留原 6 个模型
	bodyToServe = makeCatalogPayload(2)
	_, err = probe.Fetch(context.Background(), FetchOptions{
		AccessToken: "tok",
		ProjectID:   "proj-1",
		Source:      src,
	})
	nodeErr, ok := network.AsUpstreamNodeError(err)
	if !ok || nodeErr.Kind != model.UpstreamHealthCatalogIncomplete {
		t.Fatalf("want catalog_incomplete UpstreamNodeError, got err=%v", err)
	}
	if nodeErr.ExpectedCount != 6 || nodeErr.ObservedCount != 2 {
		t.Fatalf("unexpected counts: expected=6 observed=2, got %+v", nodeErr)
	}
	if got := probe.VisibleModelCount(src); got != 6 {
		t.Fatalf("healthy cache should be preserved (6 models), got %d", got)
	}

	// 3. 官方正常迭代下线 1 个模型（6 -> 5），应允许正常更新不误报
	bodyToServe = makeCatalogPayload(5)
	res, err = probe.Fetch(context.Background(), FetchOptions{
		AccessToken: "tok",
		ProjectID:   "proj-1",
		Source:      src,
	})
	if err != nil || len(res.Models) != 5 {
		t.Fatalf("normal 6->5 update should succeed, got res=%v err=%v", res, err)
	}
}
