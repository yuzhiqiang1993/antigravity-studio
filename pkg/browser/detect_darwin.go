//go:build darwin

package browser

import (
	"os"
	"path/filepath"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type darwinBrowserSpec struct {
	id               string
	name             string
	appName          string
	engine           model.BrowserEngine
	userDataRel      []string
	profilesIniRel   []string
	supportsProfiles bool
}

var darwinBrowserSpecs = []darwinBrowserSpec{
	{
		id: "chrome", name: "Google Chrome", appName: "Google Chrome.app",
		engine: model.BrowserEngineChromium, userDataRel: []string{"Google", "Chrome"}, supportsProfiles: true,
	},
	{
		id: "chrome-beta", name: "Google Chrome Beta", appName: "Google Chrome Beta.app",
		engine: model.BrowserEngineChromium, userDataRel: []string{"Google", "Chrome Beta"}, supportsProfiles: true,
	},
	{
		id: "chrome-canary", name: "Google Chrome Canary", appName: "Google Chrome Canary.app",
		engine: model.BrowserEngineChromium, userDataRel: []string{"Google", "Chrome Canary"}, supportsProfiles: true,
	},
	{
		id: "edge", name: "Microsoft Edge", appName: "Microsoft Edge.app",
		engine: model.BrowserEngineChromium, userDataRel: []string{"Microsoft Edge"}, supportsProfiles: true,
	},
	{
		id: "brave", name: "Brave Browser", appName: "Brave Browser.app",
		engine: model.BrowserEngineChromium, userDataRel: []string{"BraveSoftware", "Brave-Browser"}, supportsProfiles: true,
	},
	{
		id: "vivaldi", name: "Vivaldi", appName: "Vivaldi.app",
		engine: model.BrowserEngineChromium, userDataRel: []string{"Vivaldi"}, supportsProfiles: true,
	},
	{
		id: "opera", name: "Opera", appName: "Opera.app",
		engine: model.BrowserEngineChromium, userDataRel: []string{"com.operasoftware.Opera"}, supportsProfiles: true,
	},
	{
		id: "chromium", name: "Chromium", appName: "Chromium.app",
		engine: model.BrowserEngineChromium, userDataRel: []string{"Chromium"}, supportsProfiles: true,
	},
	{
		// Arc 使用内置 Space 管理，不遵守标准 Chromium --profile-directory 路由，仅按常规浏览器登记。
		id: "arc", name: "Arc", appName: "Arc.app",
		engine: model.BrowserEngineGeneric, supportsProfiles: false,
	},
	{
		id: "firefox", name: "Firefox", appName: "Firefox.app",
		engine: model.BrowserEngineGecko, profilesIniRel: []string{"Firefox", "profiles.ini"}, supportsProfiles: true,
	},
	{
		id: "firefox-dev", name: "Firefox Developer Edition", appName: "Firefox Developer Edition.app",
		engine: model.BrowserEngineGecko, profilesIniRel: []string{"Firefox", "profiles.ini"}, supportsProfiles: true,
	},
	{
		id: "zen", name: "Zen Browser", appName: "Zen.app",
		engine: model.BrowserEngineGecko, profilesIniRel: []string{"zen", "profiles.ini"}, supportsProfiles: true,
	},
	{
		id: "librewolf", name: "LibreWolf", appName: "LibreWolf.app",
		engine: model.BrowserEngineGecko, profilesIniRel: []string{"LibreWolf", "profiles.ini"}, supportsProfiles: true,
	},
}

func detectPlatformBrowsers() []browserCandidate {
	home, _ := os.UserHomeDir()
	appSupport := filepath.Join(home, "Library", "Application Support")
	appDirs := []string{"/Applications"}
	if home != "" {
		appDirs = append(appDirs, filepath.Join(home, "Applications"))
	}

	var out []browserCandidate
	for _, spec := range darwinBrowserSpecs {
		bundlePath := findDarwinBundle(appDirs, spec.appName)
		if bundlePath == "" {
			continue
		}
		if resolveDarwinAppBinary(bundlePath) == "" {
			continue
		}
		cand := browserCandidate{
			ID:               spec.id,
			Name:             spec.name,
			Engine:           spec.engine,
			ExecutablePath:   bundlePath,
			SupportsProfiles: spec.supportsProfiles,
			Available:        true,
		}
		if len(spec.userDataRel) > 0 && home != "" {
			cand.UserDataDir = filepath.Join(append([]string{appSupport}, spec.userDataRel...)...)
		}
		if len(spec.profilesIniRel) > 0 && home != "" {
			cand.ProfilesIniPath = filepath.Join(append([]string{appSupport}, spec.profilesIniRel...)...)
		}
		out = append(out, cand)
	}
	return out
}

func findDarwinBundle(dirs []string, appName string) string {
	for _, dir := range dirs {
		candidate := filepath.Join(dir, appName)
		if fi, err := os.Stat(candidate); err == nil && fi.IsDir() {
			return candidate
		}
	}
	return ""
}
