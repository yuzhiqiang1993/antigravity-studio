package com.yuzhiqiang.antigravity.studio.presentation

import com.yuzhiqiang.antigravity.ui.presentation.*

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.flow.MutableStateFlow
import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlinx.coroutines.*
import java.nio.file.Files
import java.util.Collections
import kotlin.test.*

class AppBootstrapperTest {
    private fun withBootstrapper(
        prepare: suspend (ConfigRepository, AccountStore) -> Unit = { _, _ -> },
        failSync: Boolean = false,
        cancelSync: Boolean = false,
        verify: (List<String>, Boolean, Job) -> Unit
    ) = runBlocking {
        val root = Files.createTempDirectory("bootstrap-test-").toFile()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        try {
            val config = object : ConfigRepository {
                override val configState = MutableStateFlow(AppConfig())
                override val currentConfig get() = configState.value
                override fun updateConfig(transform: (AppConfig) -> AppConfig) {
                    configState.value = transform(currentConfig)
                }
            }
            val accounts = AccountStore(root)
            prepare(config, accounts)
            val events = Collections.synchronizedList(mutableListOf<String>())
            var onboarding = false
            val actions = BootstrapActions(
                configureNetwork = { events += "network" },
                startWatchers = { events += "watchers" },
                syncAccounts = {
                    events += "accounts"
                    if (cancelSync) throw CancellationException("test cancellation")
                    if (failSync) error("test failure")
                },
                startTokenRenewal = { events += "renewal" },
                startQuotaPolling = { events += "quota" },
                startProxy = { events += "proxy" },
                refreshHostStatus = { events += "hosts" },
                fetchOfficialModels = { events += "models" },
                warmUsage = { events += "usage" },
                refreshSessions = { events += "sessions" }
            )
            val job = AppBootstrapper(scope, config, accounts, actions,
                onCheckForUpdates = { events += "update" },
                onShowOnboarding = { onboarding = true }
            ).bootstrap()
            withTimeout(5.seconds) { job.join() }
            verify(events.toList(), onboarding, job)
        } finally {
            scope.cancel()
            root.deleteRecursively()
        }
    }

    @Test
    fun startsCoreServicesInOrderAndWarmsIndependentData() = withBootstrapper { events, onboarding, job ->
        assertEquals(listOf("network", "watchers", "accounts", "renewal", "quota", "proxy", "hosts"), events.take(7))
        assertTrue(events.containsAll(listOf("models", "usage", "sessions")))
        assertTrue(onboarding)
        assertFalse(job.isCancelled)
    }

    @Test
    fun serviceFailureDoesNotPreventLaterServices() = withBootstrapper(failSync = true) { events, _, job ->
        assertTrue("proxy" in events)
        assertTrue("usage" in events)
        assertFalse(job.isCancelled)
    }

    @Test
    fun cancellationStopsThePipeline() = withBootstrapper(cancelSync = true) { events, onboarding, job ->
        assertEquals(listOf("network", "watchers", "accounts"), events)
        assertFalse(onboarding)
        assertTrue(job.isCancelled)
    }

    @Test
    fun completedOnboardingIsNotRepeated() = withBootstrapper(prepare = { config, _ ->
        config.updateConfig { it.copy(hasCompletedOnboarding = true) }
    }) { _, onboarding, _ -> assertFalse(onboarding) }

    @Test
    fun existingAccountsSkipOnboarding() = withBootstrapper(prepare = { _, accounts ->
        accounts.upsertAccount(AccountInfo(
            id = "existing",
            profile = AccountProfile(email = "test@example.invalid"),
            tokens = OAuthTokens(accessToken = "test-only-token", refreshToken = "", expiryTimestamp = 0L)
        )).getOrThrow()
    }) { _, onboarding, _ -> assertFalse(onboarding) }

    @Test
    fun customProvidersSkipOnboardingAndAutoUpdateCanBeDisabled() = withBootstrapper(prepare = { config, _ ->
        config.updateConfig { it.copy(autoCheckUpdate = false, providers = listOf(Provider(
            id = "test", name = "Test", protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            baseUrl = "http://example.invalid"
        ))) }
    }) { events, onboarding, _ ->
        assertFalse(onboarding)
        assertFalse("update" in events)
    }
}
