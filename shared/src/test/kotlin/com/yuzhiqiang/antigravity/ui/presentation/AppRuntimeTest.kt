package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.data.usage.UsageRepository
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.services.quota.QuotaFetchService
import com.yuzhiqiang.antigravity.session.data.repository.SessionRepositoryImpl
import com.yuzhiqiang.antigravity.session.ui.presentation.SessionViewModel
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import io.ktor.client.HttpClient
import io.ktor.client.engine.cio.CIO
import kotlinx.coroutines.*
import java.nio.file.Files
import kotlin.test.*

class AppRuntimeTest {
    private suspend fun withRuntime(test: suspend (AppRuntime) -> Unit) {
        val root = Files.createTempDirectory("app-runtime-test-").toFile()
        val client = HttpClient(CIO)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        val config = ConfigStore(root)
        val accounts = AccountStore(root)
        val auth = GoogleAuthService(client)
        val pool = AccountPoolManager(accounts, config, auth)
        val runtime = AppRuntime(
            config, accounts, auth, pool, LocalProxyServer(config), QuotaFetchService(httpClient = client),
            UsageRepository(customRootDir = root, refreshPricingCatalog = false),
            SessionRepositoryImpl(DefaultAppDispatchers(), customUserHome = root), scope
        )
        try {
            // 不启动 Bootstrapper：不得启动真实宿主探测、OAuth 或代理监听。
            test(runtime)
        } finally {
            runtime.closeAndJoin()
            auth.close()
            client.close()
            UiEventBus.dismissNotice()
            root.deleteRecursively()
        }
    }

    @Test
    fun pagesShareStateInsteadOfCreatingDelegates() = runBlocking {
        withRuntime { runtime ->
            val account = AccountViewModel(runtime)
            val host = HostViewModel(runtime)
            val models = ModelViewModel(runtime)
            val usage = UsageViewModel(runtime)
            val activity = ActivityViewModel(runtime)
            val sessions = SessionViewModel(runtime)
            assertSame(runtime.accountDelegate, account.accountDelegate)
            assertSame(runtime.quotaPoller.quotaSnapshots, account.accountQuotas)
            assertSame(account.accountQuotas.value, runtime.accountPoolManager.quotasProvider())
            assertSame(runtime.proxyServer.actualPort, account.actualProxyPort)
            assertSame(runtime.hostDelegate, host.hostDelegate)
            assertSame(runtime.hostDelegate.isInitialDetecting, host.isInitialHostDetecting)
            assertSame(runtime.providerModelDelegate.officialModels, models.officialModels)
            assertSame(runtime.sessionDelegate.uiState, sessions.uiState)
            assertSame(runtime.usageDelegate.autoRefreshInterval, usage.autoRefreshInterval)
            usage.setAutoRefreshInterval(0)
            assertEquals(0, runtime.usageDelegate.autoRefreshInterval.value)
            activity.togglePrivacyMode()
            assertTrue(runtime.activityDelegate.isPrivacyMode.value)
            host.openHostPathDialog("app", "App")
            assertSame(runtime.hostPathDialogState, host.hostPathDialogState)
            assertEquals("app", runtime.hostPathDialogState.value?.hostKey)
            runtime.closeHostPathDialog()
            assertNull(host.hostPathDialogState.value)
        }
    }

    @Test
    fun closingRuntimeIsIdempotentAndPreventsRestart() = runBlocking {
        withRuntime { runtime ->
            runtime.close()
            runtime.close()
            runtime.start(onCheckForUpdates = { fail("关闭后不能检查更新") }, onShowOnboarding = { fail("关闭后不能启动") })
            assertFalse(runtime.scope.isActive)
            assertFalse(runtime.proxyServer.isRunning.value)
        }
    }

    @Test
    fun closeWaitsForNonCancellableTransactionCleanup() = runBlocking {
        withRuntime { runtime ->
            val entered = CompletableDeferred<Unit>()
            val rollingBack = CompletableDeferred<Unit>()
            val releaseRollback = CompletableDeferred<Unit>()
            runtime.scope.launch {
                try { entered.complete(Unit); awaitCancellation() }
                finally { withContext(NonCancellable) { rollingBack.complete(Unit); releaseRollback.await() } }
            }
            entered.await()
            val closing = async { runtime.closeAndJoin() }
            rollingBack.await()
            assertFalse(closing.isCompleted)
            releaseRollback.complete(Unit)
            closing.await()
            assertFalse(runtime.scope.isActive)
        }
    }

    @Test
    fun shellAndPagesUseTheSameRuntimeEvenAfterRuntimeWasClosed() = runBlocking {
        withRuntime { runtime ->
            runtime.close() // 构造 Shell 时阻止真实启动链；测试只检查接线。
            val shell = AppViewModel(
                runtime.configStore, runtime.accountStore, runtime.googleAuthService,
                runtime.accountPoolManager, runtime.proxyServer,
                com.yuzhiqiang.antigravity.doctor.engine.DoctorEngine(runtime.configStore, runtime.proxyServer),
                runtime.quotaFetchService, runtime.usageRepository, runtime.sessionRepository, runtime
            )
            assertSame(HostViewModel(runtime).hostPathDialogState, shell.hostPathDialogState)
            assertSame(HostViewModel(runtime).isAppRunning, shell.isAppRunning)
            assertSame(AccountViewModel(runtime).accountQuotas, shell.accountQuotas)
            assertSame(ActivityViewModel(runtime).isPrivacyMode, shell.isPrivacyMode)
            assertSame(ModelViewModel(runtime).officialModels, shell.officialModels)
            assertFalse(runtime.scope.isActive)
        }
    }

    @Test
    fun settingCommandsWaitAndFailureDoesNotPublishSuccess() = runBlocking {
        withRuntime { runtime ->
            val entered = CompletableDeferred<Unit>()
            val release = CompletableDeferred<Unit>()
            val order = mutableListOf<Int>()
            val first = runtime.saveSetting { entered.complete(Unit); release.await(); order += 1 }
            entered.await()
            val second = runtime.saveSetting { order += 2 }
            assertTrue(order.isEmpty())
            release.complete(Unit)
            joinAll(first, second)
            assertEquals(listOf(1, 2), order)
            runtime.saveSetting { error("模拟写盘失败") }.join()
            assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
            assertEquals("模拟写盘失败", UiEventBus.notice.value?.message)
        }
    }

    @Test
    fun relaySavePublishesOnlyPersistedConfiguration() = runBlocking {
        withRuntime { runtime ->
            AccountViewModel(runtime).toggleAccountPoolRelay(true).join()
            assertTrue(runtime.configStore.currentConfig.accountPoolRelayConfig.enabled)
            assertEquals(NoticeKind.SUCCESS, UiEventBus.notice.value?.kind)
            runtime.configStore.configFile.delete()
            runtime.configStore.configFile.mkdir()
            AccountViewModel(runtime).toggleAccountPoolRelay(false).join()
            assertTrue(runtime.configStore.currentConfig.accountPoolRelayConfig.enabled)
            assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
        }
    }
}
