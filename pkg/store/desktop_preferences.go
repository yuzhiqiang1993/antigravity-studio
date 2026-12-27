package store

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"
)

const desktopPreferencesFile = "ui_preferences.v1.json"

// DesktopPreferences 只在本机保存。dir 由 AppDataPaths.RootDir 或 GetAppInfo().DataDir 提供。
type DesktopPreferences struct {
	CardViewConfig                 AccountCardViewConfig `json:"cardViewConfig"`
	RefreshBatchCheckAvailability  bool                  `json:"refreshBatchCheckAvailability"`
	RefreshSingleCheckAvailability bool                  `json:"refreshSingleCheckAvailability"`
	Density                        string                `json:"density"`
	ActivityListMode               string                `json:"activityListMode"`
	OverviewListMode               string                `json:"overviewListMode"`
	ThemePreviewAutoplay           bool                  `json:"themePreviewAutoplay,omitempty"`
	PasswordBookPinned             bool                  `json:"passwordBookPinned,omitempty"`
	SidebarOrder                   []string              `json:"sidebarOrder,omitempty"`
	LastWorkspaceImportSource      string                `json:"lastWorkspaceImportSource,omitempty"`
}

type AccountCardViewConfig struct {
	Density         string `json:"density"`
	QuotaStyle      string `json:"quotaStyle"`
	ResetTime       string `json:"resetTime"`
	FeatureModels   string `json:"featureModels"`
	NoteMode        string `json:"noteMode"`
	ShowTierBadge   bool   `json:"showTierBadge"`
	ShowRuntimeRow  bool   `json:"showRuntimeRow"`
	ShowCustomTags  bool   `json:"showCustomTags"`
	ShowProxy       bool   `json:"showProxy"`
	ShowBankedReset bool   `json:"showBankedReset"`
	ShowSyncTime    bool   `json:"showSyncTime"`
	ShowDiagnostics bool   `json:"showDiagnostics"`
}

func DefaultDesktopPreferences() DesktopPreferences {
	return DesktopPreferences{
		CardViewConfig: AccountCardViewConfig{
			Density: "standard", QuotaStyle: "ring", ResetTime: "countdown", FeatureModels: "summary", NoteMode: "filled",
			ShowTierBadge: true, ShowRuntimeRow: true, ShowProxy: true, ShowBankedReset: true, ShowSyncTime: true,
		},
		Density: "compact", ActivityListMode: "cluster", OverviewListMode: "cluster",
	}
}

func (p *DesktopPreferences) normalize() {
	pick := func(s *string, choices ...string) {
		if !slices.Contains(choices, *s) {
			*s = choices[0]
		}
	}
	card := &p.CardViewConfig
	pick(&card.Density, "standard", "compact")
	pick(&card.QuotaStyle, "ring", "bar")
	pick(&card.ResetTime, "countdown", "full", "hidden")
	pick(&card.FeatureModels, "summary", "all", "hidden")
	pick(&card.NoteMode, "filled", "always", "hidden")
	pick(&p.Density, "compact", "detailed")
	pick(&p.ActivityListMode, "cluster", "timeline")
	pick(&p.OverviewListMode, "cluster", "timeline")
	// 只记住本机绝对路径。这里不访问路径，不能借导入探测文件或连接 UNC 共享。
	src := p.LastWorkspaceImportSource
	if !filepath.IsAbs(src) || len(src) > 4096 || strings.HasPrefix(filepath.ToSlash(src), "//") || strings.IndexFunc(src, unicode.IsControl) >= 0 || filepath.Clean(src) != src {
		p.LastWorkspaceImportSource = ""
	}
}

func readDesktopFile(dir, name string, limit int64) ([]byte, error) {
	if !filepath.IsAbs(dir) {
		return nil, os.ErrInvalid
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, os.ErrInvalid
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, os.ErrInvalid
	}
	return data, err
}

// LoadDesktopPreferences 在首次使用时返回默认值，不创建文件。
func LoadDesktopPreferences(dir string) (DesktopPreferences, error) {
	p := DefaultDesktopPreferences()
	data, err := readDesktopFile(dir, desktopPreferencesFile, 64<<10)
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return DefaultDesktopPreferences(), err
	}
	p.normalize()
	return p, nil
}

var desktopPreferencesMu sync.Mutex

// UpdateDesktopPreferences 串行合并不同页面的修改，读取失败时保留原文件。
func UpdateDesktopPreferences(dir string, edit func(*DesktopPreferences)) error {
	desktopPreferencesMu.Lock()
	defer desktopPreferencesMu.Unlock()
	p, err := LoadDesktopPreferences(dir)
	if err != nil {
		return err
	}
	edit(&p)
	p.normalize()
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return WriteFileAtomically(filepath.Join(dir, desktopPreferencesFile), data, true)
}
