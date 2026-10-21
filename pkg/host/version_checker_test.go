package host

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestHostVersionChecker_IdeOfficialAndRollout(t *testing.T) {
	checker := NewHostVersionChecker()
	checker.SetHTTPFetcherForTest(func(ctx context.Context, url, method string, headers map[string]string, body string) (string, error) {
		if strings.Contains(url, "antigravity-ide-auto-updater") {
			return "Antigravity IDE Auto updater is running. Stable Version: 2.5.5. Rolled out to 100%", nil
		}
		return "", errors.New("not found")
	})

	info := checker.CheckVersion(context.Background(), "ide", "2.5.0", true)
	if info.HostKey != "ide" {
		t.Fatalf("expected hostKey 'ide', got %s", info.HostKey)
	}
	if info.LatestVersion != "2.5.5" {
		t.Fatalf("expected latestVersion 2.5.5, got %s", info.LatestVersion)
	}
	if !info.HasUpdate {
		t.Fatalf("expected hasUpdate to be true (2.5.5 > 2.5.0)")
	}
	if info.RolloutPercent == nil || *info.RolloutPercent != 100 {
		t.Fatalf("expected rolloutPercent 100, got %v", info.RolloutPercent)
	}
}

func TestHostVersionChecker_AppStagedRollout(t *testing.T) {
	checker := NewHostVersionChecker()
	checker.SetHTTPFetcherForTest(func(ctx context.Context, url, method string, headers map[string]string, body string) (string, error) {
		if strings.Contains(url, "antigravity-hub-auto-updater") {
			return "Antigravity Hub auto updater is running. Stable Version: 2.25.0. Rolled out to 25%", nil
		}
		return "", errors.New("not found")
	})

	info := checker.CheckVersion(context.Background(), "app", "2.24.0", true)
	if info.LatestVersion != "2.25.0" {
		t.Fatalf("expected 2.25.0, got %s", info.LatestVersion)
	}
	if !info.HasUpdate {
		t.Fatalf("expected hasUpdate to be true")
	}
	if info.RolloutPercent == nil || *info.RolloutPercent != 25 {
		t.Fatalf("expected rolloutPercent 25, got %v", info.RolloutPercent)
	}
	if !info.IsStagedRollout() {
		t.Fatalf("expected IsStagedRollout to be true for 25%%")
	}
}

func TestHostVersionChecker_CliManifest(t *testing.T) {
	checker := NewHostVersionChecker()
	checker.SetHTTPFetcherForTest(func(ctx context.Context, url, method string, headers map[string]string, body string) (string, error) {
		if strings.Contains(url, "manifests") {
			return `{"version": "1.4.5", "url": "https://example.com/cli.tar.gz"}`, nil
		}
		return "", errors.New("not found")
	})

	info := checker.CheckVersion(context.Background(), "cli", "1.4.2", true)
	if info.LatestVersion != "1.4.5" {
		t.Fatalf("expected latestVersion 1.4.5, got %s", info.LatestVersion)
	}
	if !info.HasUpdate {
		t.Fatalf("expected hasUpdate to be true (1.4.5 > 1.4.2)")
	}
}

func TestHostVersionChecker_VsMarketplace(t *testing.T) {
	checker := NewHostVersionChecker()
	checker.SetHTTPFetcherForTest(func(ctx context.Context, url, method string, headers map[string]string, body string) (string, error) {
		if strings.Contains(url, "extensionquery") {
			return `{"results":[{"extensions":[{"extensionName":"google-antigravity","versions":[{"version":"1.9.0"}]}]}]}`, nil
		}
		return "", errors.New("not found")
	})

	info := checker.CheckVersion(context.Background(), "extension", "1.8.0", true)
	if info.LatestVersion != "1.9.0" {
		t.Fatalf("expected latestVersion 1.9.0, got %s", info.LatestVersion)
	}
	if !info.HasUpdate {
		t.Fatalf("expected hasUpdate to be true (1.9.0 > 1.8.0)")
	}
}

func TestHostVersionChecker_NetworkErrorDoesNotPolluteCache(t *testing.T) {
	checker := NewHostVersionChecker()
	callCount := 0
	checker.SetHTTPFetcherForTest(func(ctx context.Context, url, method string, headers map[string]string, body string) (string, error) {
		callCount++
		return "", errors.New("connection refused")
	})

	// 第一次检测失败，返回空最新版本
	info1 := checker.CheckVersion(context.Background(), "ide", "2.5.5", false)
	if info1.LatestVersion != "" {
		t.Fatalf("expected empty latestVersion on failure, got %s", info1.LatestVersion)
	}
	if callCount == 0 {
		t.Fatalf("expected at least 1 network call")
	}

	// 失败不应写入缓存，第二次非 force 调用应当继续尝试发起请求
	recordedCalls := callCount
	info2 := checker.CheckVersion(context.Background(), "ide", "2.5.5", false)
	if info2.LatestVersion != "" {
		t.Fatalf("expected empty latestVersion on second failure")
	}
	if callCount <= recordedCalls {
		t.Fatalf("failed request should not be cached, second call should attempt fetch")
	}
}

func TestHostVersionChecker_CheckAllParallel(t *testing.T) {
	checker := NewHostVersionChecker()
	checker.SetHTTPFetcherForTest(func(ctx context.Context, url, method string, headers map[string]string, body string) (string, error) {
		switch {
		case strings.Contains(url, "antigravity-hub-auto-updater"):
			return "Antigravity Hub auto updater is running. Stable Version: 2.24.0. Rolled out to 100%", nil
		case strings.Contains(url, "antigravity-ide-auto-updater"):
			return "Antigravity IDE Auto updater is running. Stable Version: 2.5.5. Rolled out to 100%", nil
		case strings.Contains(url, "manifests"):
			return `{"version": "1.4.2"}`, nil
		case strings.Contains(url, "extensionquery"):
			return `{"results":[{"extensions":[{"versions":[{"version":"1.8.0"}]}]}]}`, nil
		default:
			return "", nil
		}
	})

	versions := map[string]string{
		"ide":       "2.5.5",
		"app":       "2.23.0",
		"cli":       "1.4.2",
		"extension": "1.8.0",
	}

	results := checker.CheckAll(context.Background(), versions, true)
	if len(results) != 4 {
		t.Fatalf("expected 4 results, got %d", len(results))
	}
	if results["app"].LatestVersion != "2.24.0" || !results["app"].HasUpdate {
		t.Fatalf("app should have update 2.24.0 > 2.23.0, got %+v", results["app"])
	}
	if results["ide"].LatestVersion != "2.5.5" || results["ide"].HasUpdate {
		t.Fatalf("ide should be up to date (2.5.5), got %+v", results["ide"])
	}
}
