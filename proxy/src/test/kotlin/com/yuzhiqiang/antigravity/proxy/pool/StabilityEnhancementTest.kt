package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.RelayReason
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.proxy.network.RetryAfterParser
import com.yuzhiqiang.antigravity.proxy.server.ByokForwardHandler
import kotlinx.coroutines.runBlocking
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class StabilityEnhancementTest {

    private fun createAccount(id: String, email: String): AccountInfo {
        return AccountInfo(
            id = id,
            profile = AccountProfile(name = id, email = email),
            tokens = OAuthTokens(accessToken = "token_$id", refreshToken = "refresh_$id", expiryTimestamp = 9999999999L),
            claudeStatus = ClaudeStatus.UNTESTED
        )
    }

    private fun createSnapshot(account: AccountInfo, pct: Int): AccountQuotaSnapshot {
        return AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            fetchedAt = 1000L,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "gemini",
                    displayName = "Gemini",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "gemini-5h",
                            displayName = "五小时额度",
                            family = "gemini",
                            window = QuotaWindow.FIVE_HOUR,
                            remainingFraction = pct / 100.0,
                            percentage = pct
                        )
                    )
                ),
                QuotaGroup(
                    family = "claude",
                    label = "claude",
                    displayName = "Claude",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "claude-5h",
                            displayName = "五小时额度",
                            family = "claude",
                            window = QuotaWindow.FIVE_HOUR,
                            remainingFraction = pct / 100.0,
                            percentage = pct
                        )
                    )
                )
            )
        )
    }

    @Test
    fun testTransientFailureDoesNotLockQuotaVersion() {
        val tracker = AccountCooldownTracker()
        val account = createAccount("acc1", "acc1@test.com")

        // 1. 模拟网络异常/503 触发瞬态故障
        tracker.recordTransientFailure(account.id, "gemini", 503)

        // 验证：绝不写入 exhaustedQuotaVersions，冷却时间也不被强制锁死
        assertFalse(tracker.exhaustedQuotaVersions.containsKey("${account.id}:gemini"))
        assertEquals(0L, tracker.rateLimitExpirations["${account.id}:gemini"] ?: 0L)

        // 2. 模拟真实的 429 限流
        tracker.record429(account.id, "gemini", 60_000L, 1000L)

        // 验证：真实 429 才会写入 exhaustedQuotaVersions
        assertTrue(tracker.exhaustedQuotaVersions.containsKey("${account.id}:gemini"))
        assertTrue((tracker.rateLimitExpirations["${account.id}:gemini"] ?: 0L) > System.currentTimeMillis())
    }

    @Test
    fun testStickySessionFailureUnbindsOnlyTargetFamilyAndRebindsNewAccount() {
        val selector = StickySessionAccountSelector()
        val tracker = AccountCooldownTracker()
        val evaluator = com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaEvaluator()

        val acc1 = createAccount("acc1", "acc1@test.com")
        val acc2 = createAccount("acc2", "acc2@test.com")
        val snap1 = createSnapshot(acc1, 80)
        val snap2 = createSnapshot(acc2, 90)

        // 预设粘性绑定：acc1 同时服务 session1 的 claude 和 session2 的 gemini
        selector.bindSession("session1:claude", acc1.id)
        selector.bindSession("session2:gemini", acc1.id)

        val context = AccountSelectionContext(
            allAccounts = listOf(acc1, acc2),
            effectiveHost = acc1,
            config = AccountPoolRelayConfig(enabled = true, strategy = AccountPoolRelayStrategy.STICKY_SESSION),
            quotas = mapOf(acc1.id to snap1, acc2.id to snap2),
            effectiveCooldownMs = 60_000L,
            modelId = "claude-sonnet",
            sessionId = "session1",
            parentSessionId = null,
            isAuxiliaryTask = false,
            isRelayEnabled = true,
            activeHostIds = setOf(acc1.id),
            clientSource = null
        )

        // 当 acc1 在 claude 上失败调用 selectNextAfterFailure
        val nextAccount = selector.selectNextAfterFailure(acc1.id, context, tracker, evaluator)

        assertNotNull(nextAccount)
        assertEquals(acc2.id, nextAccount.id)

        // 验证：session1:claude 已经解绑并原子重新绑定到 acc2
        assertEquals(acc2.id, selector.getBoundAccountId("session1:claude"))

        // 关键验证：acc1 上正在跑 gemini 的 session2 粘性绑定未受影响，绝不发生跨模型族连坐！
        assertEquals(acc1.id, selector.getBoundAccountId("session2:gemini"))
    }

    @Test
    fun testRetryAfterParserSupportsMultipleFormats() {
        // 1. 秒数
        val secResult = RetryAfterParser.parseRetryAfterMs { header ->
            if (header.equals("Retry-After", ignoreCase = true)) "15" else null
        }
        assertEquals(15_000L, secResult)

        // 2. 毫秒专用头
        val msResult = RetryAfterParser.parseRetryAfterMs { header ->
            if (header == "retry-after-ms") "2500" else null
        }
        assertEquals(2500L, msResult)

        // 3. x-ratelimit-reset-requests
        val resetResult = RetryAfterParser.parseRetryAfterMs { header ->
            if (header == "x-ratelimit-reset-requests") "3.5s" else null
        }
        assertEquals(3500L, resetResult)
    }

    @Test
    fun testCalculateBackoffRespectsRetryAfterMs() {
        val baseDelayMs = 500L
        val retryAfterMs = 4000L

        val backoff = ByokForwardHandler.calculateBackoff(
            attempt = 1,
            baseDelayMs = baseDelayMs,
            retryAfterMs = retryAfterMs
        )

        // 应当对齐到约 4000ms（带 ±15% Jitter），远大于默认 attempt 1 的 500ms
        assertTrue(backoff in 3400L..4600L, "Backoff was $backoff, expected near 4000ms")
    }

    @Test
    fun testHardQuota429FailsFastWithoutRetry() {
        val hardQuotaError = NeutralStreamChunk.Error(
            message = "OpenAI API error (429): You exceeded your current quota, please check your plan and billing details.",
            statusCode = 429
        )
        assertFalse(ByokForwardHandler.isRetryableError(hardQuotaError))

        val anthropicCreditError = NeutralStreamChunk.Error(
            message = "Anthropic API error (429): Your credit balance is too low to access the Claude API.",
            statusCode = 429
        )
        assertFalse(ByokForwardHandler.isRetryableError(anthropicCreditError))

        val transientRateLimit = NeutralStreamChunk.Error(
            message = "Rate limit reached for requests per minute (RPM)",
            statusCode = 429
        )
        assertTrue(ByokForwardHandler.isRetryableError(transientRateLimit))
    }

    @Test
    fun testSensitiveTokenSanitization() {
        val rawMessage = "Failed connect to upstream with Authorization: Bearer ya29.a0AfH6SM...secret and sk-ant-api03-abcdefghijklmnop and key=AIzaSyD_abcdefghijklmnopqrstuvwxyz123456"
        val sanitized = ByokForwardHandler.sanitizeSensitiveTokens(rawMessage)

        assertFalse(sanitized.contains("AIzaSyD_abcdefghijklmnopqrstuvwxyz123456"))
        assertFalse(sanitized.contains("sk-ant-api03-abcdefghijklmnop"))
        assertFalse(sanitized.contains("ya29.a0AfH6SM...secret"))
        assertTrue(sanitized.contains("***"))
    }
}
