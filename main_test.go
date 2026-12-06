package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestGenerateBindingsWithRunningInstance(t *testing.T) {
	if os.Getenv("ANTIGRAVITY_TEST_GENERATE_BINDINGS") == "1" {
		main()
		return
	}

	dataDir, runtimeDir := t.TempDir(), t.TempDir()
	paths := store.NewAppDataPaths(dataDir)
	lock := &host.AppInstanceLock{}
	if !lock.TryAcquire(paths.GoAppLockFile(), 0) {
		t.Fatal("acquire isolated instance lock")
	}
	defer lock.Release()

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	bindings := filepath.Join(t.TempDir(), "mygo.ts")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, "-test.run=^TestGenerateBindingsWithRunningInstance$")
	cmd.Env = append(os.Environ(),
		"ANTIGRAVITY_TEST_GENERATE_BINDINGS=1",
		"MYGO_GENERATE="+bindings,
		"ANTIGRAVITY_STUDIO_CONFIG_PATH="+dataDir,
		"ANTIGRAVITY_APP_DATA_DIR="+runtimeDir,
		"GOPROXY=off",
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate bindings: %v\n%s", err, output)
	}
	source, err := os.ReadFile(bindings)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"export const StudioService", "getModelLatencyStats(", "diagnoseNetwork(", "host_status_changed"} {
		if !strings.Contains(string(source), want) {
			t.Errorf("generated bindings missing %q", want)
		}
	}

	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != store.GoAppLockFileName {
		t.Errorf("generation initialized user data: %v", entries)
	}
	entries, err = os.ReadDir(runtimeDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("generation initialized shared runtime data: %v", entries)
	}
}

func TestIdleFlyoutTrimUsesRuntimeMode(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", t.TempDir())
	activity, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = activity.Close() })
	svc := service.NewStudioService(nil, nil, activity, nil, nil, paths)
	t.Cleanup(func() { service.CloseStudioService(svc) })
	a := desktopApp{studioService: svc}
	a.trimmer = newMemoryTrimmer(a.isQuitting.Load, a.hasVisibleSurface)
	db := activity.DB()
	if err := db.Ping(); err != nil {
		t.Fatal(err)
	}
	before := db.Stats().MaxIdleClosed
	for _, visible := range []bool{true, false} {
		a.isWindowVisible.Store(visible)
		a.trimServiceAndOSMemory()
		if db.Stats().MaxIdleClosed != before {
			t.Fatalf("普通模式回收浮窗时关闭了 SQLite 空闲连接，主窗口可见 %t", visible)
		}
	}
	a.isLightweight.Store(true)
	a.trimServiceAndOSMemory()
	if db.Stats().MaxIdleClosed == before {
		t.Fatal("轻量模式应释放 SQLite 空闲连接")
	}
}
