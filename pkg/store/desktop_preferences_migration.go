package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

const (
	desktopSnapshotFile  = ".desktop_preferences_migration.v1.json"
	desktopSnapshotLimit = 2 << 20
)

// DesktopPreferenceSnapshot 只包含旧版和原生版共有的本机偏好，不携带远端操作或自动重试标记。
type DesktopPreferenceSnapshot struct {
	Views         *DesktopPreferences         `json:"views,omitempty"`
	Announcements *DesktopAnnouncementHistory `json:"announcements,omitempty"`
	ThemeMarks    map[string]DesktopThemeMark `json:"themeMarks,omitempty"`
	TrayTab       string                      `json:"trayTab,omitempty"`
}

type DesktopAnnouncementHistory struct {
	Read   []string `json:"read"`
	Popped []string `json:"popped"`
	Quiet  bool     `json:"quiet"`
}

type DesktopThemeMark struct {
	Liked bool `json:"liked,omitempty"`
	Saved bool `json:"saved,omitempty"`
}

var (
	announcementToken = regexp.MustCompile(`^[\pL\pN_.:/-]{1,160}:[0-9]{1,19}$`)
	themeMarkID       = regexp.MustCompile(`^(?:[a-z0-9-]{1,48}/[a-z0-9._-]{1,96}|(?:community|antigravity_plugin|pack|builtin|preset):[\pL\pN_.-]{1,128})$`)
)

func desktopTokens(tokens []string) []string {
	out := make([]string, 0, min(80, len(tokens)))
	for _, t := range tokens {
		if announcementToken.MatchString(t) && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out[max(0, len(out)-80):]
}

func (s *DesktopPreferenceSnapshot) normalize() error {
	if len(s.ThemeMarks) > 4096 {
		return os.ErrInvalid
	}
	for id, mark := range s.ThemeMarks {
		if !themeMarkID.MatchString(id) || !mark.Liked && !mark.Saved {
			delete(s.ThemeMarks, id)
		}
	}
	if s.Views != nil {
		s.Views.normalize()
	}
	if h := s.Announcements; h != nil {
		if len(h.Read) > 160 || len(h.Popped) > 80 {
			return os.ErrInvalid
		}
		h.Read, h.Popped = desktopTokens(h.Read), desktopTokens(h.Popped)
	}
	if s.TrayTab != "usage" && s.TrayTab != "dispatch" {
		s.TrayTab = ""
	}
	return nil
}

// SaveDesktopPreferenceSnapshot 由过渡版更新独立快照，不触碰原生版已保存的偏好。
func SaveDesktopPreferenceSnapshot(dir string, snapshot DesktopPreferenceSnapshot) error {
	if snapshot.Views != nil {
		views := *snapshot.Views
		snapshot.Views = &views
	}
	if snapshot.Announcements != nil {
		history := *snapshot.Announcements
		snapshot.Announcements = &history
	}
	snapshot.ThemeMarks = maps.Clone(snapshot.ThemeMarks)
	if err := snapshot.normalize(); err != nil {
		return err
	}
	data, err := json.Marshal(snapshot)
	if err != nil || len(data) > desktopSnapshotLimit {
		return os.ErrInvalid
	}
	desktopPreferencesMu.Lock()
	defer desktopPreferencesMu.Unlock()
	previous, err := readDesktopFile(dir, desktopSnapshotFile, desktopSnapshotLimit)
	if errors.Is(err, os.ErrNotExist) {
		if string(data) == "{}" { // 没有偏好的新装环境。
			return nil
		}
	} else if err != nil || bytes.Equal(data, previous) {
		return err
	}
	return WriteFileAtomically(filepath.Join(dir, desktopSnapshotFile), data, true)
}

// ImportDesktopPreferences 在原生窗口初始化前调用。未经过过渡版本的安装无需迁移。
func ImportDesktopPreferences(dir string) error {
	desktopPreferencesMu.Lock()
	defer desktopPreferencesMu.Unlock()
	data, err := readDesktopFile(dir, desktopSnapshotFile, desktopSnapshotLimit)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var snapshot DesktopPreferenceSnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return err
	}
	if err := snapshot.normalize(); err != nil {
		return err
	}
	var result error
	add := func(name string, content []byte, err error) {
		if err == nil {
			err = createDesktopFile(dir, name, content)
		}
		result = errors.Join(result, err)
	}
	if snapshot.Views != nil {
		b, err := json.Marshal(snapshot.Views)
		add(desktopPreferencesFile, b, err)
	}
	if snapshot.Announcements != nil {
		b, err := json.Marshal(snapshot.Announcements)
		add("announcements.v1.json", b, err)
	}
	if len(snapshot.ThemeMarks) > 0 {
		b, err := json.Marshal(snapshot.ThemeMarks)
		add("theme_marks.json", b, err)
	}
	if snapshot.TrayTab != "" {
		add(".tray-tab", []byte(snapshot.TrayTab), nil)
	}
	return result
}

// 同卷硬链接只发布完整文件，避免先检查再重命名覆盖并发写入的偏好。
func createDesktopFile(dir, name string, data []byte) error {
	dest := filepath.Join(dir, name)
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	tmp, err := os.MkdirTemp(dir, ".desktop-import-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	file := filepath.Join(tmp, name)
	if err := WriteFileAtomically(file, data, true); err != nil {
		return err
	}
	if err := os.Link(file, dest); !errors.Is(err, os.ErrExist) {
		return err
	}
	return nil
}
