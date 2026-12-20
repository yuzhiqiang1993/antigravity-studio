package thememgr

import (
	"context"
	"runtime"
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
	if s.studioUsesChinese() {
		return "zh-CN"
	}
	return "en-US"
}

func (s *Service) anonymousInstallID() string {
	return store.LoadOrCreateInstallID(s.Paths)
}

func (s *Service) reportCommunityInstallAsync(uid, packID string) {
	if uid == "" {
		return
	}
	installID := s.anonymousInstallID()
	transport := s.HTTPTransport
	baseCtx := s.opContext()
	done := make(chan struct{})
	go func() {
		defer close(done)
		themes.ReportCommunityThemeInstall(baseCtx, transport, uid, packID, installID)
	}()
	// 最多短暂等待上报落库（东京节点约 50~150ms），使随后的列表刷新立即呈现最新安装数；超时不阻塞安装返回。
	timer := time.NewTimer(1200 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	}
	invalidateCommunityCache()
}

func invalidateCommunityCache() {
	communityCacheMu.Lock()
	communityCache.fetchedAt = time.Time{}
	communityCacheMu.Unlock()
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
