package session

import (
	"sync"
	"time"
)

const (
	maxSessionDBHUDCacheSize   = 128
	sessionDBMediumWALBytes    = 4 << 20  // 4 MiB
	sessionDBLargeWALBytes     = 16 << 20 // 16 MiB
	sessionDBMediumWALCooldown = 2 * time.Second
	sessionDBLargeWALCooldown  = 4 * time.Second
)

type sessionDBLiveStepCacheEntry struct {
	sig       int64
	checkedAt time.Time
	liveStep  *SessionDBLiveStep
	bgTasks   []SessionDBBackgroundTask
}

type sessionDBHUDCacheEntry struct {
	sig        int64
	checkedAt  time.Time
	lastGenIdx int64
	detail     SessionDBHUDDetail
	ttftSum    int64
	ttftCount  int
	durSum     int64
	durCount   int
	tpsSum     float64
	tpsCount   int
}

type sessionDBHUDFlight struct {
	done   chan struct{}
	detail SessionDBHUDDetail
	ok     bool
}

type sessionDBLiveFlight struct {
	done     chan struct{}
	liveStep *SessionDBLiveStep
	bgTasks  []SessionDBBackgroundTask
	ok       bool
}

var (
	sessionDBHUDMu         sync.Mutex
	sessionDBHUDCache      = make(map[string]sessionDBHUDCacheEntry)
	sessionDBLiveStepCache = make(map[string]sessionDBLiveStepCacheEntry)
	sessionDBLastOpenAt    = make(map[string]time.Time)
	sessionDBHUDFlights    = make(map[string]*sessionDBHUDFlight)
	sessionDBLiveFlights   = make(map[string]*sessionDBLiveFlight)
	sessionDBNowFunc       = time.Now
)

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

func isWithinSessionDBWALCooldownLocked(dbFile string, walSize int64, now time.Time) bool {
	cooldown := sessionDBWALCooldown(walSize)
	if cooldown <= 0 {
		return false
	}
	lastOpen, ok := sessionDBLastOpenAt[dbFile]
	return ok && now.Sub(lastOpen) < cooldown
}

func recordSessionDBOpenLocked(dbFile string, now time.Time) {
	if _, exists := sessionDBLastOpenAt[dbFile]; !exists {
		evictCacheFraction(sessionDBLastOpenAt, maxSessionDBLiveStepCacheSize)
	}
	sessionDBLastOpenAt[dbFile] = now
}

func storeSessionDBLiveStepCacheLocked(dbFile string, sig int64, checkedAt time.Time, liveStep *SessionDBLiveStep, bgTasks []SessionDBBackgroundTask) {
	if _, exists := sessionDBLiveStepCache[dbFile]; !exists {
		evictCacheFraction(sessionDBLiveStepCache, maxSessionDBLiveStepCacheSize)
	}
	sessionDBLiveStepCache[dbFile] = sessionDBLiveStepCacheEntry{
		sig:       sig,
		checkedAt: checkedAt,
		liveStep:  cloneSessionDBLiveStep(liveStep),
		bgTasks:   cloneSessionDBBackgroundTasks(bgTasks),
	}
}

func storeSessionDBHUDCache(dbFile string, entry sessionDBHUDCacheEntry, openAt time.Time, hasSig bool) {
	sessionDBHUDMu.Lock()
	defer sessionDBHUDMu.Unlock()
	recordSessionDBOpenLocked(dbFile, openAt)
	if !hasSig {
		return
	}
	entry.checkedAt = openAt
	if _, exists := sessionDBHUDCache[dbFile]; !exists && len(sessionDBHUDCache) >= maxSessionDBHUDCacheSize {
		for k := range sessionDBHUDCache {
			delete(sessionDBHUDCache, k)
			break
		}
	}
	sessionDBHUDCache[dbFile] = entry
	storeSessionDBLiveStepCacheLocked(dbFile, entry.sig, openAt, entry.detail.LiveStep, entry.detail.BackgroundTasks)
}

func storeSessionDBLiveStepCache(dbFile string, sig int64, openAt time.Time, hasSig bool, liveStep *SessionDBLiveStep, bgTasks []SessionDBBackgroundTask) {
	sessionDBHUDMu.Lock()
	defer sessionDBHUDMu.Unlock()
	recordSessionDBOpenLocked(dbFile, openAt)
	if !hasSig {
		return
	}
	storeSessionDBLiveStepCacheLocked(dbFile, sig, openAt, liveStep, bgTasks)
}

func hasSessionDBHUDContent(detail SessionDBHUDDetail) bool {
	return len(detail.Rows) > 0 || detail.StepCount > 0 || detail.LiveStep != nil || len(detail.BackgroundTasks) > 0
}
