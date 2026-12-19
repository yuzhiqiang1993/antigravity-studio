package host

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestCDPPathsAndDevToolsActivePort(t *testing.T) {
	home := "/Users/tester"
	if got, err := statedb.ResolveHostUserDataDirForOS("darwin", home, "", "", model.HostTypeApp); err != nil || got != filepath.Join(home, "Library", "Application Support", "Antigravity") {
		t.Fatalf("darwin app path mismatch: %q %v", got, err)
	}
	if got, err := statedb.ResolveHostUserDataDirForOS("darwin", home, "", "", model.HostTypeIDE); err != nil || got != filepath.Join(home, "Library", "Application Support", "Antigravity IDE") {
		t.Fatalf("darwin ide path mismatch: %q %v", got, err)
	}
	if got, err := statedb.ResolveHostUserDataDirForOS("darwin", home, "", "", model.HostTypeVSCode); err != nil || got != filepath.Join(home, "Library", "Application Support", "Code") {
		t.Fatalf("darwin vscode path mismatch: %q %v", got, err)
	}
	if got, err := statedb.ResolveHostUserDataDirForOS("windows", `C:\Users\tester`, `C:\Users\tester\AppData\Roaming`, "", model.HostTypeIDE); err != nil || got != filepath.Join(`C:\Users\tester\AppData\Roaming`, "Antigravity IDE") {
		t.Fatalf("windows ide path mismatch: %q %v", got, err)
	}
	if got, err := statedb.ResolveHostUserDataDirForOS("linux", "/home/tester", "", "/xdg/cfg", model.HostTypeExtension); err != nil || got != filepath.Join("/xdg/cfg", "Code") {
		t.Fatalf("linux vscode path mismatch: %q %v", got, err)
	}

	dir := t.TempDir()
	portFile := filepath.Join(dir, "DevToolsActivePort")
	if err := os.WriteFile(portFile, []byte("62725\r\n/devtools/browser/ac9326dd-af21-438b-9385-fc097b6d83f7\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := ParseDevToolsActivePortFile(portFile)
	if err != nil {
		t.Fatalf("ParseDevToolsActivePortFile failed: %v", err)
	}
	if info.Port != 62725 || info.BrowserPath != "/devtools/browser/ac9326dd-af21-438b-9385-fc097b6d83f7" ||
		info.WebSocketURL != "ws://127.0.0.1:62725/devtools/browser/ac9326dd-af21-438b-9385-fc097b6d83f7" {
		t.Fatalf("unexpected port info: %+v", info)
	}

	// 端口越界与格式不全拒绝
	badFile := filepath.Join(dir, "BadPort")
	_ = os.WriteFile(badFile, []byte("99999\n/devtools/browser/x\n"), 0600)
	if _, err := ParseDevToolsActivePortFile(badFile); err == nil {
		t.Fatal("expected error for out-of-range port")
	}
	_ = os.WriteFile(badFile, []byte("9222\n"), 0600)
	if _, err := ParseDevToolsActivePortFile(badFile); err == nil {
		t.Fatal("expected error for missing browser path")
	}
}

func TestArgvJSONCSafeReadWriteAndBackup(t *testing.T) {
	var editor ArgvEditor
	t.Run("并发启用只提交一次并保留最初的备份", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "argv.json")
		const original = "{\"sample\":1}"
		if err := os.WriteFile(path, []byte(original), 0600); err != nil {
			t.Fatal(err)
		}
		type result struct {
			changed bool
			backup  string
			err     error
		}
		results := make(chan result, 8)
		for range cap(results) {
			go func() {
				changed, backup, err := editor.EnableDebugFile(path)
				results <- result{changed, backup, err}
			}()
		}
		changes := 0
		var backup string
		for range cap(results) {
			r := <-results
			if r.err != nil {
				t.Error(r.err)
			}
			if r.changed {
				changes++
				backup = r.backup
			}
		}
		data, err := os.ReadFile(backup)
		if err != nil || changes != 1 || string(data) != original {
			t.Fatalf("commits=%d, backup=%q, err=%v", changes, data, err)
		}
	})
	t.Run("真实带注释argv格式保留注释并备份", func(t *testing.T) {
		dir := t.TempDir()
		argvPath := filepath.Join(dir, ".vscode", "argv.json")
		original := strings.Join([]string{
			"// This configuration file allows you to pass permanent command line arguments to VS Code.",
			"// NOTE: Changing this file requires a restart of VS Code.",
			"{",
			"\t// Use software rendering instead of hardware accelerated rendering.",
			"\t// \"disable-hardware-acceleration\": true,",
			"",
			"\t\"enable-crash-reporter\": true,",
			"",
			"\t// Unique id used for correlating crash reports sent from this instance.",
			"\t\"crash-reporter-id\": \"cfeb49ee-8361-4903-b08f-9d6f496c322d\"",
			"}",
		}, "\n")
		pathFixture(t, argvPath, []byte(original), 0600)

		st, err := InspectArgvDebugFile(argvPath)
		if err != nil || !st.Exists || st.Configured {
			t.Fatalf("unexpected initial status: %+v %v", st, err)
		}

		changed, backupPath, err := editor.EnableDebugFile(argvPath)
		if err != nil || !changed || backupPath != argvPath+".studio.bak" {
			t.Fatalf("EnableDebugFile failed: changed=%v backup=%q err=%v", changed, backupPath, err)
		}

		// 验证备份原样保留
		backupBytes, err := os.ReadFile(backupPath)
		if err != nil || string(backupBytes) != original {
			t.Fatalf("backup mismatch: %v %q", err, backupBytes)
		}

		// 验证原注释和字段完整留存，且值严格为字符串 "0"
		updatedBytes, err := os.ReadFile(argvPath)
		if err != nil {
			t.Fatal(err)
		}
		updated := string(updatedBytes)
		for _, mustKeep := range []string{
			"// This configuration file allows you to pass permanent command line arguments to VS Code.",
			"// \"disable-hardware-acceleration\": true,",
			"\"enable-crash-reporter\": true",
			"\"crash-reporter-id\": \"cfeb49ee-8361-4903-b08f-9d6f496c322d\"",
			"\"remote-debugging-port\": \"0\"",
		} {
			if !strings.Contains(updated, mustKeep) {
				t.Fatalf("updated argv.json lost %q:\n%s", mustKeep, updated)
			}
		}

		// 再次 Inspect 确认为字符串 "0" 且 Configured=true
		stAfter, err := InspectArgvDebugFile(argvPath)
		if err != nil || !stAfter.Configured || stAfter.RawValue != "0" {
			t.Fatalf("unexpected status after enable: %+v %v", stAfter, err)
		}

		// 再次调用保持幂等，不修改也不覆写首次备份
		changed2, _, err := editor.EnableDebugFile(argvPath)
		if err != nil || changed2 {
			t.Fatalf("expected idempotent no-op, got changed=%v err=%v", changed2, err)
		}
	})

	t.Run("含尾随逗号与行尾注释的JSONC不产生双逗号", func(t *testing.T) {
		dir := t.TempDir()
		argvPath := filepath.Join(dir, "argv.json")
		original := "{\n\t// 保留顶部注释\n\t\"crash-reporter-id\": \"abc-123\", // 行尾注释\n}\n"
		pathFixture(t, argvPath, []byte(original), 0600)

		changed, _, err := editor.EnableDebugFile(argvPath)
		if err != nil || !changed {
			t.Fatalf("trailing comma JSONC failed: changed=%v err=%v", changed, err)
		}
		updated, err := os.ReadFile(argvPath)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(updated), ",,") {
			t.Fatalf("produced double comma:\n%s", updated)
		}
		if !strings.Contains(string(updated), "// 行尾注释") || !strings.Contains(string(updated), "\"remote-debugging-port\": \"0\"") {
			t.Fatalf("lost trailing comment or port:\n%s", updated)
		}
		st, err := InspectArgvDebugFile(argvPath)
		if err != nil || !st.Configured || st.RawValue != "0" {
			t.Fatalf("inspect failed after trailing comma edit: %+v %v", st, err)
		}
	})

	t.Run("无尾随逗号但带行尾注释的JSONC将逗号放到注释前", func(t *testing.T) {
		dir := t.TempDir()
		argvPath := filepath.Join(dir, "argv.json")
		original := "{\n\t\"crash-reporter-id\": \"abc-456\" // keep comment\n}\n"
		pathFixture(t, argvPath, []byte(original), 0600)

		changed, _, err := editor.EnableDebugFile(argvPath)
		if err != nil || !changed {
			t.Fatalf("inline comment JSONC failed: changed=%v err=%v", changed, err)
		}
		updated, err := os.ReadFile(argvPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(updated), "\"abc-456\", // keep comment") {
			t.Fatalf("comma should precede inline comment:\n%s", updated)
		}
		st, err := InspectArgvDebugFile(argvPath)
		if err != nil || !st.Configured || st.RawValue != "0" {
			t.Fatalf("inspect failed: %+v %v", st, err)
		}
	})

	t.Run("数值型0不被VSCode白名单接受并自动修复为字符串0", func(t *testing.T) {
		dir := t.TempDir()
		argvPath := filepath.Join(dir, "argv.json")
		pathFixture(t, argvPath, []byte("\xef\xbb\xbf{\n  \"remote-debugging-port\": 0,\n  \"crash-reporter-id\": \"keep-me\"\n}\n"), 0600)

		st, err := InspectArgvDebugFile(argvPath)
		if err != nil || st.Configured || st.RawValue != "0" {
			t.Fatalf("numeric 0 must not be treated as configured: %+v %v", st, err)
		}

		changed, _, err := editor.EnableDebugFile(argvPath)
		if err != nil || !changed {
			t.Fatalf("expected numeric 0 to be rewritten to string \"0\": changed=%v err=%v", changed, err)
		}
		updated, err := os.ReadFile(argvPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(updated), "\xef\xbb\xbf") {
			t.Fatalf("expected UTF-8 BOM preserved")
		}
		stAfter, err := InspectArgvDebugFile(argvPath)
		if err != nil || !stAfter.Configured || stAfter.RawValue != "0" {
			t.Fatalf("inspect after fix failed: %+v %v", stAfter, err)
		}
	})

	t.Run("文件缺失时创建最小配置且损坏JSONC与软链接拒绝覆盖", func(t *testing.T) {
		dir := t.TempDir()
		missing := filepath.Join(dir, "new", "argv.json")
		changed, backup, err := editor.EnableDebugFile(missing)
		if err != nil || !changed || backup != "" {
			t.Fatalf("create missing failed: changed=%v backup=%q err=%v", changed, backup, err)
		}
		if st, err := InspectArgvDebugFile(missing); err != nil || !st.Exists || !st.Configured {
			t.Fatalf("created file inspect failed: %+v %v", st, err)
		}

		corrupt := filepath.Join(dir, "corrupt.json")
		pathFixture(t, corrupt, []byte(`{"crash-reporter-id": `), 0600)
		if _, _, err := editor.EnableDebugFile(corrupt); err == nil {
			t.Fatal("expected error for corrupt argv.json")
		}
		if data, _ := os.ReadFile(corrupt); string(data) != `{"crash-reporter-id": ` {
			t.Fatalf("corrupt file was modified: %q", data)
		}

		if runtime.GOOS != "windows" {
			linkPath := filepath.Join(dir, "link-argv.json")
			if err := os.Symlink(missing, linkPath); err == nil {
				if _, _, err := editor.EnableDebugFile(linkPath); err == nil {
					t.Fatal("expected symlink modification to be rejected")
				}
			}
		}
	})
}

func TestProcessManagerRemoteDebugLaunch(t *testing.T) {
	var editor ArgvEditor
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	// 1. 默认未配置 argv.json 且未显式开启时，IDE / App 均不附带额外参数
	pm := &ProcessManager{}
	if pm.shouldLaunchWithRemoteDebug(model.HostTypeApp) {
		t.Fatal("app should not attach extra --remote-debugging-port arg")
	}
	if pm.shouldLaunchWithRemoteDebug(model.HostTypeIDE) {
		t.Fatal("ide without argv or toggle should not attach extra arg")
	}

	// 2. App 只跟随显式开关，CLI 不附带调试参数。
	pm.SetRemoteDebugLaunch(model.HostTypeIDE, true)
	pm.SetRemoteDebugLaunch(model.HostTypeVSCode, true)
	pm.SetRemoteDebugLaunch(model.HostTypeApp, true)
	if !pm.shouldLaunchWithRemoteDebug(model.HostTypeIDE) || !pm.shouldLaunchWithRemoteDebug(model.HostTypeExtension) {
		t.Fatal("expected ide and extension to enable remote debug launch")
	}
	if !pm.shouldLaunchWithRemoteDebug(model.HostTypeApp) || pm.shouldLaunchWithRemoteDebug(model.HostTypeCLI) {
		t.Fatal("expected the debug flag on the enabled app, not the CLI")
	}
	pm.SetRemoteDebugLaunch(model.HostTypeApp, false)
	if pm.shouldLaunchWithRemoteDebug(model.HostTypeApp) {
		t.Fatal("disabled HUD must not enable App debugging on the next launch")
	}

	// 3. argv.json 开启后默认自动附加参数
	pmAuto := &ProcessManager{}
	ideArgv := filepath.Join(home, ".antigravity-ide", "argv.json")
	if _, _, err := editor.EnableDebugFile(ideArgv); err != nil {
		t.Fatal(err)
	}
	if !pmAuto.shouldLaunchWithRemoteDebug(model.HostTypeIDE) {
		t.Fatal("expected ide with configured argv.json to launch with remote debugging flag")
	}

	// 4. hostLaunchCommandWithEnv 传递参数并屏蔽 Electron 污染变量
	cmd := hostLaunchCommandWithEnv("/tmp/fake-ide", "http://127.0.0.1:8321", []string{"PATH=/bin", "ELECTRON_RUN_AS_NODE=1"}, nil, "--remote-debugging-port=0")
	if len(cmd.Args) != 2 || cmd.Args[1] != "--remote-debugging-port=0" {
		t.Fatalf("unexpected args: %+v", cmd.Args)
	}
	for _, env := range cmd.Env {
		if strings.HasPrefix(env, "ELECTRON_RUN_AS_NODE=") {
			t.Fatalf("blocked env leaked: %s", env)
		}
	}

	// 5. 自定义启动参数透传，且对 --remote-debugging-port 正确去重
	pmCustom := &ProcessManager{}
	pmCustom.SetCustomLaunchArgs(map[string]string{
		string(model.HostTypeApp):    `--remote-debugging-port=9222 --user-data-dir="C:\My App"`,
		string(model.HostTypeVSCode): "--disable-gpu",
	})
	pmCustom.SetRemoteDebugLaunch(model.HostTypeApp, true)
	pmCustom.SetRemoteDebugLaunch(model.HostTypeExtension, true)

	appArgs, err := pmCustom.resolveHostLaunchArgs(model.HostTypeApp, nil)
	if err != nil {
		t.Fatalf("resolveHostLaunchArgs(app) err: %v", err)
	}
	wantAppArgs := []string{"--remote-debugging-port=9222", `--user-data-dir=C:\My App`}
	if len(appArgs) != len(wantAppArgs) || appArgs[0] != wantAppArgs[0] || appArgs[1] != wantAppArgs[1] {
		t.Fatalf("app args = %#v, want %#v (should not duplicate --remote-debugging-port=0)", appArgs, wantAppArgs)
	}

	extArgs, err := pmCustom.resolveHostLaunchArgs(model.HostTypeExtension, nil)
	if err != nil {
		t.Fatalf("resolveHostLaunchArgs(extension) err: %v", err)
	}
	if len(extArgs) != 2 || extArgs[0] != "--disable-gpu" || extArgs[1] != "--remote-debugging-port=0" {
		t.Fatalf("extension args = %#v, want [--disable-gpu --remote-debugging-port=0]", extArgs)
	}

	pmCustom.SetRemoteDebugLaunch(model.HostTypeApp, false)
	pmCustom.SetCustomLaunchArgs(map[string]string{string(model.HostTypeApp): "--remote-debugging-port=0"})
	manualArgs, err := pmCustom.resolveHostLaunchArgs(model.HostTypeApp, nil)
	if err != nil || len(manualArgs) != 1 || manualArgs[0] != "--remote-debugging-port=0" {
		t.Fatalf("manual debug args = %#v, err=%v", manualArgs, err)
	}

	pmCustom.SetCustomLaunchArgs(map[string]string{string(model.HostTypeApp): `--broken="unclosed`})
	if _, err := pmCustom.resolveHostLaunchArgs(model.HostTypeApp, nil); err == nil {
		t.Fatal("expected invalid custom launch args to fail")
	}
}
