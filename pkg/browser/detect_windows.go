//go:build windows

package browser

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"golang.org/x/sys/windows/registry"
)

type windowsBrowserSpec struct {
	id               string
	name             string
	exeName          string
	engine           model.BrowserEngine
	fallbackPaths    []string
	userDataLocalRel []string
	profilesRoamRel  []string
	supportsProfiles bool
}

func buildWindowsBrowserSpecs(localAppData, programFiles, programFilesX86 string) []windowsBrowserSpec {
	joinIf := func(base string, parts ...string) string {
		if strings.TrimSpace(base) == "" {
			return ""
		}
		return filepath.Join(append([]string{base}, parts...)...)
	}
	return []windowsBrowserSpec{
		{
			id: "chrome", name: "Google Chrome", exeName: "chrome.exe", engine: model.BrowserEngineChromium,
			fallbackPaths: []string{
				joinIf(programFiles, "Google", "Chrome", "Application", "chrome.exe"),
				joinIf(programFilesX86, "Google", "Chrome", "Application", "chrome.exe"),
				joinIf(localAppData, "Google", "Chrome", "Application", "chrome.exe"),
			},
			userDataLocalRel: []string{"Google", "Chrome", "User Data"}, supportsProfiles: true,
		},
		{
			id: "edge", name: "Microsoft Edge", exeName: "msedge.exe", engine: model.BrowserEngineChromium,
			fallbackPaths: []string{
				joinIf(programFilesX86, "Microsoft", "Edge", "Application", "msedge.exe"),
				joinIf(programFiles, "Microsoft", "Edge", "Application", "msedge.exe"),
			},
			userDataLocalRel: []string{"Microsoft", "Edge", "User Data"}, supportsProfiles: true,
		},
		{
			id: "brave", name: "Brave Browser", exeName: "brave.exe", engine: model.BrowserEngineChromium,
			fallbackPaths: []string{
				joinIf(programFiles, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
				joinIf(programFilesX86, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
				joinIf(localAppData, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
			},
			userDataLocalRel: []string{"BraveSoftware", "Brave-Browser", "User Data"}, supportsProfiles: true,
		},
		{
			id: "vivaldi", name: "Vivaldi", exeName: "vivaldi.exe", engine: model.BrowserEngineChromium,
			fallbackPaths: []string{
				joinIf(localAppData, "Vivaldi", "Application", "vivaldi.exe"),
				joinIf(programFiles, "Vivaldi", "Application", "vivaldi.exe"),
			},
			userDataLocalRel: []string{"Vivaldi", "User Data"}, supportsProfiles: true,
		},
		{
			id: "opera", name: "Opera", exeName: "opera.exe", engine: model.BrowserEngineChromium,
			fallbackPaths: []string{
				joinIf(localAppData, "Programs", "Opera", "opera.exe"),
				joinIf(programFiles, "Opera", "opera.exe"),
			},
			userDataLocalRel: []string{"Opera Software", "Opera Stable"}, supportsProfiles: true,
		},
		{
			id: "chromium", name: "Chromium", exeName: "chrome.exe", engine: model.BrowserEngineChromium,
			fallbackPaths: []string{
				joinIf(localAppData, "Chromium", "Application", "chrome.exe"),
			},
			userDataLocalRel: []string{"Chromium", "User Data"}, supportsProfiles: true,
		},
		{
			id: "firefox", name: "Firefox", exeName: "firefox.exe", engine: model.BrowserEngineGecko,
			fallbackPaths: []string{
				joinIf(programFiles, "Mozilla Firefox", "firefox.exe"),
				joinIf(programFilesX86, "Mozilla Firefox", "firefox.exe"),
			},
			profilesRoamRel: []string{"Mozilla", "Firefox", "profiles.ini"}, supportsProfiles: true,
		},
		{
			id: "zen", name: "Zen Browser", exeName: "zen.exe", engine: model.BrowserEngineGecko,
			fallbackPaths: []string{
				joinIf(programFiles, "Zen Browser", "zen.exe"),
				joinIf(localAppData, "Programs", "Zen Browser", "zen.exe"),
			},
			profilesRoamRel: []string{"zen", "profiles.ini"}, supportsProfiles: true,
		},
		{
			id: "librewolf", name: "LibreWolf", exeName: "librewolf.exe", engine: model.BrowserEngineGecko,
			fallbackPaths: []string{
				joinIf(programFiles, "LibreWolf", "librewolf.exe"),
			},
			profilesRoamRel: []string{"librewolf", "profiles.ini"}, supportsProfiles: true,
		},
	}
}

func detectPlatformBrowsers() []browserCandidate {
	localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	roamingAppData := strings.TrimSpace(os.Getenv("APPDATA"))
	programFiles := strings.TrimSpace(os.Getenv("ProgramFiles"))
	programFilesX86 := strings.TrimSpace(os.Getenv("ProgramFiles(x86)"))
	startMenuIndex := scanStartMenuInternetBrowsers()

	specs := buildWindowsBrowserSpecs(localAppData, programFiles, programFilesX86)
	var out []browserCandidate
	seenExe := make(map[string]bool)

	for _, spec := range specs {
		exe := resolveWindowsBrowserExe(spec, startMenuIndex)
		if exe == "" {
			continue
		}
		normExe := strings.ToLower(filepath.Clean(exe))
		if seenExe[normExe] {
			continue
		}
		seenExe[normExe] = true

		cand := browserCandidate{
			ID:               spec.id,
			Name:             spec.name,
			Engine:           spec.engine,
			ExecutablePath:   exe,
			SupportsProfiles: spec.supportsProfiles,
			Available:        true,
		}
		if len(spec.userDataLocalRel) > 0 && localAppData != "" {
			cand.UserDataDir = filepath.Join(append([]string{localAppData}, spec.userDataLocalRel...)...)
		}
		if len(spec.profilesRoamRel) > 0 && roamingAppData != "" {
			cand.ProfilesIniPath = filepath.Join(append([]string{roamingAppData}, spec.profilesRoamRel...)...)
		}
		out = append(out, cand)
	}
	return out
}

func resolveWindowsBrowserExe(spec windowsBrowserSpec, startMenu map[string]string) string {
	for _, candidate := range spec.fallbackPaths {
		if candidate != "" && isRegularFile(candidate) {
			return candidate
		}
	}
	if spec.id != "chromium" {
		if path := startMenu[strings.ToLower(spec.exeName)]; path != "" && isRegularFile(path) {
			return path
		}
		if path := lookupWindowsAppPath(spec.exeName); path != "" && isRegularFile(path) {
			return path
		}
	}
	return ""
}

func scanStartMenuInternetBrowsers() map[string]string {
	found := make(map[string]string)
	for _, hive := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
			root, err := registry.OpenKey(hive, `SOFTWARE\Clients\StartMenuInternet`, registry.ENUMERATE_SUB_KEYS|view)
			if err != nil {
				continue
			}
			names, err := root.ReadSubKeyNames(-1)
			_ = root.Close()
			if err != nil {
				continue
			}
			for _, sub := range names {
				cmdKey, err := registry.OpenKey(hive, `SOFTWARE\Clients\StartMenuInternet\`+sub+`\shell\open\command`, registry.QUERY_VALUE|view)
				if err != nil {
					continue
				}
				raw, kind, err := cmdKey.GetStringValue("")
				_ = cmdKey.Close()
				if err != nil {
					continue
				}
				exe := extractWindowsCommandExecutable(raw, kind)
				if exe == "" {
					continue
				}
				base := strings.ToLower(filepath.Base(exe))
				if _, exists := found[base]; !exists {
					found[base] = exe
				}
			}
		}
	}
	return found
}

func lookupWindowsAppPath(exeName string) string {
	for _, hive := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
			key, err := registry.OpenKey(hive, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+exeName, registry.QUERY_VALUE|view)
			if errors.Is(err, registry.ErrNotExist) || err != nil {
				continue
			}
			raw, kind, err := key.GetStringValue("")
			_ = key.Close()
			if err != nil {
				continue
			}
			if exe := extractWindowsCommandExecutable(raw, kind); exe != "" {
				return exe
			}
		}
	}
	return ""
}

func extractWindowsCommandExecutable(raw string, kind uint32) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	if kind == registry.EXPAND_SZ {
		if expanded, err := registry.ExpandString(value); err == nil {
			value = strings.TrimSpace(expanded)
		}
	}
	if strings.HasPrefix(value, `"`) {
		if end := strings.Index(value[1:], `"`); end >= 0 {
			return strings.TrimSpace(value[1 : end+1])
		}
	}
	if idx := strings.Index(strings.ToLower(value), ".exe"); idx >= 0 {
		return strings.TrimSpace(value[:idx+4])
	}
	return strings.Trim(value, `"`)
}
