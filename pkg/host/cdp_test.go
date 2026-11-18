package host

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestCDPPathsAndDevToolsActivePort(t *testing.T) {
	home := "/Users/tester"
	if got, err := resolveHostUserDataDirForOS("darwin", home, "", "", model.HostTypeApp); err != nil || got != filepath.Join(home, "Library", "Application Support", "Antigravity") {
		t.Fatalf("darwin app path mismatch: %q %v", got, err)
	}
	if got, err := resolveHostUserDataDirForOS("darwin", home, "", "", model.HostTypeIDE); err != nil || got != filepath.Join(home, "Library", "Application Support", "Antigravity IDE") {
		t.Fatalf("darwin ide path mismatch: %q %v", got, err)
	}
	if got, err := resolveHostUserDataDirForOS("darwin", home, "", "", model.HostTypeVSCode); err != nil || got != filepath.Join(home, "Library", "Application Support", "Code") {
		t.Fatalf("darwin vscode path mismatch: %q %v", got, err)
	}
	if got, err := resolveHostUserDataDirForOS("windows", `C:\Users\tester`, `C:\Users\tester\AppData\Roaming`, "", model.HostTypeIDE); err != nil || got != filepath.Join(`C:\Users\tester\AppData\Roaming`, "Antigravity IDE") {
		t.Fatalf("windows ide path mismatch: %q %v", got, err)
	}
	if got, err := resolveHostUserDataDirForOS("linux", "/home/tester", "", "/xdg/cfg", model.HostTypeExtension); err != nil || got != filepath.Join("/xdg/cfg", "Code") {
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

		changed, backupPath, err := EnableArgvRemoteDebugFile(argvPath)
		if err != nil || !changed || backupPath != argvPath+".studio.bak" {
			t.Fatalf("EnableArgvRemoteDebugFile failed: changed=%v backup=%q err=%v", changed, backupPath, err)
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
		changed2, _, err := EnableArgvRemoteDebugFile(argvPath)
		if err != nil || changed2 {
			t.Fatalf("expected idempotent no-op, got changed=%v err=%v", changed2, err)
		}
	})

	t.Run("含尾随逗号与行尾注释的JSONC不产生双逗号", func(t *testing.T) {
		dir := t.TempDir()
		argvPath := filepath.Join(dir, "argv.json")
		original := "{\n\t// 保留顶部注释\n\t\"crash-reporter-id\": \"abc-123\", // 行尾注释\n}\n"
		pathFixture(t, argvPath, []byte(original), 0600)

		changed, _, err := EnableArgvRemoteDebugFile(argvPath)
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

		changed, _, err := EnableArgvRemoteDebugFile(argvPath)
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

		changed, _, err := EnableArgvRemoteDebugFile(argvPath)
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
		changed, backup, err := EnableArgvRemoteDebugFile(missing)
		if err != nil || !changed || backup != "" {
			t.Fatalf("create missing failed: changed=%v backup=%q err=%v", changed, backup, err)
		}
		if st, err := InspectArgvDebugFile(missing); err != nil || !st.Exists || !st.Configured {
			t.Fatalf("created file inspect failed: %+v %v", st, err)
		}

		corrupt := filepath.Join(dir, "corrupt.json")
		pathFixture(t, corrupt, []byte(`{"crash-reporter-id": `), 0600)
		if _, _, err := EnableArgvRemoteDebugFile(corrupt); err == nil {
			t.Fatal("expected error for corrupt argv.json")
		}
		if data, _ := os.ReadFile(corrupt); string(data) != `{"crash-reporter-id": ` {
			t.Fatalf("corrupt file was modified: %q", data)
		}

		if runtime.GOOS != "windows" {
			linkPath := filepath.Join(dir, "link-argv.json")
			if err := os.Symlink(missing, linkPath); err == nil {
				if _, _, err := EnableArgvRemoteDebugFile(linkPath); err == nil {
					t.Fatal("expected symlink modification to be rejected")
				}
			}
		}
	})
}

func TestProcessManagerRemoteDebugLaunch(t *testing.T) {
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
	if _, _, err := EnableArgvRemoteDebugFile(ideArgv); err != nil {
		t.Fatal(err)
	}
	if !pmAuto.shouldLaunchWithRemoteDebug(model.HostTypeIDE) {
		t.Fatal("expected ide with configured argv.json to launch with remote debugging flag")
	}

	// 4. hostLaunchCommandWithArgs 传递参数并屏蔽 Electron 污染变量
	cmd := hostLaunchCommandWithArgs("/tmp/fake-ide", "http://127.0.0.1:8321", []string{"PATH=/bin", "ELECTRON_RUN_AS_NODE=1"}, "--remote-debugging-port=0")
	if len(cmd.Args) != 2 || cmd.Args[1] != "--remote-debugging-port=0" {
		t.Fatalf("unexpected args: %+v", cmd.Args)
	}
	for _, env := range cmd.Env {
		if strings.HasPrefix(env, "ELECTRON_RUN_AS_NODE=") {
			t.Fatalf("blocked env leaked: %s", env)
		}
	}
}

func TestComposerHUDStaticSafetyAndAnchors(t *testing.T) {
	if strings.TrimSpace(composerHUDJS) == "" {
		t.Fatal("embedded composer_hud.js must not be empty")
	}
	// 严格安全红线：禁止 innerHTML / outerHTML / document.write 防止 XSS 与 Trusted Types 阻拦
	for _, forbidden := range []string{"innerHTML", "outerHTML", "document.write"} {
		if strings.Contains(composerHUDJS, forbidden) {
			t.Fatalf("composer_hud.js contains forbidden DOM sink %q", forbidden)
		}
	}
	if strings.Contains(composerHUDJS, ".agy-studio-hud-top::after") {
		t.Fatal("composer_hud.js must not reintroduce a static horizontal strikethrough line under top bar")
	}
	for _, required := range []string{
		`data-studio-hud`,
		`.surface-composer-card`,
		`.agy-composer-footer`,
		`@container/input-footer`,
		`[data-testid="agent-input-box"]`,
		`button[data-testid="model-selector-trigger"]`,
		`button[data-testid="permissions-selector-trigger"]`,
		`[contenteditable="true"]`,
		`__reactFiber$`,
		`pushState`,
		`request_refresh`,
		`gateway_5`,
		`data-studio-hud-top`,
		`.agy-studio-hud-top`,
		`.agy-studio-hud-spark-svg`,
		`.agy-studio-hud-opt-tip`,
		`is-collapsed`,
		`agy_studio_hud_top_collapsed`,
		`实时生成与用量摘要`,
		`backdrop-filter`,
		`tabular-nums`,
		`requestAnimationFrame`,
		`prefers-reduced-motion`,
		`调度与用量`,
		`会话累计`,
		`缓存命中`,
		`用量`,
		`总用量`,
		`.agy-studio-hud-trace-matrix`,
		`__studioBridge`,
		`__studioOnBridgeReply`,
		`__studioOnMetricsUpdate`,
		`__studioHudUnmount`,
		`MutationObserver`,
		`ResizeObserver`,
		`380`,
		`execCommand`,
		`InputEvent`,
		`.agy-studio-hud-subagent-trigger`,
		`.agy-studio-hud-subagent-pop`,
		`所属子代理`,
		`子代理运行中`,
		`HUD_I18N`,
		`en-US`,
		`Context Window`,
		`Dispatch & Usage`,
		`Subagents`,
		`Polish Prompt`,
	} {
		if !strings.Contains(composerHUDJS, required) {
			t.Fatalf("composer_hud.js missing expected contract/anchor %q", required)
		}
	}
	for _, removed := range []string{`.agy-studio-hud-marquee`, `agyStudioMarqueeOrbit`} {
		if strings.Contains(composerHUDJS, removed) {
			t.Fatalf("composer_hud.js should not retain removed marquee token %q", removed)
		}
	}
}

func TestCDPManagerProbeInjectBridgeAndLifecycle(t *testing.T) {
	mock := newMockCDPServer(t, []mockCDPTarget{
		{
			TargetID: "devtools-1",
			Type:     "page",
			URL:      "devtools://devtools/bundled/inspector.html",
		},
		{
			TargetID: "workbench-1",
			Type:     "page",
			URL:      "vscode-file://vscode-app/workbench.html",
		},
		{
			TargetID: "webview-1",
			Type:     "webview",
			URL:      "vscode-webview://1a2b3c/index.html",
			Children: []mockCDPTarget{
				{
					TargetID: "jetski-iframe-1",
					Type:     "iframe",
					URL:      "https://127.0.0.1:59876/?extensionView=true&conversationId=conv-1",
				},
			},
		},
		{
			TargetID:          "dom-fallback-1",
			Type:              "page",
			URL:               "vscode-webview://custom/panel.html",
			HasComposerFooter: true,
		},
	})
	defer mock.Close()

	dir := t.TempDir()
	portFile := filepath.Join(dir, "DevToolsActivePort")
	if err := os.WriteFile(portFile, []byte(fmt.Sprintf("%d\n/devtools/browser/test-browser-id\n", mock.Port())), 0600); err != nil {
		t.Fatal(err)
	}
	ideArgv := filepath.Join(dir, "ide-argv.json")
	_, _, _ = EnableArgvRemoteDebugFile(ideArgv)

	mgr := NewCDPManager()
	mgr.hudScript = "/* mock-hud */ window.__mockHudLoaded = true;"
	mgr.probeRunning = func(context.Context) (map[model.HostType]bool, error) {
		return map[model.HostType]bool{
			model.HostTypeApp:       false,
			model.HostTypeIDE:       true,
			model.HostTypeExtension: true,
		}, nil
	}
	mgr.resolveInstall = func(_ context.Context, hostType model.HostType, _ string) (hostInstallation, error) {
		if hostType == model.HostTypeApp || hostType == model.HostTypeIDE || hostType == model.HostTypeExtension {
			return hostInstallation{Root: dir, Executable: dir}, nil
		}
		return hostInstallation{}, os.ErrNotExist
	}
	mgr.readActivePort = func(hostType model.HostType) (*DevToolsActivePortInfo, error) {
		if hostType == model.HostTypeIDE {
			return ParseDevToolsActivePortFile(portFile)
		}
		return nil, os.ErrNotExist
	}
	mgr.inspectArgv = func(hostType model.HostType) (ArgvDebugStatus, error) {
		if hostType == model.HostTypeIDE {
			return InspectArgvDebugFile(ideArgv)
		}
		if hostType == model.HostTypeExtension {
			return ArgvDebugStatus{Supported: true, FilePath: filepath.Join(dir, "missing-argv.json")}, nil
		}
		return ArgvDebugStatus{Supported: false}, nil
	}
	defer mgr.Close()

	// 1. 探测三端各自状态
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	statuses, err := mgr.ProbeAllHosts(ctx)
	if err != nil {
		t.Fatalf("ProbeAllHosts failed: %v", err)
	}
	if len(statuses) != 3 {
		t.Fatalf("expected 3 host statuses, got %d", len(statuses))
	}
	byHost := make(map[model.HostType]model.HostCDPStatus)
	for _, st := range statuses {
		byHost[st.HostType] = st
	}
	if byHost[model.HostTypeApp].State != model.HostCDPStateNotRunning {
		t.Fatalf("expected app not_running, got %+v", byHost[model.HostTypeApp])
	}
	if byHost[model.HostTypeIDE].State != model.HostCDPStateReady || !byHost[model.HostTypeIDE].DebugEnabled || byHost[model.HostTypeIDE].DebugPort != mock.Port() {
		t.Fatalf("expected ide ready on port %d, got %+v", mock.Port(), byHost[model.HostTypeIDE])
	}
	if byHost[model.HostTypeExtension].State != model.HostCDPStateDebugDisabled {
		t.Fatalf("expected vscode debug_disabled, got %+v", byHost[model.HostTypeExtension])
	}

	// 2. 注册 Bridge 处理器并执行自动注入（使用空参数触发“注入所有就绪宿主”）
	bridgeCh := make(chan string, 1)
	mgr.SetBridgeHandler(func(_ context.Context, hostType model.HostType, targetID string, payloadJSON string) (string, error) {
		bridgeCh <- fmt.Sprintf("%s:%s:%s", hostType, targetID, payloadJSON)
		return `{"ok":true,"quote":"it's \"fine\"\nline2","context":{"used_tokens":1200}}`, nil
	})

	if err := mgr.StartInjection(ctx, ""); err != nil {
		t.Fatalf("StartInjection failed: %v", err)
	}

	// 等待两个目标（webview 内嵌 jetski-frame 与 DOM 探测命中的 dom-fallback-1）完成注入
	waitUntil(t, 2*time.Second, func() bool {
		return mock.InjectedCount("jetski-iframe-1") == 1 && mock.InjectedCount("dom-fallback-1") == 1
	}, "expected both matched targets to be injected")

	// 确认非匹配 target 未被注入 HUD 脚本及 binding
	if mock.InjectedCount("devtools-1") != 0 || mock.InjectedCount("workbench-1") != 0 || mock.InjectedCount("webview-1") != 0 {
		t.Fatalf("unexpected injection on non-jetski targets: devtools=%d workbench=%d webview=%d",
			mock.InjectedCount("devtools-1"), mock.InjectedCount("workbench-1"), mock.InjectedCount("webview-1"))
	}
	if !mock.HasBinding("jetski-iframe-1", "__studioBridge") || !mock.HasBinding("dom-fallback-1", "__studioBridge") {
		t.Fatal("expected __studioBridge binding on both injected targets")
	}

	// 验证 ProbeAllHosts 反映 injected 状态与准确数量
	statuses, err = mgr.ProbeAllHosts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range statuses {
		if st.HostType == model.HostTypeIDE {
			if st.State != model.HostCDPStateInjected || !st.IsInjected || st.TargetCount != 2 || st.InjectedCount != 2 {
				t.Fatalf("unexpected injected IDE status: %+v", st)
			}
		}
	}

	// 3. 验证双向通信桥：页面调用 __studioBridge -> Go BridgeHandler -> __studioOnBridgeReply 回传
	mock.SendBindingCalled("jetski-iframe-1", "__studioBridge", `{"reqId":"req-99","action":"get_metrics","conversationId":"conv-1"}`)
	select {
	case callInfo := <-bridgeCh:
		if !strings.Contains(callInfo, "ide:jetski-iframe-1:") {
			t.Fatalf("unexpected bridge call context: %s", callInfo)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for BridgeHandler invocation")
	}
	waitUntil(t, 2*time.Second, func() bool {
		for _, expr := range mock.EvaluatedExprs("jetski-iframe-1") {
			if strings.Contains(expr, `window.__studioOnBridgeReply("req-99"`) && strings.Contains(expr, `used_tokens`) {
				return true
			}
		}
		return false
	}, "expected __studioOnBridgeReply evaluation on jetski-iframe-1")

	// 4. 验证实时指标广播 BroadcastMetrics
	mgr.BroadcastMetrics(`{"conversation_id":"conv-1","performance":{"first_token_ms":310,"tokens_per_second":68.5}}`)
	waitUntil(t, 2*time.Second, func() bool {
		check := func(id string) bool {
			for _, expr := range mock.EvaluatedExprs(id) {
				if strings.Contains(expr, "window.__studioOnMetricsUpdate(") && strings.Contains(expr, "310") {
					return true
				}
			}
			return false
		}
		return check("jetski-iframe-1") && check("dom-fallback-1")
	}, "expected BroadcastMetrics to reach all injected targets")

	// 5. 验证目标关闭事件正确清理会话计数
	mock.DestroyTarget("dom-fallback-1")
	waitUntil(t, 2*time.Second, func() bool {
		stList, _ := mgr.ProbeAllHosts(ctx)
		for _, st := range stList {
			if st.HostType == model.HostTypeIDE {
				return st.TargetCount == 1 && st.InjectedCount == 1
			}
		}
		return false
	}, "expected destroyed target to be cleaned up")

	// 6. 验证 StopInjection 通知页面卸载 DOM 并清理会话
	if err := mgr.StopInjection(model.HostTypeIDE); err != nil {
		t.Fatalf("StopInjection failed: %v", err)
	}
	waitUntil(t, 2*time.Second, func() bool {
		for _, expr := range mock.EvaluatedExprs("jetski-iframe-1") {
			if strings.Contains(expr, "window.__studioHudUnmount()") {
				return true
			}
		}
		return false
	}, "expected __studioHudUnmount on StopInjection")

	statuses, err = mgr.ProbeAllHosts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range statuses {
		if st.HostType == model.HostTypeIDE && (st.IsInjected || st.State != model.HostCDPStateReady) {
			t.Fatalf("expected IDE back to ready after StopInjection, got %+v", st)
		}
	}
}

func TestCDPManagerBridgeErrorAndDisconnectCleanup(t *testing.T) {
	mock := newMockCDPServer(t, []mockCDPTarget{
		{
			TargetID: "app-main",
			Type:     "page",
			URL:      "https://127.0.0.1:45678/jetski",
		},
	})
	defer mock.Close()

	dir := t.TempDir()
	portFile := filepath.Join(dir, "DevToolsActivePort")
	_ = os.WriteFile(portFile, []byte(fmt.Sprintf("%d\n/devtools/browser/test-browser-id\n", mock.Port())), 0600)

	mgr := NewCDPManager()
	mgr.hudScript = "window.__mockHud = 1;"
	mgr.probeRunning = func(context.Context) (map[model.HostType]bool, error) {
		return map[model.HostType]bool{model.HostTypeApp: true}, nil
	}
	mgr.resolveInstall = func(context.Context, model.HostType, string) (hostInstallation, error) {
		return hostInstallation{Root: dir, Executable: dir}, nil
	}
	mgr.readActivePort = func(hostType model.HostType) (*DevToolsActivePortInfo, error) {
		if hostType == model.HostTypeApp {
			return ParseDevToolsActivePortFile(portFile)
		}
		return nil, os.ErrNotExist
	}
	mgr.inspectArgv = func(model.HostType) (ArgvDebugStatus, error) {
		return ArgvDebugStatus{Supported: false}, nil
	}
	defer mgr.Close()

	mgr.SetBridgeHandler(func(context.Context, model.HostType, string, string) (string, error) {
		return "", errors.New("上游模型服务暂不可用")
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := mgr.StartInjection(ctx, model.HostTypeApp); err != nil {
		t.Fatalf("StartInjection(app) failed: %v", err)
	}
	waitUntil(t, 2*time.Second, func() bool {
		return mock.InjectedCount("app-main") == 1
	}, "expected app-main injected")

	mock.SendBindingCalled("app-main", "__studioBridge", `{"reqId":"err-1","action":"optimize_prompt"}`)
	waitUntil(t, 2*time.Second, func() bool {
		for _, expr := range mock.EvaluatedExprs("app-main") {
			if strings.Contains(expr, `window.__studioOnBridgeReply("err-1"`) && strings.Contains(expr, "上游模型服务暂不可用") {
				return true
			}
		}
		return false
	}, "expected error JSON reply via __studioOnBridgeReply")

	// 验证 cancel_optimize 能立即取消正在执行中的 optimize_prompt 上下文
	startedCh := make(chan struct{}, 1)
	canceledCh := make(chan struct{}, 1)
	mgr.SetBridgeHandler(func(callCtx context.Context, _ model.HostType, _ string, _ string) (string, error) {
		select {
		case startedCh <- struct{}{}:
		default:
		}
		<-callCtx.Done()
		select {
		case canceledCh <- struct{}{}:
		default:
		}
		return "", callCtx.Err()
	})
	mock.SendBindingCalled("app-main", "__studioBridge", `{"reqId":"opt-cancel-1","action":"optimize_prompt"}`)
	select {
	case <-startedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected optimize_prompt handler to start")
	}
	mock.SendBindingCalled("app-main", "__studioBridge", `{"reqId":"cancel-1","action":"cancel_optimize","targetReqId":"opt-cancel-1"}`)
	select {
	case <-canceledCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected cancel_optimize to cancel in-flight optimize_prompt context")
	}

	// 模拟宿主进程强制退出断开连接，验证 session 自动退出且状态回归
	mock.CloseConnections()
	waitUntil(t, 2*time.Second, func() bool {
		mgr.mu.RLock()
		_, exists := mgr.sessions[model.HostTypeApp]
		mgr.mu.RUnlock()
		return !exists
	}, "expected session removed after websocket disconnect")
}

func TestCDPAutoInjectionLifecycle(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	mock := newMockCDPServer(t, []mockCDPTarget{{
		TargetID: "auto-main", Type: "page", URL: "https://127.0.0.1:45678/jetski",
	}})
	defer mock.Close()
	mgr := NewCDPManager()
	defer mgr.Close()
	mgr.hudScript = "/* mock-hud */"
	running := false
	mgr.probeRunning = func(context.Context) (map[model.HostType]bool, error) {
		return map[model.HostType]bool{model.HostTypeIDE: running}, nil
	}
	mgr.resolveInstall = func(context.Context, model.HostType, string) (hostInstallation, error) {
		return hostInstallation{}, os.ErrNotExist
	}
	mgr.inspectArgv = func(model.HostType) (ArgvDebugStatus, error) {
		return ArgvDebugStatus{}, nil
	}
	failDial := true
	mgr.readActivePort = func(model.HostType) (*DevToolsActivePortInfo, error) {
		wsURL := fmt.Sprintf("ws://127.0.0.1:%d/devtools/browser/test-browser-id", mock.Port())
		if failDial {
			wsURL += "-unavailable"
		}
		return &DevToolsActivePortInfo{
			Port: mock.Port(), BrowserPath: "/devtools/browser/test-browser-id", WebSocketURL: wsURL,
		}, nil
	}
	reconcile := func(wantStarted bool) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		started, err := mgr.ReconcileAutoInjection(ctx)
		if err != nil || started != wantStarted {
			t.Fatalf("ReconcileAutoInjection = %v, %v; want started=%v", started, err, wantStarted)
		}
	}
	mgr.SetAutoInjectionEnabled(true)
	reconcile(false) // Studio 先启动，不把尚未运行的宿主当作已注入。
	running = true
	if started, err := mgr.ReconcileAutoInjection(context.Background()); started || err == nil {
		t.Fatal("expected recoverable connection error")
	}
	if st := mgr.probeSingleHost(context.Background(), model.HostTypeIDE, true); st.LastError == "" {
		t.Fatal("connection error was not exposed in status")
	}
	failDial = false
	reconcile(true)
	waitUntil(t, 2*time.Second, func() bool { return mock.InjectedCount("auto-main") == 1 }, "late host injection")
	mgr.mu.RLock()
	original := mgr.sessions[model.HostTypeIDE]
	mgr.mu.RUnlock()
	nextID := original.nextID.Load()
	for i := 0; i < 3; i++ {
		reconcile(false)
	}
	if original.nextID.Load() != nextID+3 || mock.InjectedCount("auto-main") != 1 {
		t.Fatal("each sweep should only discover targets, without reattaching or reinjecting the active page")
	}
	mock.DestroyTarget("auto-main")
	waitUntil(t, 2*time.Second, func() bool {
		st := mgr.probeSingleHost(context.Background(), model.HostTypeIDE, true)
		return !st.IsInjected && st.InjectedCount == 0 && st.State == model.HostCDPStateReady && st.LastError == ""
	}, "connected session without DOM targets must not report injected")
	reconcile(false)

	mock.CloseConnections()
	waitUntil(t, 2*time.Second, func() bool {
		mgr.mu.RLock()
		defer mgr.mu.RUnlock()
		return mgr.sessions[model.HostTypeIDE] == nil
	}, "disconnected session cleanup")
	// 重启后端口会变化，必须重新读取 DevToolsActivePort。
	restarted := newMockCDPServer(t, []mockCDPTarget{{
		TargetID: "restarted", Type: "page", URL: "https://127.0.0.1:45678/jetski",
	}})
	defer restarted.Close()
	mock = restarted
	reconcile(true)
	waitUntil(t, 2*time.Second, func() bool { return mock.InjectedCount("restarted") == 1 }, "restarted host injection")
	if err := mgr.StopInjection(model.HostTypeIDE); err != nil {
		t.Fatal(err)
	}
	reconcile(false)
	mgr.SetAutoInjectionEnabled(true) // 同值保存不能解除手动暂停。
	reconcile(false)
	if err := mgr.StartInjection(context.Background(), model.HostTypeIDE); err != nil {
		t.Fatal(err)
	}
	mgr.mu.RLock()
	paused := mgr.autoPaused[model.HostTypeIDE]
	mgr.mu.RUnlock()
	if paused {
		t.Fatal("manual enable did not clear pause")
	}
	if err := mgr.StopInjection("all"); err != nil {
		t.Fatal(err)
	}
	reconcile(false)
	mgr.SetAutoInjectionEnabled(false)
	reconcile(false)
	mgr.SetAutoInjectionEnabled(true)
	reconcile(true)
	mgr.SetAutoInjectionEnabled(false)
	mgr.mu.RLock()
	alive := mgr.sessions[model.HostTypeIDE].isAlive()
	mgr.mu.RUnlock()
	if !alive {
		t.Fatal("disabling auto must not unload an existing session")
	}
	mgr.Close()
	reconcile(false)
}

func newAutoInjectionTestManager(t *testing.T, mock *mockCDPServer) *CDPManager {
	t.Helper()
	mgr := NewCDPManager()
	t.Cleanup(mgr.Close)
	mgr.hudScript = "/* mock-hud */"
	dir := t.TempDir()
	mgr.probeRunning = func(context.Context) (map[model.HostType]bool, error) {
		return map[model.HostType]bool{model.HostTypeIDE: true}, nil
	}
	mgr.resolveInstall = func(context.Context, model.HostType, string) (hostInstallation, error) {
		return hostInstallation{Root: dir, Executable: dir}, nil
	}
	mgr.inspectArgv = func(model.HostType) (ArgvDebugStatus, error) {
		return ArgvDebugStatus{Configured: true}, nil
	}
	mgr.readActivePort = func(model.HostType) (*DevToolsActivePortInfo, error) {
		return &DevToolsActivePortInfo{
			Port: mock.Port(), BrowserPath: "/devtools/browser/test-browser-id",
			WebSocketURL: fmt.Sprintf("ws://127.0.0.1:%d/devtools/browser/test-browser-id", mock.Port()),
		}, nil
	}
	mgr.SetAutoInjectionEnabled(true)
	return mgr
}

func TestCDPAutoInjectionRetriesFailedTargets(t *testing.T) {
	for _, failure := range []string{"Target.setAutoAttach", "Target.attachToTarget", "Runtime.addBinding", "Runtime.evaluate", "exception"} {
		t.Run(failure, func(t *testing.T) {
			mock := newMockCDPServer(t, []mockCDPTarget{
				{TargetID: "healthy", Type: "page", URL: "https://127.0.0.1:45678/jetski"},
				{TargetID: "retry", Type: "page", URL: "https://127.0.0.1:45678/jetski"},
			})
			t.Cleanup(mock.Close)
			mgr := newAutoInjectionTestManager(t, mock)
			var failing, dropReply atomic.Bool
			var attempts atomic.Int32
			failing.Store(true)
			mock.handleRequest = func(ws *mockWSConn, req cdpWireMessage) bool {
				// 不发送 executionContextCreated，恢复必须来自后台重试而不是后续事件。
				if req.Method == "Runtime.enable" {
					raw, _ := json.Marshal(map[string]any{"id": req.ID, "result": map[string]any{}})
					_ = ws.writeText(raw)
					return true
				}
				method := failure
				if method == "exception" {
					method = "Runtime.evaluate"
				}
				mock.mu.Lock()
				targetID := mock.sessToTgt[req.SessionID]
				mock.mu.Unlock()
				if req.Method == "Target.attachToTarget" {
					var params struct {
						TargetID string `json:"targetId"`
					}
					_ = json.Unmarshal(req.Params, &params)
					targetID = params.TargetID
				}
				if targetID != "retry" || req.Method != method || (method == "Runtime.evaluate" && !strings.Contains(string(req.Params), "mock-hud")) {
					return false
				}
				attempts.Add(1)
				if dropReply.Load() {
					return true
				}
				if !failing.Load() {
					return false
				}
				response := map[string]any{"id": req.ID, "error": map[string]any{"code": -32000, "message": "temporary failure"}}
				if failure == "exception" {
					response = map[string]any{"id": req.ID, "result": map[string]any{"exceptionDetails": map[string]any{"text": "temporary failure"}}}
				}
				raw, _ := json.Marshal(response)
				_ = ws.writeText(raw)
				return true
			}
			if _, err := mgr.ReconcileAutoInjection(context.Background()); err != nil {
				t.Fatal(err)
			}
			initialInjected := 1
			if failure == "Target.setAutoAttach" {
				initialInjected = 2 // 递归附着失败不能阻断当前页面注入。
			}
			waitUntil(t, 2*time.Second, func() bool {
				st := mgr.probeSingleHost(context.Background(), model.HostTypeIDE, true)
				return st.InjectedCount == initialInjected && strings.Contains(st.LastError, "retry: ") && strings.Contains(st.LastError, "temporary failure")
			}, "target failure must be visible even with a healthy injected target")
			waitUntil(t, 2*time.Second, func() bool {
				if _, err := mgr.ReconcileAutoInjection(context.Background()); err != nil {
					t.Fatal(err)
				}
				return attempts.Load() == 2
			}, "one retry after initial worker exits")
			if attempts.Load() != 2 || mock.InjectedCount("healthy") != 1 {
				t.Fatal("expected one bounded retry without reinjecting the successful target")
			}
			dropReply.Store(true)
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
			defer cancel()
			_, err := mgr.ReconcileAutoInjection(ctx)
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("retry exceeded/ignored caller budget: %v", err)
			}
			st := mgr.probeSingleHost(context.Background(), model.HostTypeIDE, true)
			if !strings.Contains(st.LastError, "deadline exceeded") {
				t.Fatalf("retry timeout must be observable: %+v", st)
			}
			dropReply.Store(false)
			failing.Store(false)
			if _, err := mgr.ReconcileAutoInjection(context.Background()); err != nil {
				t.Fatal(err)
			}
			waitUntil(t, 2*time.Second, func() bool {
				st := mgr.probeSingleHost(context.Background(), model.HostTypeIDE, true)
				return st.InjectedCount == 2 && st.LastError == ""
			}, "failed or initially unattached target must recover without another host event")
			for i := 0; i < 3; i++ {
				if _, err := mgr.ReconcileAutoInjection(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			if attempts.Load() != 4 || mock.InjectedCount("healthy") != 1 || mock.InjectedCount("retry") != 1 {
				t.Fatal("successful targets were reinjected")
			}
		})
	}
}

func TestCDPStopUnmountsInFlightInjection(t *testing.T) {
	for _, closeManager := range []bool{false, true} {
		t.Run(fmt.Sprintf("close=%v", closeManager), func(t *testing.T) {
			mock := newMockCDPServer(t, []mockCDPTarget{{TargetID: "pending", Type: "page", URL: "https://127.0.0.1:45678/jetski"}})
			t.Cleanup(mock.Close)
			mgr := newAutoInjectionTestManager(t, mock)
			var mounted atomic.Bool
			var injections atomic.Int32
			evaluated := make(chan string, 1)
			unmounted := make(chan struct{}, 1)
			mock.handleRequest = func(ws *mockWSConn, req cdpWireMessage) bool {
				if req.Method != "Runtime.evaluate" {
					return false
				}
				if strings.Contains(string(req.Params), "mock-hud") {
					mounted.Store(true)
					injections.Add(1)
					evaluated <- req.SessionID
					return true // 宿主已执行脚本但不返回回应，injected 仍为 false。
				}
				if strings.Contains(string(req.Params), "__studioHudUnmount") {
					mounted.Store(false)
					unmounted <- struct{}{}
				}
				return false
			}
			if _, err := mgr.ReconcileAutoInjection(context.Background()); err != nil {
				t.Fatal(err)
			}
			var sessionID string
			select {
			case sessionID = <-evaluated:
			case <-time.After(2 * time.Second):
				t.Fatal("no in-flight injection")
			}
			mgr.mu.RLock()
			sess := mgr.sessions[model.HostTypeIDE]
			mgr.mu.RUnlock()
			_, injected := sess.counts()
			if injected != 0 {
				t.Fatal("fixture should have no acknowledged injection")
			}
			// 已排队的上下文事件不能在卸载后重新注入。
			sess.handleExecutionContextCreated(sessionID, 2)
			done := make(chan struct{})
			go func() {
				if closeManager {
					mgr.Close()
				} else {
					_ = mgr.StopInjection(model.HostTypeIDE)
				}
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("stop did not cancel in-flight evaluate")
			}
			select {
			case <-unmounted:
			default:
				t.Fatal("possibly injected target was not unmounted")
			}
			if mounted.Load() || injections.Load() != 1 || sess.tryEnterWG() {
				t.Fatal("HUD or worker survived stop")
			}
		})
	}
}

func TestCDPAutoInjectionPreconfigurationAndRecovery(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	mgr := NewCDPManager()
	defer mgr.Close()
	dir := t.TempDir()
	argv := filepath.Join(dir, "argv.json")
	// 损坏配置应保留，修复后下一轮自动恢复。
	if err := os.WriteFile(argv, []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	running := false
	mgr.probeRunning = func(context.Context) (map[model.HostType]bool, error) {
		return map[model.HostType]bool{model.HostTypeIDE: running}, nil
	}
	mgr.resolveInstall = func(_ context.Context, ht model.HostType, _ string) (hostInstallation, error) {
		if ht == model.HostTypeIDE {
			return hostInstallation{Root: dir, Executable: dir}, nil
		}
		return hostInstallation{}, os.ErrNotExist
	}
	mgr.inspectArgv = func(ht model.HostType) (ArgvDebugStatus, error) {
		if ht == model.HostTypeIDE {
			return InspectArgvDebugFile(argv)
		}
		return ArgvDebugStatus{}, nil
	}
	writes := 0
	mgr.enableArgvDebug = func(ht model.HostType) (bool, string, error) {
		if ht != model.HostTypeIDE {
			t.Fatalf("attempt to configure unsupported/uninstalled host: %s", ht)
		}
		writes++
		return EnableArgvRemoteDebugFile(argv)
	}
	mgr.readActivePort = func(model.HostType) (*DevToolsActivePortInfo, error) { return nil, os.ErrNotExist }
	ctx := context.Background()
	if _, err := mgr.ReconcileAutoInjection(ctx); err != nil || writes != 0 {
		t.Fatal("disabled auto performed work")
	}
	mgr.SetAutoInjectionEnabled(true)
	if started, err := mgr.ReconcileAutoInjection(ctx); started || err == nil {
		t.Fatal("expected invalid argv error, without injection")
	}
	if raw, _ := os.ReadFile(argv); string(raw) != "{broken" {
		t.Fatal("invalid argv was overwritten")
	}
	// 手动补齐 "remote-debugging-port": "0" 后，此前损坏配置留下的 LastError 必须自动清除。
	if err := os.WriteFile(argv, []byte("{\"remote-debugging-port\": \"0\"}"), 0600); err != nil {
		t.Fatal(err)
	}
	if started, err := mgr.ReconcileAutoInjection(ctx); started || err != nil {
		t.Fatalf("manually fixed argv should clear stale error: %v, %v", started, err)
	}
	if st := mgr.probeSingleHost(ctx, model.HostTypeIDE, false); st.LastError != "" || !st.ArgvConfigured {
		t.Fatalf("expected stale argv error cleared after manual fix: %+v", st)
	}
	if err := os.WriteFile(argv, []byte("{\"existing\": true}"), 0600); err != nil {
		t.Fatal(err)
	}
	if started, err := mgr.ReconcileAutoInjection(ctx); started || err != nil {
		t.Fatalf("preconfigure stopped host: %v, %v", started, err)
	}
	st := mgr.probeSingleHost(ctx, model.HostTypeIDE, false)
	if !st.ArgvConfigured || st.IsInjected || st.NeedsRestart || st.LastError != "" || st.State != model.HostCDPStateNotRunning {
		t.Fatalf("stopped host status: %+v", st)
	}
	running = true
	if _, err := mgr.ReconcileAutoInjection(ctx); err != nil {
		t.Fatal(err)
	}
	st = mgr.probeSingleHost(ctx, model.HostTypeIDE, true)
	if !st.NeedsRestart || st.IsInjected || writes != 2 {
		t.Fatalf("expected restart hint without repeated writes: writes=%d status=%+v", writes, st)
	}
	if raw, err := os.ReadFile(argv + ".studio.bak"); err != nil || string(raw) != "{\"existing\": true}" {
		t.Fatalf("original argv backup: %s, %v", raw, err)
	}
}

func TestCDPAutoInjectionCancellation(t *testing.T) {
	for _, action := range []string{"disable", "close", "parent"} {
		t.Run(action, func(t *testing.T) {
			mgr := NewCDPManager()
			defer mgr.Close()
			entered := make(chan struct{})
			mgr.probeRunning = func(ctx context.Context) (map[model.HostType]bool, error) {
				close(entered)
				<-ctx.Done()
				return nil, ctx.Err()
			}
			mgr.SetAutoInjectionEnabled(true)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { _, err := mgr.ReconcileAutoInjection(ctx); done <- err }()
			<-entered
			switch action {
			case "disable":
				mgr.SetAutoInjectionEnabled(false)
			case "close":
				mgr.Close()
			case "parent":
				cancel()
			}
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("expected canceled reconcile, got %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("auto reconcile did not stop")
			}
		})
	}
}

func TestCDPAutoInjectionSkipsUnsupportedAutoAttach(t *testing.T) {
	mock := newMockCDPServer(t, []mockCDPTarget{
		{TargetID: "leaf", Type: "page", URL: "https://127.0.0.1:45678/jetski"},
	})
	t.Cleanup(mock.Close)
	mgr := newAutoInjectionTestManager(t, mock)
	var autoAttachAttempts atomic.Int32
	mock.handleRequest = func(ws *mockWSConn, req cdpWireMessage) bool {
		if req.Method == "Target.setAutoAttach" && req.SessionID != "" {
			autoAttachAttempts.Add(1)
			raw, _ := json.Marshal(map[string]any{
				"id":    req.ID,
				"error": map[string]any{"code": -32601, "message": "'Target.setAutoAttach' wasn't found"},
			})
			_ = ws.writeText(raw)
			return true
		}
		return false
	}

	if _, err := mgr.ReconcileAutoInjection(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 2*time.Second, func() bool {
		st := mgr.probeSingleHost(context.Background(), model.HostTypeIDE, true)
		return st.InjectedCount == 1 && st.IsInjected && st.LastError == ""
	}, "unsupported Target.setAutoAttach must still inject without surfacing LastError")

	for i := 0; i < 3; i++ {
		if _, err := mgr.ReconcileAutoInjection(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if got := autoAttachAttempts.Load(); got != 1 {
		t.Fatalf("unsupported Target.setAutoAttach retried %d times, want 1", got)
	}
}

func TestCDPManualStartInjectionRetriesPendingTargets(t *testing.T) {
	mock := newMockCDPServer(t, []mockCDPTarget{
		{TargetID: "pending", Type: "page", URL: "https://127.0.0.1:45678/jetski"},
	})
	t.Cleanup(mock.Close)
	mgr := newAutoInjectionTestManager(t, mock)
	mgr.SetAutoInjectionEnabled(false)

	var failing atomic.Bool
	failing.Store(true)
	mock.handleRequest = func(ws *mockWSConn, req cdpWireMessage) bool {
		if req.Method == "Runtime.evaluate" && strings.Contains(string(req.Params), "mock-hud") && failing.Load() {
			raw, _ := json.Marshal(map[string]any{
				"id":    req.ID,
				"error": map[string]any{"code": -32000, "message": "temporary eval failure"},
			})
			_ = ws.writeText(raw)
			return true
		}
		return false
	}

	if err := mgr.StartInjection(context.Background(), model.HostTypeIDE); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 2*time.Second, func() bool {
		st := mgr.probeSingleHost(context.Background(), model.HostTypeIDE, true)
		return st.State == model.HostCDPStateReady && st.InjectedCount == 0 && strings.Contains(st.LastError, "temporary eval failure")
	}, "initial failed target must keep session Ready with LastError")

	failing.Store(false)
	if err := mgr.StartInjection(context.Background(), model.HostTypeIDE); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 2*time.Second, func() bool {
		st := mgr.probeSingleHost(context.Background(), model.HostTypeIDE, true)
		return st.State == model.HostCDPStateInjected && st.InjectedCount == 1 && st.LastError == ""
	}, "manual StartInjection on alive session must retry pending targets")
}

func TestCDPManagerConcurrentBroadcastAndStopRace(t *testing.T) {
	mock := newMockCDPServer(t, []mockCDPTarget{
		{
			TargetID: "app-main",
			Type:     "page",
			URL:      "https://127.0.0.1:45678/jetski",
		},
	})
	defer mock.Close()

	dir := t.TempDir()
	portFile := filepath.Join(dir, "DevToolsActivePort")
	_ = os.WriteFile(portFile, []byte(fmt.Sprintf("%d\n/devtools/browser/test-browser-id\n", mock.Port())), 0600)

	mgr := NewCDPManager()
	mgr.hudScript = "window.__mockHud = 1;"
	mgr.probeRunning = func(context.Context) (map[model.HostType]bool, error) {
		return map[model.HostType]bool{model.HostTypeApp: true}, nil
	}
	mgr.resolveInstall = func(context.Context, model.HostType, string) (hostInstallation, error) {
		return hostInstallation{Root: dir, Executable: dir}, nil
	}
	mgr.readActivePort = func(hostType model.HostType) (*DevToolsActivePortInfo, error) {
		if hostType == model.HostTypeApp {
			return ParseDevToolsActivePortFile(portFile)
		}
		return nil, os.ErrNotExist
	}
	mgr.inspectArgv = func(model.HostType) (ArgvDebugStatus, error) {
		return ArgvDebugStatus{Supported: false}, nil
	}
	defer mgr.Close()

	for round := 0; round < 12; round++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := mgr.StartInjection(ctx, model.HostTypeApp); err != nil {
			cancel()
			t.Fatalf("round %d StartInjection(app) failed: %v", round, err)
		}
		cancel()

		var wg sync.WaitGroup
		startGate := make(chan struct{})
		for worker := 0; worker < 4; worker++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-startGate
				for j := 0; j < 25; j++ {
					mgr.BroadcastMetrics(`{"context":{"used_tokens":1024}}`)
				}
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-startGate
			_, _ = mgr.ProbeAllHosts(context.Background())
		}()
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-startGate
			time.Sleep(time.Duration(round%3) * time.Millisecond)
			_ = mgr.StopInjection(model.HostTypeApp)
		}()
		close(startGate)
		wg.Wait()
	}

	// 验证 BroadcastMetrics 与 Close() 并发不发生 WaitGroup 竞态
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := mgr.StartInjection(ctx, model.HostTypeApp); err != nil {
		t.Fatalf("final StartInjection(app) failed: %v", err)
	}
	var closeWG sync.WaitGroup
	gate := make(chan struct{})
	for i := 0; i < 3; i++ {
		closeWG.Add(1)
		go func() {
			defer closeWG.Done()
			<-gate
			for j := 0; j < 20; j++ {
				mgr.BroadcastMetrics(`{"context":{"used_tokens":2048}}`)
			}
		}()
	}
	closeWG.Add(1)
	go func() {
		defer closeWG.Done()
		<-gate
		mgr.Close()
	}()
	close(gate)
	closeWG.Wait()
}

func TestCDPWebSocketFragmentAndPingPong(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Sec-WebSocket-Key")
		hj := w.(http.Hijacker)
		conn, rw, err := hj.Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		h := sha1.New()
		_, _ = io.WriteString(h, key+wsGUID)
		accept := base64.StdEncoding.EncodeToString(h.Sum(nil))
		_, _ = io.WriteString(rw, fmt.Sprintf(
			"HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n",
			accept,
		))
		_ = rw.Flush()

		ws := &mockWSConn{conn: conn, br: rw.Reader}
		// 发送第一分片 (FIN=0, opcode=Text)
		_, _ = conn.Write([]byte{0x01, 5, 'h', 'e', 'l', 'l', 'o'})
		// 穿插发送 Ping 控制帧 (FIN=1, opcode=Ping)
		_, _ = conn.Write([]byte{0x89, 2, 'p', 'i'})
		// 等待客户端回复 Pong 控制帧
		var pongHdr [2]byte
		if _, err := io.ReadFull(ws.br, pongHdr[:]); err != nil || (pongHdr[0]&0x0F) != wsOpcodePong {
			return
		}
		var mask [4]byte
		_, _ = io.ReadFull(ws.br, mask[:])
		pongBody := make([]byte, int(pongHdr[1]&0x7F))
		_, _ = io.ReadFull(ws.br, pongBody)
		// 发送末分片 (FIN=1, opcode=Continuation)
		_, _ = conn.Write([]byte{0x80, 6, '-', 'w', 'o', 'r', 'l', 'd'})
		_, _ = ws.readText()
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := dialCDPWebSocket(ctx, wsURL)
	if err != nil {
		t.Fatalf("dialCDPWebSocket failed: %v", err)
	}
	defer conn.Close()

	msg, err := conn.ReadText()
	if err != nil {
		t.Fatalf("ReadText failed: %v", err)
	}
	if string(msg) != "hello-world" {
		t.Fatalf("fragmented message mismatch: got %q", msg)
	}
	if err := conn.WriteText([]byte("done")); err != nil {
		t.Fatalf("WriteText failed: %v", err)
	}
}

// -----------------------------------------------------------------------------
// 测试辅助：纯 Go 标准库实现的 Mock Browser-Level CDP Server
// -----------------------------------------------------------------------------

type mockCDPTarget struct {
	TargetID          string
	Type              string
	URL               string
	HasComposerFooter bool
	Children          []mockCDPTarget
}

type mockCDPServer struct {
	t      *testing.T
	server *httptest.Server
	port   int

	mu            sync.Mutex
	targets       map[string]mockCDPTarget
	children      map[string][]mockCDPTarget // parentTargetID -> children
	sessToTgt     map[string]string
	tgtToSess     map[string]string
	bindings      map[string][]string
	evals         map[string][]string
	injectCount   map[string]int
	conns         []*mockWSConn
	nextSessID    int
	handleRequest func(*mockWSConn, cdpWireMessage) bool // 连接前设置；模拟失败或丢失回包。
}

func newMockCDPServer(t *testing.T, topTargets []mockCDPTarget) *mockCDPServer {
	t.Helper()
	m := &mockCDPServer{
		t:           t,
		targets:     make(map[string]mockCDPTarget),
		children:    make(map[string][]mockCDPTarget),
		sessToTgt:   make(map[string]string),
		tgtToSess:   make(map[string]string),
		bindings:    make(map[string][]string),
		evals:       make(map[string][]string),
		injectCount: make(map[string]int),
	}
	for _, tgt := range topTargets {
		m.targets[tgt.TargetID] = tgt
		if len(tgt.Children) > 0 {
			m.children[tgt.TargetID] = append([]mockCDPTarget(nil), tgt.Children...)
			for _, ch := range tgt.Children {
				m.targets[ch.TargetID] = ch
			}
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/json/version", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Browser":              "Chrome/130.0.0.0",
			"webSocketDebuggerUrl": fmt.Sprintf("ws://127.0.0.1:%d/devtools/browser/test-browser-id", m.port),
		})
	})
	mux.HandleFunc("/json/list", func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		var list []map[string]any
		for _, tgt := range m.targets {
			list = append(list, map[string]any{
				"id":   tgt.TargetID,
				"type": tgt.Type,
				"url":  tgt.URL,
			})
		}
		m.mu.Unlock()
		_ = json.NewEncoder(w).Encode(list)
	})
	mux.HandleFunc("/devtools/browser/test-browser-id", m.handleWS)

	m.server = httptest.NewServer(mux)
	parsed, _ := url.Parse(m.server.URL)
	p, _ := strconv.Atoi(parsed.Port())
	m.port = p
	return m
}

func (m *mockCDPServer) Port() int {
	return m.port
}

func (m *mockCDPServer) Close() {
	m.CloseConnections()
	m.server.Close()
}

func (m *mockCDPServer) CloseConnections() {
	m.mu.Lock()
	conns := append([]*mockWSConn(nil), m.conns...)
	m.conns = nil
	m.mu.Unlock()
	for _, c := range conns {
		_ = c.conn.Close()
	}
}

func (m *mockCDPServer) InjectedCount(targetID string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.injectCount[targetID]
}

func (m *mockCDPServer) HasBinding(targetID, name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, b := range m.bindings[targetID] {
		if b == name {
			return true
		}
	}
	return false
}

func (m *mockCDPServer) EvaluatedExprs(targetID string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.evals[targetID]...)
}

func (m *mockCDPServer) SendBindingCalled(targetID, name, payload string) {
	m.mu.Lock()
	sessID := m.tgtToSess[targetID]
	conns := append([]*mockWSConn(nil), m.conns...)
	m.mu.Unlock()
	if sessID == "" {
		return
	}
	ev, _ := json.Marshal(map[string]any{
		"method":    "Runtime.bindingCalled",
		"sessionId": sessID,
		"params": map[string]any{
			"name":    name,
			"payload": payload,
		},
	})
	for _, c := range conns {
		_ = c.writeText(ev)
	}
}

func (m *mockCDPServer) DestroyTarget(targetID string) {
	m.mu.Lock()
	delete(m.targets, targetID)
	sessID := m.tgtToSess[targetID]
	delete(m.tgtToSess, targetID)
	delete(m.sessToTgt, sessID)
	conns := append([]*mockWSConn(nil), m.conns...)
	m.mu.Unlock()

	ev, _ := json.Marshal(map[string]any{
		"method": "Target.targetDestroyed",
		"params": map[string]any{"targetId": targetID},
	})
	for _, c := range conns {
		_ = c.writeText(ev)
	}
}

func (m *mockCDPServer) handleWS(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		http.Error(w, "missing key", http.StatusBadRequest)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "hijack unsupported", http.StatusInternalServerError)
		return
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return
	}
	h := sha1.New()
	_, _ = io.WriteString(h, key+wsGUID)
	accept := base64.StdEncoding.EncodeToString(h.Sum(nil))
	_, _ = io.WriteString(rw, fmt.Sprintf(
		"HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n",
		accept,
	))
	_ = rw.Flush()

	ws := &mockWSConn{conn: conn, br: rw.Reader}
	m.mu.Lock()
	m.conns = append(m.conns, ws)
	m.mu.Unlock()

	defer func() { _ = conn.Close() }()

	for {
		raw, err := ws.readText()
		if err != nil {
			return
		}
		var req cdpWireMessage
		if json.Unmarshal(raw, &req) != nil {
			continue
		}
		m.handleCDPRequest(ws, req)
	}
}

func (m *mockCDPServer) attachTarget(targetID string) (string, mockCDPTarget, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tgt, ok := m.targets[targetID]
	if !ok {
		return "", mockCDPTarget{}, false
	}
	if sessID, exists := m.tgtToSess[targetID]; exists {
		return sessID, tgt, true
	}
	m.nextSessID++
	sessID := fmt.Sprintf("sess-%d", m.nextSessID)
	m.tgtToSess[targetID] = sessID
	m.sessToTgt[sessID] = targetID
	return sessID, tgt, true
}

func (m *mockCDPServer) handleCDPRequest(ws *mockWSConn, req cdpWireMessage) {
	if m.handleRequest != nil && m.handleRequest(ws, req) {
		return
	}
	sendReply := func(result any) {
		b, _ := json.Marshal(map[string]any{
			"id":     req.ID,
			"result": result,
		})
		_ = ws.writeText(b)
	}
	sendEvent := func(method string, sessID string, params any) {
		msg := map[string]any{
			"method": method,
			"params": params,
		}
		if sessID != "" {
			msg["sessionId"] = sessID
		}
		b, _ := json.Marshal(msg)
		_ = ws.writeText(b)
	}

	switch req.Method {
	case "Target.setDiscoverTargets":
		sendReply(map[string]any{})

	case "Target.setAutoAttach":
		sendReply(map[string]any{})
		// 仅在父 webview 会话开启 setAutoAttach 时才推送其子 iframe（模拟真实 OOPIF 穿透）
		if req.SessionID != "" {
			m.mu.Lock()
			parentID := m.sessToTgt[req.SessionID]
			kids := append([]mockCDPTarget(nil), m.children[parentID]...)
			m.mu.Unlock()
			for _, kid := range kids {
				kidSess, tgt, ok := m.attachTarget(kid.TargetID)
				if ok {
					sendEvent("Target.attachedToTarget", "", map[string]any{
						"sessionId": kidSess,
						"targetInfo": map[string]any{
							"targetId": tgt.TargetID,
							"type":     tgt.Type,
							"url":      tgt.URL,
						},
					})
				}
			}
		}

	case "Target.getTargets":
		// 默认仅返回顶层 Targets（子 iframe 隐藏在 webview 内，必须靠 setAutoAttach 穿透）
		m.mu.Lock()
		isChild := make(map[string]bool)
		for _, kids := range m.children {
			for _, k := range kids {
				isChild[k.TargetID] = true
			}
		}
		var infos []map[string]any
		for _, tgt := range m.targets {
			if isChild[tgt.TargetID] {
				continue
			}
			infos = append(infos, map[string]any{
				"targetId": tgt.TargetID,
				"type":     tgt.Type,
				"url":      tgt.URL,
			})
		}
		m.mu.Unlock()
		sendReply(map[string]any{"targetInfos": infos})

	case "Target.attachToTarget":
		var p struct {
			TargetID string `json:"targetId"`
		}
		_ = json.Unmarshal(req.Params, &p)
		sessID, _, ok := m.attachTarget(p.TargetID)
		if !ok {
			b, _ := json.Marshal(map[string]any{
				"id":    req.ID,
				"error": map[string]any{"code": -32000, "message": "target not found"},
			})
			_ = ws.writeText(b)
			return
		}
		sendReply(map[string]any{"sessionId": sessID})

	case "Runtime.enable":
		sendReply(map[string]any{})
		if req.SessionID != "" {
			sendEvent("Runtime.executionContextCreated", req.SessionID, map[string]any{
				"context": map[string]any{
					"id":      1,
					"auxData": map[string]any{"isDefault": true},
				},
			})
		}

	case "Runtime.addBinding":
		var p struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(req.Params, &p)
		m.mu.Lock()
		targetID := m.sessToTgt[req.SessionID]
		if targetID != "" && p.Name != "" {
			m.bindings[targetID] = append(m.bindings[targetID], p.Name)
		}
		m.mu.Unlock()
		sendReply(map[string]any{})

	case "Runtime.evaluate":
		var p struct {
			Expression string `json:"expression"`
		}
		_ = json.Unmarshal(req.Params, &p)
		m.mu.Lock()
		targetID := m.sessToTgt[req.SessionID]
		tgt := m.targets[targetID]
		if targetID != "" {
			m.evals[targetID] = append(m.evals[targetID], p.Expression)
			if strings.Contains(p.Expression, "mock-hud") || strings.Contains(p.Expression, "__mockHud") {
				m.injectCount[targetID]++
			}
		}
		m.mu.Unlock()

		var val any = true
		if strings.Contains(p.Expression, "querySelector('.agy-composer-footer')") {
			val = tgt.HasComposerFooter
		}
		sendReply(map[string]any{"result": map[string]any{"value": val}})

	default:
		sendReply(map[string]any{})
	}
}

type mockWSConn struct {
	conn    net.Conn
	br      *bufio.Reader
	writeMu sync.Mutex
}

func (c *mockWSConn) readText() ([]byte, error) {
	var msg []byte
	for {
		var hdr [2]byte
		if _, err := io.ReadFull(c.br, hdr[:]); err != nil {
			return nil, err
		}
		fin := (hdr[0] & 0x80) != 0
		opcode := hdr[0] & 0x0F
		masked := (hdr[1] & 0x80) != 0
		length := uint64(hdr[1] & 0x7F)
		switch length {
		case 126:
			var ext [2]byte
			if _, err := io.ReadFull(c.br, ext[:]); err != nil {
				return nil, err
			}
			length = uint64(binary.BigEndian.Uint16(ext[:]))
		case 127:
			var ext [8]byte
			if _, err := io.ReadFull(c.br, ext[:]); err != nil {
				return nil, err
			}
			length = binary.BigEndian.Uint64(ext[:])
		}
		var maskKey [4]byte
		if masked {
			if _, err := io.ReadFull(c.br, maskKey[:]); err != nil {
				return nil, err
			}
		}
		payload := make([]byte, int(length))
		if length > 0 {
			if _, err := io.ReadFull(c.br, payload); err != nil {
				return nil, err
			}
			if masked {
				for i := range payload {
					payload[i] ^= maskKey[i%4]
				}
			}
		}
		if opcode == wsOpcodeClose {
			return nil, io.EOF
		}
		if opcode == wsOpcodePing {
			_ = c.writeFrame(wsOpcodePong, payload)
			continue
		}
		msg = append(msg, payload...)
		if fin {
			return msg, nil
		}
	}
}

func (c *mockWSConn) writeText(data []byte) error {
	return c.writeFrame(wsOpcodeText, data)
}

func (c *mockWSConn) writeFrame(opcode byte, payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	frame := []byte{0x80 | opcode}
	n := len(payload)
	switch {
	case n < 126:
		frame = append(frame, byte(n))
	case n <= 65535:
		frame = append(frame, 126, byte(n>>8), byte(n))
	default:
		var ext [8]byte
		binary.BigEndian.PutUint64(ext[:], uint64(n))
		frame = append(frame, 127)
		frame = append(frame, ext[:]...)
	}
	frame = append(frame, payload...)
	_, err := c.conn.Write(frame)
	return err
}

func waitUntil(t *testing.T, timeout time.Duration, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %s", msg)
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func TestCDPManagerSetHUDLanguageInjectionPrefix(t *testing.T) {
	mgr := NewCDPManager()
	mgr.hudScript = "/* mock-hud */"
	if got := mgr.hudInjectionScript(); got != "/* mock-hud */" {
		t.Fatalf("expected raw script when hudLang unset, got %q", got)
	}
	mgr.SetHUDLanguage("en-US")
	got := mgr.hudInjectionScript()
	if !strings.HasPrefix(got, `window.__studioHudLang="en-US";`) || !strings.Contains(got, "/* mock-hud */") {
		t.Fatalf("expected en-US language bootstrap prefix, got %q", got)
	}
}
