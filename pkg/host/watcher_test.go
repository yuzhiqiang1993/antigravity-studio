package host

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func testHost(t model.HostType, running bool, integration model.ClientIntegrationState) model.HostDetailedStatus {
	return model.HostDetailedStatus{
		Type:             t,
		Name:             string(t),
		IsInstalled:      true,
		IsRunning:        running,
		IntegrationState: integration,
	}
}

// 验证指纹比对：状态变化与新增宿主会被识别，未变化不重复上报。
func TestDiffHosts(t *testing.T) {
	prev := map[string]model.HostDetailedStatus{
		"ide": testHost(model.HostTypeIDE, false, model.IntegrationOfficial),
		"cli": testHost(model.HostTypeCLI, true, model.IntegrationManaged),
	}
	next := map[string]model.HostDetailedStatus{
		"ide": testHost(model.HostTypeIDE, true, model.IntegrationManaged),   // 运行 + 接管变化
		"cli": testHost(model.HostTypeCLI, true, model.IntegrationManaged),   // 无变化
		"app": testHost(model.HostTypeApp, false, model.IntegrationOfficial), // 新增
	}

	changed := DiffHosts(prev, next)
	if len(changed) != 2 {
		t.Fatalf("changed = %d, want 2 (%+v)", len(changed), changed)
	}
	seen := map[model.HostType]bool{}
	for _, item := range changed {
		seen[item.Type] = true
	}
	if !seen[model.HostTypeIDE] || !seen[model.HostTypeApp] {
		t.Errorf("变化宿主识别错误: %+v", seen)
	}
	if seen[model.HostTypeCLI] {
		t.Errorf("未变化宿主不应上报")
	}
}

// 验证监视器：状态不变不回调，变化后回调一次，Stop 可正常退出。
func TestHostWatcherLifecycle(t *testing.T) {
	var running atomic.Bool
	var calls atomic.Int32
	detect := func() []model.HostDetailedStatus {
		return []model.HostDetailedStatus{testHost(model.HostTypeCLI, running.Load(), model.IntegrationOfficial)}
	}

	watcher := NewHostWatcher(detect, 10*time.Millisecond, func(changed []model.HostDetailedStatus) {
		calls.Add(1)
	})
	watcher.Start()
	defer watcher.Stop()

	time.Sleep(40 * time.Millisecond)
	if got := calls.Load(); got != 0 {
		t.Fatalf("状态未变化不应回调，实际 %d 次", got)
	}

	running.Store(true)
	deadline := time.Now().Add(500 * time.Millisecond)
	for calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if calls.Load() == 0 {
		t.Fatal("状态变化后应触发回调")
	}

	before := calls.Load()
	time.Sleep(40 * time.Millisecond)
	if calls.Load() != before {
		t.Errorf("同一状态不应重复回调: %d -> %d", before, calls.Load())
	}
}
