package com.yuzhiqiang.antigravity.studio.di

import com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import com.yuzhiqiang.antigravity.services.auth.HostActiveStateHolder
import com.yuzhiqiang.antigravity.services.quota.QuotaPoller
import com.yuzhiqiang.antigravity.services.quota.AccountQuotaRuntime
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Before
import org.junit.Test
import org.koin.core.KoinApplication
import org.koin.dsl.koinApplication
import org.koin.dsl.module
import java.io.File
import java.nio.file.Files
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertSame
import kotlin.test.assertEquals

class EngineKoinGraphResolutionTest {
    private lateinit var root: File
    private lateinit var app: KoinApplication

    @Before
    fun setUp() {
        AppLifecycle.resetForTesting()
        root = Files.createTempDirectory("studio-engine-di-").toFile()
        app = koinApplication {
            modules(applicationModule, module {
                single { ConfigStore(root) }
                single { AccountStore(root) }
            })
        }
    }

    @After
    fun tearDown() {
        try {
            AppLifecycle.shutdown()
        } finally {
            app.close()
            AppLifecycle.resetForTesting()
            root.deleteRecursively()
        }
    }

    @Test
    fun testEngineModuleResolvesKeySingletonsWithoutCycles() {
        val koin = app.koin
        val registry = koin.get<com.yuzhiqiang.antigravity.contracts.port.ModelRegistryPort>()
        assertNotNull(registry)
        val before = registry.revision
        com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe.setRawOfficialCatalog("""{"response":{"models":{"test-model":{"model":"test","vertexModelId":"test"}}}}""")
        assertEquals(before + 1, registry.revision)
        com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe.clearRawOfficialCatalog()
        assertEquals(before + 2, registry.revision)

        val hostActiveState = koin.get<HostActiveStateHolder>()
        assertNotNull(hostActiveState)

        val quotaPoller = koin.get<QuotaPoller>()
        assertNotNull(quotaPoller)

        val accountPoolManager = koin.get<AccountPoolManager>()
        assertNotNull(accountPoolManager)
        assertSame(quotaPoller.quotaSnapshots, accountPoolManager.quotaSnapshots)
        assertNotNull(koin.get<com.yuzhiqiang.antigravity.contracts.port.PoolAccountOperations>())
        assertNotNull(koin.get<com.yuzhiqiang.antigravity.contracts.port.ProxyMessageFormatter>())

        // 验证单例引用一致性与装配正常
        val secondPoolManager = koin.get<AccountPoolManager>()
        assertSame(accountPoolManager, secondPoolManager)

        val secondHostActiveState = koin.get<HostActiveStateHolder>()
        assertSame(hostActiveState, secondHostActiveState)
        assertSame(koin.get<AccountQuotaRuntime>(), koin.get<AccountQuotaRuntime>())
        assertSame(koin.get<com.yuzhiqiang.antigravity.contracts.app.host.HostObservationService>(),
            koin.get<com.yuzhiqiang.antigravity.contracts.app.host.HostObservationService>())
    }

    @Test
    fun activityPricingResolvesRegisteredInterfaceAndSharedCatalog() = runBlocking {
        val pricing = com.yuzhiqiang.antigravity.data.usage.PricingCatalogService(customRootDir = root)
        val scanner = object : com.yuzhiqiang.antigravity.contracts.port.UsageScannerPort {
            override fun discoverSnapshot() = com.yuzhiqiang.antigravity.contracts.port.UsageScanSnapshot(emptyList(), true)
            override suspend fun parseConversationResults(
                changedTargets: List<com.yuzhiqiang.antigravity.contracts.port.ScannedUsageTarget>,
                cachedByKey: Map<String, com.yuzhiqiang.antigravity.domain.model.usage.ConversationUsageData>
            ) = com.yuzhiqiang.antigravity.contracts.port.UsageParseBatchResult(emptyList(), emptySet(), emptySet())
        }
        val usage = com.yuzhiqiang.antigravity.data.usage.UsageRepository(
            pricingService = pricing, scanner = scanner, customRootDir = root, coroutineScope = this
        )
        app.koin.loadModules(listOf(module { single { usage } }))
        val activity = app.koin.get<com.yuzhiqiang.antigravity.contracts.app.activity.ActivityService>()
        assertSame(pricing.revisions, activity.pricingRevisions)
        val file = File(root, "activity-prices.json")
        file.writeText("""{"vendor/model":{"input":2,"output":4}}""")
        pricing.setCustomPricingSource(file.path)
        val log = com.yuzhiqiang.antigravity.domain.model.ActivityLog("priced", method = "POST", path = "/generate",
            modelIdentity = com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity(
                canonicalModelId = "vendor/model",
                identityResolution = com.yuzhiqiang.antigravity.domain.model.ModelIdentityResolution(
                    status = com.yuzhiqiang.antigravity.domain.model.ModelIdentityStatus.RESOLVED)),
            inputTokens = 1000, outputTokens = 2000)
        assertEquals(0.01, activity.estimateCosts(listOf(log)).getValue("priced").costUsd)
    }

    @Test
    fun engineShutdownClosesAccountPoolWithoutUiRuntime() {
        val manager = app.koin.get<AccountPoolManager>()
        app.koin.get<AccountQuotaRuntime>().start()

        AppLifecycle.shutdown()

        assertFalse(manager.submitBackgroundTask {})
    }

    @Test
    fun activeQuotaAccountsIncludeHostRelayAndLiveRequestWithoutUi() = runBlocking {
        val store = app.koin.get<AccountStore>()
        val config = app.koin.get<ConfigStore>()
        config.updateConfig { it.copy(accountPoolRelayConfig = it.accountPoolRelayConfig.copy(enabled = false)) }
        val accounts = listOf("host", "relay", "live", "idle").map { id ->
            AccountInfo(id = id, profile = AccountProfile(email = "$id@example.com"),
                tokens = OAuthTokens("test", "test", 2000000000L))
        }
        accounts.forEach { store.upsertAccount(it).getOrThrow() }
        app.koin.get<HostActiveStateHolder>().updateAppCliActiveEmail("host@example.com")
        val pool = app.koin.get<AccountPoolManager>()
        val runtime = app.koin.get<AccountQuotaRuntime>()
        pool.setHostServingAccount("host", "relay", "gemini")
        val id = ActivityRecorder.startActivity(
            method = "POST", path = "/test", providerName = "test",
            isOfficialPassthrough = true, sessionId = "quota-runtime-test", routedAccountId = "live"
        )
        try {
            assertEquals(setOf("host", "relay", "live"), runtime.currentActiveAccounts().map { it.id }.toSet())
        } finally {
            ActivityRecorder.finishActivity(id = id, statusCode = 200, durationMs = 1L,
                sessionId = "quota-runtime-test", routedAccountId = "live")
            ActivityRecorder.clear()
        }
        pool.setHostServingAccount("host", null, "gemini")
        assertEquals(listOf("host"), runtime.currentActiveAccounts().map { it.id })
    }
}
