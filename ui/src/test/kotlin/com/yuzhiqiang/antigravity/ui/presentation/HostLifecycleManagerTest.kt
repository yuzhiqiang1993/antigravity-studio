package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.host.ClientConfigurationState
import com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState
import com.yuzhiqiang.antigravity.domain.model.host.HostDetailedStatus
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.host.HostProcessResult
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import javax.swing.SwingUtilities
import kotlin.test.*

class HostLifecycleManagerTest {

    private fun withManager(
        isProxyRunning: MutableStateFlow<Boolean> = MutableStateFlow(false),
        test: suspend (
            manager: HostLifecycleManager,
            operatingKeys: MutableStateFlow<Set<String>>,
            refreshedPorts: MutableList<Int>
        ) -> Unit
    ) = runBlocking {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
        val operatingKeys = MutableStateFlow<Set<String>>(emptySet())
        val refreshedPorts = mutableListOf<Int>()

        val manager = HostLifecycleManager(
            scope = scope,
            isProxyRunning = isProxyRunning,
            operatingHostKeys = operatingKeys,
            refreshCallback = { refreshedPorts.add(it) }
        )

        UiEventBus.dismissNotice()
        UiEventBus.dismissConfirmDialog()
        try {
            withTimeout(5.seconds) { test(manager, operatingKeys, refreshedPorts) }
        } finally {
            scope.coroutineContext[Job]!!.cancelAndJoin()
            UiEventBus.dismissNotice()
            UiEventBus.dismissConfirmDialog()
        }
    }

    @Test
    fun launchHostAction_addsKeyDuringExecutionAndRefreshesPort() = withManager { manager, operatingKeys, refreshedPorts ->
        var actionExecuted = false
        var capturedOperatingKeys: Set<String>? = null

        manager.launchHostAction("ide", actualPort = 8321) {
            assertFalse(SwingUtilities.isEventDispatchThread(), "Blocking host operations must leave the EDT")
            capturedOperatingKeys = operatingKeys.value
            actionExecuted = true
        }.join()

        assertTrue(actionExecuted)
        assertEquals(setOf("ide"), capturedOperatingKeys)
        // In finally block, operating key must be removed
        assertFalse("ide" in operatingKeys.value)
        assertEquals(listOf(8321), refreshedPorts)
    }

    @Test
    fun executeProcessAction_runsActionAndRefreshes() = withManager { manager, operatingKeys, refreshedPorts ->
        var executed = false
        manager.executeProcessAction(
            hostKey = "cli",
            hostTitle = "Antigravity CLI",
            actualPort = 8321,
            actionType = HostLifecycleManager.ProcessActionType.RESTART
        ) {
            executed = true
            HostProcessResult(true)
        }.join()

        assertTrue(executed)
        assertEquals(listOf(8321), refreshedPorts)
        assertFalse("cli" in operatingKeys.value)
    }

    @Test
    fun processResultPreservesProxyRequirementAndFailureDetails() = withManager { manager, _, _ ->
        manager.executeProcessAction("app", "App", 8321, HostLifecycleManager.ProcessActionType.LAUNCH) {
            HostProcessResult(false, requiresProxy = true)
        }.join()
        assertEquals(com.yuzhiqiang.antigravity.i18n.I18nManager.strings.hostLaunchProxyNotRunning("App"), UiEventBus.notice.value?.message)
        assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
        manager.executeProcessAction("app", "App", 8321, HostLifecycleManager.ProcessActionType.RESTART) {
            HostProcessResult(false, error = "ownership conflict")
        }.join()
        assertEquals("ownership conflict", UiEventBus.notice.value?.message)
        assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
    }

    @Test
    fun requestToggleHost_whenNotInstalled_doesNotOpenConfirmDialog() = withManager { manager, _, _ ->
        val notInstalledStatus = HostDetailedStatus(
            type = HostType.APP,
            isInstalled = false,
            isRunning = false,
            integrationState = ClientIntegrationState.UNAVAILABLE,
            configurationState = ClientConfigurationState.UNAVAILABLE
        )

        var enableCalled = false
        manager.requestToggleHost(
            hostKey = "app",
            hostTitle = "Antigravity App",
            status = notInstalledStatus,
            actualPort = 8321,
            updateConfirmTitle = "Update",
            updateConfirmMessage = { _, _ -> "Update msg" },
            enableConfirmTitle = "Enable",
            enableConfirmMessageRunning = "Enable running",
            enableConfirmMessageStopped = "Enable stopped",
            disableConfirmTitle = "Disable",
            disableConfirmMessageRunning = "Disable running",
            disableConfirmMessageStopped = "Disable stopped",
            onEnable = { _, _ -> enableCalled = true },
            onDisable = {}
        )

        assertFalse(enableCalled)
        assertNull(UiEventBus.confirmDialog.value)
    }

    @Test
    fun duplicateHostActionDoesNotExecuteOrReleaseTheCurrentOperation() = withManager { manager, keys, ports ->
        val entered = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        val first = manager.launchHostAction("ide", 8321) { entered.complete(Unit); release.await() }
        entered.await()
        manager.launchHostAction("ide", 9000) { fail("Duplicate operation executed") }.join()
        assertEquals(setOf("ide"), keys.value)
        assertTrue(ports.isEmpty())
        release.complete(Unit)
        first.join()
        assertTrue(keys.value.isEmpty())
        assertEquals(listOf(8321), ports)
    }

    @Test
    fun cancellingOneHostPreservesTheOtherHostsBusyState() = withManager { manager, keys, ports ->
        val ideEntered = CompletableDeferred<Unit>()
        val appEntered = CompletableDeferred<Unit>()
        val appRelease = CompletableDeferred<Unit>()
        val ide = manager.launchHostAction("ide", 8321) { ideEntered.complete(Unit); awaitCancellation() }
        val app = manager.launchHostAction("app", 9000) { appEntered.complete(Unit); appRelease.await() }
        ideEntered.await()
        appEntered.await()
        assertEquals(setOf("ide", "app"), keys.value)
        ide.cancelAndJoin()
        assertEquals(setOf("app"), keys.value)
        assertTrue(ports.isEmpty())
        appRelease.complete(Unit)
        app.join()
        assertEquals(listOf(9000), ports)
        assertTrue(keys.value.isEmpty())
    }

    @Test
    fun cancelledProcessActionDoesNotPublishItsLateResult() = withManager { manager, keys, ports ->
        val entered = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        val action = manager.executeProcessAction("ide", "IDE", 8321, HostLifecycleManager.ProcessActionType.LAUNCH) {
            withContext(NonCancellable) { entered.complete(Unit); release.await() }
            HostProcessResult(true)
        }
        entered.await()
        action.cancel()
        release.complete(Unit)
        action.join()
        assertNull(UiEventBus.notice.value)
        assertTrue(ports.isEmpty())
        assertTrue(keys.value.isEmpty())
    }

    @Test
    fun failedActionReleasesHostForRetryWithoutRefreshing() = withManager { manager, keys, ports ->
        manager.launchHostAction("ide", 8321) { error("failed") }.join()
        assertTrue(keys.value.isEmpty())
        assertTrue(ports.isEmpty())
        manager.launchHostAction("ide", 9000) {}.join()
        assertEquals(listOf(9000), ports)
    }

    @Test
    fun toggleReadsCurrentProxyStateAndWaitsForConfirmation() {
        val running = MutableStateFlow(false)
        withManager(running) { manager, _, _ ->
            var enables = 0
            fun request() = manager.requestToggleHost(
                hostKey = "app", hostTitle = "App",
                status = HostDetailedStatus(HostType.APP, isInstalled = true, isRunning = false,
                    integrationState = ClientIntegrationState.UNAVAILABLE,
                    configurationState = ClientConfigurationState.UNAVAILABLE),
                actualPort = 8321, updateConfirmTitle = "Update", updateConfirmMessage = { _, _ -> "Update" },
                enableConfirmTitle = "Enable", enableConfirmMessageRunning = "Running", enableConfirmMessageStopped = "Stopped",
                disableConfirmTitle = "Disable", disableConfirmMessageRunning = "Running", disableConfirmMessageStopped = "Stopped",
                onEnable = { _, _ -> enables++ }, onDisable = { fail("Unexpected disable") }
            )
            request()
            assertNull(UiEventBus.confirmDialog.value)
            assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
            running.value = true
            request()
            assertEquals(0, enables)
            val confirmation = assertNotNull(UiEventBus.confirmDialog.value)
            assertEquals("Stopped", confirmation.message)
            confirmation.onConfirm()
            assertEquals(1, enables)
        }
    }
}
