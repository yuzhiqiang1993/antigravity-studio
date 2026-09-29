package com.yuzhiqiang.antigravity.core.startup

import kotlinx.coroutines.runBlocking
import java.util.concurrent.atomic.AtomicBoolean
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AppStartupDAGTest {

    @Test
    fun testEmptyDAGRunsSmoothly() = runBlocking {
        val dag = AppStartupDAG.builder().build()
        val report = dag.execute(this)
        assertEquals(0, report.executedTasks.size)
        assertEquals(0, report.failedTasks.size)
    }

    @Test
    fun testDiamondDependencyExecutionOrder() = runBlocking {
        val executionOrder = mutableListOf<String>()
        val mutex = kotlinx.coroutines.sync.Mutex()

        val dag = AppStartupDAG.builder()
            .addTask("A", StartupPhase.CORE_UI) {
                mutex.lock()
                executionOrder.add("A")
                mutex.unlock()
            }
            .addTask("B", StartupPhase.CORE_UI, dependencies = setOf("A")) {
                mutex.lock()
                executionOrder.add("B")
                mutex.unlock()
            }
            .addTask("C", StartupPhase.CORE_UI, dependencies = setOf("A")) {
                mutex.lock()
                executionOrder.add("C")
                mutex.unlock()
            }
            .addTask("D", StartupPhase.CORE_UI, dependencies = setOf("B", "C")) {
                mutex.lock()
                executionOrder.add("D")
                mutex.unlock()
            }
            .build()

        val report = dag.execute(this)
        assertEquals(4, report.executedTasks.size)
        assertEquals("A", executionOrder.first())
        assertEquals("D", executionOrder.last())
        assertTrue(executionOrder.indexOf("B") > executionOrder.indexOf("A"))
        assertTrue(executionOrder.indexOf("C") > executionOrder.indexOf("A"))
        assertTrue(executionOrder.indexOf("D") > executionOrder.indexOf("B"))
        assertTrue(executionOrder.indexOf("D") > executionOrder.indexOf("C"))
    }

    @Test
    fun testCycleDetectionThrowsCircularStartupDependencyException() {
        assertFailsWith<CircularStartupDependencyException> {
            AppStartupDAG.builder()
                .addTask("A", dependencies = setOf("B")) {}
                .addTask("B", dependencies = setOf("C")) {}
                .addTask("C", dependencies = setOf("A")) {}
                .build()
        }
    }

    @Test
    fun testSelfDependencyCycleDetection() {
        assertFailsWith<CircularStartupDependencyException> {
            AppStartupDAG.builder()
                .addTask("A", dependencies = setOf("A")) {}
                .build()
        }
    }

    @Test
    fun testNonCriticalTaskFailureDoesNotBlockDownstream() = runBlocking {
        val downstreamRan = AtomicBoolean(false)

        val dag = AppStartupDAG.builder()
            .addTask("FlakyNonCritical", isCritical = false) {
                throw RuntimeException("Network timeout simulation")
            }
            .addTask("Downstream", dependencies = setOf("FlakyNonCritical")) {
                downstreamRan.set(true)
            }
            .build()

        val report = dag.execute(this)
        assertEquals(1, report.failedTasks.size)
        assertTrue(report.failedTasks.containsKey("FlakyNonCritical"))
        assertTrue(downstreamRan.get())
        assertEquals(1, report.executedTasks.size)
    }

    @Test
    fun testPhaseFilteringExecution() = runBlocking {
        val coreExecuted = AtomicBoolean(false)
        val asyncExecuted = AtomicBoolean(false)

        val dag = AppStartupDAG.builder()
            .addTask("Core", phase = StartupPhase.CORE_UI) {
                coreExecuted.set(true)
            }
            .addTask("Async", phase = StartupPhase.ASYNC_WARMUP) {
                asyncExecuted.set(true)
            }
            .build()

        dag.execute(this, targetPhases = setOf(StartupPhase.CORE_UI))
        assertTrue(coreExecuted.get())
        assertFalse(asyncExecuted.get())
    }
}
