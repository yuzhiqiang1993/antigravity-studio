package com.yuzhiqiang.antigravity.services.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import kotlin.test.*

class QuotaParserTest {

    @Test
    fun testModelQuotaInfoProperties() {
        val nowSec = System.currentTimeMillis() / 1000L
        val quota1 = ModelQuotaInfo(
            id = "claude-3-7-sonnet",
            displayName = "Claude 3.7 Sonnet",
            family = "claude",
            window = QuotaWindow.FIVE_HOUR,
            remainingFraction = 0.75,
            resetTimeEpochSeconds = nowSec + 3600L + 600L // 1小时10分后
        )

        assertEquals(75, quota1.percentage)
        assertFalse(quota1.isExhausted)

        val currentNow = System.currentTimeMillis() / 1000L
        val exhaustedQuota = ModelQuotaInfo(
            id = "claude-3-5-haiku",
            displayName = "Claude 3.5 Haiku",
            family = "claude",
            window = QuotaWindow.FIVE_HOUR,
            remainingFraction = 0.0,
            resetTimeEpochSeconds = currentNow + 125L // 约2分钟后
        )
        assertTrue(exhaustedQuota.isExhausted)
        assertEquals(0, exhaustedQuota.percentage)
    }


    @Test
    fun testPrimaryQuotasExtraction() {
        val snapshot = AccountQuotaSnapshot(
            accountId = "acc_test",
            email = "demo002@lab.test",
            tierName = "Antigravity Pro",
            isPro = true,
            models = listOf(
                ModelQuotaInfo("gemini-2.5-flash", "Gemini 2.5 Flash", "gemini", remainingFraction = 1.0),
                ModelQuotaInfo("claude-3-7-sonnet", "Claude 3.7 Sonnet", "claude", remainingFraction = 0.8),
                ModelQuotaInfo("gemini-2.5-pro", "Gemini 2.5 Pro", "gemini", remainingFraction = 0.95),
                ModelQuotaInfo("gpt-4o", "GPT-4o", "gpt", remainingFraction = 0.5)
            )
        )

        val claude = snapshot.claudeQuota()
        assertNotNull(claude)
        assertEquals("claude-3-7-sonnet", claude.id)

        val geminiPro = snapshot.geminiProQuota()
        assertNotNull(geminiPro)
        assertEquals("gemini-2.5-pro", geminiPro.id)

        val geminiFlash = snapshot.geminiFlashQuota()
        assertNotNull(geminiFlash)
        assertEquals("gemini-2.5-flash", geminiFlash.id)

        val primaries = snapshot.primaryQuotas()
        assertEquals(3, primaries.size)
        assertEquals("claude-3-7-sonnet", primaries[0].id)
        assertEquals("gemini-2.5-pro", primaries[1].id)
        assertEquals("gemini-2.5-flash", primaries[2].id)
    }

    }
