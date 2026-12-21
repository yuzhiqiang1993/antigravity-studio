//go:build !darwin && !windows

package hud

import (
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func platformRevealFile(ctx context.Context, target string) error {
	fileURI := (&url.URL{Scheme: "file", Path: target}).String()
	if _, err := exec.LookPath("dbus-send"); err == nil {
		dbusCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
		err := exec.CommandContext(
			dbusCtx,
			"dbus-send", "--session", "--dest=org.freedesktop.FileManager1",
			"--type=method_call", "/org/freedesktop/FileManager1",
			"org.freedesktop.FileManager1.ShowItems",
			"array:string:"+fileURI, "string:",
		).Run()
		cancel()
		if err == nil {
			return nil
		}
	}
	dir := target
	if info, err := os.Stat(target); err == nil && !info.IsDir() {
		dir = filepath.Dir(target)
	}
	cmd := exec.CommandContext(ctx, "xdg-open", dir)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func platformOpenFile(ctx context.Context, target string) error {
	cmd := exec.CommandContext(ctx, "xdg-open", target)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func platformOpenFileWithApp(ctx context.Context, target, _ string) error {
	return platformOpenFile(ctx, target)
}

func platformListOpenWithApps(_ context.Context, _ string) (*fileActionOpenApp, []fileActionOpenApp) {
	return nil, nil
}

func platformCopyFilesToClipboard(ctx context.Context, paths []string) error {
	var b strings.Builder
	for _, p := range paths {
		b.WriteString((&url.URL{Scheme: "file", Path: p}).String())
		b.WriteString("\r\n")
	}
	uriList := b.String()
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := exec.LookPath("wl-copy"); err == nil {
		cmd := exec.CommandContext(runCtx, "wl-copy", "--type", "text/uri-list")
		cmd.Stdin = strings.NewReader(uriList)
		return cmd.Run()
	}
	if _, err := exec.LookPath("xclip"); err == nil {
		cmd := exec.CommandContext(runCtx, "xclip", "-selection", "clipboard", "-t", "text/uri-list")
		cmd.Stdin = strings.NewReader(uriList)
		return cmd.Run()
	}
	return errors.New("wl-copy or xclip is required on Linux")
}

func platformCopyTextToClipboard(ctx context.Context, text string) error {
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	candidates := [][]string{
		{"wl-copy"},
		{"xclip", "-selection", "clipboard"},
		{"xsel", "--clipboard", "--input"},
	}
	for _, spec := range candidates {
		if _, err := exec.LookPath(spec[0]); err != nil {
			continue
		}
		cmd := exec.CommandContext(runCtx, spec[0], spec[1:]...)
		cmd.Stdin = strings.NewReader(text)
		return cmd.Run()
	}
	return errors.New("clipboard utility (wl-copy/xclip/xsel) not found")
}

func platformPromptSaveAs(ctx context.Context, sourcePath, lang string) (string, bool, error) {
	title := model.LocalizedText(lang, "另存为...", "Save As...")
	if _, err := exec.LookPath("zenity"); err == nil {
		out, err := exec.CommandContext(ctx, "zenity", "--file-selection", "--save", "--confirm-overwrite", "--title="+title, "--filename="+sourcePath).Output()
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
				return "", true, nil
			}
			return "", false, err
		}
		return strings.TrimSpace(string(out)), false, nil
	}
	if _, err := exec.LookPath("kdialog"); err == nil {
		out, err := exec.CommandContext(ctx, "kdialog", "--getsavefilename", sourcePath, "--title", title).Output()
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
				return "", true, nil
			}
			return "", false, err
		}
		return strings.TrimSpace(string(out)), false, nil
	}
	return "", false, errors.New("zenity or kdialog is required for Save As on Linux")
}
