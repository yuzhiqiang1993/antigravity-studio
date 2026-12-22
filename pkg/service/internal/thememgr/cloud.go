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
	items     []model.StudioAnnouncement
}

var (
	announcementCacheMu sync.RWMutex
	announcementCache   announcementCacheEntry
)

func (s *Service) studioLocaleCode() string {
	return s.studioLocaleTag()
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
	if installs > communityCache.catalog.LiveDownloads[normUID] {
		communityCache.catalog.LiveDownloads[normUID] = installs
	}
	liveStats := map[string]int64{normUID: installs}
	communityCache.catalog.Contributors = themes.MergeCommunityThemeStats(
		communityCache.catalog.Themes,
		communityCache.catalog.Contributors,
		liveStats,
	)
	for i := range communityCache.catalog.Themes {
		item := communityCache.catalog.Themes[i]
		if themes.NormalizeThemeUID(item.UID) != normUID {
			continue
		}
		if rec, ok := communityCache.records[strings.ToLower(item.ID)]; ok {
			rec.Item.Downloads = item.Downloads
			communityCache.records[strings.ToLower(item.ID)] = rec
		}
		if rec, ok := communityCache.records[normUID]; ok {
			rec.Item.Downloads = item.Downloads
			communityCache.records[normUID] = rec
		}
		break
	}
}

// GetStudioAnnouncements 按当前应用版本、操作系统与语言拉取生效的系统公告（带 5 分钟缓存，离线返回空）。
func (s *Service) GetStudioAnnouncements() []model.StudioAnnouncement {
	locale := s.studioLocaleCode()
	cacheKey := themes.StudioAPIBaseURL() + "|" + model.AppVersion + "|" + runtime.GOOS + "|" + locale

	announcementCacheMu.RLock()
	if announcementCache.key == cacheKey && !announcementCache.fetchedAt.IsZero() &&
		time.Since(announcementCache.fetchedAt) <= announcementCacheTTL {
		out := make([]model.StudioAnnouncement, len(announcementCache.items))
		copy(out, announcementCache.items)
		announcementCacheMu.RUnlock()
		return out
	}
	announcementCacheMu.RUnlock()

	items := themes.FetchStudioAnnouncements(s.opContext(), s.HTTPTransport, model.AppVersion, runtime.GOOS, locale)
	if items == nil {
		items = []model.StudioAnnouncement{}
	}

	announcementCacheMu.Lock()
	announcementCache = announcementCacheEntry{
		key:       cacheKey,
		fetchedAt: time.Now(),
		items:     items,
	}
	announcementCacheMu.Unlock()

	out := make([]model.StudioAnnouncement, len(items))
	copy(out, items)
	return out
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
			_ = themes.SendTelemetryPing(ctx, s.HTTPTransport, installID, model.AppVersion, runtime.GOOS, runtime.GOARCH, s.studioLocaleCode())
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
