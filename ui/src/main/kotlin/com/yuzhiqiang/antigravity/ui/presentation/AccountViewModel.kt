package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.contracts.app.account.AccountRepository
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy
import com.yuzhiqiang.antigravity.contracts.app.account.AccountPoolService
import com.yuzhiqiang.antigravity.contracts.app.account.ClaudeScreening
import com.yuzhiqiang.antigravity.contracts.app.account.AccountAuthenticationService
import com.yuzhiqiang.antigravity.contracts.app.account.AccountSwitchService
import com.yuzhiqiang.antigravity.contracts.app.account.TokenRenewalService
import com.yuzhiqiang.antigravity.contracts.app.account.QuotaService
import com.yuzhiqiang.antigravity.contracts.app.session.SessionRepository
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch

/**
 * 账号管理 ViewModel —— 从 AppViewModel 拆分。
 *
 * 负责 OAuth 认证、账号切换、配额刷新、接力换号和 Claude 检测。
 * 内部委托给 AccountDelegate 完成实际操作，支持通过 DI 容器直接构造注入。
 */
class AccountViewModel(
    val configStore: ConfigRepository,
    val accountStore: AccountRepository,
    val authenticationService: AccountAuthenticationService,
    val accountPoolService: AccountPoolService,
    val hotSwitchCoordinator: AccountSwitchService,
    val tokenRenewalManager: TokenRenewalService,
    val quotaService: QuotaService,
    val accountDelegate: AccountDelegate,
    val sessionRepository: SessionRepository,
    val claudeScreeningService: ClaudeScreening,
    val settingsService: com.yuzhiqiang.antigravity.contracts.app.settings.SettingsService? = null
) : ViewModel() {

    val accountPoolManager: AccountPoolService get() = accountPoolService

    val quotaPoller: QuotaService get() = quotaService

    fun resolveParentSessionId(sessionId: String?): String? =
        accountPoolService.resolveParentSessionId(sessionId)

    suspend fun testOutboundProxy(config: com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig): com.yuzhiqiang.antigravity.domain.model.OutboundProxyTestResult =
        settingsService?.testOutboundProxy(config) ?: com.yuzhiqiang.antigravity.domain.model.OutboundProxyTestResult(
            success = false,
            latencyMs = 0L,
            error = "Settings service not available"
        )

    val config = configStore.configState
    val appCliActiveEmail: StateFlow<String?> = accountDelegate.appCliActiveEmailFlow
    val appActiveEmail: StateFlow<String?> get() = appCliActiveEmail
    val cliActiveEmail: StateFlow<String?> get() = appCliActiveEmail
    val ideActiveEmail: StateFlow<String?> = accountDelegate.ideActiveEmailFlow
    val isAccountSwitching: StateFlow<Boolean> = accountDelegate.isAccountSwitchingFlow
    val isOAuthAuthorizing: StateFlow<Boolean> = accountDelegate.isOAuthAuthorizingFlow
    val oauthAuthUrl: StateFlow<String?> = accountDelegate.oauthAuthUrlFlow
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
    val sessions = sessionRepository.sessionsFlow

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

    fun getTopRelayBackupAccounts(hostAccountId: String? = null, modelId: String = "gemini"): List<AccountInfo> =
        accountPoolService.getTopRelayBackupAccounts(hostAccountId, modelId)

    fun isAccountRateLimited(accountId: String, family: String? = null): Boolean =
        accountPoolService.isAccountRateLimited(accountId, family)

    // --- 配额方法 ---
    fun refreshAllQuotas(isManual: Boolean = true) = accountDelegate.refreshAllQuotas(isManual = isManual)
    fun refreshSingleAccountQuota(accountId: String, isManual: Boolean = true) =
        accountDelegate.refreshSingleAccountQuota(accountId, isManual = isManual)

    // --- 接力方法 ---
    fun saveAccountPoolRelayConfig(relayConfig: AccountPoolRelayConfig): Job {
        return viewModelScope.launch(Dispatchers.IO) {
            configStore.updateConfig { it.copy(accountPoolRelayConfig = relayConfig) }
            UiEventBus.showNotice(com.yuzhiqiang.antigravity.i18n.I18nManager.strings.accountsRelayConfigSaved, NoticeKind.SUCCESS)
        }
    }

    fun toggleAccountPoolRelay(enabled: Boolean): Job {
        return viewModelScope.launch(Dispatchers.IO) {
            try {
                val wasEnabled = configStore.currentConfig.accountPoolRelayConfig.enabled
                configStore.updateConfig { current ->
                    current.copy(accountPoolRelayConfig = current.accountPoolRelayConfig.copy(enabled = enabled))
                }
                val s = com.yuzhiqiang.antigravity.i18n.I18nManager.strings
                val notice = if (!wasEnabled && enabled) s.accountsRelayEnabledNotice else s.accountsRelayDisabledNotice
                UiEventBus.showNotice(notice, NoticeKind.SUCCESS)
            } catch (cancelled: kotlinx.coroutines.CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                com.yuzhiqiang.antigravity.logging.AppLog.w("Settings/Save", error) { "保存接力配置失败" }
                UiEventBus.showNotice(error.message ?: com.yuzhiqiang.antigravity.i18n.I18nManager.strings.commonUnknown, NoticeKind.ERROR)
            }
        }
    }

    fun updateRelayStrategy(strategy: AccountPoolRelayStrategy): Job {
        return viewModelScope.launch(Dispatchers.IO) {
            try {
                configStore.updateConfig { current ->
                    current.copy(accountPoolRelayConfig = current.accountPoolRelayConfig.copy(strategy = strategy))
                }
                UiEventBus.showNotice(com.yuzhiqiang.antigravity.i18n.I18nManager.strings.accountsRelayConfigSaved, NoticeKind.SUCCESS)
            } catch (cancelled: kotlinx.coroutines.CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                com.yuzhiqiang.antigravity.logging.AppLog.w("Settings/Save", error) { "保存接力策略失败" }
                UiEventBus.showNotice(error.message ?: com.yuzhiqiang.antigravity.i18n.I18nManager.strings.commonUnknown, NoticeKind.ERROR)
            }
        }
    }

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
        selectedModels: List<com.yuzhiqiang.antigravity.domain.model.account.ClaudeModelOption>,
        rounds: Int
    ) {
        claudeScreeningService.startScreening(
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
