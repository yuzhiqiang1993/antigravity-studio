package main

import (
	"bytes"
	"context"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestGenerateModeExitsBeforeStartup(t *testing.T) {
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
	cmd := exec.CommandContext(ctx, executable, "-test.run=^TestGenerateModeExitsBeforeStartup$")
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
	if _, err := os.Stat(bindings); !os.IsNotExist(err) {
		t.Fatalf("native app should not generate a web client: %v", err)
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
	activity, err := store.NewActivityStore(paths, nil)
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

func TestFileLoggingRedactsCredentialsAcrossRotation(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "logs")
	path := filepath.Join(dir, "app.log")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("legacy\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	prev := log.Writer()
	defer log.SetOutput(prev)
	closeLogs := initFileLogging(root)
	defer closeLogs()
	w, ok := log.Writer().(*rotatingLogWriter)
	if !ok {
		t.Fatal("file logger not installed")
	}
	var mirror bytes.Buffer
	w.mirror = &mirror
	w.size = maxAppLogFileBytes
	line := "task-ready: Bearer fixtureA bEaReR\tfixtureB ya29.fixtureC 1//fixtureD AIzafixtureE sk-fixtureF \"refresh_token\":\"fixtureG\" api_key=fixtureH\n"
	input := []byte(line)
	if n, err := w.Write(input); err != nil || n != len(line) || string(input) != line {
		t.Fatalf("invalid Write result: n=%d err=%v", n, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, mirror.Bytes()) || bytes.Contains(data, []byte("fixture")) ||
		!bytes.HasPrefix(data, []byte("task-ready")) || bytes.Count(data, []byte("[REDACTED]")) != 8 {
		t.Fatalf("unexpected log filtering, read error: %v", err)
	}
	for name, mode := range map[string]os.FileMode{dir: 0o700, path: 0o600, path + ".1": 0o600} {
		info, err := os.Stat(name)
		if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != mode) {
			t.Errorf("expected %s with mode %o: %v", filepath.Base(name), mode, err)
		}
	}
}

func TestFileLoggingSurvivesBrokenStderr(t *testing.T) {
	// 用已关闭读端的管道模拟 GUI 进程没有可写的标准错误。
	reader, stderr := io.Pipe()
	_ = reader.Close()
	defer stderr.Close()
	path := filepath.Join(t.TempDir(), "app.log")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := &rotatingLogWriter{path: path, file: file, mirror: stderr}
	defer w.Close()
	log.New(w, "", 0).Println("started")
	w.size = maxAppLogFileBytes
	line := []byte("ready Bearer fixture-secret\n")
	if n, err := w.Write(line); err != nil || n != len(line) {
		t.Fatalf("Write returned %d, %v", n, err)
	}
	for name, want := range map[string]string{path + ".1": "started\n", path: "ready Bearer [REDACTED]\n"} {
		got, err := os.ReadFile(name)
		if err != nil || string(got) != want {
			t.Errorf("%s: unexpected log contents, read error: %v", filepath.Base(name), err)
		}
	}
}

func TestLogWriterRedactsQuotedSecretsAndProxyURLs(t *testing.T) {
	var out bytes.Buffer
	w := rotatingLogWriter{mirror: &out}
	for _, record := range []string{
		`{"password":"private prefix \"fixture-A\" suffix","clientSecret":"fixture-B"}`,
		`Proxy-Authorization: Basic fixture-C==`,
		`http://user:fixture-D@proxy.test:8080/`,
		`socks5h://fixture-E:p%40ss@127.0.0.1:1080`,
		`https://localhost/auth/callback?state=ok&code=fixture-F&scope=a`,
		`Authorization: Bearer fixture-G`,
		`x-goog-api-key: fixture-H`,
		`{"private_key":"-----BEGIN PRIVATE KEY-----\nfixture-I\n-----END PRIVATE KEY-----"}`,
	} {
		out.Reset()
		if n, err := w.Write([]byte(record)); err != nil || n != len(record) || strings.Contains(out.String(), "fixture") || !strings.Contains(out.String(), "[REDACTED]") {
			t.Fatal("unfiltered credential or invalid write result")
		}
	}
	const ordinary = "account=demo token_count=30 status=200 mode=basic"
	out.Reset()
	if _, err := w.Write([]byte(ordinary)); err != nil || out.String() != ordinary {
		t.Fatal("unexpected redaction of ordinary fields")
	}
}

func TestApplyGraphicsRenderModeRespectsOSAndExternalEnv(t *testing.T) {
	reset := func() {
		t.Setenv("MYGO_GPU", "")
		_ = os.Unsetenv("MYGO_GPU")
		t.Setenv("MYGO_PARTIAL", "")
		_ = os.Unsetenv("MYGO_PARTIAL")
	}

	reset()
	applyGraphicsRenderMode(model.GraphicsRenderModeSoftware, "darwin")
	if got := os.Getenv("MYGO_GPU"); got != "0" {
		t.Fatalf("software mode should set MYGO_GPU=0, got %q", got)
	}
	if _, ok := os.LookupEnv("MYGO_PARTIAL"); ok {
		t.Fatal("software mode should not set MYGO_PARTIAL")
	}

	reset()
	applyGraphicsRenderMode(model.GraphicsRenderModeNoPartial, "windows")
	if got := os.Getenv("MYGO_PARTIAL"); got != "0" {
		t.Fatalf("windows no_partial mode should set MYGO_PARTIAL=0, got %q", got)
	}
	if _, ok := os.LookupEnv("MYGO_GPU"); ok {
		t.Fatal("no_partial mode should not set MYGO_GPU")
	}

	reset()
	applyGraphicsRenderMode(model.GraphicsRenderModeNoPartial, "darwin")
	if _, ok := os.LookupEnv("MYGO_PARTIAL"); ok {
		t.Fatal("non-windows no_partial mode must not set MYGO_PARTIAL")
	}

	reset()
	t.Setenv("MYGO_GPU", "1")
	applyGraphicsRenderMode(model.GraphicsRenderModeSoftware, "linux")
	if got := os.Getenv("MYGO_GPU"); got != "1" {
		t.Fatalf("external MYGO_GPU must take precedence, got %q", got)
	}

	reset()
	t.Setenv("MYGO_PARTIAL", "1")
	applyGraphicsRenderMode(model.GraphicsRenderModeNoPartial, "windows")
	if got := os.Getenv("MYGO_PARTIAL"); got != "1" {
		t.Fatalf("external MYGO_PARTIAL must take precedence, got %q", got)
	}
}
