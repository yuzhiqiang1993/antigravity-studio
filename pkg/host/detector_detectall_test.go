package host

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// countingScan 构造一个只统计调用次数、返回固定快照的扫描钩子。
func countingScan(calls *atomic.Int32, snapshots []ProcessSnapshot) func(context.Context) ([]ProcessSnapshot, error) {
	return func(context.Context) ([]ProcessSnapshot, error) {
		calls.Add(1)
		return snapshots, nil
	}
}

// TestDetectAllScansProcessesOnce 断言一次 DetectAll 只扫描一次进程表。
// 回归点：历史实现每个宿主分支各执行一次 ps，4 个宿主共 4 次（实测约 130ms）。
func TestDetectAllScansProcessesOnce(t *testing.T) {
	var calls atomic.Int32
	manager := NewHostManager()
	manager.detectTTL = 0 // 关闭缓存，验证单次调用内部的扫描次数
	manager.scanProcessesHook = countingScan(&calls, []ProcessSnapshot{
		{PID: 101, Executable: "Antigravity", CommandLine: "/Applications/Antigravity.app/Contents/MacOS/Antigravity"},
		{PID: 202, Executable: "Code", CommandLine: "/Applications/Visual Studio Code.app/Contents/MacOS/Electron"},
		{PID: 303, Executable: "agy", CommandLine: "/opt/homebrew/bin/agy --hub"},
	})

	_ = manager.DetectAll(8321)

	if got := calls.Load(); got != 1 {
		t.Fatalf("DetectAll 应只扫描 1 次进程表，实际 %d 次", got)
	}
}

// TestDetectAllCacheHit 断言 TTL 内连续调用复用缓存，失效后重新扫描。
func TestDetectAllCacheHit(t *testing.T) {
	var calls atomic.Int32
	manager := NewHostManager()
	manager.detectTTL = time.Minute
	manager.scanProcessesHook = countingScan(&calls, nil)

	_ = manager.DetectAll(8321)
	_ = manager.DetectAll(8321)
	if got := calls.Load(); got != 1 {
		t.Fatalf("TTL 内应命中缓存，期望扫描 1 次，实际 %d 次", got)
	}

	manager.InvalidateDetectCache()
	_ = manager.DetectAll(8321)
	if got := calls.Load(); got != 2 {
		t.Fatalf("缓存失效后应重新扫描，期望 2 次，实际 %d 次", got)
	}

	_ = manager.DetectAllFresh(8321)
	if got := calls.Load(); got != 3 {
		t.Fatalf("DetectAllFresh 应绕过缓存，期望 3 次，实际 %d 次", got)
	}
}

// TestDetectAllCachePortChange 断言端口变化会重新扫描。
// 端口参与 TargetEndpoint/ConfigurationState 计算，不能复用旧结果。
func TestDetectAllCachePortChange(t *testing.T) {
	var calls atomic.Int32
	manager := NewHostManager()
	manager.detectTTL = time.Minute
	manager.scanProcessesHook = countingScan(&calls, nil)

	_ = manager.DetectAll(8321)
	_ = manager.DetectAll(8322)

	if got := calls.Load(); got != 2 {
		t.Fatalf("端口变化应重新扫描，期望 2 次，实际 %d 次", got)
	}
}

// TestDetectAllCachePerPort 断言不同端口各自缓存，不互相驱逐。
// SyncHostAccounts 会用端口 0 探测，不能因此击穿主链路的真实端口缓存。
func TestDetectAllCachePerPort(t *testing.T) {
	var calls atomic.Int32
	manager := NewHostManager()
	manager.detectTTL = time.Minute
	manager.scanProcessesHook = countingScan(&calls, nil)

	_ = manager.DetectAll(8321)
	_ = manager.DetectAll(0)
	_ = manager.DetectAll(8321)
	_ = manager.DetectAll(0)

	if got := calls.Load(); got != 2 {
		t.Fatalf("两种端口应各缓存一份，期望 2 次扫描，实际 %d 次", got)
	}
}

// TestDetectAllSharedSnapshotPIDs 断言 4 个宿主共用同一份快照的 PID 分组。
func TestDetectAllSharedSnapshotPIDs(t *testing.T) {
	var calls atomic.Int32
	manager := NewHostManager()
	manager.detectTTL = 0
	manager.scanProcessesHook = countingScan(&calls, []ProcessSnapshot{
		{PID: 101, Executable: "Antigravity", CommandLine: "/Applications/Antigravity.app/Contents/MacOS/Antigravity"},
		{PID: 202, Executable: "Code", CommandLine: "/Applications/Visual Studio Code.app/Contents/MacOS/Electron"},
	})

	results := manager.DetectAll(8321)
	byType := make(map[model.HostType]model.HostDetailedStatus, len(results))
	for _, status := range results {
		byType[status.Type] = status
	}

	app, ok := byType[model.HostTypeApp]
	if !ok {
		t.Fatal("缺少 App 宿主结果")
	}
	if !app.IsRunning || len(app.PIDs) != 1 || app.PIDs[0] != 101 {
		t.Fatalf("App 宿主 PID 分组错误: running=%v pids=%v", app.IsRunning, app.PIDs)
	}

	ext, ok := byType[model.HostTypeExtension]
	if !ok {
		t.Fatal("缺少扩展宿主结果")
	}
	if !ext.IsRunning || len(ext.PIDs) != 1 || ext.PIDs[0] != 202 {
		t.Fatalf("扩展宿主 PID 分组错误: running=%v pids=%v", ext.IsRunning, ext.PIDs)
	}
}

// TestSetCustomPathsKeepsCacheWhenUnchanged 断言 GetHosts 的重复写入不会击穿缓存。
func TestSetCustomPathsKeepsCacheWhenUnchanged(t *testing.T) {
	var calls atomic.Int32
	manager := NewHostManager()
	manager.detectTTL = time.Minute
	manager.scanProcessesHook = countingScan(&calls, nil)

	paths := map[string]string{"app": "/Applications/Antigravity.app"}
	manager.SetCustomPaths(paths)
	_ = manager.DetectAll(8321)

	// GetHosts 每次都会重新下发同一份路径，必须视为未变化。
	manager.SetCustomPaths(map[string]string{"app": "/Applications/Antigravity.app"})
	_ = manager.DetectAll(8321)

	if got := calls.Load(); got != 1 {
		t.Fatalf("路径未变化时不应失效缓存，期望扫描 1 次，实际 %d 次", got)
	}

	manager.SetCustomPaths(map[string]string{"app": "/tmp/other.app"})
	_ = manager.DetectAll(8321)
	if got := calls.Load(); got != 2 {
		t.Fatalf("路径变化后应重新扫描，期望 2 次，实际 %d 次", got)
	}
}
