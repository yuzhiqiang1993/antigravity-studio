package com.yuzhiqiang.antigravity.domain.model.account

import kotlin.test.Test
import kotlin.test.assertEquals

class AccountSwitchReportTest {
    @Test
    fun onlyConfirmedAndConfiguredTargetsAreApplied() {
        AccountSwitchTargetStatus.entries.forEach { status ->
            val result = AccountSwitchTargetResult(status)
            assertEquals(status == AccountSwitchTargetStatus.CONFIRMED, result.isConfirmed)
            assertEquals(status in setOf(AccountSwitchTargetStatus.CONFIRMED,
                AccountSwitchTargetStatus.CONFIGURED), result.isApplied)
        }
    }

    @Test
    fun overallStatusPreservesErrorAndWarningPrecedence() {
        val account = AccountInfo("test", AccountProfile("test@example.com"), OAuthTokens("test", "test", 0))
        AccountSwitchTargetStatus.entries.forEach { ide ->
            AccountSwitchTargetStatus.entries.forEach { app ->
                val report = AccountSwitchReport(account.email, account,
                    AccountSwitchTargetResult(ide), AccountSwitchTargetResult(app), false, false)
                val expected = when {
                    ide == AccountSwitchTargetStatus.FAILED || app == AccountSwitchTargetStatus.FAILED ->
                        AccountSwitchOverallStatus.ERROR
                    listOf(ide, app).any { it in setOf(AccountSwitchTargetStatus.CONFIGURED,
                        AccountSwitchTargetStatus.PENDING_RESTART, AccountSwitchTargetStatus.NOT_AVAILABLE) } ->
                        AccountSwitchOverallStatus.WARNING
                    else -> AccountSwitchOverallStatus.SUCCESS
                }
                assertEquals(expected, report.overallStatus, "$ide / $app")
            }
        }
    }
}
