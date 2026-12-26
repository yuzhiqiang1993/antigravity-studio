package browser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func scanProfilesForCandidate(c browserCandidate) []model.SystemBrowserProfile {
	switch c.Engine {
	case model.BrowserEngineChromium:
		if c.UserDataDir == "" {
			return nil
		}
		return scanChromiumProfiles(c.ID, c.Name, c.UserDataDir)
	case model.BrowserEngineGecko:
		if c.ProfilesIniPath == "" {
			return nil
		}
		return scanFirefoxProfiles(c.ID, c.Name, c.ProfilesIniPath)
	default:
		return nil
	}
}

type chromiumLocalState struct {
	Profile struct {
		InfoCache map[string]chromiumProfileInfo `json:"info_cache"`
	} `json:"profile"`
}

type chromiumProfileInfo struct {
	Name          string `json:"name"`
	GaiaName      string `json:"gaia_name"`
	ShortcutName  string `json:"shortcut_name"`
	UserName      string `json:"user_name"`
	IsEphemeral   bool   `json:"is_ephemeral"`
	IsOmittedList bool   `json:"is_omitted_from_profile_list"`
}

// scanChromiumProfiles 只读取纯文本 Local State 中的 profile.info_cache，绝不触碰 Cookie 或凭据库。
func scanChromiumProfiles(browserID, browserName, userDataDir string) []model.SystemBrowserProfile {
	raw, err := os.ReadFile(filepath.Join(userDataDir, "Local State"))
	if err != nil {
		return nil
	}
	return parseChromiumLocalState(browserID, browserName, userDataDir, raw)
}

func parseChromiumLocalState(browserID, browserName, userDataDir string, raw []byte) []model.SystemBrowserProfile {
	var state chromiumLocalState
	if err := json.Unmarshal(raw, &state); err != nil || len(state.Profile.InfoCache) == 0 {
		return nil
	}
	out := make([]model.SystemBrowserProfile, 0, len(state.Profile.InfoCache))
	for dirName, info := range state.Profile.InfoCache {
		dir := strings.TrimSpace(dirName)
		if dir == "" || info.IsEphemeral || info.IsOmittedList {
			continue
		}
		if strings.EqualFold(dir, "System Profile") || strings.EqualFold(dir, "Guest Profile") {
			continue
		}
		if userDataDir != "" && !isProfileDirectory(joinSystemProfileDir(userDataDir, dir)) {
			continue
		}
		display := firstNonEmpty(info.Name, info.ShortcutName, info.GaiaName, dir)
		out = append(out, model.SystemBrowserProfile{
			BrowserID:        browserID,
			BrowserName:      browserName,
			Engine:           model.BrowserEngineChromium,
			ProfileDirectory: dir,
			DisplayName:      display,
			DetectedEmail:    strings.TrimSpace(info.UserName),
			IsDefault:        strings.EqualFold(dir, "Default"),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDefault != out[j].IsDefault {
			return out[i].IsDefault
		}
		if out[i].DisplayName != out[j].DisplayName {
			return out[i].DisplayName < out[j].DisplayName
		}
		return out[i].ProfileDirectory < out[j].ProfileDirectory
	})
	return out
}

func scanFirefoxProfiles(browserID, browserName, profilesIniPath string) []model.SystemBrowserProfile {
	raw, err := os.ReadFile(profilesIniPath)
	if err != nil {
		return nil
	}
	return parseFirefoxProfilesINI(browserID, browserName, filepath.Dir(profilesIniPath), string(raw))
}

type firefoxProfileSection struct {
	name         string
	path         string
	relativeFlag string
	isDefault    bool
}

func isProfileDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func parseFirefoxProfilesINI(browserID, browserName, baseDir, content string) []model.SystemBrowserProfile {
	var sections []firefoxProfileSection
	var current *firefoxProfileSection

	flush := func() {
		if current != nil && strings.TrimSpace(current.name) != "" {
			sections = append(sections, *current)
		}
		current = nil
	}

	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			flush()
			header := strings.TrimSpace(line[1 : len(line)-1])
			if strings.HasPrefix(header, "Profile") {
				current = &firefoxProfileSection{}
			}
			continue
		}
		if current == nil {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "Name":
			current.name = strings.TrimSpace(val)
		case "Path":
			current.path = filepath.FromSlash(strings.TrimSpace(val))
		case "IsRelative":
			current.relativeFlag = strings.TrimSpace(val)
		case "Default":
			current.isDefault = strings.TrimSpace(val) == "1"
		}
	}
	flush()

	out := make([]model.SystemBrowserProfile, 0, len(sections))
	for _, sec := range sections {
		abs := filepath.IsAbs(sec.path)
		if sec.path == "" || (sec.relativeFlag == "1" && abs) || (sec.relativeFlag == "0" && !abs) {
			continue
		}
		path := sec.path
		if !abs {
			path = filepath.Join(baseDir, path)
		}
		if !isProfileDirectory(path) {
			continue
		}
		out = append(out, model.SystemBrowserProfile{
			BrowserID:        browserID,
			BrowserName:      browserName,
			Engine:           model.BrowserEngineGecko,
			ProfileDirectory: sec.name,
			DisplayName:      sec.name,
			IsDefault:        sec.isDefault,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDefault != out[j].IsDefault {
			return out[i].IsDefault
		}
		return out[i].DisplayName < out[j].DisplayName
	})
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
