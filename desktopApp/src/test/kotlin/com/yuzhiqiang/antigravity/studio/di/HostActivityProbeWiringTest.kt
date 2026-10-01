package com.yuzhiqiang.antigravity.studio.di

import com.yuzhiqiang.antigravity.contracts.port.SessionActivityProbe
import com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle
import com.yuzhiqiang.antigravity.host.session.source.DefaultSessionActivityProbe
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import org.koin.dsl.koinApplication
import kotlin.test.*

class HostActivityProbeWiringTest {
    @Test
    fun productionHostModuleAttachesProbeWithoutAnyConsumerResolution() {
        val previous = ActivityRecorder.sessionActivityProbe
        val previousParent = ActivityRecorder.parentSessionQuery
        AppLifecycle.resetForTesting()
        ActivityRecorder.sessionActivityProbe = SessionActivityProbe.NO_OP
        val app = koinApplication { modules(hostModule) }
        try {
            app.createEagerInstances()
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
        }
    }
}
