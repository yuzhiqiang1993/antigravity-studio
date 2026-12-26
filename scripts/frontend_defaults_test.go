package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var writeFrontendDefaults = flag.Bool("write-frontend-defaults", false, "更新前端启动前可用的模型常量快照")

// 前端在 IPC 就绪前也要显示默认值。仅导出公开常量，不加载用户配置。
func TestFrontendDefaults(t *testing.T) {
	const path = "../frontend/src/studioDefaults.json"
	defaults := struct {
		SpeedMetricsVersion, MaxExactFirstChunkTokens                                             int
		LoopbackIPv4, BrowserLaunchURL, RepositoryURL, ThemesRepositoryURL, GithubOwner           string
		AppDownloadURL, IDEDownloadURL, ExtensionDownloadURL                                      string
		GatewayPort, MinGatewayPort, MaxTCPPort, OutboundProxyPort, MaxBrowserLaunchURLs          int
		QuotaActiveSeconds, QuotaBackgroundSeconds, CandidateMinPercent, RateLimitCooldownSeconds int
	}{
		SpeedMetricsVersion:      model.SpeedMetricsVersionGeneration,
		MaxExactFirstChunkTokens: model.MaxExactFirstChunkTokens,
		LoopbackIPv4:             model.LoopbackIPv4,
		BrowserLaunchURL:         model.DefaultBrowserLaunchURL,
		RepositoryURL:            model.UpdateRepositoryURL,
		ThemesRepositoryURL:      model.ThemesRepositoryURL,
		GithubOwner:              model.UpdateGithubOwner,
		AppDownloadURL:           model.AppDownloadURL,
		IDEDownloadURL:           model.IDEDownloadURL,
		ExtensionDownloadURL:     model.ExtensionDownloadURL,
		GatewayPort:              model.DefaultGoProxyPort,
		MinGatewayPort:           model.MinGatewayPort,
		MaxTCPPort:               model.MaxTCPPort,
		OutboundProxyPort:        model.DefaultOutboundProxyPort,
		MaxBrowserLaunchURLs:     model.MaxBrowserLaunchURLs,
		QuotaActiveSeconds:       model.DefaultQuotaActiveIntervalSeconds,
		QuotaBackgroundSeconds:   model.DefaultQuotaBackgroundIntervalSeconds,
		CandidateMinPercent:      model.DefaultCandidateMinPercent,
		RateLimitCooldownSeconds: model.DefaultRateLimitCooldownSeconds,
	}
	want, err := json.MarshalIndent(defaults, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	if *writeFrontendDefaults {
		if err := os.WriteFile(path, want, 0644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
		t.Fatal("前端默认值与 Go 不一致，请执行 go test ./scripts -run '^TestFrontendDefaults$' -write-frontend-defaults")
	}
}
