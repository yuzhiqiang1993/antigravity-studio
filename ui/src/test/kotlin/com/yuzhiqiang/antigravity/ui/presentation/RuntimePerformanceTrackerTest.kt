package com.yuzhiqiang.antigravity.ui.presentation

import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

class RuntimePerformanceTrackerTest {

    @Test
    fun testCurrentSnapshotContainsValidMetrics() {
        val snapshot = RuntimePerformanceTracker.currentSnapshot()

        assertNotNull(snapshot)
        assertTrue("Available processors should be at least 1", snapshot.availableProcessors >= 1)
        assertTrue("JVM Heap used bytes should be non-negative", snapshot.jvmHeapUsedBytes >= 0L)
        assertTrue("JVM Heap max bytes should be non-negative", snapshot.jvmHeapMaxBytes >= 0L)
        assertTrue("JVM NonHeap committed bytes should be non-negative", snapshot.jvmNonHeapCommittedBytes >= 0L)
        assertTrue("Physical memory RSS in MB should be non-negative", snapshot.displayRssMb >= 0L)
        assertTrue("Normalized CPU should be in [0.0, 100.0]", snapshot.processNormalizedCpuPercent in 0.0..100.0)
        assertTrue("Formatted normalized CPU should not be blank", snapshot.formattedNormalizedCpu.isNotBlank())
    }

    @Test
    fun testTrimMemoryExecutesSafely() {
        val (snapshot, freedMb) = RuntimePerformanceTracker.trimMemory()

        assertNotNull(snapshot)
        assertTrue("Freed MB should be >= 0", freedMb >= 0L)
        assertTrue("Snapshot after trim should remain valid", snapshot.jvmHeapUsedBytes >= 0L)
    }
}
