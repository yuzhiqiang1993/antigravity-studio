package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.doctor.engine.DoctorEngine
import com.yuzhiqiang.antigravity.doctor.model.DoctorFixAction
import com.yuzhiqiang.antigravity.doctor.model.DoctorReport
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import java.nio.file.Files
import kotlin.test.*

class DoctorDelegateTest {

    @Test
    fun testOpenAddProviderFixActionClosesDialogAndOpensPage() = runBlocking {
        val root = Files.createTempDirectory("doctor-delegate-test-").toFile()
        try {
            val configStore = ConfigStore(customRootDir = root.resolve("config"))
            val proxyServer = LocalProxyServer(configStore)
            val doctorEngine = DoctorEngine(configStore, proxyServer)

            val isRunningFlow = MutableStateFlow(false)
            val reportFlow = MutableStateFlow<DoctorReport?>(null)
            val dialogFlow = MutableStateFlow(true)
            var openAddProviderCalled = false
            var refreshHostStatusCalled = false

            val delegate = DoctorDelegate(
                scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined),
                doctorEngine = doctorEngine,
                isDoctorRunningFlow = isRunningFlow,
                doctorReportFlow = reportFlow,
                showDoctorDialogFlow = dialogFlow,
                onOpenAddProvider = { openAddProviderCalled = true },
                onOpenNetworkSettings = {},
                onRefreshHostStatus = { refreshHostStatusCalled = true }
            )

            delegate.runDoctorAutoFix(DoctorFixAction.OpenAddProvider)

            assertTrue(openAddProviderCalled, "Should invoke onOpenAddProvider callback")
            assertFalse(dialogFlow.value, "Doctor dialog should be closed")
            assertFalse(isRunningFlow.value, "isRunning should remain false")
            assertFalse(refreshHostStatusCalled, "Should not refresh host status for navigation fix")
        } finally {
            root.deleteRecursively()
        }
    }

    @Test
    fun testOpenNetworkSettingsFixActionClosesDialogAndOpensPage() = runBlocking {
        val root = Files.createTempDirectory("doctor-delegate-test-").toFile()
        try {
            val configStore = ConfigStore(customRootDir = root.resolve("config"))
            val proxyServer = LocalProxyServer(configStore)
            val doctorEngine = DoctorEngine(configStore, proxyServer)

            val isRunningFlow = MutableStateFlow(false)
            val reportFlow = MutableStateFlow<DoctorReport?>(null)
            val dialogFlow = MutableStateFlow(true)
            var openNetworkSettingsCalled = false

            val delegate = DoctorDelegate(
                scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined),
                doctorEngine = doctorEngine,
                isDoctorRunningFlow = isRunningFlow,
                doctorReportFlow = reportFlow,
                showDoctorDialogFlow = dialogFlow,
                onOpenAddProvider = {},
                onOpenNetworkSettings = { openNetworkSettingsCalled = true },
                onRefreshHostStatus = {}
            )

            delegate.runDoctorAutoFix(DoctorFixAction.OpenNetworkSettings)

            assertTrue(openNetworkSettingsCalled, "Should invoke onOpenNetworkSettings callback")
            assertFalse(dialogFlow.value, "Doctor dialog should be closed")
            assertFalse(isRunningFlow.value, "isRunning should remain false")
        } finally {
            root.deleteRecursively()
        }
    }

    @Test
    fun testRunDoctorAutoFixResetsRunningStateEvenOnEngineFailure(): Unit = runBlocking {
        val root = Files.createTempDirectory("doctor-delegate-test-").toFile()
        try {
            val configStore = ConfigStore(customRootDir = root.resolve("config"))
            val proxyServer = LocalProxyServer(configStore)
            val doctorEngine = DoctorEngine(configStore, proxyServer)

            val isRunningFlow = MutableStateFlow(false)
            val reportFlow = MutableStateFlow<DoctorReport?>(null)
            val dialogFlow = MutableStateFlow(true)
            var refreshHostStatusCalled = false

            val delegate = DoctorDelegate(
                scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined),
                doctorEngine = doctorEngine,
                isDoctorRunningFlow = isRunningFlow,
                doctorReportFlow = reportFlow,
                showDoctorDialogFlow = dialogFlow,
                onOpenAddProvider = {},
                onOpenNetworkSettings = {},
                onRefreshHostStatus = { refreshHostStatusCalled = true }
            )

            // 执行网络重测修复动作
            delegate.runDoctorAutoFix(DoctorFixAction.RetestNetwork)

            // 无论执行成败，运行状态必须在 finally 中彻底复位，杜绝假死
            assertFalse(isRunningFlow.value, "isDoctorRunningFlow must be reset to false after autoFix finishes")
            assertTrue(refreshHostStatusCalled, "Should refresh host status")
            assertNotNull(UiEventBus.notice.value, "Notice must be shown to the user")
            assertNotNull(reportFlow.value, "Doctor report must be re-diagnosed and updated")
            UiEventBus.dismissNotice()
        } finally {
            root.deleteRecursively()
        }
    }
}
