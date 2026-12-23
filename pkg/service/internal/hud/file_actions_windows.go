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

const windowsPowerShellReadUTF8Stdin = `$ErrorActionPreference='Stop'; $ProgressPreference='SilentlyContinue'; ` +
	`$utf8 = [System.Text.UTF8Encoding]::new($false); ` +
	`$sr = [System.IO.StreamReader]::new([Console]::OpenStandardInput(), $utf8, $false); ` +
	`$raw = $sr.ReadToEnd(); $sr.Dispose(); `

func platformRevealFile(_ context.Context, target string) error {
	if strings.ContainsRune(target, '"') {
		return errors.New("unsupported quote in Windows path")
	}
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: `explorer.exe /select,"` + target + `"`,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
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
	script := windowsPowerShellReadUTF8Stdin +
		`Add-Type -AssemblyName System.Windows.Forms; ` +
		`$items = ConvertFrom-Json $raw; ` +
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
	script := windowsPowerShellReadUTF8Stdin + `Set-Clipboard -Value $raw`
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
	script := windowsPowerShellReadUTF8Stdin +
		`Add-Type -AssemblyName System.Windows.Forms; ` +
		`$cfg = ConvertFrom-Json $raw; ` +
		`$dlg = New-Object System.Windows.Forms.SaveFileDialog; ` +
		`$dlg.Title = $cfg.title; $dlg.InitialDirectory = $cfg.dir; $dlg.FileName = $cfg.name; ` +
		`if ($dlg.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { ` +
		`$bytes = $utf8.GetBytes($dlg.FileName); ` +
		`$stdout = [Console]::OpenStandardOutput(); ` +
		`$stdout.Write($bytes, 0, $bytes.Length); $stdout.Flush() }`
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
