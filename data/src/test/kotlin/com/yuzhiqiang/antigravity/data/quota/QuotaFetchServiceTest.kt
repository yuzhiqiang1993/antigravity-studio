package com.yuzhiqiang.antigravity.data.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlin.test.*

class QuotaFetchServiceTest {

    @Test
    fun testParseQuotaFromOfficialCatalogJson() {
        val service = QuotaFetchService()
        val account = AccountInfo(
            id = "acc_1",
            profile = AccountProfile("test@antigravity.ai"),
            tokens = OAuthTokens("access", "refresh", 9999999999L)
        )

        val mockCatalogJson = """
            {
              "response": {
                "models": {
                  "claude-3-7-sonnet": {
                    "quotaInfo": {
                      "remainingFraction": 0.85,
                      "resetTime": "2025-03-30T12:00:00Z"
                    }
                  },
                  "gemini-2.5-pro": {
                    "quotaInfo": {
                      "remainingFraction": 0.50
                    }
                  }
                }
              }
            }
        """.trimIndent()

        val snapshot = service.parseQuotaFromOfficialCatalogJson(account, mockCatalogJson)
        assertEquals("acc_1", snapshot.accountId)
        assertEquals("test@antigravity.ai", snapshot.email)
        assertEquals(2, snapshot.models.size)

        val claude = snapshot.models.first { it.id == "claude-3-7-sonnet" }
        assertEquals(85, claude.percentage)
        assertNotNull(claude.resetTimeEpochSeconds)

        val gemini = snapshot.models.first { it.id == "gemini-2.5-pro" }
        assertEquals(50, gemini.percentage)
    }

    @Test
    fun testCancellationPropagates() = runBlocking {
        val service = QuotaFetchService()
        val account = AccountInfo(
            id = "acc_1",
            profile = AccountProfile("test@antigravity.ai"),
            tokens = OAuthTokens("access", "refresh", 9999999999L)
        )
        val job = launch {
            cancel()
            service.fetchRemoteAccountQuota(account)
        }
        job.join()
        assertTrue(job.isCancelled)
    }

    @Test
    fun testFormatRawErrorResponse() {
        val service = QuotaFetchService()
        val compactJson = """{"error":{"code":403,"message":"Verify your account to continue.","status":"PERMISSION_DENIED","details":[{"reason":"VALIDATION_REQUIRED"}]}}"""
        val formatted = service.formatRawErrorResponse(compactJson)
        assertTrue(formatted.contains("\n"))
        assertTrue(formatted.contains("\"code\": 403"))
        assertTrue(formatted.contains("\"message\": \"Verify your account to continue.\""))
        assertTrue(formatted.contains("\"reason\": \"VALIDATION_REQUIRED\""))
        assertFalse(formatted.contains("Google 提示需安全验证"))

        val plainText = "Custom upstream 403 forbidden error text"
        assertEquals(plainText, service.formatRawErrorResponse(plainText))

        assertEquals("HTTP 403 Forbidden", service.formatRawErrorResponse(""))
        assertEquals("HTTP 403 Forbidden", service.formatRawErrorResponse("   "))
    }
}

