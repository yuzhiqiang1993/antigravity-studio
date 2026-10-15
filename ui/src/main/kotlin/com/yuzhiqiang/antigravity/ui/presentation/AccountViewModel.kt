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
import com.yuzhiqiang.antigravity.ui.screens.AccountModelTab
import com.yuzhiqiang.antigravity.ui.screens.AccountsSortDirection
import com.yuzhiqiang.antigravity.ui.screens.AccountsSortMode
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.stateIn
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
    val accountWakeService: com.yuzhiqiang.antigravity.contracts.app.account.AccountWakeServiceContract? = null,
    private val testProxy: suspend (com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig) -> com.yuzhiqiang.antigravity.domain.model.OutboundProxyTestResult,
    private val saveRelayConfig: ((AccountPoolRelayConfig) -> AccountPoolRelayConfig) -> Job
) : ViewModel() {

    val operationFeedback = accountDelegate.operationFeedback.state

    /** 探测与筛选所用的模型目录流 */
    val probeCatalogModels: StateFlow<List<com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel>> =
        claudeScreeningService.catalogUpdates

    val wakeProgress: StateFlow<com.yuzhiqiang.antigravity.domain.model.account.AccountWakeProgress> =
        accountWakeService?.progress ?: MutableStateFlow(com.yuzhiqiang.antigravity.domain.model.account.AccountWakeProgress())

    fun prepareWakeup(accounts: List<AccountInfo>) {
        accountWakeService?.prepareWakeup(accounts)
    }

    fun toggleWakeAccountSelection(accountId: String, isSelected: Boolean) {
        accountWakeService?.toggleAccountSelection(accountId, isSelected)
    }

    fun setAccountsWakeSelected(accountIds: Collection<String>, selected: Boolean) {
        accountWakeService?.setAccountsSelected(accountIds, selected)
    }

    fun selectOnlyInactiveWake(
        accounts: List<AccountInfo>,
        inactiveAccountIds: Set<String>,
        scopeAccountIds: Collection<String>? = null
    ) {
        accountWakeService?.selectOnlyInactive(accounts, inactiveAccountIds, scopeAccountIds)
    }

    fun startWakeup(
        accounts: List<AccountInfo>,
        targets: Set<com.yuzhiqiang.antigravity.domain.model.account.AccountWakeTarget>,
        concurrency: Int,
        prompt: String = "hi，你是什么模型",
        geminiModel: String? = null,
        claudeModel: String? = null,
        onComplete: ((successCount: Int, failedCount: Int) -> Unit)? = null
    ): Job? = accountWakeService?.startWakeup(
        accounts = accounts,
        targets = targets,
        concurrency = concurrency,
        prompt = prompt,
        geminiModel = geminiModel,
        claudeModel = claudeModel,
        onComplete = onComplete
    )

    fun stopWakeup() {
        accountWakeService?.stopWakeup()
    }

    val accountPoolManager: AccountPoolService get() = accountPoolService

    val quotaPoller: QuotaService get() = quotaService

    fun resolveParentSessionId(sessionId: String?): String? =
        accountPoolService.resolveParentSessionId(sessionId)

    suspend fun testOutboundProxy(config: com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig): com.yuzhiqiang.antigravity.domain.model.OutboundProxyTestResult =
        testProxy(config)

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
    val ideActiveAccount = hotSwitchCoordinator.ideActiveAccount
    val accountQuotas get() = quotaPoller.quotaSnapshots
    val isRefreshingQuotas get() = quotaPoller.isRefreshing
    val refreshingAccountIds get() = quotaPoller.refreshingAccountIds
    val hostServingAccounts = accountPoolManager.hostServingAccounts
    val allServingAccountIds = accountPoolManager.allServingAccountIds
    val activeRelayAssignments = accountPoolManager.activeRelayAssignments
    val sessionServingAccounts = accountPoolManager.sessionServingAccounts
    val sessions = sessionRepository.sessionsFlow

    // --- 列表筛选与排序 UI 状态（跨 Tab 保持） ---
    private val _selectedModelTab = MutableStateFlow(AccountModelTab.GEMINI)
    val selectedModelTab: StateFlow<AccountModelTab> = _selectedModelTab.asStateFlow()

    private val _searchQuery = MutableStateFlow("")
    val searchQuery: StateFlow<String> = _searchQuery.asStateFlow()

    private val _sortMode = MutableStateFlow(AccountsSortMode.DEFAULT)
    val sortMode: StateFlow<AccountsSortMode> = _sortMode.asStateFlow()

    private val _sortDirection = MutableStateFlow(AccountsSortMode.DEFAULT.defaultDirection)
    val sortDirection: StateFlow<AccountsSortDirection> = _sortDirection.asStateFlow()

    private val _pinActive = MutableStateFlow(true)
    val pinActive: StateFlow<Boolean> = _pinActive.asStateFlow()

    private val _selectedTag = MutableStateFlow<String?>(null)
    val selectedTag: StateFlow<String?> = _selectedTag.asStateFlow()

    fun selectTag(tag: String?) {
        _selectedTag.value = tag
    }

    fun selectModelTab(tab: AccountModelTab) {
        if (_selectedModelTab.value != tab) {
            _selectedModelTab.value = tab
            if (tab == AccountModelTab.CLAUDE && _sortMode.value == AccountsSortMode.DEFAULT) {
                updateSortMode(AccountsSortMode.CLAUDE_PRIORITY)
            } else if (tab == AccountModelTab.GEMINI && (_sortMode.value == AccountsSortMode.CLAUDE_PRIORITY || _sortMode.value == AccountsSortMode.CLAUDE_AVAILABILITY)) {
                updateSortMode(AccountsSortMode.DEFAULT)
            }
        }
    }

    val customTags: StateFlow<List<String>> = accountDelegate.customTagsFlow
    val allAvailableTags: StateFlow<List<String>> = kotlinx.coroutines.flow.combine(
        accounts,
        customTags
    ) { accs, custom ->
        (custom + accs.flatMap { it.tags }).distinct().filter { it.isNotBlank() }
    }.stateIn(viewModelScope, kotlinx.coroutines.flow.SharingStarted.Eagerly, emptyList())

    fun updateSearchQuery(query: String) {
        _searchQuery.value = query
    }

    fun updateSortMode(mode: AccountsSortMode) {
        if (_sortMode.value != mode) {
            _sortMode.value = mode
            _sortDirection.value = mode.defaultDirection
        }
    }

    fun updateSortDirection(direction: AccountsSortDirection) {
        _sortDirection.value = direction
    }

    private val s get() = com.yuzhiqiang.antigravity.i18n.I18nManager.strings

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
    fun updateAccountTags(id: String, tags: List<String>, note: String? = null) =
        accountDelegate.updateAccountTags(id, tags, note)
    fun createCustomTag(tag: String) = accountDelegate.createCustomTag(tag)
    fun renameCustomTag(oldTag: String, newTag: String) = accountDelegate.renameCustomTag(oldTag, newTag)
    fun deleteCustomTag(tag: String) = accountDelegate.deleteCustomTag(tag)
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
    fun refreshAllQuotas(isManual: Boolean = true) = accountDelegate.refreshAllQuotas(isManual = isManual) {
        accountPoolService.checkAndRestoreHostRelay()
    }
    fun refreshSingleAccountQuota(accountId: String, isManual: Boolean = true) =
        accountDelegate.refreshSingleAccountQuota(accountId, isManual = isManual) {
            accountPoolService.checkAndRestoreHostRelay()
        }

    // --- 接力方法 ---
    fun saveAccountPoolRelayConfig(relayConfig: AccountPoolRelayConfig): Job {
        return saveRelayConfig { relayConfig }
    }

    fun toggleAccountPoolRelay(enabled: Boolean): Job {
        return saveRelayConfig { it.copy(enabled = enabled) }
    }

    fun updateRelayStrategy(strategy: AccountPoolRelayStrategy): Job {
        return saveRelayConfig { it.copy(strategy = strategy) }
    }

    fun updateCandidateMinPercent(percent: Int): Job {
        return saveRelayConfig { it.copy(candidateMinPercent = percent) }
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
