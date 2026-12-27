//go:build windows

package browser

import (
	"strings"

	"golang.org/x/sys/windows/registry"
)

// detectSystemDefaultBrowserExecutable 读取 Windows https/http 协议 UserChoice 对应的精确浏览器 .exe 路径。
func detectSystemDefaultBrowserExecutable() string {
	progID := readWindowsDefaultBrowserProgID()
	if progID == "" {
		return ""
	}
	return lookupWindowsProgIDExecutable(progID)
}

func readWindowsDefaultBrowserProgID() string {
	for _, scheme := range []string{"https", "http"} {
		key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\Shell\Associations\UrlAssociations\`+scheme+`\UserChoice`, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		progID, _, valErr := key.GetStringValue("ProgId")
		_ = key.Close()
		if valErr == nil && strings.TrimSpace(progID) != "" {
			return strings.TrimSpace(progID)
		}
	}
	return ""
}

func lookupWindowsProgIDExecutable(progID string) string {
	type lookup struct {
		hive registry.Key
		path string
	}
	targets := []lookup{
		{registry.CLASSES_ROOT, progID + `\shell\open\command`},
		{registry.CURRENT_USER, `Software\Classes\` + progID + `\shell\open\command`},
		{registry.LOCAL_MACHINE, `SOFTWARE\Classes\` + progID + `\shell\open\command`},
	}
	for _, target := range targets {
		key, err := registry.OpenKey(target.hive, target.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		raw, kind, valErr := key.GetStringValue("")
		_ = key.Close()
		if valErr != nil {
			continue
		}
		if exe := extractWindowsCommandExecutable(raw, kind); exe != "" && isRegularFile(exe) {
			return exe
		}
	}
	return ""
}
