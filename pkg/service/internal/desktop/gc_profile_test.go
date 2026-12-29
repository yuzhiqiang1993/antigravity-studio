package desktop

import (
	"runtime/debug"
	"testing"
)

func TestGCProfilesAvoidLightweightThrashing(t *testing.T) {
	prevLimit := debug.SetMemoryLimit(-1)
	prevGC := debug.SetGCPercent(-1)
	debug.SetGCPercent(prevGC)
	t.Cleanup(func() {
		debug.SetMemoryLimit(prevLimit)
		debug.SetGCPercent(prevGC)
	})

	ApplyLightweightGCProfile()
	lightLimit := debug.SetMemoryLimit(-1)
	lightGC := debug.SetGCPercent(-1)
	debug.SetGCPercent(lightGC)
	if lightLimit != MemoryLimitLightweight || lightLimit < 96<<20 || lightLimit >= MemoryLimitNormal {
		t.Fatalf("unexpected lightweight memory limit: %d", lightLimit)
	}
	if lightGC != GCPercentLightweight || lightGC < 50 {
		t.Fatalf("unexpected lightweight GOGC: %d", lightGC)
	}

	ApplyGCProfile(true)
	bgLimit := debug.SetMemoryLimit(-1)
	bgGC := debug.SetGCPercent(-1)
	debug.SetGCPercent(bgGC)
	if bgLimit != MemoryLimitNormal || bgGC != GCPercentBackground || bgGC < 40 {
		t.Fatalf("unexpected background profile: limit=%d gogc=%d", bgLimit, bgGC)
	}

	ApplyGCProfile(false)
	fgLimit := debug.SetMemoryLimit(-1)
	fgGC := debug.SetGCPercent(-1)
	debug.SetGCPercent(fgGC)
	if fgLimit != MemoryLimitNormal || fgGC != GCPercentForeground {
		t.Fatalf("unexpected foreground profile: limit=%d gogc=%d", fgLimit, fgGC)
	}
}
