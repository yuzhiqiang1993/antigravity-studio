//go:build !darwin && !windows

package browser

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type linuxBrowserSpec struct {
	id               string
	name             string
	commands         []string
	engine           model.BrowserEngine
	userDataRel      []string
	profilesIniRel   []string
	supportsProfiles bool
}

var linuxBrowserSpecs = []linuxBrowserSpec{
	{
		id: "chrome", name: "Google Chrome", commands: []string{"google-chrome-stable", "google-chrome"},
		engine: model.BrowserEngineChromium, userDataRel: []string{"google-chrome"}, supportsProfiles: true,
	},
	{
		id: "chrome-beta", name: "Google Chrome Beta", commands: []string{"google-chrome-beta"},
		engine: model.BrowserEngineChromium, userDataRel: []string{"google-chrome-beta"}, supportsProfiles: true,
	},
	{
		id: "edge", name: "Microsoft Edge", commands: []string{"microsoft-edge-stable", "microsoft-edge"},
		engine: model.BrowserEngineChromium, userDataRel: []string{"microsoft-edge"}, supportsProfiles: true,
	},
	{
		id: "brave", name: "Brave Browser", commands: []string{"brave-browser-stable", "brave-browser", "brave"},
		engine: model.BrowserEngineChromium, userDataRel: []string{"BraveSoftware", "Brave-Browser"}, supportsProfiles: true,
	},
	{
		id: "vivaldi", name: "Vivaldi", commands: []string{"vivaldi-stable", "vivaldi"},
		engine: model.BrowserEngineChromium, userDataRel: []string{"vivaldi"}, supportsProfiles: true,
	},
	{
		id: "chromium", name: "Chromium", commands: []string{"chromium", "chromium-browser"},
		engine: model.BrowserEngineChromium, userDataRel: []string{"chromium"}, supportsProfiles: true,
	},
	{
		id: "firefox", name: "Firefox", commands: []string{"firefox"},
		engine: model.BrowserEngineGecko, profilesIniRel: []string{".mozilla", "firefox", "profiles.ini"}, supportsProfiles: true,
	},
	{
		id: "zen", name: "Zen Browser", commands: []string{"zen-browser", "zen"},
		engine: model.BrowserEngineGecko, profilesIniRel: []string{".zen", "profiles.ini"}, supportsProfiles: true,
	},
	{
		id: "librewolf", name: "LibreWolf", commands: []string{"librewolf"},
		engine: model.BrowserEngineGecko, profilesIniRel: []string{".librewolf", "profiles.ini"}, supportsProfiles: true,
	},
}

func detectPlatformBrowsers() []browserCandidate {
	home, _ := os.UserHomeDir()
	config := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(config) && home != "" {
		config = filepath.Join(home, ".config")
	}
	dataHome := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(dataHome) && home != "" {
		dataHome = filepath.Join(home, ".local", "share")
	}
	dataDirs := os.Getenv("XDG_DATA_DIRS")
	if dataDirs == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}
	roots := append([]string{dataHome}, filepath.SplitList(dataDirs)...)
	var out []browserCandidate
	for _, spec := range linuxBrowserSpecs {
		exe := findLinuxCommand(spec.commands, roots)
		if exe == "" {
			continue
		}
		cand := browserCandidate{
			ID:               spec.id,
			Name:             spec.name,
			Engine:           spec.engine,
			ExecutablePath:   exe,
			SupportsProfiles: spec.supportsProfiles,
			Available:        true,
		}
		if len(spec.userDataRel) > 0 && filepath.IsAbs(config) {
			cand.UserDataDir = filepath.Join(append([]string{config}, spec.userDataRel...)...)
		}
		if len(spec.profilesIniRel) > 0 && home != "" {
			cand.ProfilesIniPath = filepath.Join(append([]string{home}, spec.profilesIniRel...)...)
		}
		out = append(out, cand)
	}
	return out
}

func findLinuxCommand(names, roots []string) string {
	for _, name := range names {
		if path, err := exec.LookPath(name); err == nil && isRegularFile(path) {
			return path
		}
	}
	for _, root := range roots {
		if !filepath.IsAbs(root) {
			continue
		}
		for _, name := range names {
			path := filepath.Join(root, "applications", name+".desktop")
			if exe := desktopBrowserExecutable(path, names); exe != "" {
				return exe
			}
		}
	}
	return ""
}

// 只取已知浏览器的可执行文件。忽略桌面条目的额外参数、包装器和快捷操作。
func desktopBrowserExecutable(path string, names []string) string {
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Size() > 128<<10 {
		return ""
	}
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	var exe string
	inEntry := false
	scanner := bufio.NewScanner(io.LimitReader(file, 128<<10))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") {
			inEntry = line == "[Desktop Entry]"
		}
		if !inEntry {
			continue
		}
		if line == "Hidden=true" || line == "NoDisplay=true" {
			return ""
		}
		if raw, ok := strings.CutPrefix(line, "Exec="); ok {
			args, err := model.ParseHostLaunchArgs(raw)
			if err != nil || len(args) == 0 || !filepath.IsAbs(args[0]) || !slices.Contains(names, filepath.Base(args[0])) {
				return ""
			}
			exe = args[0]
		}
	}
	if scanner.Err() != nil || exe == "" {
		return ""
	}
	if info, err := os.Stat(exe); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
		return exe
	}
	return ""
}
