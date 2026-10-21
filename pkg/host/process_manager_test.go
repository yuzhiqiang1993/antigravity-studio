package host

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestProcessManager_NeverKillsStudioItself(t *testing.T) {
	selfPid := os.Getpid()
	mockSnapshots := []ProcessSnapshot{
		{
			PID:         selfPid,
			Executable:  "antigravity-studio",
			CommandLine: "/Applications/Antigravity Studio.app/Contents/MacOS/antigravity-studio",
		},
		{
			PID:         99991,
			Executable:  "antigravity-studio-core-go",
			CommandLine: "./bin/antigravity-studio",
		},
		{
			PID:         99992,
			Executable:  "Antigravity",
			CommandLine: "/Applications/Antigravity.app/Contents/MacOS/Antigravity",
		},
		{
			PID:         99993,
			Executable:  "language_server",
			CommandLine: "/Applications/Antigravity.app/Contents/Resources/bin/language_server --csrf_token=123",
		},
	}

	// 验证 ClassifyHost 排除 studio
	for _, s := range mockSnapshots[:2] {
		hType, ok := ClassifyHost(s)
		if ok && hType == model.HostTypeApp {
			t.Fatalf("Studio 自身进程不应被误判为 HostTypeApp: %v", s)
		}
	}

	// 验证真正 App 进程被正常识别
	hTypeApp, okApp := ClassifyHost(mockSnapshots[2])
	if !okApp || hTypeApp != model.HostTypeApp {
		t.Fatalf("真实的 Antigravity App 应该被识别为 HostTypeApp, got: %v, %v", hTypeApp, okApp)
	}
}

func TestFindHostPids_ExtensionTargetsVsCodeMainProcess(t *testing.T) {
	snapshots := []ProcessSnapshot{
		{
			PID:         100,
			Executable:  "/Applications/Visual Studio Code.app/Contents/MacOS/Code",
			CommandLine: "/Applications/Visual Studio Code.app/Contents/MacOS/Code",
		},
		{
			PID:         101,
			Executable:  "/Applications/Visual Studio Code.app/Contents/Frameworks/Code Helper.app/Contents/MacOS/Code Helper",
			CommandLine: "/Applications/Visual Studio Code.app/Contents/Frameworks/Code Helper.app/Contents/MacOS/Code Helper --type=gpu-process --user-data-dir=/tmp/code",
		},
		{
			PID:         102,
			Executable:  "/Applications/Visual Studio Code.app/Contents/Frameworks/Electron Framework.framework/Helpers/chrome_crashpad_handler",
			CommandLine: "/Applications/Visual Studio Code.app/Contents/Frameworks/Electron Framework.framework/Helpers/chrome_crashpad_handler --monitor-self",
		},
		{
			PID:         103,
			Executable:  "language_server",
			CommandLine: "/Applications/Antigravity.app/Contents/Resources/bin/language_server --csrf_token=test --app_data_dir antigravity",
		},
		{
			PID:         104,
			Executable:  "/Applications/Antigravity.app/Contents/MacOS/Antigravity",
			CommandLine: "/Applications/Antigravity.app/Contents/MacOS/Antigravity",
		},
		{
			PID:         105,
			Executable:  "/opt/homebrew/bin/node",
			CommandLine: "/opt/homebrew/bin/node /Users/test/Library/Application Support/Zed/languages/vscode-eslint/server/out/eslintServer.js --stdio",
		},
		{
			PID:         106,
			Executable:  "/Applications/Visual Studio Code.app/Contents/Resources/app/node_modules.asar.unpacked/@github/copilot-sdk-darwin-arm64/prebuilds/darwin-arm64/copilot-runtime",
			CommandLine: "/Applications/Visual Studio Code.app/Contents/Resources/app/node_modules.asar.unpacked/@github/copilot-sdk-darwin-arm64/prebuilds/darwin-arm64/copilot-runtime --headless --no-auto-update",
		},
		{
			PID:         107,
			Executable:  "/Applications/Visual Studio Code.app/Contents/MacOS/Code",
			CommandLine: "/Applications/Visual Studio Code.app/Contents/MacOS/Code --no-sandbox",
		},
	}

	manager := &ProcessManager{
		scanProcesses: func(context.Context) ([]ProcessSnapshot, error) {
			return snapshots, nil
		},
	}

	extensionPids := manager.findHostPids(model.HostTypeExtension)
	if len(extensionPids) != 2 || !slices.Contains(extensionPids, 100) || !slices.Contains(extensionPids, 107) {
		t.Fatalf("extension control targets = %v, want VS Code main processes [100 107]", extensionPids)
	}

	vscodePids := manager.findHostPids(model.HostTypeVSCode)
	if len(vscodePids) != 2 || !slices.Contains(vscodePids, 100) || !slices.Contains(vscodePids, 107) {
		t.Fatalf("vscode control targets = %v, want VS Code main processes [100 107]", vscodePids)
	}

	appPids := manager.findHostPids(model.HostTypeApp)
	if !slices.Contains(appPids, 103) || !slices.Contains(appPids, 104) {
		t.Fatalf("app control targets = %v, want App main + its language_server", appPids)
	}
}
