package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.data.usage.UsageRepository
import com.yuzhiqiang.antigravity.doctor.engine.DoctorEngine
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.services.quota.QuotaFetchService
import com.yuzhiqiang.antigravity.session.data.repository.SessionRepositoryImpl
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.runBlocking
import java.nio.file.Files
import kotlin.test.*

class AppShellViewModelTest {

    private suspend fun withViewModel(test: suspend (AppShellViewModel, AppRuntime) -> Unit) {
        val root = Files.createTempDirectory("app-shell-vm-test-").toFile()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        val config = ConfigStore(root)
        val accounts = AccountStore(root)
        val auth = GoogleAuthService()
        val pool = AccountPoolManager(accounts, config, auth)
        val proxy = LocalProxyServer(config)
        val runtime = AppRuntime(
            config, accounts, auth, pool, proxy, QuotaFetchService(),
            UsageRepository(customRootDir = root, refreshPricingCatalog = false),
            SessionRepositoryImpl(DefaultAppDispatchers(), customUserHome = root), scope
        )
        runtime.close() // Close runtime background jobs for unit testing

        val doctorEngine = DoctorEngine(config, proxy)
        val viewModel = AppShellViewModel(config, doctorEngine, runtime)

        try {
            test(viewModel, runtime)
        } finally {
            runtime.closeAndJoin()
            auth.close()
            root.deleteRecursively()
        }
    }

    @Test
    fun tabNavigation_selectsCorrectTab() = runBlocking {
        withViewModel { viewModel, _ ->
            assertEquals(NavTab.OVERVIEW, viewModel.currentTab.value)
            viewModel.selectTab(NavTab.ACCOUNTS)
            assertEquals(NavTab.ACCOUNTS, viewModel.currentTab.value)
            viewModel.selectTab(NavTab.SETTINGS)
            assertEquals(NavTab.SETTINGS, viewModel.currentTab.value)

            viewModel.navigateToSession("session-12345")
            assertEquals(NavTab.SESSIONS, viewModel.currentTab.value)
        }
    }

    @Test
    fun sidebar_toggleExpandCollapse() = runBlocking {
        withViewModel { viewModel, _ ->
            assertFalse(viewModel.isSidebarCollapsed.value)
            viewModel.toggleSidebar()
            assertTrue(viewModel.isSidebarCollapsed.value)
            viewModel.expandSidebar()
            assertFalse(viewModel.isSidebarCollapsed.value)
            viewModel.collapseSidebar()
            assertTrue(viewModel.isSidebarCollapsed.value)
        }
    }

    @Test
    fun doctorDialog_openAndClose() = runBlocking {
        withViewModel { viewModel, _ ->
            assertFalse(viewModel.showDoctorDialog.value)
            viewModel.openDoctorDialog()
            assertTrue(viewModel.showDoctorDialog.value)
            viewModel.closeDoctorDialog()
            assertFalse(viewModel.showDoctorDialog.value)
        }
    }

    @Test
    fun onboarding_openAndComplete() = runBlocking {
        withViewModel { viewModel, _ ->
            assertFalse(viewModel.showOnboardingDialog.value)
            viewModel.openOnboardingDialog()
            assertTrue(viewModel.showOnboardingDialog.value)
            viewModel.completeOnboarding()
            assertFalse(viewModel.showOnboardingDialog.value)
        }
    }
}
