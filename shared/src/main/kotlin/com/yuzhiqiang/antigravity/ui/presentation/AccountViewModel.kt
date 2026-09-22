package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator
import com.yuzhiqiang.antigravity.services.auth.TokenRenewalManager
import com.yuzhiqiang.antigravity.services.quota.QuotaFetchService
import com.yuzhiqiang.antigravity.services.quota.QuotaPoller
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/**
 * 账号管理 ViewModel —— 从 AppViewModel 拆分。
 *
 * 负责 OAuth 认证、账号切换、配额刷新、接力换号和 Claude 检测。
 * 内部委托给 AccountDelegate 完成实际操作，
 * AccountDelegate 的 MutableStateFlows 由本 ViewModel 持有。
 */
class AccountViewModel(
    val configStore: ConfigStore,
    val accountStore: AccountStore,
    val googleAuthService: GoogleAuthService,
    val accountPoolManager: AccountPoolManager,
    val quotaFetchService: QuotaFetchService
) : ViewModel() {

    val hotSwitchCoordinator = HotSwitchCoordinator(
        accountStore = accountStore,
        customHostPathsProvider = { configStore.currentConfig.customHostPaths },
        proxyPortProvider = { actualProxyPort.value },
        googleAuthService = googleAuthService
    )

    val tokenRenewalManager = TokenRenewalManager(accountStore, googleAuthService, viewModelScope)

    val quotaPoller = QuotaPoller(quotaFetchService, viewModelScope) { snapshot ->
        val acc = accountStore.currentAccounts().firstOrNull { it.id == snapshot.accountId }
        if (acc != null && acc.profile.tier != snapshot.tier && snapshot.tier != com.yuzhiqiang.antigravity.domain.model.account.AccountTier.FREE) {
            val updated = acc.copy(profile = acc.profile.copy(tier = snapshot.tier))
            viewModelScope.launch(Dispatchers.IO) {
                accountStore.upsertAccount(updated)
            }
        }
    }

    val config: StateFlow<com.yuzhiqiang.antigravity.domain.model.AppConfig> = configStore.configState

    // 外部可通过 Koin 获取 proxyServer.actualPort，这里为方便访问暂存
    private val _actualProxyPort = MutableStateFlow(0)
    val actualProxyPort: StateFlow<Int> = _actualProxyPort.asStateFlow()
    fun setActualProxyPort(port: Int) { _actualProxyPort.value = port }

    private val _appCliActiveEmail = MutableStateFlow<String?>(null)
    val appCliActiveEmail: StateFlow<String?> = _appCliActiveEmail.asStateFlow()
    val appActiveEmail: StateFlow<String?> get() = appCliActiveEmail
    val cliActiveEmail: StateFlow<String?> get() = appCliActiveEmail

    private val _ideActiveEmail = MutableStateFlow<String?>(null)
    val ideActiveEmail: StateFlow<String?> = _ideActiveEmail.asStateFlow()

    private val _isAccountSwitching = MutableStateFlow(false)
    val isAccountSwitching: StateFlow<Boolean> = _isAccountSwitching.asStateFlow()

    private val _isOAuthAuthorizing = MutableStateFlow(false)
    val isOAuthAuthorizing: StateFlow<Boolean> = _isOAuthAuthorizing.asStateFlow()

    private val _oauthAuthUrl = MutableStateFlow<String?>(null)
    val oauthAuthUrl: StateFlow<String?> = _oauthAuthUrl.asStateFlow()

    val accounts: StateFlow<List<AccountInfo>> = accountStore.accountsState
    val activeAccount: StateFlow<AccountInfo?> = accountStore.activeAccountState
    val cliActiveAccount: StateFlow<AccountInfo?> = accountStore.activeAccountState
    val ideActiveAccount: StateFlow<AccountInfo?> = hotSwitchCoordinator.ideActiveAccount

    val accountQuotas: StateFlow<Map<String, AccountQuotaSnapshot>> get() = quotaPoller.quotaSnapshots
    val isRefreshingQuotas: StateFlow<Boolean> get() = quotaPoller.isRefreshing
    val refreshingAccountIds: StateFlow<Set<String>> get() = quotaPoller.refreshingAccountIds

    val hostServingAccounts: StateFlow<Map<String, String>> = accountPoolManager.hostServingAccounts
    val sessionServingAccounts: StateFlow<Map<String, String>> = accountPoolManager.sessionServingAccounts

    val claudeScreeningService by lazy {
        com.yuzhiqiang.antigravity.services.account.ClaudeScreeningService(accountStore, googleAuthService)
    }

    // onRefreshHostStatus 由外部注入（通常引用 HostViewModel.refreshHostStatus）
    private var _onRefreshHostStatus: () -> Unit = {}
    fun setOnRefreshHostStatus(callback: () -> Unit) { _onRefreshHostStatus = callback }

    // onFetchOfficialModels 由外部注入（通常引用 ModelViewModel.fetchOfficialModels）
    private var _onFetchOfficialModels: () -> Job = { viewModelScope.launch {} }
    fun setOnFetchOfficialModels(callback: () -> Job) { _onFetchOfficialModels = callback }

    val accountDelegate = AccountDelegate(
        scope = viewModelScope,
        configStore = configStore,
        accountStore = accountStore,
        googleAuthService = googleAuthService,
        hotSwitchCoordinator = hotSwitchCoordinator,
        tokenRenewalManager = tokenRenewalManager,
        quotaPoller = quotaPoller,
        appCliActiveEmailFlow = _appCliActiveEmail,
        ideActiveEmailFlow = _ideActiveEmail,
        isAccountSwitchingFlow = _isAccountSwitching,
        isOAuthAuthorizingFlow = _isOAuthAuthorizing,
        oauthAuthUrlFlow = _oauthAuthUrl,
        onRefreshHostStatus = { _onRefreshHostStatus() },
        onFetchOfficialModels = { _onFetchOfficialModels() },
        servingAccountIdsProvider = { accountPoolManager.hostServingAccounts.value.values.toSet() },
        backupAccountsProvider = { accountPoolManager.getTopRelayBackupAccounts() }
    )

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
    fun saveAccountPoolRelayConfig(relayConfig: AccountPoolRelayConfig) {
        val wasEnabled = configStore.currentConfig.accountPoolRelayConfig.enabled
        viewModelScope.launch(Dispatchers.IO) {
            configStore.saveConfig(
                configStore.currentConfig.copy(accountPoolRelayConfig = relayConfig)
            )
        }
        accountPoolManager.checkAndRestoreHostRelay()
        val notice = when {
            wasEnabled && !relayConfig.enabled -> s.accountsRelayDisabledNotice
            !wasEnabled && relayConfig.enabled -> s.accountsRelayEnabledNotice
            else -> s.accountsRelayConfigSaved
        }
        UiEventBus.showNotice(notice, NoticeKind.SUCCESS)
    }

    fun toggleAccountPoolRelay(enabled: Boolean) {
        val current = configStore.currentConfig.accountPoolRelayConfig
        configStore.saveConfig(
            configStore.currentConfig.copy(accountPoolRelayConfig = current.copy(enabled = enabled))
        )
        accountPoolManager.checkAndRestoreHostRelay()
        val notice = if (enabled) s.accountsRelayEnabledNotice else s.accountsRelayDisabledNotice
        UiEventBus.showNotice(notice, NoticeKind.SUCCESS)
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
        selectedModels: List<com.yuzhiqiang.antigravity.services.account.ClaudeModelOption>,
        rounds: Int
    ) {
        claudeScreeningService.startScreening(
            scope = viewModelScope,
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

    override fun onCleared() {
        tokenRenewalManager.stop()
        quotaPoller.stop()
        super.onCleared()
    }
}
