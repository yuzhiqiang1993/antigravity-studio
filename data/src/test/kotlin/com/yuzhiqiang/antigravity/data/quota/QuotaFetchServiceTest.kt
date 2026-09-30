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

    @Test
    fun testIsGoogleValidationChallenge() {
        val service = QuotaFetchService()

        // 1. Google 官方风控 JSON：包含 VALIDATION_REQUIRED
        val googleChallengeJson1 = """
            {
              "error": {
                "code": 403,
                "message": "Verify your account to continue.",
                "status": "PERMISSION_DENIED",
                "details": [
                  {
                    "reason": "VALIDATION_REQUIRED"
                  }
                ]
              }
            }
        """.trimIndent()
        assertTrue(service.isGoogleValidationChallenge(googleChallengeJson1))

        // 2. Google 官方风控 JSON：包含 accounts.google.com
        val googleChallengeJson2 = """
            {
              "error": {
                "code": 403,
                "message": "Challenge required",
                "details": [
                  {
                    "url": "https://accounts.google.com/signin/continue?sarp=1"
                  }
                ]
              }
            }
        """.trimIndent()
        assertTrue(service.isGoogleValidationChallenge(googleChallengeJson2))

        // 3. 常见 Cloudflare / 代理网关 HTML 403 页面：必须被排除
        val cloudflareHtml = """
            <!DOCTYPE html>
            <html lang="en">
            <head><title>403 Forbidden</title></head>
            <body><p>Cloudflare error: Access denied</p></body>
            </html>
        """.trimIndent()
        assertFalse(service.isGoogleValidationChallenge(cloudflareHtml))

        val nginxHtml = "<html><head><title>403 Forbidden</title></head><body><center><h1>403 Forbidden</h1></center></body></html>"
        assertFalse(service.isGoogleValidationChallenge(nginxHtml))

        // 4. 普通非 Google 403 JSON 或纯文本：必须被排除
        val genericJson = """{"error":{"code":403,"message":"IP restricted by proxy"}}"""
        assertFalse(service.isGoogleValidationChallenge(genericJson))

        val genericText = "403 Forbidden: proxy connection denied"
        assertFalse(service.isGoogleValidationChallenge(genericText))

        // 5. 巧合包含 accounts.google.com 的代理/网关拦截报错：绝不能误判为 Google 挑战！
        val proxyPlainTextWithGoogleUrl = "403 Forbidden: Transparent proxy failed to reach accounts.google.com"
        assertFalse(service.isGoogleValidationChallenge(proxyPlainTextWithGoogleUrl), "包含 accounts.google.com 的纯文本代理报错不得被判定为 Google 挑战")

        val proxyJsonWithGoogleUrl = """{"error":"Connection to accounts.google.com timed out","status":403}"""
        assertFalse(service.isGoogleValidationChallenge(proxyJsonWithGoogleUrl), "包含 accounts.google.com 但非 Google 风控结构的代理 JSON 不得被判定为挑战")

        // 6. 包含 validation_url 键的 Google PA 挑战 JSON
        val validationUrlJson = """{"error":{"code":403,"details":[{"metadata":{"validation_url":"https://accounts.google.com/signin/v2/challenge"}}]}}"""
        assertTrue(service.isGoogleValidationChallenge(validationUrlJson))

        // 7. 空串或空白：必须被排除
        assertFalse(service.isGoogleValidationChallenge(""))
        assertFalse(service.isGoogleValidationChallenge("   "))
    }
}

