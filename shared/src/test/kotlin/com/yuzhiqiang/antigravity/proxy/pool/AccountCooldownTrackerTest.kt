package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AccountCooldownTrackerTest {

    private fun createAccount(id: String): AccountInfo {
        return AccountInfo(
            id = id,
            profile = AccountProfile(name = id, email = "$id@example.com"),
            tokens = OAuthTokens(accessToken = "token_$id", refreshToken = "refresh_$id", expiryTimestamp = 9999999999L)
        )
    }

    private fun createSnapshot(
        accountId: String,
        pct: Int,
        fetchedAt: Long = System.currentTimeMillis(),
        family: String = "gemini"
    ): AccountQuotaSnapshot {
        return AccountQuotaSnapshot(
            accountId = accountId,
            email = "$accountId@example.com",
            fetchedAt = fetchedAt,
            groups = listOf(
                QuotaGroup(
                    family = family,
                    label = family,
                    displayName = family,
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "$family-5h",
                            displayName = "五小时额度",
                            family = family,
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
    fun testRecord429AndCleanRecoveredExpirationsWithZeroFetchedAt() {
        val tracker = AccountCooldownTracker()
        val account = createAccount("acc1")

        // 模拟 429 发生且 fetchedAt 为 0L（快照未准备好）
        tracker.record429(
            failedAccountId = account.id,
            targetFamily = "gemini",
            effectiveCooldownMs = 0L, // 0 毫秒即时测试
            fetchedAt = 0L
        )

        assertTrue(tracker.isAccountRateLimited(account.id, "gemini", 0L), "记录后应处于限流中")

        // 拉取到健康快照
        val quotas = mapOf(account.id to createSnapshot(account.id, 100, fetchedAt = System.currentTimeMillis()))

        var recoveredCalled = false
        tracker.cleanRecoveredExpirations(
            quotas = quotas,
            effectiveCooldownMs = 0L,
            thresholdFraction = 0.05,
            thresholdPercent = 5,
            onRecovered = { _, _ -> recoveredCalled = true }
        )

        assertTrue(recoveredCalled, "健康快照且冷却到期应触发恢复回调")
        assertFalse(tracker.isAccountRateLimited(account.id, "gemini", 0L), "恢复后不应再被判定为限流")
    }

    @Test
    fun testRecord429RespectsActiveCooldown() {
        val tracker = AccountCooldownTracker()
        val account = createAccount("acc2")

        // 模拟 429 发生，冷却期为 60 秒
        tracker.record429(
            failedAccountId = account.id,
            targetFamily = "claude",
            effectiveCooldownMs = 60_000L,
            fetchedAt = System.currentTimeMillis()
        )

        assertTrue(tracker.isAccountRateLimited(account.id, "claude", 60_000L))

        // 即使有健康快照，在冷却期内也不得清除
        val quotas = mapOf(account.id to createSnapshot(account.id, 100, fetchedAt = System.currentTimeMillis() + 1000L, family = "claude"))

        var recoveredCalled = false
        tracker.cleanRecoveredExpirations(
            quotas = quotas,
            effectiveCooldownMs = 60_000L,
            thresholdFraction = 0.05,
            thresholdPercent = 5,
            onRecovered = { _, _ -> recoveredCalled = true }
        )

        assertFalse(recoveredCalled, "冷却期未满绝不能提前解除")
        assertTrue(tracker.isAccountRateLimited(account.id, "claude", 60_000L))
    }

    @Test
    fun testCalculateSmartCooldownMsAwareOfResetTime() {
        val tracker = AccountCooldownTracker()
        val account = createAccount("acc3")
        val nowSec = System.currentTimeMillis() / 1000L

        // 场景 1：配额耗尽且有官方重置时间（1800 秒后重置）
        val exhaustedSnapshot = AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            groups = listOf(
                QuotaGroup(
                    family = "gemini",
                    label = "Gemini",
                    displayName = "Gemini",
                    buckets = listOf(
                        ModelQuotaInfo(
                            id = "gemini-5h",
                            displayName = "五小时额度",
                            family = "gemini",
                            window = QuotaWindow.FIVE_HOUR,
                            remainingFraction = 0.0,
                            percentage = 0,
                            isExhausted = true,
                            resetTimeEpochSeconds = nowSec + 1800L
                        )
                    )
                )
            )
        )

        val smartCooldown = tracker.calculateSmartCooldownMs(
            snapshot = exhaustedSnapshot,
            family = "gemini",
            configuredCooldownMs = 60_000L
        )
        // 1800s + 5s buffer = 1805s -> 1,805,000ms
        assertTrue(smartCooldown >= 1800_000L && smartCooldown <= 1810_000L, "真耗尽时应绑定到官方重置倒计时（约 1805s）")

        // 场景 2：配额充裕（90%）但收到 429（瞬时并发流控）
        val healthySnapshot = createSnapshot(account.id, 90)
        val spikeCooldown = tracker.calculateSmartCooldownMs(
            snapshot = healthySnapshot,
            family = "gemini",
            configuredCooldownMs = 60_000L
        )
        assertEquals(15_000L, spikeCooldown, "配额充裕时的偶发流控应赋予短时冷却 15s")
    }
}
