package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	settingsProfilesFile  = "settings_profiles.v1.json"
	settingsProfilesLimit = 4 << 20
)

var settingsProfilesMu sync.Mutex

// SettingsProfiles 只读本机文件，未保存过方案时不创建文件。
func (s *ConfigStore) SettingsProfiles() (model.SettingsProfiles, error) {
	var book model.SettingsProfiles
	data, err := readDesktopFile(s.paths.RootDir(), settingsProfilesFile, settingsProfilesLimit)
	if errors.Is(err, os.ErrNotExist) {
		return model.SettingsProfiles{Profiles: make(map[string]model.SettingsProfile)}, nil
	}
	if err != nil {
		return book, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if !json.Valid(data) || decoder.Decode(&book) != nil || book.Profiles == nil {
		return model.SettingsProfiles{}, model.ErrProfileInvalid
	}
	names := make(map[string]bool, len(book.Profiles))
	for name, p := range book.Profiles {
		key := strings.ToLower(name)
		if !model.ValidProfileName(name) || names[key] || !validStoredProfile(p) {
			return model.SettingsProfiles{}, model.ErrProfileInvalid
		}
		names[key] = true
	}
	book.Revision = sha256.Sum256(data)
	return book, nil
}

func validStoredProfile(p model.SettingsProfile) bool {
	_, err := model.NormalizeAccountPoolRelayConfig(p.Relay)
	return err == nil && p.Relay.Strategy != "" && p.Outbound.Valid() && p.SessionRefresh >= 0
}

// UpdateSettingsProfile 通过版本校验将同名覆盖与删除串行化，nil 表示删除。
// 文件不进入配置同步，也不触发运行中网关的配置变更通知。
func (s *ConfigStore) UpdateSettingsProfile(revision [32]byte, name string, value *model.SettingsProfile) error {
	settingsProfilesMu.Lock()
	defer settingsProfilesMu.Unlock()
	book, err := s.SettingsProfiles()
	if err != nil {
		return err
	}
	if book.Revision != revision {
		return model.ErrProfileConflict
	}
	if existing := book.MatchingName(name); !model.ValidProfileName(name) || existing != "" && existing != name {
		return model.ErrProfileName
	}
	if value == nil {
		if _, ok := book.Profiles[name]; !ok {
			return model.ErrProfileConflict
		}
		delete(book.Profiles, name)
	} else {
		if !validStoredProfile(*value) {
			return model.ErrProfileInvalid
		}
		book.Profiles[name] = *value
	}
	data, err := json.Marshal(book)
	if err != nil {
		return err
	}
	if len(data) > settingsProfilesLimit {
		return model.ErrProfileInvalid
	}
	return WriteFileAtomically(filepath.Join(s.paths.RootDir(), settingsProfilesFile), data, true)
}
