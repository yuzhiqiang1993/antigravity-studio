package com.yuzhiqiang.antigravity.studio.tray

import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.i18n.Strings

/**
 * 托盘图标 Tooltip 派生与格式化辅助工具。
 *
 * 负责根据当前账号号池中继策略、中继状态及活动账号派生最准确的托盘提示文案，
 * 将状态派生与策略判断逻辑从宿主入口中收敛隔离。
 */
object AppTrayTooltipSupport {

    /**
     * 根据号池中继配置与当前活跃账号计算托盘提示文本。
     */
    fun computeTooltip(
        relayConfig: AccountPoolRelayConfig,
        servingAccountId: String?,
        activeAccount: AccountInfo?,
        accounts: List<AccountInfo>,
        strings: Strings = I18nManager.strings
    ): String {
        val isRelayEnabled = relayConfig.enabled
        val strategy = relayConfig.strategy
        val hostAccount = activeAccount ?: accounts.firstOrNull()
        val isFailoverRelaying = isRelayEnabled &&
                strategy == AccountPoolRelayStrategy.FAILOVER_RELAY &&
                servingAccountId != null && servingAccountId != hostAccount?.id
        val servingAccount = accounts.firstOrNull { it.id == servingAccountId }

        return when {
            isFailoverRelaying && servingAccount != null -> {
                strings.trayTooltipRelaying(servingAccount.email, hostAccount?.email ?: "--")
            }
            isRelayEnabled && strategy == AccountPoolRelayStrategy.RESET_FIRST -> {
                strings.trayTooltipExpiring(servingAccount?.email ?: hostAccount?.email ?: "--", hostAccount?.email ?: "--")
            }
            isRelayEnabled && strategy == AccountPoolRelayStrategy.ROUND_ROBIN -> {
                strings.trayTooltipRoundRobin(servingAccount?.email ?: hostAccount?.email ?: "--", accounts.size)
            }
            isRelayEnabled && strategy == AccountPoolRelayStrategy.STICKY_SESSION -> {
                strings.trayTooltipSticky(servingAccount?.email ?: hostAccount?.email ?: "--", hostAccount?.email ?: "--")
            }
            hostAccount != null -> {
                strings.trayTooltipNormal(hostAccount.email)
            }
            else -> strings.appName
        }
    }

    /**
     * 响应式记忆托盘提示文本。
     */
    @Composable
    fun rememberTrayTooltip(
        relayConfig: AccountPoolRelayConfig,
        servingAccountId: String?,
        activeAccount: AccountInfo?,
        accounts: List<AccountInfo>,
        strings: Strings = I18nManager.strings
    ): String {
        return remember(relayConfig, servingAccountId, activeAccount, accounts, strings) {
            computeTooltip(
                relayConfig = relayConfig,
                servingAccountId = servingAccountId,
                activeAccount = activeAccount,
                accounts = accounts,
                strings = strings
            )
        }
    }
}
