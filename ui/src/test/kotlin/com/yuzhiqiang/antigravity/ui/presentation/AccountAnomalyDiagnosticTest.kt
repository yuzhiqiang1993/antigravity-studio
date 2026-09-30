package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.isCredentialExpired
import com.yuzhiqiang.antigravity.domain.model.quota.isNetworkError
import com.yuzhiqiang.antigravity.domain.model.quota.isPendingVerification
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.components.resolveAccountAnomaly
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class AccountAnomalyDiagnosticTest {

    private val s = StringsZh

    private fun createAccount(
        id: String = "acc_test",
        email: String = "demo027@lab.test",
        status: AccountStatus = AccountStatus.STANDBY
    ): AccountInfo {
        return AccountInfo(
            id = id,
            profile = AccountProfile(email = email, name = "Tester", tier = AccountTier.PRO),
            tokens = OAuthTokens(
                accessToken = "valid_token",
                refreshToken = "valid_refresh",
                expiryTimestamp = System.currentTimeMillis() / 1000L + 3600L
            ),
            status = status
        )
    }

    @Test
    fun testForbiddenAccountDiagnosis() {
        val account = createAccount(email = "demo038@lab.test")
        val snapshot = AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            isForbidden = true,
            isError = false,
            errorMessage = """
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
        )

        val anomaly = resolveAccountAnomaly(account, snapshot, s)
        assertNotNull(anomaly)
        assertEquals("待验证", anomaly.badgeLabel)
        assertTrue(anomaly.title.contains("403 Forbidden"))
        assertTrue(anomaly.rawError.contains("VALIDATION_REQUIRED"))
        assertTrue(anomaly.suggestion.contains("Antigravity"))
        assertTrue(anomaly.suggestion.contains("刷新") || anomaly.suggestion.contains("重新添加"))
    }

    @Test
    fun testForbiddenAccountWithoutExplicitMessageFallback() {
        val account = createAccount(email = "demo043@lab.test")
        val snapshot = AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            isForbidden = true,
            isError = false,
            errorMessage = null
        )

        val anomaly = resolveAccountAnomaly(account, snapshot, s)
        assertNotNull(anomaly)
        assertEquals("待验证", anomaly.badgeLabel)
        assertEquals("HTTP 403 Forbidden", anomaly.rawError)
        assertTrue(anomaly.suggestion.contains("Antigravity"))
    }

    @Test
    fun testExpiredAccountDiagnosis() {
        val account = createAccount(status = AccountStatus.EXPIRED)
        val snapshot = AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            isForbidden = false,
            isError = false
        )

        val anomaly = resolveAccountAnomaly(account, snapshot, s)
        assertNotNull(anomaly)
        assertEquals("失效", anomaly.badgeLabel)
        assertTrue(anomaly.title.contains("401"))
        assertTrue(anomaly.suggestion.contains("Antigravity") || anomaly.suggestion.contains("重新"))
    }

    @Test
    fun testErrorAccountDiagnosis() {
        val account = createAccount(status = AccountStatus.ERROR)
        val snapshot = AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            isForbidden = false,
            isError = true,
            errorMessage = "Connect to cloudcode-pa.googleapis.com failed: timed out"
        )

        val anomaly = resolveAccountAnomaly(account, snapshot, s)
        assertNotNull(anomaly)
        assertEquals("异常", anomaly.badgeLabel)
        assertTrue(anomaly.title.contains("配额拉取异常"))
        assertTrue(anomaly.rawError.contains("timed out"))
        assertTrue(anomaly.suggestion.contains("网络") || anomaly.suggestion.contains("代理"))
    }

    @Test
    fun testNormalAccountHasNoAnomaly() {
        val account = createAccount(status = AccountStatus.ACTIVE)
        val snapshot = AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            isForbidden = false,
            isError = false,
            errorMessage = null
        )

        val anomaly = resolveAccountAnomaly(account, snapshot, s)
        assertNull(anomaly)
    }

    @Test
    fun testEnglishLocalizationForAnomaly() {
        val enStrings = com.yuzhiqiang.antigravity.i18n.StringsEn
        val account = createAccount(email = "demo038@lab.test")
        val snapshot = AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            isForbidden = true,
            isError = false,
            errorMessage = """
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
        )

        val anomaly = resolveAccountAnomaly(account, snapshot, enStrings)
        assertNotNull(anomaly)
        assertEquals("Pending Verification", anomaly.badgeLabel)
        assertEquals("Account Verification Required (403 Forbidden)", anomaly.title)
        assertTrue(anomaly.suggestion.contains("Antigravity"))
        assertTrue(anomaly.suggestion.contains("refresh") || anomaly.suggestion.contains("re-add"))
    }

    @Test
    fun testExtractVerificationUrlFromLinks() {
        val rawJson = """
            {
              "error": {
                "code": 403,
                "message": "Verify your account to continue.",
                "status": "PERMISSION_DENIED",
                "details": [
                  {
                    "@type": "type.googleapis.com/google.rpc.ErrorInfo",
                    "reason": "VALIDATION_REQUIRED",
                    "domain": "googleapis.com",
                    "metadata": {
                      "consumer": "projects/123456",
                      "service": "cloudaicompanion.googleapis.com"
                    }
                  },
                  {
                    "@type": "type.googleapis.com/google.rpc.Help",
                    "links": [
                      {
                        "description": "Verify your account",
                        "url": "https://accounts.google.com/signin/continue?sarp=1&scc=1&plt=AK1nsu...\u0026flowName=GlifWebSignIn\u0026authuser"
                      },
                      {
                        "description": "Learn more",
                        "url": "https://support.google.com/accounts?p=al_alert"
                      }
                    ]
                  }
                ]
              }
            }
        """.trimIndent()

        val extracted = com.yuzhiqiang.antigravity.ui.components.extractVerificationUrl(rawJson)
        assertNotNull(extracted)
        assertTrue(extracted.startsWith("https://accounts.google.com/signin/continue?"))
        assertTrue(extracted.contains("flowName=GlifWebSignIn"))
        assertFalse(extracted.contains("support.google.com"))

        val account = createAccount(email = "demo043@lab.test")
        val snapshot = AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            isForbidden = true,
            isError = false,
            errorMessage = rawJson
        )
        val anomaly = resolveAccountAnomaly(account, snapshot, s)
        assertNotNull(anomaly)
        assertEquals(extracted, anomaly.verificationUrl)
    }

    @Test
    fun testExtractVerificationUrlFromMetadata() {
        val rawJson = """
            {
              "error": {
                "code": 403,
                "message": "Verify your account to continue.",
                "details": [
                  {
                    "reason": "VALIDATION_REQUIRED",
                    "metadata": {
                      "validation_url": "https://accounts.google.com/signin/v2/challenge?flowName=GlifWebSignIn"
                    }
                  }
                ]
              }
            }
        """.trimIndent()

        val extracted = com.yuzhiqiang.antigravity.ui.components.extractVerificationUrl(rawJson)
        assertEquals("https://accounts.google.com/signin/v2/challenge?flowName=GlifWebSignIn", extracted)
    }

    @Test
    fun testExtractVerificationUrlFromGoogleCloudCodePayload() {
        val rawJson = """
            {
              "error": {
                "code": 403,
                "message": "Verify your account to continue.",
                "status": "PERMISSION_DENIED",
                "details": [
                  {
                    "@type": "type.googleapis.com/google.rpc.ErrorInfo",
                    "reason": "VALIDATION_REQUIRED",
                    "domain": "cloudcode-pa.googleapis.com",
                    "metadata": {
                      "validation_error_message": "Verify your account to continue.",
                      "validation_url_link_text": "Verify your account",
                      "validation_url": "https://accounts.google.com/signin/continue?sarp=1\u0026scc=1\u0026continue=https://developers.google.com/gemini-code-assist/auth/auth_success_gemini\u0026plt=synthetic-verification-value"
                    }
                  }
                ]
              }
            }
        """.trimIndent()

        val extracted = com.yuzhiqiang.antigravity.ui.components.extractVerificationUrl(rawJson)
        assertNotNull(extracted)
        assertEquals(
            "https://accounts.google.com/signin/continue?sarp=1&scc=1&continue=https://developers.google.com/gemini-code-assist/auth/auth_success_gemini&plt=synthetic-verification-value",
            extracted
        )
    }

    @Test
    fun testExtractVerificationUrlReturnsNullWhenNoUrl() {
        val genericError = """{"error":{"code":403,"message":"Permission Denied"}}"""
        assertNull(com.yuzhiqiang.antigravity.ui.components.extractVerificationUrl(genericError))
        assertNull(com.yuzhiqiang.antigravity.ui.components.extractVerificationUrl(""))
    }

    @Test
    fun testExpiredTakesPrecedenceOverForbidden() {
        // 当账号凭据失效 (401) 时，即使历史快照包含 isForbidden = true，也必须优先展示“失效”
        val account = createAccount(status = AccountStatus.EXPIRED)
        val snapshot = AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            isForbidden = true,
            isError = false,
            errorMessage = "HTTP 401 Unauthorized: token expired"
        )

        val anomaly = resolveAccountAnomaly(account, snapshot, s)
        assertNotNull(anomaly)
        assertEquals("失效", anomaly.badgeLabel, "401 失效必须优先于历史受限/待验证标记")
        assertTrue(anomaly.title.contains("401"), "弹窗标题应为 401 失效")
    }

    @Test
    fun testNetworkTimeoutInForbiddenSnapshotDegradesToError() {
        // 当快照残留 isForbidden = true 但错误信息为网络超时时，语义守卫必须降级为“异常”
        val account = createAccount(email = "test@example.com")
        val snapshot = AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            isForbidden = true,
            isError = false,
            errorMessage = "Connect to cloudcode-pa.googleapis.com failed: SocketTimeoutException: timed out"
        )

        val anomaly = resolveAccountAnomaly(account, snapshot, s)
        assertNotNull(anomaly)
        assertEquals("异常", anomaly.badgeLabel, "包含 timed out 的快照不得展示为待验证")
        assertTrue(anomaly.title.contains("配额拉取异常"), "应展示配额拉取异常")
        assertTrue(anomaly.suggestion.contains("网络") || anomaly.suggestion.contains("代理"), "应引导检查网络或代理")
    }

    @Test
    fun testForbiddenChallengeWithTokenParameterIsNotMistakenForExpired() {
        // 403 挑战 JSON 的验证 URL 中通常包含 token 参数，绝不能因此被误判为 401 失效！
        val account = createAccount(email = "challenge@example.com")
        val snapshot = AccountQuotaSnapshot(
            accountId = account.id,
            email = account.email,
            isForbidden = true,
            isError = false,
            errorMessage = """
                {
                  "error": {
                    "code": 403,
                    "message": "Verify your account to continue.",
                    "status": "PERMISSION_DENIED",
                    "details": [
                      {
                        "reason": "VALIDATION_REQUIRED",
                        "metadata": {
                          "validation_url": "https://accounts.google.com/signin/v2/challenge?flowName=GlifWebSignIn&token=AIzbSyDemoToken123"
                        }
                      }
                    ]
                  }
                }
            """.trimIndent()
        )

        val anomaly = resolveAccountAnomaly(account, snapshot, s)
        assertNotNull(anomaly)
        assertEquals("待验证", anomaly.badgeLabel, "包含 token URL 参数的 403 挑战必须判定为待验证，不得误判为失效")
        assertTrue(anomaly.title.contains("403 Forbidden"), "弹窗标题应为 403 Forbidden")
        assertEquals(
            "https://accounts.google.com/signin/v2/challenge?flowName=GlifWebSignIn&token=AIzbSyDemoToken123",
            anomaly.verificationUrl
        )
    }

    @Test
    fun testIsPendingVerificationProperty() {
        val normal = AccountQuotaSnapshot("1", "a@test.com", isForbidden = false)
        assertFalse(normal.isPendingVerification)
        assertFalse(normal.isNetworkError)

        val realForbidden = AccountQuotaSnapshot(
            "2", "b@test.com", isForbidden = true,
            errorMessage = """{"error":{"code":403,"details":[{"reason":"VALIDATION_REQUIRED"}]}}"""
        )
        assertTrue(realForbidden.isPendingVerification)
        assertFalse(realForbidden.isNetworkError)

        val dirtyTimeout = AccountQuotaSnapshot(
            "3", "c@test.com", isForbidden = true,
            errorMessage = "SocketTimeoutException: timed out"
        )
        assertFalse(dirtyTimeout.isPendingVerification, "网络超时快照即使 isForbidden=true 也不得判定为 isPendingVerification")
        assertTrue(dirtyTimeout.isNetworkError)

        val expired = AccountQuotaSnapshot(
            "4", "d@test.com", isForbidden = true,
            errorMessage = "HTTP 401 Unauthorized: Access Token 已失效"
        )
        assertFalse(expired.isPendingVerification, "401 凭据失效即使残留 isForbidden 也不得判定为 isPendingVerification")
        assertTrue(expired.isCredentialExpired)
    }
}
