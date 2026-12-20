package thememgr

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/themes"
)

const communityCacheTTL = 5 * time.Minute

type communityCacheEntry struct {
	key       string
	fetchedAt time.Time
	catalog   model.CommunityThemeCatalog
	records   map[string]themes.CommunityRegistryRecord
}

var (
	communityCacheMu sync.RWMutex
	communityCache   communityCacheEntry
)

func (s *Service) opContext() context.Context {
	if s.OpContext != nil {
		if ctx := s.OpContext(); ctx != nil {
			return ctx
		}
	}
	return context.Background()
}

// ListCommunityThemes 按需拉取公开社区主题仓库（antigravity-themes）清单并标注本机安装态。
func (s *Service) ListCommunityThemes(force bool) model.CommunityThemeCatalog {
	studioZH := s.studioUsesChinese()
	catalog, _, _ := s.loadCommunityRegistry(force, studioZH)
	return s.decorateCommunityCatalog(catalog)
}

// InstallCommunityTheme 按唯一 ID 或 UID 从社区仓库下载 .agtheme、校验 SHA-256 并安全安装到 Antigravity 插件目录。
func (s *Service) InstallCommunityTheme(themeID string) (model.ThemePackActionResult, error) {
	lookupKey := normalizeCommunityLookupKey(themeID)
	if lookupKey == "" {
		return model.ThemePackActionResult{}, fmt.Errorf("无效的社区主题 ID %q", themeID)
	}
	rec, err := s.resolveCommunityRecord(lookupKey)
	if err != nil {
		return model.ThemePackActionResult{}, err
	}
	res, err := themes.DownloadAndInstallCommunityTheme(
		s.opContext(),
		s.HTTPTransport,
		s.Paths.AntigravityPluginsDir(),
		rec,
		s.hostUsesChinese(),
	)
	if err != nil {
		return model.ThemePackActionResult{}, err
	}
	s.reportCommunityInstallAsync(rec.Item.UID, res.PackID)
	s.notifyChanged()
	return res, nil
}

// PreviewCommunityTheme 下载社区 .agtheme 并在隔离临时目录中加载为完整可编辑结构，供 1:1 主题工坊试看或二创。
func (s *Service) PreviewCommunityTheme(themeID string) (model.EditableThemePack, error) {
	lookupKey := normalizeCommunityLookupKey(themeID)
	if lookupKey == "" {
		return model.EditableThemePack{}, fmt.Errorf("无效的社区主题 ID %q", themeID)
	}
	rec, err := s.resolveCommunityRecord(lookupKey)
	if err != nil {
		return model.EditableThemePack{}, err
	}
	return themes.DownloadAndPreviewCommunityTheme(
		s.opContext(),
		s.HTTPTransport,
		rec,
		s.hostUsesChinese(),
	)
}

func (s *Service) resolveCommunityRecord(cleanID string) (themes.CommunityRegistryRecord, error) {
	_, records, err := s.loadCommunityRegistry(false, s.studioUsesChinese())
	if rec, ok := records[cleanID]; ok {
		return rec, nil
	}
	_, records, err = s.loadCommunityRegistry(true, s.studioUsesChinese())
	if err != nil {
		return themes.CommunityRegistryRecord{}, err
	}
	rec, ok := records[cleanID]
	if !ok {
		return themes.CommunityRegistryRecord{}, fmt.Errorf("社区主题广场中未找到 %q", cleanID)
	}
	return rec, nil
}

func (s *Service) loadCommunityRegistry(
	force bool,
	studioZH bool,
) (model.CommunityThemeCatalog, map[string]themes.CommunityRegistryRecord, error) {
	cacheKey := communityRegistryCacheKey(studioZH)
	if !force {
		if entry, ok := readFreshCommunityCache(cacheKey); ok {
			cat := cloneCommunityCatalog(entry.catalog)
			cat.FromCache = true
			return cat, entry.records, nil
		}
	}

	catalog, records, err := themes.FetchCommunityRegistry(s.opContext(), s.HTTPTransport, studioZH, force)
	if err != nil {
		if stale, ok := readStaleCommunityCache(cacheKey); ok {
			cat := cloneCommunityCatalog(stale.catalog)
			cat.FromCache = true
			cat.Error = err.Error()
			return cat, stale.records, err
		}
		return catalog, nil, err
	}

	communityCacheMu.Lock()
	communityCache = communityCacheEntry{
		key:       cacheKey,
		fetchedAt: time.Now(),
		catalog:   cloneCommunityCatalog(catalog),
		records:   records,
	}
	communityCacheMu.Unlock()
	return catalog, records, nil
}

func normalizeCommunityLookupKey(raw string) string {
	if uid := themes.NormalizeThemeUID(raw); uid != "" {
		return uid
	}
	return themes.SanitizePackID(raw)
}

func (s *Service) decorateCommunityCatalog(catalog model.CommunityThemeCatalog) model.CommunityThemeCatalog {
	out := cloneCommunityCatalog(catalog)
	if s.Paths == nil || len(out.Themes) == 0 {
		return out
	}
	hostState := s.readHostActiveState()
	installedByUID := make(map[string]model.ThemePackSummary)
	installedByPackID := make(map[string]model.ThemePackSummary)
	pluginPacks, _ := themes.ScanRoot(s.Paths.AntigravityPluginsDir(), model.ThemeSourceAntigravityPlugin)
	for i := range pluginPacks {
		pluginPacks[i].InstalledInApp = true
		activeMode := themes.PackActiveHostMode(pluginPacks[i], hostState)
		pluginPacks[i].ActiveInHost = activeMode != ""
		pluginPacks[i].ActiveHostMode = activeMode
		installedByPackID[strings.ToLower(pluginPacks[i].PackID)] = pluginPacks[i]
		if uid := themes.NormalizeThemeUID(pluginPacks[i].UID); uid != "" {
			installedByUID[uid] = pluginPacks[i]
		}
	}
	for i := range out.Themes {
		matched, ok := themes.FindInstalledCommunityPack(out.Themes[i], installedByUID, installedByPackID)
		out.Themes[i].InstalledInApp = ok
		if ok {
			out.Themes[i].InstalledPackID = matched.PackID
			out.Themes[i].InstalledVersion = matched.Version
			out.Themes[i].HasUpdate = themes.CompareThemeVersions(out.Themes[i].Version, matched.Version) > 0
			out.Themes[i].ActiveInHost = matched.ActiveInHost
			out.Themes[i].ActiveHostMode = matched.ActiveHostMode
		} else {
			out.Themes[i].InstalledPackID = ""
			out.Themes[i].InstalledVersion = ""
			out.Themes[i].HasUpdate = false
			out.Themes[i].ActiveInHost = false
			out.Themes[i].ActiveHostMode = ""
		}
	}
	return out
}

func communityRegistryCacheKey(studioZH bool) string {
	lang := "en"
	if studioZH {
		lang = "zh"
	}
	return lang + "|" + strings.Join(themes.CommunityRegistryBases(), ",")
}

func readFreshCommunityCache(key string) (communityCacheEntry, bool) {
	communityCacheMu.RLock()
	defer communityCacheMu.RUnlock()
	if communityCache.key != key || communityCache.fetchedAt.IsZero() {
		return communityCacheEntry{}, false
	}
	if time.Since(communityCache.fetchedAt) > communityCacheTTL {
		return communityCacheEntry{}, false
	}
	return communityCache, true
}

func readStaleCommunityCache(key string) (communityCacheEntry, bool) {
	communityCacheMu.RLock()
	defer communityCacheMu.RUnlock()
	if communityCache.key != key || len(communityCache.catalog.Themes) == 0 {
		return communityCacheEntry{}, false
	}
	return communityCache, true
}

func cloneCommunityCatalog(src model.CommunityThemeCatalog) model.CommunityThemeCatalog {
	out := src
	if len(src.LiveDownloads) > 0 {
		out.LiveDownloads = make(map[string]int64, len(src.LiveDownloads))
		for k, v := range src.LiveDownloads {
			out.LiveDownloads[k] = v
		}
	}
	if len(src.Contributors) > 0 {
		out.Contributors = make([]model.CommunityThemeContributor, len(src.Contributors))
		copy(out.Contributors, src.Contributors)
	} else {
		out.Contributors = []model.CommunityThemeContributor{}
	}
	if len(src.Themes) > 0 {
		out.Themes = make([]model.CommunityThemeItem, len(src.Themes))
		copy(out.Themes, src.Themes)
	} else {
		out.Themes = []model.CommunityThemeItem{}
	}
	return out
}
