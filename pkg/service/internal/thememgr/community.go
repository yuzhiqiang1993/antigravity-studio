package thememgr

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/themes"
)

const (
	communityCacheTTL = 5 * time.Minute
	communityStatsTTL = 30 * time.Second
)

type communityCacheEntry struct {
	key            string
	fetchedAt      time.Time
	statsFetchedAt time.Time
	catalog        model.CommunityThemeCatalog
	records        map[string]themes.CommunityRegistryRecord
}

type communityFlightCall struct {
	key     string
	force   bool
	done    chan struct{}
	catalog model.CommunityThemeCatalog
	records map[string]themes.CommunityRegistryRecord
	err     error
}

var (
	communityCacheMu  sync.RWMutex
	communityCache    communityCacheEntry
	communityFlightMu sync.Mutex
	communityFlight   *communityFlightCall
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
	studioLocale := s.studioLocaleTag()
	catalog, _, _ := s.loadCommunityRegistry(force, studioLocale)
	return s.decorateCommunityCatalog(catalog)
}

// InstallCommunityTheme 按唯一 ID 或 UID 从社区仓库下载 .agtheme、校验 SHA-256 并安全安装到 Antigravity 插件目录。
func (s *Service) InstallCommunityTheme(themeID string) (model.ThemePackActionResult, error) {
	lookupKey := normalizeCommunityLookupKey(themeID)
	if lookupKey == "" {
		return model.ThemePackActionResult{}, fmt.Errorf("无效的社区主题 ID %q", themeID)
	}
	rec, err := s.resolveCommunityRecordForInstall(lookupKey)
	if err != nil {
		return model.ThemePackActionResult{}, err
	}
	rec.ArchiveCache = s.themeCacheFile(rec.Item.ID, ".agtheme")
	res, err := themes.DownloadAndInstallCommunityTheme(
		s.opContext(),
		s.HTTPTransport,
		s.Paths.AntigravityPluginsDir(),
		rec,
		s.hostLocaleTag(),
	)
	if err != nil {
		return model.ThemePackActionResult{}, err
	}
	s.syncPackHostDisplayAdapt(res.Directory)
	s.reportCommunityInstallAsync(rec.Item.UID, res.PackID)
	s.notifyChanged()
	return res, nil
}

func (s *Service) resolveCommunityRecordForInstall(cleanID string) (themes.CommunityRegistryRecord, error) {
	studioLocale := s.studioLocaleTag()
	rec, forced, err := s.lookupCommunityRecord(cleanID, studioLocale)
	if err != nil {
		return themes.CommunityRegistryRecord{}, err
	}

	installed, hasInstalled := s.findInstalledCommunityPack(rec.Item)
	if hasInstalled && themes.CompareThemeVersions(rec.Item.Version, installed.Version) <= 0 && !forced {
		// 本机已安装且当前缓存未体现更高版本时，主动强刷一次源站，避免缓存滞后导致把旧版本覆盖安装成“更新成功”。
		if _, freshRecords, refreshErr := s.loadCommunityRegistry(true, studioLocale); refreshErr == nil {
			if freshRec, exists := freshRecords[cleanID]; exists {
				rec = freshRec
			}
		}
	}
	if hasInstalled && themes.CompareThemeVersions(rec.Item.Version, installed.Version) < 0 {
		return themes.CommunityRegistryRecord{}, fmt.Errorf(
			"社区镜像尚未同步最新版本（当前镜像为 v%s，本机已安装 v%s），已拒绝降级覆盖",
			rec.Item.Version,
			installed.Version,
		)
	}
	return rec, nil
}

func (s *Service) findInstalledCommunityPack(item model.CommunityThemeItem) (model.ThemePackSummary, bool) {
	if s.Paths == nil {
		return model.ThemePackSummary{}, false
	}
	pluginPacks, _ := themes.ScanRootMetadata(s.Paths.AntigravityPluginsDir(), model.ThemeSourceAntigravityPlugin)
	if len(pluginPacks) == 0 {
		return model.ThemePackSummary{}, false
	}
	installedByUID := make(map[string]model.ThemePackSummary, len(pluginPacks))
	installedByPackID := make(map[string]model.ThemePackSummary, len(pluginPacks))
	for _, p := range pluginPacks {
		installedByPackID[strings.ToLower(p.PackID)] = p
		if uid := themes.NormalizeThemeUID(p.UID); uid != "" {
			installedByUID[uid] = p
		}
	}
	return themes.FindInstalledCommunityPack(item, installedByUID, installedByPackID)
}

func (s *Service) resolveCommunityRecord(cleanID string) (themes.CommunityRegistryRecord, error) {
	studioLocale := s.studioLocaleTag()
	// 预览只需要版本和地址，不为每次点击重新拉取互动统计。
	if cache, ok := readFreshCommunityCache(communityRegistryCacheKey(studioLocale)); ok {
		if rec, found := cache.records[cleanID]; found {
			return rec, nil
		}
	}
	rec, _, err := s.lookupCommunityRecord(cleanID, studioLocale)
	return rec, err
}

// 首次读取失败时仍可能带回可用的旧缓存。未命中才强刷一次，
// 并告知安装流程是否已强刷，避免版本比较时重复请求。
func (s *Service) lookupCommunityRecord(cleanID, locale string) (themes.CommunityRegistryRecord, bool, error) {
	_, records, _ := s.loadCommunityRegistry(false, locale)
	if rec, ok := records[cleanID]; ok {
		return rec, false, nil
	}
	_, records, err := s.loadCommunityRegistry(true, locale)
	if err != nil {
		return themes.CommunityRegistryRecord{}, true, err
	}
	rec, ok := records[cleanID]
	if !ok {
		return themes.CommunityRegistryRecord{}, true, fmt.Errorf("社区主题广场中未找到 %q", cleanID)
	}
	return rec, true, nil
}

func (s *Service) loadCommunityRegistry(
	force bool,
	targetLocale string,
) (model.CommunityThemeCatalog, map[string]themes.CommunityRegistryRecord, error) {
	cacheKey := communityRegistryCacheKey(targetLocale)
	if !force {
		if entry, ok := readFreshCommunityCache(cacheKey); ok {
			if themes.StudioAPIBaseURL() != "" && (entry.statsFetchedAt.IsZero() || time.Since(entry.statsFetchedAt) > communityStatsTTL) {
				if refreshed, refreshedOK := s.refreshCommunityStatsInCache(cacheKey); refreshedOK {
					entry = refreshed
				}
			}
			cat := entry.catalog
			cat.FromCache = true
			return cat, entry.records, nil
		}
	}

	communityFlightMu.Lock()
	if cur := communityFlight; cur != nil && cur.key == cacheKey && (!force || cur.force) {
		communityFlightMu.Unlock()
		<-cur.done
		return cloneCommunityCatalog(cur.catalog), maps.Clone(cur.records), cur.err
	}
	call := &communityFlightCall{key: cacheKey, force: force, done: make(chan struct{})}
	communityFlight = call
	communityFlightMu.Unlock()

	defer func() {
		communityFlightMu.Lock()
		if communityFlight == call {
			communityFlight = nil
		}
		communityFlightMu.Unlock()
		close(call.done)
	}()

	catalog, records, err := themes.FetchCommunityRegistry(s.opContext(), s.HTTPTransport, targetLocale, force)
	if err != nil {
		if stale, ok := readStaleCommunityCache(cacheKey); ok {
			cat := stale.catalog
			cat.FromCache = true
			cat.Error = err.Error()
			call.catalog, call.records, call.err = cloneCommunityCatalog(cat), maps.Clone(stale.records), err
			return cat, stale.records, err
		}
		call.catalog, call.err = cloneCommunityCatalog(catalog), err
		return catalog, nil, err
	}

	catalog, records = commitCommunityCache(cacheKey, catalog, records)
	if s.Paths != nil {
		s.backfillInstalledI18nFromCommunity(catalog.Themes)
	}
	call.catalog, call.records = cloneCommunityCatalog(catalog), maps.Clone(records)
	return catalog, records, nil
}

// 互动可以撤销，只比较同一 UID 的版本。目录生成时间和安装量不能用于判断互动新旧。
func mergeNewerReactions(dst, src []model.CommunityThemeItem) bool {
	changed := false
	byUID := make(map[string]*model.ThemeReactionCounts, len(src))
	for i := range src {
		byUID[src[i].UID] = src[i].Reactions
	}
	for i := range dst {
		newer := byUID[dst[i].UID]
		if newer != nil && (dst[i].Reactions == nil || newer.Revision > dst[i].Reactions.Revision) {
			dst[i].Reactions = newer
			changed = true
		}
	}
	return changed
}

// MergeCommunityReactions 只合并更新的计数，避免刷新与互动回包交错时回退或改变现有安装态。
func MergeCommunityReactions(catalog model.CommunityThemeCatalog, updates []model.CommunityThemeItem) model.CommunityThemeCatalog {
	out := cloneCommunityCatalog(catalog)
	if mergeNewerReactions(out.Themes, updates) {
		out.Contributors = themes.RecomputeCommunityContributors(out.Themes, out.Contributors)
	}
	return out
}

// commitCommunityCache 拒绝滞后的 CDN 索引覆盖当前版本，独立合并实时统计。
func commitCommunityCache(
	cacheKey string,
	catalog model.CommunityThemeCatalog,
	records map[string]themes.CommunityRegistryRecord,
) (model.CommunityThemeCatalog, map[string]themes.CommunityRegistryRecord) {
	communityCacheMu.Lock()
	defer communityCacheMu.Unlock()
	now := time.Now()
	hasLiveStats := catalog.LiveDownloads != nil

	if communityCache.key == cacheKey && isCommunityCatalogOlder(catalog, communityCache.catalog) {
		if hasLiveStats {
			liveStats := themes.StudioThemeStats{
				Themes:         catalog.LiveDownloads,
				RecentInstalls: collectCatalogRecentDownloads(catalog.Themes),
				Reactions:      collectCatalogReactions(catalog.Themes),
			}
			communityCache.catalog.LiveDownloads = catalog.LiveDownloads
			communityCache.catalog.Contributors = themes.ApplyCommunityLiveStats(
				communityCache.catalog.Themes,
				communityCache.catalog.Contributors,
				liveStats,
			)
			syncRecordsStatsFromCatalogLocked()
			communityCache.statsFetchedAt = now
		} else {
			mergeNewerReactions(communityCache.catalog.Themes, catalog.Themes)
		}
		return cloneCommunityCatalog(communityCache.catalog), maps.Clone(communityCache.records)
	}
	if communityCache.key == cacheKey {
		mergeNewerReactions(catalog.Themes, communityCache.catalog.Themes)
		catalog.Contributors = themes.RecomputeCommunityContributors(catalog.Themes, catalog.Contributors)
	}

	statsAt := time.Time{}
	if hasLiveStats {
		statsAt = now
	}
	communityCache = communityCacheEntry{
		key:            cacheKey,
		fetchedAt:      now,
		statsFetchedAt: statsAt,
		catalog:        cloneCommunityCatalog(catalog),
		records:        maps.Clone(records),
	}
	return catalog, records
}

func isCommunityCatalogOlder(candidate, existing model.CommunityThemeCatalog) bool {
	if len(existing.Themes) == 0 {
		return false
	}
	candTS, okCand := themes.ParseRegistryGeneratedAt(candidate.GeneratedAt)
	existTS, okExist := themes.ParseRegistryGeneratedAt(existing.GeneratedAt)
	if !okCand || !okExist {
		return false
	}
	return candTS.Before(existTS)
}

// backfillInstalledI18nFromCommunity 利用刚拉取到的社区索引，为本机已安装但尚缺 i18n 块的早期纯主题插件
// 补写 plugin.json.i18n，实现“不硬编码、无需手工重装也能立刻支持中英文切换”。
func (s *Service) backfillInstalledI18nFromCommunity(items []model.CommunityThemeItem) {
	if s.Paths == nil || len(items) == 0 {
		return
	}
	pluginsDir := s.Paths.AntigravityPluginsDir()
	pluginPacks, _ := themes.ScanRootMetadata(pluginsDir, model.ThemeSourceAntigravityPlugin)
	if len(pluginPacks) == 0 {
		return
	}
	installedByUID := make(map[string]model.ThemePackSummary, len(pluginPacks))
	installedByPackID := make(map[string]model.ThemePackSummary, len(pluginPacks))
	for _, p := range pluginPacks {
		installedByPackID[strings.ToLower(p.PackID)] = p
		if uid := themes.NormalizeThemeUID(p.UID); uid != "" {
			installedByUID[uid] = p
		}
	}
	hostLocale := s.hostLocaleTag()
	updated := false
	for _, item := range items {
		if len(item.I18n) == 0 {
			continue
		}
		if matched, ok := themes.FindInstalledCommunityPack(item, installedByUID, installedByPackID); ok && matched.Directory != "" {
			if len(matched.I18n) > 0 {
				continue
			}
			if changed, err := themes.SyncPackHostLabelsForLocale(matched.Directory, hostLocale, item.I18n, true); err == nil && changed {
				updated = true
			}
		}
	}
	if updated {
		s.notifyChanged()
	}
}

func normalizeCommunityLookupKey(raw string) string {
	if uid := themes.NormalizeThemeUID(raw); uid != "" {
		return uid
	}
	return themes.SanitizePackID(raw)
}

func (s *Service) decorateCommunityCatalog(catalog model.CommunityThemeCatalog) model.CommunityThemeCatalog {
	out := cloneCommunityCatalog(catalog)
	out.MarksLocalOnly = themes.StudioAPIBaseURL() == ""
	if s.Paths == nil || len(out.Themes) == 0 {
		return out
	}
	hostState := readHostActiveState(s.Paths)
	installedByUID := make(map[string]model.ThemePackSummary)
	installedByPackID := make(map[string]model.ThemePackSummary)
	pluginPacks, _ := themes.ScanRootMetadata(s.Paths.AntigravityPluginsDir(), model.ThemeSourceAntigravityPlugin)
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

func communityRegistryCacheKey(targetLocale string) string {
	norm := themes.NormalizeLocaleTag(targetLocale)
	if norm == "" {
		norm = "en"
	}
	return norm + "|" + themes.StudioAPIBaseURL() + "|" + strings.Join(themes.CommunityRegistryBases(), ",")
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
	return snapshotCommunityCache(), true
}

func readStaleCommunityCache(key string) (communityCacheEntry, bool) {
	communityCacheMu.RLock()
	defer communityCacheMu.RUnlock()
	if communityCache.key != key || len(communityCache.catalog.Themes) == 0 {
		return communityCacheEntry{}, false
	}
	return snapshotCommunityCache(), true
}

// 持有读锁时复制，避免快照与安装、互动回写并发访问同一份切片和映射。
func snapshotCommunityCache() communityCacheEntry {
	entry := communityCache
	entry.catalog = cloneCommunityCatalog(entry.catalog)
	entry.records = maps.Clone(entry.records)
	return entry
}

func cloneCommunityCatalog(src model.CommunityThemeCatalog) model.CommunityThemeCatalog {
	out := src
	if len(src.AvailableLocales) > 0 {
		out.AvailableLocales = make([]string, len(src.AvailableLocales))
		copy(out.AvailableLocales, src.AvailableLocales)
	}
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
		for i := range src.Themes {
			item := src.Themes[i]
			if item.Reactions != nil {
				counts := *item.Reactions
				item.Reactions = &counts
			}
			item.I18n = themes.CloneThemeI18n(src.Themes[i].I18n)
			if len(src.Themes[i].SearchAliases) > 0 {
				item.SearchAliases = append([]string(nil), src.Themes[i].SearchAliases...)
			}
			if len(src.Themes[i].Variants) > 0 {
				item.Variants = append([]model.ThemeVariantSummary(nil), src.Themes[i].Variants...)
			}
			out.Themes[i] = item
		}
	} else {
		out.Themes = []model.CommunityThemeItem{}
	}
	return out
}
