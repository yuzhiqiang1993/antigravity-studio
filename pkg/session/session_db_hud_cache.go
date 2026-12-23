package session

import "time"

const (
	maxSessionDBHUDCacheSize     = 128
	sessionDBMediumWALBytes      = 4 << 20  // 4 MiB
	sessionDBLargeWALBytes       = 16 << 20 // 16 MiB
	sessionDBMediumWALCooldown   = 2 * time.Second
	sessionDBLargeWALCooldown    = 4 * time.Second
	sessionDBMediumMainBytes     = 16 << 20 // 16 MiB
	sessionDBLargeMainBytes      = 64 << 20 // 64 MiB
	sessionDBMediumMainCooldown  = 1500 * time.Millisecond
	sessionDBLargeMainCooldown   = 3 * time.Second
	sessionDBLiveMediumWALBounce = 100 * time.Millisecond
	sessionDBLiveLargeWALBounce  = 180 * time.Millisecond
)

type sessionDBLiveStepCacheEntry struct {
	sig       int64
	checkedAt time.Time
	liveStep  *SessionDBLiveStep
	bgTasks   []SessionDBBackgroundTask
}

type sessionDBHUDCacheEntry struct {
	sig         int64
	checkedAt   time.Time
	lastGenIdx  int64
	lastStepIdx int64
	detail      SessionDBHUDDetail
	ttftSum     int64
	ttftCount   int
	durSum      int64
	durCount    int
}

type sessionDBHUDFlight struct {
	done   chan struct{}
	detail SessionDBHUDDetail
	ok     bool
}

type sessionDBLiveFlight struct {
	done  chan struct{}
	entry sessionDBLiveStepCacheEntry
}

func (e *sessionDBHUDCacheEntry) liveView() sessionDBLiveStepCacheEntry {
	return sessionDBLiveStepCacheEntry{sig: e.sig, checkedAt: e.checkedAt, liveStep: e.detail.LiveStep, bgTasks: e.detail.BackgroundTasks}
}

func sessionDBWALCooldown(walSize int64) time.Duration {
	switch {
	case walSize >= sessionDBLargeWALBytes:
		return sessionDBLargeWALCooldown
	case walSize >= sessionDBMediumWALBytes:
		return sessionDBMediumWALCooldown
	default:
		return 0
	}
}

func sessionDBMainCooldown(dbSize int64) time.Duration {
	switch {
	case dbSize >= sessionDBLargeMainBytes:
		return sessionDBLargeMainCooldown
	case dbSize >= sessionDBMediumMainBytes:
		return sessionDBMediumMainCooldown
	default:
		return 0
	}
}

func sessionDBCooldown(dbSize, walSize int64) time.Duration {
	return max(sessionDBWALCooldown(walSize), sessionDBMainCooldown(dbSize))
}

// 轻量尾部步骤查询只按主键倒序读取最近 32 行，不受主库体积的全量统计冷却限制，
// 仅在超大 WAL 连续写入时做百毫秒级短防抖。
func sessionDBLiveCooldown(walSize int64) time.Duration {
	switch {
	case walSize >= sessionDBLargeWALBytes:
		return sessionDBLiveLargeWALBounce
	case walSize >= sessionDBMediumWALBytes:
		return sessionDBLiveMediumWALBounce
	default:
		return 0
	}
}

func (r *Reader) isWithinSessionDBLiveCooldownLocked(dbFile string, walSize int64, now time.Time) bool {
	cooldown := sessionDBLiveCooldown(walSize)
	if cooldown <= 0 {
		return false
	}
	lastOpen, ok := r.sessionDBLiveLastOpenAt[dbFile]
	return ok && now.Sub(lastOpen) < cooldown
}

func (r *Reader) lookupSessionDBHUDTokenStats(dbFile string, sig int64) (SessionDBTokenStats, bool) {
	r.sessionDBHUDMu.Lock()
	entry, hit := r.sessionDBHUDCache[dbFile]
	r.sessionDBHUDMu.Unlock()
	if !hit || entry.sig != sig || (len(entry.detail.Rows) == 0 && entry.detail.TotalTokens == 0 && entry.detail.LastModelID == "") {
		return SessionDBTokenStats{}, false
	}
	return SessionDBTokenStats{
		TotalTokens:   entry.detail.TotalTokens,
		ContextTokens: entry.detail.LastContextTokens,
		LastModelID:   entry.detail.LastModelID,
	}, true
}

func (r *Reader) storeSessionDBLiveStepCacheLocked(dbFile string, entry sessionDBLiveStepCacheEntry) {
	if _, exists := r.sessionDBLiveLastOpenAt[dbFile]; !exists {
		evictCacheFraction(r.sessionDBLiveLastOpenAt, maxSessionDBLiveStepCacheSize)
	}
	r.sessionDBLiveLastOpenAt[dbFile] = entry.checkedAt
	if _, exists := r.sessionDBLiveStepCache[dbFile]; !exists {
		evictCacheFraction(r.sessionDBLiveStepCache, maxSessionDBLiveStepCacheSize)
	}
	r.sessionDBLiveStepCache[dbFile] = entry
}

func (r *Reader) storeSessionDBHUDCache(dbFile string, entry sessionDBHUDCacheEntry, openAt time.Time) {
	r.sessionDBHUDMu.Lock()
	defer r.sessionDBHUDMu.Unlock()
	entry.checkedAt = openAt
	if _, exists := r.sessionDBLastOpenAt[dbFile]; !exists {
		evictCacheFraction(r.sessionDBLastOpenAt, maxSessionDBHUDCacheSize)
	}
	r.sessionDBLastOpenAt[dbFile] = openAt
	if _, exists := r.sessionDBHUDCache[dbFile]; !exists && len(r.sessionDBHUDCache) >= maxSessionDBHUDCacheSize {
		for k := range r.sessionDBHUDCache {
			delete(r.sessionDBHUDCache, k)
			break
		}
	}
	r.sessionDBHUDCache[dbFile] = entry
	r.storeSessionDBLiveStepCacheLocked(dbFile, entry.liveView())
}

func hasSessionDBHUDContent(detail SessionDBHUDDetail) bool {
	return len(detail.Rows) > 0 || detail.StepCount > 0 || detail.LiveStep != nil || len(detail.BackgroundTasks) > 0
}
