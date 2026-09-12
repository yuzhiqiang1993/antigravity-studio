package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.data.usage.UsageRepository
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator
import com.yuzhiqiang.antigravity.services.auth.TokenRenewalManager
import com.yuzhiqiang.antigravity.services.quota.QuotaFetchService
import com.yuzhiqiang.antigravity.services.quota.QuotaPoller
import com.yuzhiqiang.antigravity.session.data.repository.SessionRepositoryImpl
import com.yuzhiqiang.antigravity.session.ui.presentation.SessionDelegate
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import java.io.File
import java.util.concurrent.atomic.AtomicBoolean
import kotlin.test.*

class AppBootstrapperTest {

    private lateinit var tempRoot: File

    @BeforeTest
    fun setup() {
        tempRoot = File(System.getProperty("java.io.tmpdir"), "bootstrapper_test_${System.currentTimeMillis()}").apply { mkdirs() }
    }

    @AfterTest
    fun tearDown() {
        tempRoot.deleteRecursively()
    }

    @Test
    fun testBootstrapperPipelineExecution() {
        runBlocking {
            val testScope = CoroutineScope(Dispatchers.Default)
        val configStore = ConfigStore(customRootDir = tempRoot)
        val accountStore = AccountStore(customRootDir = tempRoot)
        val usageRepository = UsageRepository(customRootDir = tempRoot)
        val proxyServer = LocalProxyServer(configStore)
        val googleAuthService = GoogleAuthService()
        val quotaFetchService = QuotaFetchService()
        val tokenRenewalManager = TokenRenewalManager(accountStore, googleAuthService, testScope)
        val quotaPoller = QuotaPoller(quotaFetchService, testScope)
        val usageDelegate = UsageDelegate(testScope, usageRepository) { _, _ -> }
        val sessionRepository = SessionRepositoryImpl(DefaultAppDispatchers(), customUserHome = tempRoot)
        val sessionDelegate = SessionDelegate(testScope, sessionRepository, DefaultAppDispatchers()) { _, _ -> }

        val hotSwitchCoordinator = HotSwitchCoordinator(accountStore, { configStore.currentConfig.customHostPaths }, { 0 }, googleAuthService)
        val accountDelegate = AccountDelegate(
            scope = testScope,
            configStore = configStore,
            accountStore = accountStore,
            googleAuthService = googleAuthService,
            hotSwitchCoordinator = hotSwitchCoordinator,
            tokenRenewalManager = tokenRenewalManager,
            quotaPoller = quotaPoller,
            appCliActiveEmailFlow = MutableStateFlow(null),
            ideActiveEmailFlow = MutableStateFlow(null),
            isAccountSwitchingFlow = MutableStateFlow(false),
            isOAuthAuthorizingFlow = MutableStateFlow(false),
            oauthAuthUrlFlow = MutableStateFlow(null),
            showNotice = { _, _ -> },
            onRefreshHostStatus = {},
            onFetchOfficialModels = { testScope.launch {} }
        )

        val hostRefreshed = AtomicBoolean(false)
        val onboardingShown = AtomicBoolean(false)

        val bootstrapper = AppBootstrapper(
            scope = testScope,
            configStore = configStore,
            proxyServer = proxyServer,
            accountStore = accountStore,
            accountDelegate = accountDelegate,
            tokenRenewalManager = tokenRenewalManager,
            quotaPoller = quotaPoller,
            usageRepository = usageRepository,
            usageDelegate = usageDelegate,
            sessionDelegate = sessionDelegate,
            onOfficialModelsUpdated = {},
            onFetchOfficialModels = {},
            onCheckForUpdates = {},
            onRefreshHostStatus = { hostRefreshed.set(true) },
            onShowOnboarding = { onboardingShown.set(true) }
        )

        try {
            // 执行冷启动引导流水线
            bootstrapper.bootstrap()

            // 验证 Phase 1 同步基座已执行
            assertNotNull(com.yuzhiqiang.antigravity.i18n.I18nManager.currentLanguage)
        } finally {
            testScope.cancel()
            proxyServer.stop()
        }
        }
    }
}
