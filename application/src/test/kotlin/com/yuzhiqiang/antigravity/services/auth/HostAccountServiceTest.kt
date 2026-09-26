package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.contracts.port.HostAccountProbePort
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.account.*
import java.io.File
import java.nio.file.Files
import kotlinx.coroutines.*
import kotlin.test.*

class HostAccountServiceTest {
    private class Fixture(root: File) {
        val config = ConfigStore(root)
        val accounts = AccountStore(root)
        val state = HostActiveStateHolder()
        var now = 100_000L
        var appProbes = emptyList<HostAccountProbe>()
        var ideProbes = emptyList<HostAccountProbe>()
        var beforeApp: suspend () -> Unit = {}
        var beforeIde: suspend () -> Unit = {}
        var onRefresh: suspend () -> Unit = {}
        var probes = 0
        var cacheClears = 0
        var activeRefreshes = 0
        var appPath: String? = null
        var idePath: String? = null
        var token: String? = "test-discovered"
        val refreshed = mutableListOf<Pair<String, Boolean>>()
        val probePort = object : HostAccountProbePort {
            override suspend fun detectAppCliProbes(customPath: String?): List<HostAccountProbe> {
                probes++
                appPath = customPath
                beforeApp()
                return appProbes
            }

            override suspend fun detectIdeProbes(customPath: String?): List<HostAccountProbe> {
                idePath = customPath
                beforeIde()
                return ideProbes
            }

            override fun findAvailableRefreshToken(email: String): String? = token

            override fun clearPortCache() {
                cacheClears++
            }
        }
        val service = DefaultHostAccountService(
            configStore = config,
            accountStore = accounts,
            hostActiveState = state,
            probePort = probePort,
            refreshAccount = { account, active -> refreshed += account.email to active; onRefresh() },
            refreshActiveAccounts = { activeRefreshes++ },
            activeAccountsProvider = { state.resolveActiveHostAccounts(accounts) },
            nowMillis = { now },
            dispatcher = Dispatchers.Unconfined
        )
        suspend fun sync() = service.syncHostAccounts().join()
    }

    private fun withFixture(test: suspend CoroutineScope.(Fixture) -> Unit) = runBlocking {
        val root = Files.createTempDirectory("host-accounts-").toFile()
        val fixture = Fixture(root)
        try { withTimeout(5_000) { test(fixture) } }
        finally { fixture.service.closeAndJoin(); root.deleteRecursively() }
    }

    private fun probe(email: String, source: HostAccountProbeSource, name: String? = null, tier: String? = null) =
        HostAccountProbe(HostAccountProfile(email, name = name, tierText = tier), source)

    @Test
    fun constructionIsIdleAndStateIsShared() = withFixture { f ->
        assertEquals(0, f.probes)
        assertSame(f.state.appCliActiveEmail, f.service.appCliActiveEmail)
        assertSame(f.state.ideActiveEmail, f.service.ideActiveEmail)
    }

    @Test
    fun runtimeEvidenceWinsOverStaticCredentials() = withFixture { f ->
        f.appProbes = listOf(
            probe("static@example.com", HostAccountProbeSource.SHARED_CREDENTIALS),
            probe("app@example.com", HostAccountProbeSource.RUNTIME_API)
        )
        f.ideProbes = listOf(
            probe("db@example.com", HostAccountProbeSource.STATE_DB),
            probe("ide@example.com", HostAccountProbeSource.RUNTIME_API, tier = "Ultra")
        )
        f.sync()
        assertEquals("app@example.com", f.service.appCliActiveEmail.value)
        assertEquals("ide@example.com", f.service.ideActiveEmail.value)
        val accounts = f.accounts.currentAccounts().associateBy { it.email }
        assertEquals(setOf("app@example.com", "ide@example.com"), accounts.keys)
        assertEquals(AccountTier.PRO, accounts.getValue("app@example.com").profile.tier)
        assertEquals(AccountTier.ULTRA, accounts.getValue("ide@example.com").profile.tier)
        assertEquals(1, f.activeRefreshes)
        f.sync()
        assertEquals(1, f.activeRefreshes)
    }

    @Test
    fun staticEvidenceImportsAccountsWithoutRuntimeLabels() = withFixture { f ->
        f.appProbes = listOf(probe("app@example.com", HostAccountProbeSource.SHARED_CREDENTIALS))
        f.ideProbes = listOf(probe("ide@example.com", HostAccountProbeSource.STATE_DB))
        f.sync()
        assertEquals(2, f.accounts.currentAccounts().size)
        assertNull(f.service.appCliActiveEmail.value)
        assertNull(f.service.ideActiveEmail.value)
        assertEquals(0, f.activeRefreshes)
        assertEquals(setOf("app@example.com", "ide@example.com"), f.refreshed.map { it.first }.toSet())
    }

    @Test
    fun gracePeriodRetainsRuntimeLabelsUntilDeadline() = withFixture { f ->
        f.appProbes = listOf(probe("app@example.com", HostAccountProbeSource.RUNTIME_API))
        f.ideProbes = listOf(probe("ide@example.com", HostAccountProbeSource.RUNTIME_API))
        f.sync()
        f.appProbes = emptyList()
        f.ideProbes = emptyList()
        f.now += 60_000
        f.sync()
        assertEquals("app@example.com", f.service.appCliActiveEmail.value)
        assertEquals("ide@example.com", f.service.ideActiveEmail.value)
        f.now++
        f.sync()
        assertNull(f.service.appCliActiveEmail.value)
        assertNull(f.service.ideActiveEmail.value)
        assertEquals(2, f.activeRefreshes)
    }

    @Test
    fun switchPreparationClearsOnlyRequestedHostGrace() = withFixture { f ->
        f.appProbes = listOf(probe("app@example.com", HostAccountProbeSource.RUNTIME_API))
        f.ideProbes = listOf(probe("ide@example.com", HostAccountProbeSource.RUNTIME_API))
        f.sync()
        f.appProbes = emptyList()
        f.ideProbes = emptyList()
        f.service.prepareForSwitch(appCli = true, ide = false)
        f.sync()
        assertNull(f.service.appCliActiveEmail.value)
        assertEquals("ide@example.com", f.service.ideActiveEmail.value)
        f.service.prepareForSwitch(appCli = false, ide = true)
        f.sync()
        assertNull(f.service.ideActiveEmail.value)
        f.service.prepareForSwitch(appCli = false, ide = false)
        assertEquals(2, f.cacheClears)
    }

    @Test
    fun switchPreparationRejectsAnOlderProbeAlreadyInFlight() = withFixture { f ->
        val release = CompletableDeferred<Unit>()
        f.appProbes = listOf(probe("old@example.com", HostAccountProbeSource.RUNTIME_API))
        f.beforeIde = { release.await() }
        val pending = f.service.syncHostAccounts()
        f.service.prepareForSwitch(appCli = true, ide = true)
        release.complete(Unit)
        pending.join()
        assertNull(f.service.appCliActiveEmail.value)
        assertTrue(f.accounts.currentAccounts().isEmpty())
        assertTrue(f.refreshed.isEmpty())
        assertEquals(0, f.activeRefreshes)
        assertEquals(1, f.cacheClears)

        f.appProbes = listOf(probe("new@example.com", HostAccountProbeSource.RUNTIME_API))
        f.sync()
        assertEquals("new@example.com", f.service.appCliActiveEmail.value)
        assertEquals(listOf("new@example.com"), f.accounts.currentAccounts().map { it.email })
    }

    @Test
    fun emptySwitchTargetsDoNotInvalidateCurrentProbe() = withFixture { f ->
        val release = CompletableDeferred<Unit>()
        f.appProbes = listOf(probe("app@example.com", HostAccountProbeSource.RUNTIME_API))
        f.beforeIde = { release.await() }
        val pending = f.service.syncHostAccounts()
        f.service.prepareForSwitch(appCli = false, ide = false)
        release.complete(Unit)
        pending.join()
        assertEquals("app@example.com", f.service.appCliActiveEmail.value)
        assertEquals(0, f.cacheClears)
    }

    @Test
    fun probesUseConfiguredPathsAndOwnedCredentialsFile() = withFixture { f ->
        f.config.updateConfig { it.copy(customHostPaths = mapOf("app" to "/test/app", "ide" to "/test/ide")) }
        f.sync()
        assertEquals("/test/app", f.appPath)
        assertEquals("/test/ide", f.idePath)
    }

    @Test
    fun profileMergePreservesIdentityLocalNotesAndExistingTokens() = withFixture { f ->
        val original = AccountInfo(
            id = "existing-id",
            profile = AccountProfile(email = "ide@example.com", name = "Old"),
            tokens = OAuthTokens(accessToken = "test-access", refreshToken = "test-existing", expiryTimestamp = 1234),
            customNote = "Local note"
        )
        f.accounts.upsertAccount(original).getOrThrow()
        f.token = "test-discovered"
        f.ideProbes = listOf(probe("IDE@example.com", HostAccountProbeSource.RUNTIME_API, name = "New", tier = "Pro"))
        f.sync()
        val updated = f.accounts.currentAccounts().single()
        assertEquals(original.id, updated.id)
        assertEquals(original.customNote, updated.customNote)
        assertEquals(original.tokens, updated.tokens)
        assertEquals("New", updated.profile.name)
        assertEquals(AccountTier.PRO, updated.profile.tier)
        assertEquals(listOf(updated.email to true), f.refreshed)
    }

    @Test
    fun missingTokenIsFilledAndRefreshedSilently() = withFixture { f ->
        f.token = "test-discovered"
        f.appProbes = listOf(probe("app@example.com", HostAccountProbeSource.RUNTIME_API))
        f.sync()
        val account = f.accounts.currentAccounts().single()
        assertEquals("test-discovered", account.tokens.refreshToken)
        assertEquals(f.now / 1000 + 3600, account.tokens.expiryTimestamp)
        assertEquals(listOf(account.email to true), f.refreshed)
        assertEquals(listOf(account), f.service.currentHostActiveAccounts())
    }

    @Test
    fun probeFailureDoesNotPublishPartialStateAndNextSyncCanRetry() = withFixture { f ->
        f.appProbes = listOf(probe("app@example.com", HostAccountProbeSource.RUNTIME_API))
        f.beforeIde = { error("test failure") }
        f.sync()
        assertNull(f.service.appCliActiveEmail.value)
        assertTrue(f.accounts.currentAccounts().isEmpty())
        f.beforeIde = {}
        f.sync()
        assertEquals("app@example.com", f.service.appCliActiveEmail.value)
    }

    @Test
    fun concurrentSyncRequestsDoNotOverlap() = withFixture { f ->
        val release = CompletableDeferred<Unit>()
        f.beforeApp = { release.await() }
        val first = f.service.syncHostAccounts()
        val second = f.service.syncHostAccounts()
        assertEquals(1, f.probes)
        release.complete(Unit)
        joinAll(first, second)
        assertEquals(2, f.probes)
    }

    @Test
    fun cancellationRejectsLateProbeResults() = withFixture { f ->
        val release = CompletableDeferred<Unit>()
        f.beforeIde = { withContext(NonCancellable) { release.await() } }
        f.appProbes = listOf(probe("app@example.com", HostAccountProbeSource.RUNTIME_API))
        val sync = f.service.syncHostAccounts()
        sync.cancel()
        release.complete(Unit)
        sync.join()
        assertTrue(sync.isCancelled)
        assertNull(f.service.appCliActiveEmail.value)
        assertTrue(f.accounts.currentAccounts().isEmpty())
    }

    @Test
    fun closeDrainsQuotaRefreshAndPreventsNewProbes() = withFixture { f ->
        val cancelled = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        f.token = "test-discovered"
        f.appProbes = listOf(probe("app@example.com", HostAccountProbeSource.RUNTIME_API))
        f.onRefresh = {
            try { awaitCancellation() }
            finally { cancelled.complete(Unit); withContext(NonCancellable) { release.await() } }
        }
        f.sync()
        val close = launch { f.service.closeAndJoin() }
        cancelled.await()
        assertFalse(close.isCompleted)
        release.complete(Unit)
        close.join()
        val probes = f.probes
        val rejected = f.service.syncHostAccounts()
        rejected.join()
        assertTrue(rejected.isCancelled)
        assertEquals(probes, f.probes)
    }
}
