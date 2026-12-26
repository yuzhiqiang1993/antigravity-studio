package browser

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinuxDesktopBrowserOutsidePath(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", root)
	t.Setenv("XDG_DATA_HOME", root)
	t.Setenv("XDG_DATA_DIRS", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	exe := filepath.Join(root, "Browser App", "google-chrome")
	entry := filepath.Join(root, "applications", "google-chrome.desktop")
	for _, file := range []string{exe, entry} {
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(exe, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	data := "[Desktop Entry]\nType=Application\nExec=\"" + exe + "\" %U\n[Desktop Action Incognito]\nExec=/bin/sh\n"
	if err := os.WriteFile(entry, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	got := detectPlatformBrowsers()
	if len(got) != 1 || got[0].ID != "chrome" || got[0].ExecutablePath != exe || got[0].UserDataDir != filepath.Join(root, "config", "google-chrome") {
		t.Fatalf("未从 XDG 应用目录找到正确的 Chrome 路径: %+v", got)
	}
	if err := os.WriteFile(entry, []byte("[Desktop Entry]\nExec=/bin/sh -c test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := detectPlatformBrowsers(); len(got) != 0 {
		t.Fatal("不应使用桌面快捷方式中的 shell 包装器")
	}
}
