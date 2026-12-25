//go:build !darwin && !windows

package browser

import (
	"os"
	"os/exec"
	"path/filepath"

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
		engine: model.BrowserEngineChromium, userDataRel: []string{".config", "google-chrome"}, supportsProfiles: true,
	},
	{
		id: "chrome-beta", name: "Google Chrome Beta", commands: []string{"google-chrome-beta"},
		engine: model.BrowserEngineChromium, userDataRel: []string{".config", "google-chrome-beta"}, supportsProfiles: true,
	},
	{
		id: "edge", name: "Microsoft Edge", commands: []string{"microsoft-edge-stable", "microsoft-edge"},
		engine: model.BrowserEngineChromium, userDataRel: []string{".config", "microsoft-edge"}, supportsProfiles: true,
	},
	{
		id: "brave", name: "Brave Browser", commands: []string{"brave-browser-stable", "brave-browser", "brave"},
		engine: model.BrowserEngineChromium, userDataRel: []string{".config", "BraveSoftware", "Brave-Browser"}, supportsProfiles: true,
	},
	{
		id: "vivaldi", name: "Vivaldi", commands: []string{"vivaldi-stable", "vivaldi"},
		engine: model.BrowserEngineChromium, userDataRel: []string{".config", "vivaldi"}, supportsProfiles: true,
	},
	{
		id: "chromium", name: "Chromium", commands: []string{"chromium", "chromium-browser"},
		engine: model.BrowserEngineChromium, userDataRel: []string{".config", "chromium"}, supportsProfiles: true,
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
	var out []browserCandidate
	for _, spec := range linuxBrowserSpecs {
		exe := findLinuxCommand(spec.commands)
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
		if len(spec.userDataRel) > 0 && home != "" {
			cand.UserDataDir = filepath.Join(append([]string{home}, spec.userDataRel...)...)
		}
		if len(spec.profilesIniRel) > 0 && home != "" {
			cand.ProfilesIniPath = filepath.Join(append([]string{home}, spec.profilesIniRel...)...)
		}
		out = append(out, cand)
	}
	return out
}

func findLinuxCommand(names []string) string {
	for _, name := range names {
		if path, err := exec.LookPath(name); err == nil && isRegularFile(path) {
			return path
		}
	}
	return ""
}
