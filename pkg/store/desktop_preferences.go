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
	SwitchRestartHosts             []string              `json:"switchRestartHosts,omitempty"`
	ActivityListMode               string                `json:"activityListMode"`
	OverviewListMode               string                `json:"overviewListMode"`
	ThemePreviewAutoplay           bool                  `json:"themePreviewAutoplay,omitempty"`
	PasswordBookPinned             bool                  `json:"passwordBookPinned,omitempty"`
	SidebarOrder                   []string              `json:"sidebarOrder,omitempty"`
	LastWorkspaceImportSource      string                `json:"lastWorkspaceImportSource,omitempty"`
}

type AccountCardViewConfig struct {
	Density            string `json:"density"`
	QuotaStyle         string `json:"quotaStyle"`
	ResetTime          string `json:"resetTime"`
	FeatureModels      string `json:"featureModels"`
	NoteMode           string `json:"noteMode"`
	ShowTierBadge      bool   `json:"showTierBadge"`
	ShowRuntimeRow     bool   `json:"showRuntimeRow"`
	ShowCustomTags     bool   `json:"showCustomTags"`
	ShowProxy          bool   `json:"showProxy"`
	ShowBankedReset    bool   `json:"showBankedReset"`
	ShowSyncTime       bool   `json:"showSyncTime"`
	ShowDiagnostics    bool   `json:"showDiagnostics"`
	ShowWindowRequests bool   `json:"showWindowRequests,omitempty"`
	ShowWindowTokens   bool   `json:"showWindowTokens,omitempty"`
	ShowWindowCost     bool   `json:"showWindowCost,omitempty"`
}

func DefaultDesktopPreferences() DesktopPreferences {
	return DesktopPreferences{
		CardViewConfig: AccountCardViewConfig{
			Density: "standard", QuotaStyle: "ring", ResetTime: "countdown", FeatureModels: "summary", NoteMode: "filled",
			ShowTierBadge: true, ShowRuntimeRow: true, ShowProxy: true, ShowBankedReset: true, ShowSyncTime: true,
		},
		ActivityListMode: "cluster", OverviewListMode: "cluster",
	}
}

// 主页面的默认顺序也定义数字快捷键，可选入口不占用快捷键。
func DefaultSidebar() []string {
	return []string{"overview", "accounts", "models", "customize", "sessions", "usage", "activity", "backup"}
}

const SidebarAccountManager = "accountManager"

func SidebarOptions() []string { return append(DefaultSidebar(), SidebarAccountManager) }

// 新布局优先。旧版只记住密码本是否固定。
func (p DesktopPreferences) EffectiveSidebarOrder() []string {
	options := SidebarOptions()
	order := []string{"overview"}
	found := false
	for _, id := range p.SidebarOrder {
		// 旧版两个入口合并，保留最靠前的位置。
		if id == "passwords" || id == "browsers" {
			id = SidebarAccountManager
		}
		if slices.Contains(options, id) {
			found = true
			if !slices.Contains(order, id) {
				order = append(order, id)
			}
		}
	}
	if found {
		return order
	}
	return WithSidebarPinned(DefaultSidebar(), SidebarAccountManager, p.PasswordBookPinned)
}

// WithSidebarPinned 不改写已发布的侧栏顺序。账号管理默认紧随账号页。
func WithSidebarPinned(order []string, id string, pinned bool) []string {
	pos := slices.Index(order, id)
	if id == "overview" || !slices.Contains(SidebarOptions(), id) || pinned == (pos >= 0) {
		return order
	}
	if !pinned {
		return slices.Delete(slices.Clone(order), pos, pos+1)
	}
	at := len(order)
	if i := slices.Index(order, "accounts"); i >= 0 && id == SidebarAccountManager {
		at = i + 1
	}
	return slices.Insert(slices.Clone(order), at, id)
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
	pick(&p.ActivityListMode, "cluster", "timeline")
	pick(&p.OverviewListMode, "cluster", "timeline")
	p.SwitchRestartHosts = normalizeSwitchRestartHosts(p.SwitchRestartHosts)
	// 只记住本机绝对路径。这里不访问路径，不能借导入探测文件或连接 UNC 共享。
	src := p.LastWorkspaceImportSource
	if !filepath.IsAbs(src) || len(src) > 4096 || strings.HasPrefix(filepath.ToSlash(src), "//") || strings.IndexFunc(src, unicode.IsControl) >= 0 || filepath.Clean(src) != src {
		p.LastWorkspaceImportSource = ""
	}
}

func normalizeSwitchRestartHosts(raw []string) []string {
	var out []string
	for _, host := range raw {
		switch host {
		case "ide", "app", "vscode":
			if !slices.Contains(out, host) {
				out = append(out, host)
			}
		}
	}
	return out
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
