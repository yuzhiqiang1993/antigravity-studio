package com.yuzhiqiang.antigravity.ui.components

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.i18n.StringsZh
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class AccountAnomalyDiagnosticMapperTest {

    private val strings = StringsZh

    private fun createTestAccount(
        status: AccountStatus = AccountStatus.STANDBY,
        lastError: String? = null
    ): AccountInfo {
        return AccountInfo(
            id = "acc_test_123",
            profile = AccountProfile(email = "test@example.com", name = "Tester", tier = AccountTier.PRO),
            tokens = OAuthTokens("access", "refresh", 9999999999L),
            status = status,
            lastErrorMessage = lastError
        )
    }

    @Test
    fun testExtractVerificationUrlFromDirectValidationUrlKey() {
        val json = """{"validation_url": "https://accounts.google.com/challenge?id=123\u0026flow=test"}"""
        val url = extractVerificationUrl(json)
        assertEquals("https://accounts.google.com/challenge?id=123&flow=test", url)
    }

    @Test
    fun testExtractVerificationUrlFromCamelCaseKey() {
        val json = """{"nested": {"validationUrl": "https://accounts.google.com/signin/v2"}}"""
        val url = extractVerificationUrl(json)
        assertEquals("https://accounts.google.com/signin/v2", url)
    }

    @Test
    fun testExtractVerificationUrlFromVerifyUrlKey() {
        val json = """{"error": {"details": [{"verify_url": "https://accounts.google.com/verify"}]}}"""
        val url = extractVerificationUrl(json)
        assertEquals("https://accounts.google.com/verify", url)
    }

    @Test
    fun testExtractVerificationUrlFromDetailsLinksSkippingSupportUrl() {
        val json = """
            {
              "error": {
                "details": [
                  {
                    "links": [
                      {
                        "url": "https://support.google.com/cloud/answer/123",
                        "description": "Learn more"
                      },
                      {
                        "url": "https://accounts.google.com/signin/challenge?token=abc",
                        "description": "Verify account"
                      }
                    ]
                  }
                ]
              }
            }
        """.trimIndent()
        val url = extractVerificationUrl(json)
        assertEquals("https://accounts.google.com/signin/challenge?token=abc", url)
    }

    @Test
    fun testExtractVerificationUrlRegexFallbackOnBrokenJson() {
        val brokenJson = """Error: {"validation_url": "https://accounts.google.com/reauth?token=xyz", unclosed..."""
        val url = extractVerificationUrl(brokenJson)
        assertEquals("https://accounts.google.com/reauth?token=xyz", url)
    }

    @Test
    fun testExtractVerificationUrlAccountsUrlRegexFallback() {
        val text = "Please visit https://accounts.google.com/signin/continue?flowName=xyz to complete verification."
        val url = extractVerificationUrl(text)
        assertEquals("https://accounts.google.com/signin/continue?flowName=xyz", url)
    }

    @Test
    fun testExtractVerificationUrlAccountsUrlWithTrailingPunctuation() {
        val textWithDot = "Please visit https://accounts.google.com/signin/challenge."
        assertEquals("https://accounts.google.com/signin/challenge", extractVerificationUrl(textWithDot))

        val textWithParenthesis = "Security alert (see https://accounts.google.com/signin/challenge)"
        assertEquals("https://accounts.google.com/signin/challenge", extractVerificationUrl(textWithParenthesis))

        val textWithSemicolon = "Please visit https://accounts.google.com/signin/challenge; then retry."
        assertEquals("https://accounts.google.com/signin/challenge", extractVerificationUrl(textWithSemicolon))
    }

    @Test
    fun testExtractVerificationUrlBlankReturnsNull() {
        assertNull(extractVerificationUrl(""))
        assertNull(extractVerificationUrl("   "))
        assertNull(extractVerificationUrl("Internal Server Error without url"))
    }

    @Test
    fun testResolveAccountAnomalyPrioritizesExpiredTokenOverForbidden() {
        val account = createTestAccount(status = AccountStatus.EXPIRED)
        val snapshot = AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            isForbidden = true,
            isError = false,
            errorMessage = "HTTP 401 Unauthorized token expired"
        )
        val anomaly = resolveAccountAnomaly(account, snapshot, strings)
        assertNotNull(anomaly)
        assertEquals("失效", anomaly.badgeLabel)
        assertTrue(anomaly.title.contains("401"))
    }

    @Test
    fun testResolveAccountAnomalyDowngradesForbiddenToErrorWhenNetworkTimeout() {
        val account = createTestAccount()
        val snapshot = AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            isForbidden = true,
            isError = true,
            errorMessage = "Connect to googleapis.com failed: SocketTimeoutException timed out"
        )
        val anomaly = resolveAccountAnomaly(account, snapshot, strings)
        assertNotNull(anomaly)
        assertEquals("异常", anomaly.badgeLabel)
        assertTrue(anomaly.title.contains("配额拉取异常"))
    }

    @Test
    fun testResolveAccountAnomalyStandbyAccountWithoutErrorsReturnsNull() {
        val account = createTestAccount(status = AccountStatus.STANDBY)
        val snapshot = AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            isForbidden = false,
            isError = false
        )
        val anomaly = resolveAccountAnomaly(account, snapshot, strings)
        assertNull(anomaly)
    }
}
