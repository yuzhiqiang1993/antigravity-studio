package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.contracts.port.FakeConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.FakePoolAccountOperations
import com.yuzhiqiang.antigravity.contracts.port.ProxyMessageFormatter
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Before
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class OfficialPassthroughQuotaErrorDiagnosisTest {

    private lateinit var accountOperations: FakePoolAccountOperations
    private lateinit var configStore: FakeConfigRepository
    private lateinit var poolManager: AccountPoolManager
    private val quotaSnapshotsFlow = MutableStateFlow<Map<String, AccountQuotaSnapshot>>(emptyMap())

    private val accountA = AccountInfo(
        id = "acc_a",
        profile = AccountProfile(name = "Host", email = "host@example.com", tier = AccountTier.PRO),
        tokens = OAuthTokens(accessToken = "token_a", refreshToken = "refresh_a", expiryTimestamp = 9999999999L)
    )

    private val accountB = AccountInfo(
        id = "acc_b",
        profile = AccountProfile(name = "Backup", email = "backup@example.com", tier = AccountTier.PRO),
        tokens = OAuthTokens(accessToken = "token_b", refreshToken = "refresh_b", expiryTimestamp = 9999999999L)
    )

    @Before
    fun setUp() = runBlocking {
        accountOperations = FakePoolAccountOperations(
            accounts = listOf(accountA, accountB),
            activeAccount = accountA
        )
        configStore = FakeConfigRepository()
        quotaSnapshotsFlow.value = emptyMap()

        poolManager = AccountPoolManager(
            accountOperations = accountOperations,
            configRepository = configStore,
            quotaSnapshots = quotaSnapshotsFlow
        )
        poolManager.testCooldownMsOverride = 10_000L
    }

    @After
    fun tearDown() = runBlocking {
        poolManager.closeAndJoin()
    }

    private fun makeQuota(accountId: String, email: String, fiveHourPct: Int, weeklyPct: Int, family: String = "gemini"): AccountQuotaSnapshot {
        return AccountQuotaSnapshot(
            accountId = accountId,
            email = email,
            groups = listOf(
                QuotaGroup(
                    family = family,
                    label = family.replaceFirstChar { it.uppercase() },
                    displayName = "$family 模型",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "$family-5h",
                            displayName = "五小时额度",
                            family = family,
                            window = QuotaWindow.FIVE_HOUR,
                            percentage = fiveHourPct,
                            remainingFraction = fiveHourPct / 100.0,
                            isExhausted = (fiveHourPct <= 0)
                        ),
                        ModelQuotaInfo(
                            id = "$family-weekly",
                            displayName = "周额度",
                            family = family,
                            window = QuotaWindow.WEEKLY,
                            percentage = weeklyPct,
                            remainingFraction = weeklyPct / 100.0,
                            isExhausted = (weeklyPct <= 0)
                        )
                    )
                )
            )
        )
    }

    @Test
    fun testPreflightDiagnosisWhenAccountsTrulyExhausted() {
        quotaSnapshotsFlow.value = mapOf(
            accountA.id to makeQuota(accountA.id, accountA.email, 0, 100),
            accountB.id to makeQuota(accountB.id, accountB.email, 0, 100)
        )

        val reason = poolManager.resolvePreflightNoAccountReason("gemini", "gemini-2.5-pro")
        assertEquals(AccountPoolManager.PreflightNoAccountReason.ALL_TRULY_EXHAUSTED, reason)
    }

    @Test
    fun testPreflightDiagnosisWhenQuotaHealthyButAllRateLimited() {
        // 额度 100% 充裕，但全部账号触发了 429 冷却
        quotaSnapshotsFlow.value = mapOf(
            accountA.id to makeQuota(accountA.id, accountA.email, 100, 100),
            accountB.id to makeQuota(accountB.id, accountB.email, 100, 100)
        )
        poolManager.handle429AndSelectNext(accountA.id, modelId = "gemini-2.5-pro")
        poolManager.handle429AndSelectNext(accountB.id, modelId = "gemini-2.5-pro")

        val reason = poolManager.resolvePreflightNoAccountReason("gemini", "gemini-2.5-pro")
        assertEquals(AccountPoolManager.PreflightNoAccountReason.ALL_RATE_LIMITED, reason)

        // 额度判断：isAccountQuotaZero 绝对不能因为 429 限流而误判为清零
        assertFalse(poolManager.isAccountQuotaZero(accountA.id, "gemini", "gemini-2.5-pro"))
        assertFalse(poolManager.isAccountQuotaZero(accountB.id, "gemini", "gemini-2.5-pro"))
    }

    @Test
    fun testPreflightDiagnosisWhenQuotaBelowThreshold() {
        configStore.saveConfig(
            configStore.currentConfig.copy(
                accountPoolRelayConfig = AccountPoolRelayConfig(
                    enabled = true,
                    candidateMinPercent = 20
                )
            )
        )
        // 5小时余量为 10%，低于 20% 门槛，但额度未清零
        quotaSnapshotsFlow.value = mapOf(
            accountA.id to makeQuota(accountA.id, accountA.email, 10, 100),
            accountB.id to makeQuota(accountB.id, accountB.email, 10, 100)
        )

        val reason = poolManager.resolvePreflightNoAccountReason("gemini", "gemini-2.5-pro")
        assertEquals(AccountPoolManager.PreflightNoAccountReason.ALL_BELOW_THRESHOLD, reason)
    }

    @Test
    fun testPreflightDiagnosisWhenNoAccounts() {
        accountOperations = FakePoolAccountOperations(emptyList<AccountInfo>(), null)
        val emptyManager = AccountPoolManager(
            accountOperations = accountOperations,
            configRepository = configStore,
            quotaSnapshots = quotaSnapshotsFlow
        )
        assertEquals(
            AccountPoolManager.PreflightNoAccountReason.NO_ACCOUNTS,
            emptyManager.resolvePreflightNoAccountReason("gemini")
        )
    }

    @Test
    fun testDefaultProxyMessageFormatterDistinguishesRateLimitFromExhaustion() {
        val defaultFormatter = ProxyMessageFormatter.Default
        val email = "user@example.com"
        val family = "Gemini"

        val rateLimit = defaultFormatter.accountRateLimitedError(email, family)
        assertTrue(rateLimit.contains("429"))
        assertTrue(rateLimit.contains("Retries stopped"))

        val allRateLimited = defaultFormatter.accountsAllRateLimitedError(family)
        assertTrue(allRateLimited.contains("rate-limited (429)"))
        assertTrue(allRateLimited.contains("Retries stopped"))

        val exhausted = defaultFormatter.accountsQuotaExhaustedError(family)
        assertTrue(exhausted.contains("exhausted their quota"))
        assertTrue(exhausted.contains("Retries stopped"))

        val forbidden = defaultFormatter.accountForbiddenError(email, family)
        assertTrue(forbidden.contains("403"))
        assertTrue(forbidden.contains("Retries stopped"))
    }
}
