package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.host.HostProcessOperations
import com.yuzhiqiang.antigravity.host.model.ClientConfigurationState
import com.yuzhiqiang.antigravity.host.model.ClientIntegrationState
import com.yuzhiqiang.antigravity.host.model.HostDetailedStatus
import com.yuzhiqiang.antigravity.host.model.HostType
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.cancel
import javax.swing.SwingUtilities
import java.nio.file.Files
import kotlin.test.*

class HostLifecycleManagerTest {

    private fun withManager(
        test: suspend (
            manager: HostLifecycleManager,
            operatingKeys: MutableStateFlow<Set<String>>,
            refreshedPorts: MutableList<Int>
        ) -> Unit
    ) = runBlocking {
        val root = Files.createTempDirectory("host-lifecycle-mgr-test-").toFile()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
        val configStore = ConfigStore(root)
        val proxyServer = LocalProxyServer(configStore)
        val operations = HostProcessOperations(configStore)
        val operatingKeys = MutableStateFlow<Set<String>>(emptySet())
        val refreshedPorts = mutableListOf<Int>()

        val manager = HostLifecycleManager(
            scope = scope,
            configStore = configStore,
            proxyServer = proxyServer,
            operations = operations,
            operatingHostKeys = operatingKeys,
            refreshCallback = { refreshedPorts.add(it) }
        )

        try {
            test(manager, operatingKeys, refreshedPorts)
        } finally {
            scope.cancel()
            root.deleteRecursively()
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
            true
        }.join()

        assertTrue(executed)
        assertEquals(listOf(8321), refreshedPorts)
        assertFalse("cli" in operatingKeys.value)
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
    }
}
