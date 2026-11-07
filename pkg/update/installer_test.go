package update

import (
	"strings"
	"testing"
)

func TestBuildWindowsUpdateScript_Contract(t *testing.T) {
	pid := 12345
	exePath := `C:\Users\Developer\Downloads\Antigravity-Studio-1.15.0-windows-x64.exe`
	appExe := `C:\Users\Developer\AppData\Local\Programs\Antigravity Studio\Antigravity Studio.exe`
	expectedInstallDir := windowsDir(appExe)

	script := buildWindowsUpdateScript(pid, exePath, appExe)

	// 1. 验证目标进程退出与等待
	if !strings.Contains(script, "Get-Process -Id 12345") {
		t.Fatalf("脚本缺少等待目标进程退出的逻辑: %s", script)
	}
	if !strings.Contains(script, "WaitForExit(30000)") {
		t.Fatalf("脚本缺少超时等待: %s", script)
	}
	if !strings.Contains(script, "Stop-Process -Id 12345 -Force") {
		t.Fatalf("脚本缺少超时强杀保护: %s", script)
	}

	// 2. 验证缓冲等待内核句柄与防病毒扫描释放
	if !strings.Contains(script, "Start-Sleep -Milliseconds 1000") {
		t.Fatalf("脚本缺少句柄释放缓冲: %s", script)
	}

	// 3. 验证 NSIS /S 与 /D= 目录注入（严格无引号）
	if !strings.Contains(script, "$setupArgs = \"/S /D=$installDir\"") {
		t.Fatalf("脚本缺少正确的 NSIS /D= 参数规范: %s", script)
	}
	if !strings.Contains(script, "$installDir = '"+expectedInstallDir+"'") {
		t.Fatalf("脚本未正确绑定当前运行目录为安装目标目录: %s", script)
	}

	// 4. 验证严格的 ExitCode 校验与错误阻断
	if !strings.Contains(script, "if ($exitCode -eq 0)") {
		t.Fatalf("脚本缺少退出码判断: %s", script)
	}
	if !strings.Contains(script, "Wscript.Shell") {
		t.Fatalf("脚本缺少失败时的弹窗提示: %s", script)
	}
	if !strings.Contains(script, "antigravity_update.log") {
		t.Fatalf("脚本缺少排查日志记录: %s", script)
	}
}

func TestBuildWindowsUpdateScript_EscapeSingleQuote(t *testing.T) {
	pid := 8888
	exePath := `C:\Users\O'Connor\Downloads\Antigravity's-Update.exe`
	appExe := `C:\Program Files (x86)\O'Connor's Studio\Studio.exe`

	script := buildWindowsUpdateScript(pid, exePath, appExe)

	// 单引号转义为双单引号 ''
	if !strings.Contains(script, `C:\Users\O''Connor\Downloads\Antigravity''s-Update.exe`) {
		t.Fatalf("安装包路径中的单引号未正确转义: %s", script)
	}
	if !strings.Contains(script, `C:\Program Files (x86)\O''Connor''s Studio\Studio.exe`) {
		t.Fatalf("应用路径中的单引号未正确转义: %s", script)
	}
	if !strings.Contains(script, `C:\Program Files (x86)\O''Connor''s Studio`) {
		t.Fatalf("安装目录路径中的单引号未正确转义: %s", script)
	}
}
