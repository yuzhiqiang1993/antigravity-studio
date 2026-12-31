package controlplane

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func controlCLIPowerShellPath(cliPath string) string {
	if strings.HasSuffix(strings.ToLower(cliPath), ".cmd") {
		return cliPath[:len(cliPath)-4] + ".ps1"
	}
	return cliPath + ".ps1"
}

func bundledWindowsCLI(exe string) string {
	if !strings.EqualFold(filepath.Base(exe), model.AppName+".exe") {
		return ""
	}
	path := filepath.Join(filepath.Dir(exe), "studioctl.exe")
	if fi, err := os.Lstat(path); err == nil && fi.Mode().IsRegular() {
		return path
	}
	return ""
}

func controlPowerShellScript(marker, exe, args string) string {
	literal := "'" + strings.ReplaceAll(exe, "'", "''") + "'"
	return "\ufeff# " + marker + "\n$ErrorActionPreference = 'Stop'\n& " + literal + args + " @args\nexit $LASTEXITCODE\n"
}

func controlCLIWrapperForOS(goos, exe string) (script, ps, legacyScript, legacyPS string) {
	if goos == "windows" {
		script = "@echo off\r\nrem " + controlCLIWrapperMarker + "\r\nsetlocal DisableDelayedExpansion\r\npowershell.exe -NoLogo -NoProfile -NonInteractive -ExecutionPolicy Bypass -File \"%~dpn0.ps1\" %*\r\nexit /b %errorlevel%\r\n"
		ps = controlPowerShellScript(controlCLIWrapperMarker, exe, " ctl")
		if cli := bundledWindowsCLI(exe); cli != "" {
			ps = controlPowerShellScript(controlCLIWrapperMarker, cli, "")
		}
		legacyScript = "@echo off\r\nrem " + legacyControlCLIWrapperMarkerV1 + "\r\nsetlocal DisableDelayedExpansion\r\npowershell.exe -NoLogo -NoProfile -NonInteractive -ExecutionPolicy Bypass -File \"%~f0.ps1\" %*\r\nexit /b %errorlevel%\r\n"
		legacyPS = controlPowerShellScript(legacyControlCLIWrapperMarkerV1, exe, " ctl")
		return script, ps, legacyScript, legacyPS
	}
	quoted := "'" + strings.ReplaceAll(exe, "'", "'\"'\"'") + "'"
	script = fmt.Sprintf("#!/bin/sh\n# %s\nexec %s ctl \"$@\"\n", controlCLIWrapperMarker, quoted)
	legacyScript = fmt.Sprintf("#!/bin/sh\n# %s\nexec %s ctl \"$@\"\n", legacyControlCLIWrapperMarkerV1, quoted)
	return script, "", legacyScript, ""
}

func currentStudioExecutable() (string, error) {
	if runtime.GOOS == "linux" {
		if appImage := strings.TrimSpace(os.Getenv("APPIMAGE")); appImage != "" {
			if fi, err := os.Stat(appImage); err == nil && !fi.IsDir() {
				return appImage, nil
			}
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe, nil
}

func isGeneratedPOSIXCLIWrapper(data string) bool {
	lines := strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n")
	if len(lines) != 4 || lines[0] != "#!/bin/sh" || lines[3] != "" {
		return false
	}
	if lines[1] != "# "+controlCLIWrapperMarker && lines[1] != "# "+legacyControlCLIWrapperMarkerV1 {
		return false
	}
	return strings.HasPrefix(lines[2], "exec '") && strings.HasSuffix(lines[2], "' ctl \"$@\"")
}

func isGeneratedWindowsPSWrapper(data string) bool {
	lines := strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n")
	if len(lines) != 5 || lines[4] != "" {
		return false
	}
	if lines[0] != "\ufeff# "+controlCLIWrapperMarker && lines[0] != "\ufeff# "+legacyControlCLIWrapperMarkerV1 {
		return false
	}
	if lines[1] != "$ErrorActionPreference = 'Stop'" || lines[3] != "exit $LASTEXITCODE" {
		return false
	}
	return strings.HasPrefix(lines[2], "& '") &&
		(strings.HasSuffix(lines[2], "' ctl @args") || strings.HasSuffix(lines[2], "' @args"))
}

func controlCLIWrapper() (script, ps, legacyScript, legacyPS string, err error) {
	exe, err := currentStudioExecutable()
	if err != nil {
		return "", "", "", "", err
	}
	script, ps, legacyScript, legacyPS = controlCLIWrapperForOS(runtime.GOOS, exe)
	return script, ps, legacyScript, legacyPS, nil
}

func controlCLIStatusForOS(goos, path, exe string) string {
	script, ps, legacyScript, legacyPS := controlCLIWrapperForOS(goos, exe)
	data, status := readControlFile(path)
	if status == "blocked" {
		return status
	}
	isLegacyScript := status != "missing" && legacyScript != "" && string(data) == legacyScript
	if status != "missing" && string(data) != script && !isLegacyScript {
		if goos != "windows" && isGeneratedPOSIXCLIWrapper(string(data)) {
			isLegacyScript = true
		} else {
			return "custom"
		}
	}
	if ps != "" {
		companion, state := readControlFile(controlCLIPowerShellPath(path))
		if state == "blocked" {
			return state
		}
		if state != "missing" && string(companion) != ps {
			if isGeneratedWindowsPSWrapper(string(companion)) {
				isLegacyScript = true
			} else {
				return "custom"
			}
		}
		if legacyData, legacyState := readControlFile(path + ".ps1"); legacyState == "blocked" {
			return legacyState
		} else if legacyState != "missing" && string(legacyData) != legacyPS {
			if isGeneratedWindowsPSWrapper(string(legacyData)) {
				isLegacyScript = true
			} else {
				return "custom"
			}
		}
		if isLegacyScript || (status != "missing" && state == "missing") {
			return "outdated"
		}
	} else if isLegacyScript {
		return "outdated"
	}
	if status == "missing" {
		return status
	}
	if goos == runtime.GOOS {
		if _, err := exec.LookPath(path); err != nil {
			return "outdated"
		}
	}
	return "current"
}

func controlCLIStatus(path string) string {
	exe, err := currentStudioExecutable()
	if err != nil {
		return "blocked"
	}
	return controlCLIStatusForOS(runtime.GOOS, path, exe)
}
