//go:build !darwin && !windows

package browser

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const linuxXDGQueryTimeout = 2 * time.Second

// detectSystemDefaultBrowserExecutable 通过 xdg-settings/xdg-mime 查询 Linux 默认浏览器 .desktop 对应的精确可执行路径。
func detectSystemDefaultBrowserExecutable() string {
	desktopID := readLinuxDefaultBrowserDesktopID()
	if desktopID == "" {
		return ""
	}
	for _, root := range linuxXDGDataRoots() {
		if !filepath.IsAbs(root) {
			continue
		}
		path := filepath.Join(root, "applications", desktopID)
		if exe := parseDesktopExecExecutable(path); exe != "" {
			return exe
		}
	}
	return ""
}

func readLinuxDefaultBrowserDesktopID() string {
	for _, spec := range [][]string{
		{"xdg-settings", "get", "default-web-browser"},
		{"xdg-mime", "query", "default", "x-scheme-handler/https"},
		{"xdg-mime", "query", "default", "x-scheme-handler/http"},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), linuxXDGQueryTimeout)
		out, err := exec.CommandContext(ctx, spec[0], spec[1:]...).Output()
		cancel()
		if err != nil {
			continue
		}
		id := strings.TrimSpace(string(out))
		if strings.HasSuffix(id, ".desktop") && !strings.ContainsAny(id, `/\`) {
			return id
		}
	}
	return ""
}

func linuxXDGDataRoots() []string {
	home, _ := os.UserHomeDir()
	dataHome := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(dataHome) && home != "" {
		dataHome = filepath.Join(home, ".local", "share")
	}
	dataDirs := os.Getenv("XDG_DATA_DIRS")
	if dataDirs == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}
	return append([]string{dataHome}, filepath.SplitList(dataDirs)...)
}

func parseDesktopExecExecutable(desktopPath string) string {
	f, err := os.Open(desktopPath)
	if err != nil {
		return ""
	}
	defer f.Close()
	inEntry := false
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			inEntry = line == "[Desktop Entry]"
			continue
		}
		if !inEntry || !strings.HasPrefix(line, "Exec=") {
			continue
		}
		token := firstDesktopExecToken(strings.TrimSpace(strings.TrimPrefix(line, "Exec=")))
		if token == "" {
			return ""
		}
		if filepath.IsAbs(token) {
			if isRegularFile(token) {
				return token
			}
			return ""
		}
		if resolved, err := exec.LookPath(token); err == nil && isRegularFile(resolved) {
			return resolved
		}
		return ""
	}
	return ""
}

func firstDesktopExecToken(raw string) string {
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, `"`) {
		if end := strings.Index(raw[1:], `"`); end >= 0 {
			return strings.TrimSpace(raw[1 : end+1])
		}
	}
	if strings.HasPrefix(raw, `'`) {
		if end := strings.Index(raw[1:], `'`); end >= 0 {
			return strings.TrimSpace(raw[1 : end+1])
		}
	}
	fields := strings.Fields(raw)
	for _, field := range fields {
		if field == "env" || strings.Contains(field, "=") {
			continue
		}
		return field
	}
	return ""
}
