package com.yuzhiqiang.antigravity.i18n.sections

import org.junit.Test
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class CoreStringsQuotaErrorTest {

    @Test
    fun testCoreStringsZhDistinguishesRateLimitFromExhaustion() {
        val zh = CoreStringsZh
        val email = "alice@example.com"
        val family = "Gemini"

        // 1. 遇到 429 速率限制的文案
        val rateLimitMsg = zh.accountRateLimitedError(email, family)
        assertTrue(rateLimitMsg.contains("429"))
        assertTrue(rateLimitMsg.contains("限流"))
        assertTrue(rateLimitMsg.contains("已停止重试"))
        assertFalse(rateLimitMsg.contains("已见底"))

        // 2. 账号池全部在 429 冷却中的文案
        val allRateLimitedMsg = zh.accountsAllRateLimitedError(family)
        assertTrue(allRateLimitedMsg.contains("429 限流中"))
        assertTrue(allRateLimitedMsg.contains("已停止重试"))
        assertFalse(allRateLimitedMsg.contains("已见底"))

        // 3. 额度真的清零时的文案
        val exhaustedMsg = zh.accountsQuotaExhaustedError(family)
        assertTrue(exhaustedMsg.contains("额度已耗尽"))
        assertTrue(exhaustedMsg.contains("已停止重试"))

        // 4. 403 权限受限文案
        val forbiddenMsg = zh.accountForbiddenError(email, family)
        assertTrue(forbiddenMsg.contains("403"))
        assertTrue(forbiddenMsg.contains("权限拒绝"))
        assertTrue(forbiddenMsg.contains("已停止重试"))

        // 5. 准入门槛文案
        val thresholdMsg = zh.accountsAllBelowThresholdError(family, 20)
        assertTrue(thresholdMsg.contains("设定门槛"))
        assertTrue(thresholdMsg.contains("20%"))
        assertTrue(thresholdMsg.contains("已停止重试"))
    }

    @Test
    fun testCoreStringsEnDistinguishesRateLimitFromExhaustion() {
        val en = CoreStringsEn
        val email = "alice@example.com"
        val family = "Gemini"

        val rateLimit = en.accountRateLimitedError(email, family)
        assertTrue(rateLimit.contains("429"))
        assertTrue(rateLimit.contains("Retries stopped"))

        val allRateLimited = en.accountsAllRateLimitedError(family)
        assertTrue(allRateLimited.contains("rate-limited (429)"))
        assertTrue(allRateLimited.contains("Retries stopped"))

        val exhausted = en.accountsQuotaExhaustedError(family)
        assertTrue(exhausted.contains("exhausted their quota"))
        assertTrue(exhausted.contains("Retries stopped"))

        val forbidden = en.accountForbiddenError(email, family)
        assertTrue(forbidden.contains("403"))
        assertTrue(forbidden.contains("Retries stopped"))
    }
}
