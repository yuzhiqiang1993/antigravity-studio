package catalog

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

func TestMain(m *testing.M) {
	network.SetCloudCodeHostVersion("2.34.0")
	os.Exit(m.Run())
}

func TestProbeStrictGuardsAndProjectIDResolution(t *testing.T) {
	t.Run("rejects missing user agent", func(t *testing.T) {
		origProfiles := network.HostBuildProfileSnapshot()
		t.Cleanup(func() {
			network.ResetCloudCodeHostProfilesForTest()
			for k, p := range origProfiles {
				network.AdvanceHostBuildProfile(k, p.Subclient, p.Version, p.BuildCL)
			}
		})
		network.ResetCloudCodeHostProfilesForTest()

		var hits atomic.Int32
		probe := NewProbeWithHTTPDoer(httpDoerFunc(func(*http.Request) (*http.Response, error) {
			hits.Add(1)
			return probeResponse(http.StatusOK, `{}`), nil
		}))
		_, err := probe.Fetch(context.Background(), FetchOptions{
			AccessToken:     "tok",
			ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
		})
		if !errors.Is(err, network.ErrCloudCodeUserAgentUnavailable) {
			t.Fatalf("expected ErrCloudCodeUserAgentUnavailable, got %v", err)
		}
		if hits.Load() != 0 {
			t.Fatalf("expected zero upstream requests without UA, got %d", hits.Load())
		}
	})

	t.Run("missing cloudaicompanionProject rejects without allowedTiers and onboards new consumer", func(t *testing.T) {
		t.Cleanup(network.ResetOnboardPacingForTest(nil, nil))
		var missingFetchHits atomic.Int32
		probeMissing := NewProbeWithHTTPDoer(httpDoerFunc(func(req *http.Request) (*http.Response, error) {
			if strings.HasSuffix(req.URL.Path, "loadCodeAssist") {
				return probeResponse(http.StatusOK, `{}`), nil
			}
			missingFetchHits.Add(1)
			return probeResponse(http.StatusOK, `{"models":{"gemini-2.5-flash":{"displayName":"Flash"}}}`), nil
		}))
		if _, err := probeMissing.Fetch(context.Background(), FetchOptions{
			AccessToken:     "tok",
			ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
		}); !errors.Is(err, network.ErrMissingCloudCodeProjectID) {
			t.Fatalf("expected ErrMissingCloudCodeProjectID, got %v", err)
		}
		if missingFetchHits.Load() != 0 {
			t.Fatalf("expected 0 fetchAvailableModels calls when project is missing, got %d", missingFetchHits.Load())
		}

		var resolved string
		var seenFetchProj string
		probeOnboard := NewProbeWithHTTPDoer(httpDoerFunc(func(req *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(req.URL.Path, "loadCodeAssist"):
				return probeResponse(http.StatusOK, `{"allowedTiers":[{"id":"free-tier","isDefault":true}]}`), nil
			case strings.HasSuffix(req.URL.Path, "onboardUser"):
				return probeResponse(http.StatusOK, `{"done":true,"response":{"cloudaicompanionProject":"proj-catalog-onboarded"}}`), nil
			default:
				raw, _ := io.ReadAll(req.Body)
				seenFetchProj = string(raw)
				return probeResponse(http.StatusOK, `{"models":{"gemini-2.5-flash":{"displayName":"Flash"}}}`), nil
			}
		}))
		res, err := probeOnboard.Fetch(context.Background(), FetchOptions{
			AccessToken:         "tok",
			ExpiryTimestamp:     time.Now().Add(time.Hour).Unix(),
			OnProjectIDResolved: func(pid string) error { resolved = pid; return nil },
		})
		if err != nil || res == nil || resolved != "proj-catalog-onboarded" || res.ProjectID != resolved || !strings.Contains(seenFetchProj, resolved) {
			t.Fatalf("expected onboarded project for catalog fetch, got res=%+v resolved=%q body=%q err=%v", res, resolved, seenFetchProj, err)
		}
	})

	t.Run("persists resolved project and reuses cached ProjectID without loadCodeAssist", func(t *testing.T) {
		var paths []string
		var resolved string
		probe := NewProbeWithHTTPDoer(httpDoerFunc(func(req *http.Request) (*http.Response, error) {
			paths = append(paths, req.URL.Path)
			if strings.HasSuffix(req.URL.Path, "loadCodeAssist") {
				return probeResponse(http.StatusOK, `{"cloudaicompanionProject":"proj-resolved"}`), nil
			}
			return probeResponse(http.StatusOK, `{"models":{"gemini-2.5-flash":{"displayName":"Flash"}}}`), nil
		}))

		if _, err := probe.Fetch(context.Background(), FetchOptions{
			AccessToken:     "tok",
			ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
			OnProjectIDResolved: func(pid string) error {
				resolved = pid
				return nil
			},
		}); err != nil {
			t.Fatalf("first fetch failed: %v", err)
		}
		if resolved != "proj-resolved" || len(paths) != 2 {
			t.Fatalf("resolved=%q paths=%v", resolved, paths)
		}

		paths = nil
		if _, err := probe.Fetch(context.Background(), FetchOptions{
			AccessToken:     "tok",
			ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
			ProjectID:       resolved,
		}); err != nil {
			t.Fatalf("cached ProjectID fetch failed: %v", err)
		}
		if len(paths) != 1 || !strings.HasSuffix(paths[0], "fetchAvailableModels") {
			t.Fatalf("expected cached ProjectID to skip loadCodeAssist, got %v", paths)
		}
	})

	t.Run("business error 403 does not replay on fallback cloudcode hosts", func(t *testing.T) {
		t.Setenv(network.EnvCloudCodeURL, "")
		var calls atomic.Int32
		probe := NewProbeWithHTTPDoer(httpDoerFunc(func(req *http.Request) (*http.Response, error) {
			calls.Add(1)
			return probeResponse(http.StatusForbidden, `{"error":"forbidden"}`), nil
		}))
		_, err := probe.Fetch(context.Background(), FetchOptions{
			AccessToken:     "tok",
			ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
			ProjectID:       "proj-real",
		})
		if err == nil {
			t.Fatal("expected 403 error")
		}
		if calls.Load() != 1 {
			t.Fatalf("expected 403 fetchAvailableModels to stop without fallback host replay, got %d", calls.Load())
		}
	})

	t.Run("transient fetchAvailableModels failure retries same daily host only", func(t *testing.T) {
		t.Setenv(network.EnvCloudCodeURL, "")
		if hosts := network.DefaultCloudCodeHosts(); len(hosts) != 1 || hosts[0] != network.DefaultCloudCodeBaseURL {
			t.Fatalf("DefaultCloudCodeHosts() = %v, want [%s]", hosts, network.DefaultCloudCodeBaseURL)
		}
		var calls atomic.Int32
		probe := NewProbeWithHTTPDoer(httpDoerFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Host != network.DefaultCloudCodeHost {
				t.Fatalf("unexpected upstream host %q, want %q", req.URL.Host, network.DefaultCloudCodeHost)
			}
			if calls.Add(1) == 1 {
				return nil, io.ErrUnexpectedEOF
			}
			return probeResponse(http.StatusOK, `{"models":{"gemini-4-neon-xhigh":{"displayName":"Gemini 4 Neon (XHigh)"}}}`), nil
		}))
		res, err := probe.Fetch(context.Background(), FetchOptions{
			AccessToken:     "tok",
			ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
			ProjectID:       "proj-real",
		})
		if err != nil || res == nil || len(res.Models) != 1 || calls.Load() != 2 || res.UsedHost != network.DefaultCloudCodeBaseURL {
			t.Fatalf("expected same-host retry recovery on daily endpoint, got res=%+v err=%v calls=%d", res, err, calls.Load())
		}
	})
}
