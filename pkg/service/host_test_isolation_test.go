package service

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

func init() {
	host.EnableTestIsolationPolicy()
	// 禁止测试进程启动官方目录预热、用量预热、计价轮询与 CDP 自动注入。
	autoBackgroundTasksDisabled.Store(true)
	manualBatchJitterFn = nil
	catalogBackfillJitterFn = nil
}

// 仅用于串行用例。进出夹具都清空 provider、安装快照和构建缓存；默认没有宿主。
func isolateCloudCodeHosts(t *testing.T, hosts ...model.HostDetailedStatus) {
	t.Helper()
	network.ResetCloudCodeHostProfilesForTest()
	t.Cleanup(network.ResetCloudCodeHostProfilesForTest)
	network.SetInstalledCloudCodeHosts(hosts)
}

func fixtureInstalledApp() model.HostDetailedStatus {
	return model.HostDetailedStatus{Type: model.HostTypeApp, IsInstalled: true, Version: "0.0.1"}
}

// 只注入单个连接本地假上游的 fetcher，不注册进程级 provider。
func fixtureQuotaUserAgent() string { return "service-test/1" }

func ptr[T any](v T) *T {
	return &v
}
