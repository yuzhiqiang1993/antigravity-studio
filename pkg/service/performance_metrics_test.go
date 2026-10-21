package service

import "testing"

func TestCurrentRuntimePerformanceSnapshotContainsValidMetrics(t *testing.T) {
	snapshot := currentRuntimePerformanceSnapshot()

	if snapshot.AvailableProcessors < 1 {
		t.Fatalf("available processors = %d, want >= 1", snapshot.AvailableProcessors)
	}
	if snapshot.ProcessCPUPercent < 0 || snapshot.SystemCPUPercent < 0 {
		t.Fatalf("CPU percentages must be non-negative: process=%f system=%f", snapshot.ProcessCPUPercent, snapshot.SystemCPUPercent)
	}
	if snapshot.NormalizedCPUPercent < 0 || snapshot.NormalizedCPUPercent > 100 {
		t.Fatalf("normalized CPU = %f, want [0, 100]", snapshot.NormalizedCPUPercent)
	}
	if snapshot.PhysicalRSSBytes < 0 {
		t.Fatalf("physical RSS = %d, want >= 0", snapshot.PhysicalRSSBytes)
	}
	if snapshot.HeapAllocBytes < 0 || snapshot.HeapSysBytes < 0 || snapshot.SysBytes < 0 {
		t.Fatalf("runtime memory must be non-negative: alloc=%d heapSys=%d sys=%d", snapshot.HeapAllocBytes, snapshot.HeapSysBytes, snapshot.SysBytes)
	}
	if snapshot.NumGoroutine < 1 {
		t.Fatalf("goroutines = %d, want >= 1", snapshot.NumGoroutine)
	}
}

func TestTriggerGCReturnsReusableRuntimeSnapshot(t *testing.T) {
	svc := &StudioService{}
	stats := svc.TriggerGC()
	if stats.FreedAllocBytes > stats.BeforeAllocBytes {
		t.Fatalf("freed bytes = %d exceeds before alloc = %d", stats.FreedAllocBytes, stats.BeforeAllocBytes)
	}

	snapshot := svc.GetRuntimePerformanceSnapshot()
	if snapshot.HeapAllocBytes < 0 || snapshot.NumGC == 0 {
		t.Fatalf("snapshot after GC is invalid: heapAlloc=%d numGC=%d", snapshot.HeapAllocBytes, snapshot.NumGC)
	}
}
