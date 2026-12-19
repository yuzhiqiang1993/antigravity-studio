package service

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func init() {
	manualBatchJitterFn = nil
	catalogBackfillJitterFn = nil
}

func fixtureInstalledApp() model.HostDetailedStatus {
	return model.HostDetailedStatus{Type: model.HostTypeApp, IsInstalled: true, Version: "0.0.1"}
}

// 只注入单个连接本地假上游的 fetcher，不注册进程级 provider。
func fixtureQuotaUserAgent() string { return "service-test/1" }

func ptr[T any](v T) *T {
	return &v
}
