package thememgr

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/themes"
)

const (
	announcementCacheTTL    = 5 * time.Minute
	telemetryInitialDelay   = 6 * time.Second
	telemetryHeartbeatEvery = 24 * time.Hour
)

type announcementCacheEntry struct {
	key       string
	fetchedAt time.Time
	feed      model.StudioAnnouncementFeed
}

var (
	announcementCacheMu    sync.RWMutex
	announcementCache      announcementCacheEntry
	communityStatsFlightMu sync.Mutex
	communityStatsFlight   *communityStatsFlightCall
)

type communityStatsFlightCall struct {
	key  string
	done chan struct{}
}

func (s *Service) anonymousInstallID() string {
	return store.LoadOrCreateInstallID(s.Paths)
}

// SetCommunityThemeReaction 只向统计服务提交已在当前社区目录确认的 UID。
func (s *Service) SetCommunityThemeReaction(uid, kind string, active bool) (model.ThemeReactionCounts, error) {
	uid = strings.ToLower(strings.TrimSpace(uid))
	key := communityRegistryCacheKey(s.studioLocaleTag())
	communityCacheMu.RLock()
	rec, found := communityCache.records[uid]
	known := found && communityCache.key == key && rec.Item.UID == uid
	communityCacheMu.RUnlock()
	if !known || uid == "" || (kind != "like" && kind != "favorite") || themes.StudioAPIBaseURL() == "" {
		return model.ThemeReactionCounts{}, errors.New("无法同步此主题的互动状态")
	}
	counts, err := themes.SetCommunityThemeReaction(s.opContext(), s.HTTPTransport, uid, s.anonymousInstallID(), kind, active)
	if err != nil {
		return model.ThemeReactionCounts{}, err
	}
	communityCacheMu.Lock()
	defer communityCacheMu.Unlock()
	if communityCache.key == key {
		for i := range communityCache.catalog.Themes {
			item := &communityCache.catalog.Themes[i]
			if item.UID != uid {
				continue
			}
			if item.Reactions != nil && item.Reactions.Revision > counts.Revision {
				return *item.Reactions, nil
			}
			item.Reactions = &counts
			communityCache.catalog.Contributors = themes.RecomputeCommunityContributors(
				communityCache.catalog.Themes,
				communityCache.catalog.Contributors,
			)
			break
		}
	}
	return counts, nil
}

func (s *Service) reportCommunityInstallAsync(uid, packID string) {
	if uid == "" {
		return
	}
	installID := s.anonymousInstallID()
	transport := s.HTTPTransport
	baseCtx := s.opContext()
	done := make(chan int64, 1)
	go func() {
		done <- themes.ReportCommunityThemeInstall(baseCtx, transport, uid, packID, installID)
	}()
	// 最多短暂等待上报落库（东京节点约 50~150ms），拿到最新安装数后原地更新缓存，
	// 绝不清空已强刷到的 registry 索引缓存，避免批量/连续更新中途回退到滞后 CDN 旧版本。
	timer := time.NewTimer(1200 * time.Millisecond)
	defer timer.Stop()
	select {
	case installs := <-done:
		if installs > 0 {
			applyCommunityInstallCountToCache(uid, installs)
		}
	case <-timer.C:
	}
}

func applyCommunityInstallCountToCache(uid string, installs int64) {
	normUID := themes.NormalizeThemeUID(uid)
	if normUID == "" || installs <= 0 {
		return
	}
	communityCacheMu.Lock()
	defer communityCacheMu.Unlock()
	if len(communityCache.catalog.Themes) == 0 {
		return
	}
	if communityCache.catalog.LiveDownloads == nil {
		communityCache.catalog.LiveDownloads = make(map[string]int64, 1)
	}
	communityCache.catalog.LiveDownloads[normUID] = installs
	for i := range communityCache.catalog.Themes {
		item := &communityCache.catalog.Themes[i]
		if themes.NormalizeThemeUID(item.UID) != normUID {
			continue
		}
		if installs > item.Downloads {
			item.RecentDownloads += installs - item.Downloads
		}
		item.Downloads = installs
		if rec, ok := communityCache.records[strings.ToLower(item.ID)]; ok {
			rec.Item.Downloads = item.Downloads
			rec.Item.RecentDownloads = item.RecentDownloads
			communityCache.records[strings.ToLower(item.ID)] = rec
		}
		if rec, ok := communityCache.records[normUID]; ok {
			rec.Item.Downloads = item.Downloads
			rec.Item.RecentDownloads = item.RecentDownloads
			communityCache.records[normUID] = rec
		}
		break
	}
	communityCache.catalog.Contributors = themes.RecomputeCommunityContributors(
		communityCache.catalog.Themes,
		communityCache.catalog.Contributors,
	)
	communityCache.statsFetchedAt = time.Now()
}

// refreshCommunityStatsInCache 在命中 5 分钟索引缓存时单独拉取 2KB 的实时统计接口，
// 让安装数、点赞数、收藏数与创作者榜保持 30 秒级新鲜度，不重拉完整 registry.json。
func (s *Service) refreshCommunityStatsInCache(cacheKey string) (communityCacheEntry, bool) {
	communityStatsFlightMu.Lock()
	if cur := communityStatsFlight; cur != nil && cur.key == cacheKey {
		communityStatsFlightMu.Unlock()
		<-cur.done
		return readFreshCommunityCache(cacheKey)
	}
	call := &communityStatsFlightCall{key: cacheKey, done: make(chan struct{})}
	communityStatsFlight = call
	communityStatsFlightMu.Unlock()

	defer func() {
		communityStatsFlightMu.Lock()
		if communityStatsFlight == call {
			communityStatsFlight = nil
		}
		communityStatsFlightMu.Unlock()
		close(call.done)
	}()

	stats, ok := themes.FetchCommunityLiveStats(s.opContext(), s.HTTPTransport, false)
	if !ok {
		return communityCacheEntry{}, false
	}

	communityCacheMu.Lock()
	defer communityCacheMu.Unlock()
	if communityCache.key != cacheKey || len(communityCache.catalog.Themes) == 0 {
		return communityCacheEntry{}, false
	}
	communityCache.catalog.LiveDownloads = stats.Themes
	communityCache.catalog.Contributors = themes.ApplyCommunityLiveStats(
		communityCache.catalog.Themes,
		communityCache.catalog.Contributors,
		stats,
	)
	syncRecordsStatsFromCatalogLocked()
	communityCache.statsFetchedAt = time.Now()
	return snapshotCommunityCache(), true
}

func syncRecordsStatsFromCatalogLocked() {
	for i := range communityCache.catalog.Themes {
		item := communityCache.catalog.Themes[i]
		if rec, ok := communityCache.records[strings.ToLower(item.ID)]; ok {
			rec.Item.Downloads = item.Downloads
			rec.Item.RecentDownloads = item.RecentDownloads
			rec.Item.Reactions = item.Reactions
			communityCache.records[strings.ToLower(item.ID)] = rec
		}
		if uid := themes.NormalizeThemeUID(item.UID); uid != "" {
			if rec, ok := communityCache.records[uid]; ok {
				rec.Item.Downloads = item.Downloads
				rec.Item.RecentDownloads = item.RecentDownloads
				rec.Item.Reactions = item.Reactions
				communityCache.records[uid] = rec
			}
		}
	}
}

func collectCatalogRecentDownloads(items []model.CommunityThemeItem) map[string]int64 {
	out := make(map[string]int64, len(items))
	for _, it := range items {
		if uid := themes.NormalizeThemeUID(it.UID); uid != "" && it.RecentDownloads > 0 {
			out[uid] = it.RecentDownloads
		}
	}
	return out
}

func collectCatalogReactions(items []model.CommunityThemeItem) map[string]model.ThemeReactionCounts {
	var out map[string]model.ThemeReactionCounts
	for _, it := range items {
		if it.Reactions == nil {
			continue
		}
		if uid := themes.NormalizeThemeUID(it.UID); uid != "" {
			if out == nil {
				out = make(map[string]model.ThemeReactionCounts, len(items))
			}
			out[uid] = *it.Reactions
		}
	}
	return out
}

// GetStudioAnnouncements 按当前应用版本、操作系统与语言拉取生效的系统公告（带 5 分钟缓存，离线返回空）。
func (s *Service) GetStudioAnnouncements() []model.StudioAnnouncement {
	items := s.GetStudioAnnouncementFeed(false).Items
	if items == nil {
		return []model.StudioAnnouncement{}
	}
	return items
}

// GetStudioAnnouncementFeed 拉取多形态系统公告列表与官方重置摘要（支持 force 绕过 5 分钟缓存，请求失败不写入缓存）。
func (s *Service) GetStudioAnnouncementFeed(force bool) model.StudioAnnouncementFeed {
	// 使用 Studio 的标准语言标签，独立于主题包和浏览器的语言设置。
	var locale string
	if s.Config != nil {
		if cfg := s.Config.ReadOnlySnapshot(); cfg != nil {
			locale = cfg.Language
		}
	}
	if strings.TrimSpace(locale) == "" {
		locale = store.DetectDefaultStudioLanguage()
	}
	locale = model.ResolveStudioDefaultLanguage(locale)
	cacheKey := themes.StudioAPIBaseURL() + "|" + model.AppVersion + "|" + runtime.GOOS + "|" + locale

	announcementCacheMu.RLock()
	hasCached := announcementCache.key == cacheKey && !announcementCache.fetchedAt.IsZero()
	if !force && hasCached && time.Since(announcementCache.fetchedAt) <= announcementCacheTTL {
		out := cloneAnnouncementFeed(announcementCache.feed)
		announcementCacheMu.RUnlock()
		return out
	}
	var fallback model.StudioAnnouncementFeed
	if !force && hasCached {
		fallback = cloneAnnouncementFeed(announcementCache.feed)
	}
	announcementCacheMu.RUnlock()

	feed, err := themes.FetchStudioAnnouncementFeedResult(s.opContext(), s.HTTPTransport, model.AppVersion, runtime.GOOS, locale)
	if err != nil {
		if !force && hasCached {
			return fallback
		}
		return model.StudioAnnouncementFeed{}
	}
	if feed.Items == nil {
		feed.Items = []model.StudioAnnouncement{}
	}

	announcementCacheMu.Lock()
	announcementCache = announcementCacheEntry{
		key:       cacheKey,
		fetchedAt: time.Now(),
		feed:      cloneAnnouncementFeed(feed),
	}
	announcementCacheMu.Unlock()

	return cloneAnnouncementFeed(feed)
}

func cloneAnnouncementFeed(src model.StudioAnnouncementFeed) model.StudioAnnouncementFeed {
	items := make([]model.StudioAnnouncement, len(src.Items))
	copy(items, src.Items)
	var summary *model.StudioAnnouncementPayload
	if src.ResetSummary != nil {
		cp := *src.ResetSummary
		summary = &cp
	}
	return model.StudioAnnouncementFeed{
		Items:        items,
		ResetSummary: summary,
	}
}

// StartTelemetryHeartbeat 在应用启动后延迟发送一次匿名装机心跳，之后每 24 小时发送一次。
// 仅上报随机匿名实例 ID、版本号、操作系统、架构与语言，不采集任何个人或账号数据。
func (s *Service) StartTelemetryHeartbeat(ctx context.Context, goTracked func(func())) {
	if goTracked == nil {
		return
	}
	goTracked(func() {
		sendOnce := func() {
			if ctx.Err() != nil {
				return
			}
			installID := s.anonymousInstallID()
			if installID == "" {
				return
			}
			_ = themes.SendTelemetryPing(ctx, s.HTTPTransport, installID, model.AppVersion, runtime.GOOS, runtime.GOARCH, s.studioLocaleTag())
		}

		delay := time.NewTimer(telemetryInitialDelay)
		defer delay.Stop()
		select {
		case <-ctx.Done():
			return
		case <-delay.C:
			sendOnce()
		}

		ticker := time.NewTicker(telemetryHeartbeatEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				sendOnce()
			}
		}
	})
}
