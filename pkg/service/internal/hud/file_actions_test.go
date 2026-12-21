package hud

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestResolveLocalFilePathHandlesURIAnchorsAndRejectsUnsafeInputs(t *testing.T) {
	dir := t.TempDir()
	named := filepath.Join(dir, "演示 视频.mp4")
	if err := os.WriteFile(named, []byte("mp4"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	uriPath := filepath.ToSlash(named)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	fileURI := (&url.URL{Scheme: "file", Path: uriPath}).String() + "#L10-L24"
	got, err := resolveLocalFilePath(fileURI)
	if err != nil {
		t.Fatalf("resolveLocalFilePath(%q): %v", fileURI, err)
	}
	if got != filepath.Clean(named) {
		t.Fatalf("resolved = %q, want %q", got, filepath.Clean(named))
	}

	gotWithLine, err := resolveLocalFilePath(named + ":42:8")
	if err != nil || gotWithLine != filepath.Clean(named) {
		t.Fatalf("resolveLocalFilePath with :line = (%q, %v), want %q", gotWithLine, err, filepath.Clean(named))
	}

	for _, bad := range []string{
		"",
		"relative/path.txt",
		"file://evil.example/share/payload.exe",
		"/tmp/bad\x00file.txt",
		"/tmp/bad\nfile.txt",
	} {
		if resolved, err := resolveLocalFilePath(bad); err == nil {
			t.Fatalf("resolveLocalFilePath(%q) unexpectedly succeeded: %q", bad, resolved)
		}
	}
}

func TestIsBlockedOpenTargetGuardsExecutablesAndAllowsMedia(t *testing.T) {
	dir := t.TempDir()
	media := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(media, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	mediaInfo, _ := os.Stat(media)
	if isBlockedOpenTarget(media, mediaInfo) {
		t.Fatalf("ordinary media file should not be blocked")
	}

	script := filepath.Join(dir, "run.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	scriptInfo, _ := os.Stat(script)
	if !isBlockedOpenTarget(script, scriptInfo) {
		t.Fatalf("shell script must be blocked from direct open")
	}

	appBundle := filepath.Join(dir, "Demo.app")
	if err := os.MkdirAll(appBundle, 0o755); err != nil {
		t.Fatal(err)
	}
	appInfo, _ := os.Stat(appBundle)
	if !isBlockedOpenTarget(appBundle, appInfo) {
		t.Fatalf(".app bundle must be blocked even though it is a directory")
	}

	if runtime.GOOS != "windows" {
		bin := filepath.Join(dir, "toolbin")
		if err := os.WriteFile(bin, []byte("ELF"), 0o755); err != nil {
			t.Fatal(err)
		}
		binInfo, _ := os.Stat(bin)
		if !isBlockedOpenTarget(bin, binInfo) {
			t.Fatalf("extensionless executable file must be blocked on POSIX")
		}
	}
}

func TestBridgeHandleFileActionsRespectsToggleAndAuth(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	bridge := &Bridge{Deps: &Deps{ConfigStore: cfgStore, Paths: paths}}

	sample := filepath.Join(t.TempDir(), "notes.md")
	if err := os.WriteFile(sample, []byte("# hello\nsecret body"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 默认开启：inspect 返回元数据且不泄露文件内容
	inspectPayload, _ := json.Marshal(struct {
		Action string `json:"action"`
		Path   string `json:"path"`
	}{Action: hudBridgeActionFileInspect, Path: sample})
	rawResp, err := bridge.Handle(context.Background(), model.HostTypeApp, "t1", string(inspectPayload))
	if err != nil {
		t.Fatalf("inspect failed: %v", err)
	}
	if strings.Contains(rawResp, "secret body") {
		t.Fatalf("inspect response must never expose file contents: %s", rawResp)
	}
	var inspected fileActionInspectResult
	if err := json.Unmarshal([]byte(rawResp), &inspected); err != nil {
		t.Fatalf("decode inspect: %v", err)
	}
	if !inspected.OK || !inspected.Exists || !inspected.IsText || inspected.Name != "notes.md" {
		t.Fatalf("unexpected inspect result: %+v", inspected)
	}

	// open_with 拒绝前端伪造的任意应用路径
	forgedApp := filepath.Join(t.TempDir(), "Fake.app")
	_ = os.MkdirAll(forgedApp, 0o755)
	openWithPayload, _ := json.Marshal(struct {
		Action     string `json:"action"`
		FileAction string `json:"fileAction"`
		Path       string `json:"path"`
		AppPath    string `json:"appPath"`
	}{Action: hudBridgeActionFileRun, FileAction: "open_with", Path: sample, AppPath: forgedApp})
	openWithResp, err := bridge.Handle(context.Background(), model.HostTypeApp, "t1", string(openWithPayload))
	if err != nil {
		t.Fatalf("open_with handle error: %v", err)
	}
	var runRes fileActionRunResult
	if err := json.Unmarshal([]byte(openWithResp), &runRes); err != nil {
		t.Fatalf("decode runRes: %v", err)
	}
	if runRes.OK {
		t.Fatalf("forged open_with app path must be rejected: %+v", runRes)
	}

	// 关闭总开关后：get_metrics 上报 false，inspect 与 run 均被拒绝
	if err := cfgStore.Update(func(draft *model.AppConfig) error {
		draft.ComposerHUD.HideFileActions = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	metricsResp, err := bridge.Handle(context.Background(), model.HostTypeApp, "t1", `{"action":"get_metrics","conversationId":""}`)
	if err != nil {
		t.Fatalf("get_metrics: %v", err)
	}
	var metricsHead struct {
		FileActionsEnabled bool `json:"file_actions_enabled"`
	}
	if err := json.Unmarshal([]byte(metricsResp), &metricsHead); err != nil {
		t.Fatalf("decode metrics: %v", err)
	}
	if metricsHead.FileActionsEnabled {
		t.Fatalf("expected file_actions_enabled=false when HideFileActions is true")
	}
	if _, err := bridge.Handle(context.Background(), model.HostTypeApp, "t1", string(inspectPayload)); err == nil {
		t.Fatalf("expected inspect to be rejected when HideFileActions is true")
	}
}

func TestCopyLocalTargetSafelyPreventsSelfNestingAndSkipsSymlinks(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "export")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	srcFile := filepath.Join(srcDir, "video.txt")
	if err := os.WriteFile(srcFile, []byte("hello world"), 0o644); err != nil {
		t.Fatal(err)
	}
	srcInfo, _ := os.Stat(srcDir)

	// 拒绝将目录拷贝到自身子目录
	if err := copyLocalTargetSafely(srcDir, filepath.Join(srcDir, "nested"), srcInfo); err == nil {
		t.Fatalf("expected copying directory into itself to fail")
	}

	// 正常目录拷贝并跳过符号链接
	if runtime.GOOS != "windows" {
		outside := filepath.Join(root, "outside.txt")
		_ = os.WriteFile(outside, []byte("outside"), 0o644)
		_ = os.Symlink(outside, filepath.Join(srcDir, "escape.link"))
	}
	dstDir := filepath.Join(root, "copied")
	if err := copyLocalTargetSafely(srcDir, dstDir, srcInfo); err != nil {
		t.Fatalf("copyLocalTargetSafely: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dstDir, "video.txt"))
	if err != nil || string(data) != "hello world" {
		t.Fatalf("copied file mismatch: (%q, %v)", string(data), err)
	}
	if _, err := os.Lstat(filepath.Join(dstDir, "escape.link")); !os.IsNotExist(err) {
		t.Fatalf("symlink should have been skipped during recursive copy")
	}
}
