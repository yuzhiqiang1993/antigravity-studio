//go:build windows

package hud

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	shell32DLL    = syscall.NewLazyDLL("shell32.dll")
	shellExecuteW = shell32DLL.NewProc("ShellExecuteW")
)

func platformRevealFile(ctx context.Context, target string) error {
	if strings.ContainsRune(target, '"') {
		return errors.New("unsupported quote in Windows path")
	}
	cmd := exec.CommandContext(ctx, "explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: `explorer.exe /select,"` + target + `"`,
	}
	return cmd.Start()
}

func platformOpenFile(_ context.Context, target string) error {
	verbPtr, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	filePtr, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	ret, _, callErr := shellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(filePtr)),
		0,
		0,
		1,
	)
	if ret <= 32 {
		if callErr != nil && callErr != syscall.Errno(0) {
			return callErr
		}
		return errors.New("ShellExecuteW failed")
	}
	return nil
}

func platformOpenFileWithApp(ctx context.Context, target, _ string) error {
	return platformOpenFile(ctx, target)
}

func platformListOpenWithApps(_ context.Context, _ string) (*fileActionOpenApp, []fileActionOpenApp) {
	return nil, nil
}

func platformCopyFilesToClipboard(ctx context.Context, paths []string) error {
	payload, err := json.Marshal(paths)
	if err != nil {
		return err
	}
	script := `$ErrorActionPreference='Stop'; Add-Type -AssemblyName System.Windows.Forms; ` +
		`$raw = [Console]::In.ReadToEnd(); $items = ConvertFrom-Json $raw; ` +
		`$col = New-Object System.Collections.Specialized.StringCollection; ` +
		`foreach ($p in @($items)) { [void]$col.Add([string]$p) }; ` +
		`[System.Windows.Forms.Clipboard]::SetFileDropList($col)`
	runCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, "powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stdin = bytes.NewReader(payload)
	return cmd.Run()
}

func platformCopyTextToClipboard(ctx context.Context, text string) error {
	script := `$ErrorActionPreference='Stop'; $raw = [Console]::In.ReadToEnd(); Set-Clipboard -Value $raw`
	runCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, "powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func platformPromptSaveAs(ctx context.Context, sourcePath, lang string) (string, bool, error) {
	req, err := json.Marshal(struct {
		Title string `json:"title"`
		Dir   string `json:"dir"`
		Name  string `json:"name"`
	}{
		Title: model.LocalizedText(lang, "另存为...", "Save As..."),
		Dir:   filepath.Dir(sourcePath),
		Name:  filepath.Base(sourcePath),
	})
	if err != nil {
		return "", false, err
	}
	script := `$ErrorActionPreference='Stop'; Add-Type -AssemblyName System.Windows.Forms; ` +
		`$cfg = ConvertFrom-Json ([Console]::In.ReadToEnd()); ` +
		`$dlg = New-Object System.Windows.Forms.SaveFileDialog; ` +
		`$dlg.Title = $cfg.title; $dlg.InitialDirectory = $cfg.dir; $dlg.FileName = $cfg.name; ` +
		`if ($dlg.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { [Console]::Out.Write($dlg.FileName) }`
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stdin = bytes.NewReader(req)
	out, err := cmd.Output()
	if err != nil {
		return "", false, err
	}
	dest := strings.TrimSpace(string(out))
	if dest == "" {
		return "", true, nil
	}
	return dest, false, nil
}
