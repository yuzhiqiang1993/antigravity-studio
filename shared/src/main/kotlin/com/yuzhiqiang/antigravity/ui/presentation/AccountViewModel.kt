package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

/**
 * 账号管理 ViewModel —— 从 AppViewModel 拆分。
 *
 * 负责 OAuth 认证、账号切换、配额刷新、接力换号和 Claude 检测。
 * 内部委托给 AccountDelegate 完成实际操作，
 * 运行态由 AppRuntime 统一持有，页面不重复创建后台任务。
 */
class AccountViewModel(private val runtime: AppRuntime) : ViewModel() {
    val configStore = runtime.configStore
    val accountStore = runtime.accountStore
    val googleAuthService = runtime.googleAuthService
    val accountPoolManager = runtime.accountPoolManager
    val quotaFetchService = runtime.quotaFetchService
    val hotSwitchCoordinator = runtime.hotSwitchCoordinator
    val tokenRenewalManager = runtime.tokenRenewalManager
    val quotaPoller = runtime.quotaPoller
    val config = runtime.config
    val actualProxyPort = runtime.actualProxyPort
    val appCliActiveEmail = runtime.appCliActiveEmail
    val appActiveEmail get() = appCliActiveEmail
    val cliActiveEmail get() = appCliActiveEmail
    val ideActiveEmail = runtime.ideActiveEmail
    val isAccountSwitching = runtime.isAccountSwitching
    val isOAuthAuthorizing = runtime.isOAuthAuthorizing
    val oauthAuthUrl = runtime.oauthAuthUrl
    val accounts = accountStore.accountsState
    val accountLoadError = accountStore.loadError
    val activeAccount = accountStore.activeAccountState
    val cliActiveAccount = accountStore.activeAccountState
    val ideActiveAccount = hotSwitchCoordinator.ideActiveAccount
    val accountQuotas get() = quotaPoller.quotaSnapshots
    val isRefreshingQuotas get() = quotaPoller.isRefreshing
    val refreshingAccountIds get() = quotaPoller.refreshingAccountIds
    val hostServingAccounts = accountPoolManager.hostServingAccounts
    val allServingAccountIds = accountPoolManager.allServingAccountIds
    val sessionServingAccounts = accountPoolManager.sessionServingAccounts
    val sessions = runtime.sessionRepository.sessionsFlow
    val claudeScreeningService get() = runtime.claudeScreeningService
    val accountDelegate = runtime.accountDelegate

    private val s get() = com.yuzhiqiang.antigravity.i18n.I18nManager.strings

    val isAccountPoolRelayEnabled: Boolean
        get() = configStore.currentConfig.accountPoolRelayConfig.enabled

    // --- 账号操作方法 ---

    fun startGoogleOAuthFlow(openBrowserDirectly: Boolean = true, onFinished: ((Boolean) -> Unit)? = null) =
        accountDelegate.startGoogleOAuthFlow(openBrowserDirectly, onFinished)

    fun importAccountViaRefreshToken(token: String, onFinished: ((Boolean) -> Unit)? = null) =
        accountDelegate.importAccountViaRefreshToken(token, onFinished)

    fun switchAccount(
        targetAccount: AccountInfo,
        applyToIde: Boolean = true,
        applyToAppCli: Boolean = true,
        restartIde: Boolean = true,
        restartApp: Boolean = true
    ) = accountDelegate.switchAccount(targetAccount, applyToIde, applyToAppCli, restartIde, restartApp)

    fun setActiveAccount(idOrEmail: String) = accountDelegate.setActiveAccount(idOrEmail)
    fun removeAccount(idOrEmail: String) = accountDelegate.removeAccount(idOrEmail)
    fun refreshAccountTokens(email: String) = accountDelegate.refreshAccountTokens(email)
    fun updateAccountNote(id: String, note: String?) = accountDelegate.updateAccountNote(id, note)
    fun togglePinAccount(id: String) = accountDelegate.togglePinAccount(id)
    fun cleanInvalidAccounts() = accountDelegate.cleanInvalidAccounts()
    fun exportAccountsJson(): String = accountDelegate.exportAccountsJson()
    fun importAccountsBatch(rawText: String, onFinished: ((successCount: Int, failedCount: Int) -> Unit)? = null) =
        accountDelegate.importAccountsBatch(rawText, onFinished)
    fun submitManualOAuthCallback(callbackUrl: String): Boolean = accountDelegate.submitManualOAuthCallback(callbackUrl)
    fun cancelOAuthFlow() = accountDelegate.cancelOAuthFlow()
    fun updateQuotaRefreshConfig(enabled: Boolean, activeIntervalSec: Int, backgroundIntervalSec: Int) =
        accountDelegate.updateQuotaRefreshConfig(enabled, activeIntervalSec, backgroundIntervalSec)
    fun updateAccountProxyConfig(accountId: String, proxyConfig: com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig?) =
        accountDelegate.updateAccountProxyConfig(accountId, proxyConfig)

    fun syncHostAccounts(): Job = accountDelegate.syncHostAccounts()
    fun onWindowFocusGained() = accountDelegate.onWindowFocusGained()
    fun currentHostActiveAccounts(): List<AccountInfo> = accountDelegate.currentHostActiveAccounts()

    fun getTopRelayBackupAccounts(hostAccountId: String? = null): List<AccountInfo> =
        accountPoolManager.getTopRelayBackupAccounts(hostAccountId)

    // --- 配额方法 ---
    fun refreshAllQuotas(isManual: Boolean = true) = accountDelegate.refreshAllQuotas(isManual = isManual)
    fun refreshSingleAccountQuota(accountId: String, isManual: Boolean = true) =
        accountDelegate.refreshSingleAccountQuota(accountId, isManual = isManual)

    // --- 接力方法 ---
    fun saveAccountPoolRelayConfig(relayConfig: AccountPoolRelayConfig) = runtime.saveRelayConfig { relayConfig }
    fun toggleAccountPoolRelay(enabled: Boolean) = runtime.saveRelayConfig { it.copy(enabled = enabled) }
    fun updateRelayStrategy(strategy: AccountPoolRelayStrategy) = runtime.saveRelayConfig { it.copy(strategy = strategy) }

    fun resetRelayToHostActive() {
        accountPoolManager.resetToHostActive()
        quotaPoller.refreshActiveAccountsNow()
        UiEventBus.showNotice(s.accountsRelayAutomaticRestored, NoticeKind.INFO)
    }

    // --- 账号切换默认设置 ---
    fun updateDefaultSwitchTarget(target: String) {
        viewModelScope.launch(Dispatchers.IO) {
            configStore.updateConfig { current ->
                current.copy(defaultSwitchTarget = target)
            }
        }
    }

    fun saveLastSwitchChoice(applyToIde: Boolean, applyToAppCli: Boolean) {
        viewModelScope.launch(Dispatchers.IO) {
            configStore.updateConfig { current ->
                current.copy(
                    defaultSwitchTarget = com.yuzhiqiang.antigravity.domain.model.DefaultSwitchTarget.REMEMBER_LAST.value,
                    lastSwitchApplyToIde = applyToIde,
                    lastSwitchApplyToAppCli = applyToAppCli
                )
            }
        }
    }

    // --- Claude 检测 ---
    fun fetchOfficialClaudeModels(account: AccountInfo? = null): Job {
        return viewModelScope.launch(Dispatchers.IO) {
            val res = claudeScreeningService.fetchOfficialClaudeModels(account)
            if (res.isFailure) {
                val err = res.exceptionOrNull()?.message ?: s.commonFetchFailed
                UiEventBus.showNotice(s.claudeModelFetchFailed(err), NoticeKind.ERROR)
            } else {
                val count = res.getOrDefault(emptyList()).size
                if (count > 0) {
                    UiEventBus.showNotice(s.claudeModelSyncSuccess(count), NoticeKind.SUCCESS)
                } else {
                    UiEventBus.showNotice(s.claudeModelSyncEmpty, NoticeKind.WARNING)
                }
            }
        }
    }

    fun startClaudeScreening(
        accounts: List<AccountInfo>,
        selectedModels: List<com.yuzhiqiang.antigravity.services.account.ClaudeModelOption>,
        rounds: Int
    ) {
        claudeScreeningService.startScreening(
            scope = runtime.scope,
            accounts = accounts,
            selectedModels = selectedModels,
            rounds = rounds,
            onComplete = { successCount, _ ->
                val msg = if (successCount > 0) {
                    s.claudeScreeningCompleteSuccess(successCount)
                } else {
                    s.claudeScreeningCompleteNone
                }
                UiEventBus.showNotice(msg, if (successCount > 0) NoticeKind.SUCCESS else NoticeKind.WARNING)
            }
        )
    }

    fun stopClaudeScreening() {
        claudeScreeningService.stopScreening()
        UiEventBus.showNotice(s.claudeScreeningStopped, NoticeKind.INFO)
    }

}
