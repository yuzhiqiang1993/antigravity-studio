package com.yuzhiqiang.antigravity.studio.tray

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.i18n.I18nManager
import kotlin.test.Test
import kotlin.test.assertEquals

class AppTrayTooltipSupportTest {

    private val strings = I18nManager.strings

    private fun createAccount(id: String, email: String) = AccountInfo(
        id = id,
        profile = AccountProfile(name = id, email = email),
        tokens = OAuthTokens(accessToken = "access", refreshToken = "refresh", expiryTimestamp = 9999999999L)
    )

    private val account1 = createAccount("acc1", "primary@example.com")
    private val account2 = createAccount("acc2", "relay@example.com")
    private val account3 = createAccount("acc3", "backup@example.com")
    private val accountList = listOf(account1, account2, account3)

    @Test
    fun `test FAILOVER_RELAY strategy returns relaying tooltip when serving account differs from primary`() {
        val config = AccountPoolRelayConfig(
            enabled = true,
            strategy = AccountPoolRelayStrategy.FAILOVER_RELAY
        )

        val tooltip = AppTrayTooltipSupport.computeTooltip(
            relayConfig = config,
            servingAccountId = account2.id,
            activeAccount = account1,
            accounts = accountList,
            strings = strings
        )

        val expected = strings.trayTooltipRelaying(account2.email, account1.email)
        assertEquals(expected, tooltip)
    }

    @Test
    fun `test RESET_FIRST strategy returns expiring tooltip`() {
        val config = AccountPoolRelayConfig(
            enabled = true,
            strategy = AccountPoolRelayStrategy.RESET_FIRST
        )

        val tooltip = AppTrayTooltipSupport.computeTooltip(
            relayConfig = config,
            servingAccountId = account2.id,
            activeAccount = account1,
            accounts = accountList,
            strings = strings
        )

        val expected = strings.trayTooltipExpiring(account2.email, account1.email)
        assertEquals(expected, tooltip)
    }

    @Test
    fun `test ROUND_ROBIN strategy returns round robin tooltip with pool count`() {
        val config = AccountPoolRelayConfig(
            enabled = true,
            strategy = AccountPoolRelayStrategy.ROUND_ROBIN
        )

        val tooltip = AppTrayTooltipSupport.computeTooltip(
            relayConfig = config,
            servingAccountId = account2.id,
            activeAccount = account1,
            accounts = accountList,
            strings = strings
        )

        val expected = strings.trayTooltipRoundRobin(account2.email, accountList.size)
        assertEquals(expected, tooltip)
    }

    @Test
    fun `test STICKY_SESSION strategy returns sticky tooltip`() {
        val config = AccountPoolRelayConfig(
            enabled = true,
            strategy = AccountPoolRelayStrategy.STICKY_SESSION
        )

        val tooltip = AppTrayTooltipSupport.computeTooltip(
            relayConfig = config,
            servingAccountId = account2.id,
            activeAccount = account1,
            accounts = accountList,
            strings = strings
        )

        val expected = strings.trayTooltipSticky(account2.email, account1.email)
        assertEquals(expected, tooltip)
    }

    @Test
    fun `test normal tooltip when relay is disabled or failover is serving primary account`() {
        val disabledConfig = AccountPoolRelayConfig(
            enabled = false,
            strategy = AccountPoolRelayStrategy.FAILOVER_RELAY
        )

        val tooltipDisabled = AppTrayTooltipSupport.computeTooltip(
            relayConfig = disabledConfig,
            servingAccountId = null,
            activeAccount = account1,
            accounts = accountList,
            strings = strings
        )
        assertEquals(strings.trayTooltipNormal(account1.email), tooltipDisabled)

        val failoverConfig = AccountPoolRelayConfig(
            enabled = true,
            strategy = AccountPoolRelayStrategy.FAILOVER_RELAY
        )
        val tooltipSameAccount = AppTrayTooltipSupport.computeTooltip(
            relayConfig = failoverConfig,
            servingAccountId = account1.id,
            activeAccount = account1,
            accounts = accountList,
            strings = strings
        )
        assertEquals(strings.trayTooltipNormal(account1.email), tooltipSameAccount)
    }

    @Test
    fun `test fallback to appName when accounts list is empty and no active account`() {
        val config = AccountPoolRelayConfig(
            enabled = false,
            strategy = AccountPoolRelayStrategy.FAILOVER_RELAY
        )

        val tooltip = AppTrayTooltipSupport.computeTooltip(
            relayConfig = config,
            servingAccountId = null,
            activeAccount = null,
            accounts = emptyList(),
            strings = strings
        )

        assertEquals(strings.appName, tooltip)
    }
}
