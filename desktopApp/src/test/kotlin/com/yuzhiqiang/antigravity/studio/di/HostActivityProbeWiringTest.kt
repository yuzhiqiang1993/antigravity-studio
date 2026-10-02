package com.yuzhiqiang.antigravity.studio.di

import com.yuzhiqiang.antigravity.contracts.port.PortProcessProbe
import com.yuzhiqiang.antigravity.contracts.port.SessionActivityProbe
import com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle
import com.yuzhiqiang.antigravity.host.process.DefaultPortProcessProbe
import com.yuzhiqiang.antigravity.host.session.source.DefaultSessionActivityProbe
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector
import com.yuzhiqiang.antigravity.proxy.activity.PortHostTracker
import org.koin.dsl.koinApplication
import kotlin.test.*

class HostActivityProbeWiringTest {
    @Test
    fun productionHostModuleAttachesProbeWithoutAnyConsumerResolution() {
        val previous = ActivityRecorder.sessionActivityProbe
        val previousParent = ActivityRecorder.parentSessionQuery
        val previousProcessProbe = PortHostTracker.processProbe
        val previousVsCodeChecker = ClientSourceDetector.vsCodeSessionChecker
        AppLifecycle.resetForTesting()
        ActivityRecorder.sessionActivityProbe = SessionActivityProbe.NO_OP
        PortHostTracker.processProbe = PortProcessProbe.NO_OP
        val app = koinApplication { modules(hostModule) }
        try {
            app.createEagerInstances()
            assertIs<DefaultPortProcessProbe>(PortHostTracker.processProbe)
            assertSame(PortHostTracker.processProbe, app.koin.get<PortProcessProbe>())
            val attached = ActivityRecorder.sessionActivityProbe
            assertIs<DefaultSessionActivityProbe>(attached)
            assertSame(attached, app.koin.get<SessionActivityProbe>())
            assertTrue(attached.isAvailable)
            AppLifecycle.shutdown()
            assertFailsWith<IllegalStateException> { attached.watchSession("s", 0) {} }
            assertTrue(ActivityRecorder.activeSessionIds.value.isEmpty())
        } finally {
            app.close()
            AppLifecycle.resetForTesting()
            ActivityRecorder.sessionActivityProbe = previous
            ActivityRecorder.parentSessionQuery = previousParent
            PortHostTracker.processProbe = previousProcessProbe
            ClientSourceDetector.vsCodeSessionChecker = previousVsCodeChecker
        }
    }

    @Test
    fun repeatedHostModuleCreationReplacesGlobalProcessProbeBeforeConsumersResolve() {
        val previousActivityProbe = ActivityRecorder.sessionActivityProbe
        val previousParent = ActivityRecorder.parentSessionQuery
        val previousProcessProbe = PortHostTracker.processProbe
        val previousVsCodeChecker = ClientSourceDetector.vsCodeSessionChecker
        var lastAttached: PortProcessProbe = PortProcessProbe.NO_OP
        PortHostTracker.processProbe = lastAttached
        try {
            repeat(2) {
                AppLifecycle.resetForTesting()
                val app = koinApplication { modules(hostModule) }
                try {
                    app.createEagerInstances()
                    val attached = PortHostTracker.processProbe
                    assertIs<DefaultPortProcessProbe>(attached)
                    assertNotSame(lastAttached, attached)
                    assertSame(attached, app.koin.get<PortProcessProbe>())
                    lastAttached = attached
                } finally {
                    AppLifecycle.shutdown()
                    app.close()
                }
            }
        } finally {
            AppLifecycle.resetForTesting()
            ActivityRecorder.sessionActivityProbe = previousActivityProbe
            ActivityRecorder.parentSessionQuery = previousParent
            PortHostTracker.processProbe = previousProcessProbe
            ClientSourceDetector.vsCodeSessionChecker = previousVsCodeChecker
        }
    }

}
