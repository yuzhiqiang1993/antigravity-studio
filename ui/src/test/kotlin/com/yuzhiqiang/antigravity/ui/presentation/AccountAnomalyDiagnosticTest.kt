package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.components.resolveAccountAnomaly
import kotlin.test.Test
import kotlin.test.assertEquals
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
        assertEquals("受限", anomaly.badgeLabel)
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
        assertEquals("受限", anomaly.badgeLabel)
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
        assertEquals("Restricted", anomaly.badgeLabel)
        assertEquals("Account Restricted (403 Forbidden)", anomaly.title)
        assertTrue(anomaly.suggestion.contains("Antigravity"))
        assertTrue(anomaly.suggestion.contains("refresh") || anomaly.suggestion.contains("re-add"))
    }
}
