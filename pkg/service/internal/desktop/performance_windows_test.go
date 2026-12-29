package desktop

import (
	"testing"
	"time"
)

func TestWindowsPerformanceSnapshot(t *testing.T) {
	CurrentRuntimePerformanceSnapshot()
	time.Sleep(150 * time.Millisecond)
	s := CurrentRuntimePerformanceSnapshot()
	if s.ProcessCPUPercent == nil || s.NormalizedCPUPercent == nil || s.SystemCPUPercent == nil ||
		s.PhysicalRSSBytes == nil || *s.PhysicalRSSBytes <= 0 || *s.SystemCPUPercent < 0 || *s.SystemCPUPercent > 100 {
		t.Fatalf("invalid Windows performance snapshot: %+v", s)
	}
}
