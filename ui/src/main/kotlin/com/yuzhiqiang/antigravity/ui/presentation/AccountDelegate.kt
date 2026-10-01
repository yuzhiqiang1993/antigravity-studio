package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountSwitchTargetStatus
import com.yuzhiqiang.antigravity.domain.model.account.AccountSwitchOverallStatus
import com.yuzhiqiang.antigravity.domain.model.account.AccountSwitchTargetResult
import com.yuzhiqiang.antigravity.contracts.app.account.AccountRepository
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository

import com.yuzhiqiang.antigravity.domain.model.account.*
import com.yuzhiqiang.antigravity.contracts.app.account.AccountAuthenticationService
import com.yuzhiqiang.antigravity.contracts.app.account.AccountSwitchService
import com.yuzhiqiang.antigravity.contracts.app.account.HostAccountService
import com.yuzhiqiang.antigravity.contracts.app.host.HostObservationService
import com.yuzhiqiang.antigravity.contracts.app.account.TokenRenewalService
import com.yuzhiqiang.antigravity.contracts.app.account.QuotaService
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.ui.utils.copyToClipboard
import java.util.concurrent.atomic.AtomicBoolean
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch

/**
 * 负责 Studio 账号与外部宿主账号之间的同步、认证和切换协调。
 *
 * StateFlow 由 AppViewModel 持有并注入，保证现有 UI 继续观察原有状态实例。
 */
class AccountDelegate(
    private val scope: CoroutineScope,
    private val configStore: ConfigRepository,
    private val accountStore: AccountRepository,
    private val authenticationService: AccountAuthenticationService,
    private val hotSwitchCoordinator: AccountSwitchService,
    private val tokenRenewalManager: TokenRenewalService,
    val quotaService: QuotaService,
    val hostAccountService: HostAccountService,
    private val hostObservationService: HostObservationService,
    val isAccountSwitchingFlow: MutableStateFlow<Boolean>,
    private val onRefreshHostStatus: () -> Unit,
    private val onFetchOfficialModels: () -> Job,
    private val activeAccountsProvider: () -> List<AccountInfo>
) {
    val quotaPoller: QuotaService get() = quotaService
    val isOAuthAuthorizingFlow get() = authenticationService.isAuthorizing
    val oauthAuthUrlFlow get() = authenticationService.authUrl
    val appCliActiveEmailFlow: StateFlow<String?> get() = hostAccountService.appCliActiveEmail
    val ideActiveEmailFlow: StateFlow<String?> get() = hostAccountService.ideActiveEmail

    private fun showNotice(message: String, kind: NoticeKind) = UiEventBus.showNotice(message, kind)

    private val accountSwitchRequestActive = AtomicBoolean(false)
    private val s get() = com.yuzhiqiang.antigravity.i18n.I18nManager.strings

    fun syncHostAccounts(): Job = hostAccountService.syncHostAccounts()

    fun onWindowFocusGained() { hostObservationService.onWindowFocusGained() }

    fun submitManualOAuthCallback(callbackUrl: String): Boolean {
        return authenticationService.submitManualCallback(callbackUrl)
    }

    fun cancelOAuthFlow() {
        authenticationService.cancelAuthorization()
    }

    fun startGoogleOAuthFlow(
        openBrowserDirectly: Boolean = true,
        onFinished: ((Boolean) -> Unit)? = null
    ) {
        if (isOAuthAuthorizingFlow.value) {
            val url = oauthAuthUrlFlow.value
            if (!url.isNullOrBlank()) {
                if (openBrowserDirectly) {
                    com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService.openBrowser(url)
                } else if (copyToClipboard(url)) {
                    showNotice(s.noticeAuthLinkCopied, NoticeKind.SUCCESS)
                }
            }
            return
        }

        scope.launch(Dispatchers.IO, start = kotlinx.coroutines.CoroutineStart.UNDISPATCHED) {
            val saved = authenticationService.authorize(openBrowserDirectly = openBrowserDirectly) { authUrl ->
                if (!openBrowserDirectly && copyToClipboard(authUrl)) {
                    showNotice(s.noticeAuthLinkCopiedBrowser, NoticeKind.SUCCESS)
                }
            }
            saved.fold(
                onSuccess = {
                    showNotice(s.accountsAuthSuccess, NoticeKind.SUCCESS)
                    onFinished?.invoke(true)
                },
                onFailure = { error ->
                    showNotice("${s.accountsAuthFailed}: ${error.message ?: s.commonUnknown}", NoticeKind.ERROR)
                    onFinished?.invoke(false)
                }
            )
        }
    }

    fun importAccountViaRefreshToken(token: String, onFinished: ((Boolean) -> Unit)? = null) {
        scope.launch(Dispatchers.IO) {
            val saved = authenticationService.importRefreshToken(token)
            saved.fold(
                onSuccess = {
                    showNotice(s.accountsAuthSuccess, NoticeKind.SUCCESS)
                    onFinished?.invoke(true)
                },
                onFailure = { error ->
                    showNotice("${s.accountsAuthFailed}: ${error.message ?: s.commonUnknown}", NoticeKind.ERROR)
                    onFinished?.invoke(false)
                }
            )
        }
    }

    fun switchAccount(
        targetAccount: AccountInfo,
        applyToIde: Boolean = true,
        applyToAppCli: Boolean = true,
        restartIde: Boolean = true,
        restartApp: Boolean = true
    ) {
        if (!accountSwitchRequestActive.compareAndSet(false, true)) {
            showNotice(s.noticeSwitchAlreadyRunning, NoticeKind.WARNING)
            return
        }
        isAccountSwitchingFlow.value = true

        hostAccountService.prepareForSwitch(appCli = applyToAppCli, ide = applyToIde)

        scope.launch(Dispatchers.IO) {
            try {
                val result = hotSwitchCoordinator.switchAccountWithRestart(
                    targetAccount = targetAccount,
                    applyToIde = applyToIde,
                    applyToAppCli = applyToAppCli,
                    restartIde = restartIde,
                    restartApp = restartApp
                )
                result.fold(
                    onSuccess = { report ->
                        syncHostAccounts().join()
                        onRefreshHostStatus()

                        val statuses = listOfNotNull(
                            formatSwitchTarget("IDE", report.ide),
                            formatSwitchTarget("App & CLI", report.appCli)
                        )
                        val summary = statuses.joinToString("，")
                        val noticeKind = when (report.overallStatus) {
                            AccountSwitchOverallStatus.SUCCESS -> NoticeKind.SUCCESS
                            AccountSwitchOverallStatus.WARNING -> NoticeKind.WARNING
                            AccountSwitchOverallStatus.ERROR -> NoticeKind.ERROR
                        }
                        showNotice(s.noticeSwitchResult(summary), noticeKind)
                        if (configStore.currentConfig.desktopNotificationsEnabled) {
                            com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService.showDesktopNotification(
                                title = "Antigravity Studio",
                                message = s.noticeSwitchResult(summary)
                            )
                        }
                        if (report.appCli.isApplied ||
                            report.appCli.status == AccountSwitchTargetStatus.PENDING_RESTART
                        ) {
                            quotaPoller.refreshSingle(report.appliedAccount, true)
                            onFetchOfficialModels()
                        }
                    },
                    onFailure = { error ->
                        syncHostAccounts().join()
                        onRefreshHostStatus()
                        val failMsg = s.noticeSwitchFailed(error.message ?: s.commonUnknown)
                        showNotice(failMsg, NoticeKind.ERROR)
                        if (configStore.currentConfig.desktopNotificationsEnabled) {
                            com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService.showDesktopNotification(
                                title = "Antigravity Studio",
                                message = failMsg
                            )
                        }
                    }
                )
            } finally {
                isAccountSwitchingFlow.value = false
                accountSwitchRequestActive.set(false)
            }
        }
    }

    private fun formatSwitchTarget(
        label: String,
        result: AccountSwitchTargetResult
    ): String? {
        return when (result.status) {
            AccountSwitchTargetStatus.NOT_REQUESTED -> null
            AccountSwitchTargetStatus.NOT_AVAILABLE -> result.message ?: s.switchStatusNotAvailable(label)
            AccountSwitchTargetStatus.CONFIGURED -> result.message ?: s.switchStatusConfigured(label)
            AccountSwitchTargetStatus.CONFIRMED -> result.message ?: s.switchStatusConfirmed(label)
            AccountSwitchTargetStatus.PENDING_RESTART -> s.switchStatusPendingRestart(label)
            AccountSwitchTargetStatus.FAILED -> result.message ?: s.switchStatusFailed(label)
        }
    }

    fun setActiveAccount(idOrEmail: String) {
        val target = accountStore.currentAccounts()
            .firstOrNull { it.id == idOrEmail || it.email.equals(idOrEmail, ignoreCase = true) }
        if (target == null) {
            showNotice(s.noticeAccountNotFound(idOrEmail), NoticeKind.ERROR)
            return
        }
        switchAccount(
            target,
            restartIde = true,
            restartApp = true
        )
    }

    fun updateQuotaRefreshConfig(enabled: Boolean, activeIntervalSec: Int, backgroundIntervalSec: Int) {
        scope.launch(Dispatchers.IO) {
            configStore.updateConfig {
                it.copy(
                    quotaAutoRefreshEnabled = enabled,
                    quotaActiveIntervalSeconds = activeIntervalSec,
                    quotaBackgroundIntervalSeconds = backgroundIntervalSec
                )
            }
            quotaPoller.restart()
            showNotice(if (enabled) s.noticeQuotaAutoRefreshEnabled else s.noticeQuotaAutoRefreshDisabled, NoticeKind.INFO)
        }
    }

    fun removeAccount(idOrEmail: String) {
        scope.launch(Dispatchers.IO) {
            val result = accountStore.removeAccount(idOrEmail)
            result.fold(
                onSuccess = { showNotice(s.noticeAccountRemoved, NoticeKind.INFO) },
                onFailure = { showNotice(it.message ?: s.commonUnknown, NoticeKind.ERROR) }
            )
        }
    }

    fun refreshAccountTokens(email: String) {
        scope.launch(Dispatchers.IO) {
            val result = tokenRenewalManager.refreshAccount(email)
            result.fold(
                onSuccess = { showNotice(s.noticeTokenRefreshed, NoticeKind.SUCCESS) },
                onFailure = { showNotice(s.noticeTokenRefreshFailed(it.message ?: s.commonUnknown), NoticeKind.ERROR) }
            )
        }
    }

    fun updateAccountNote(id: String, note: String?) {
        scope.launch(Dispatchers.IO) {
            val result = accountStore.updateAccountNote(id, note)
            result.fold(
                onSuccess = { showNotice(s.noticeRemarkUpdated, NoticeKind.SUCCESS) },
                onFailure = { showNotice(it.message ?: s.commonUnknown, NoticeKind.ERROR) }
            )
        }
    }

    val customTagsFlow: StateFlow<List<String>> get() = accountStore.customTagsState

    fun updateAccountTags(id: String, tags: List<String>, note: String? = null) {
        scope.launch(Dispatchers.IO) {
            val result = accountStore.updateAccountTags(id, tags, note)
            result.fold(
                onSuccess = { showNotice(s.accountsTagSaveSuccess, NoticeKind.SUCCESS) },
                onFailure = { showNotice(it.message ?: s.commonUnknown, NoticeKind.ERROR) }
            )
        }
    }

    fun createCustomTag(tag: String) {
        scope.launch(Dispatchers.IO) {
            accountStore.createCustomTag(tag)
        }
    }

    fun renameCustomTag(oldTag: String, newTag: String) {
        scope.launch(Dispatchers.IO) {
            accountStore.renameCustomTag(oldTag, newTag)
        }
    }

    fun deleteCustomTag(tag: String) {
        scope.launch(Dispatchers.IO) {
            accountStore.deleteCustomTag(tag)
        }
    }

    fun togglePinAccount(id: String) {
        scope.launch(Dispatchers.IO) {
            accountStore.togglePinAccount(id)
        }
    }

    fun cleanInvalidAccounts() {
        scope.launch(Dispatchers.IO) {
            val result = accountStore.cleanInvalidAccounts()
            result.fold(
                onSuccess = { count -> showNotice(s.noticeCleanAccountsSuccess(count), NoticeKind.SUCCESS) },
                onFailure = { showNotice(s.noticeCleanAccountsFailed(it.message ?: s.commonUnknown), NoticeKind.ERROR) }
            )
        }
    }

    fun exportAccountsJson(): String {
        return accountStore.exportAccountsJson()
    }

    fun importAccountsBatch(rawText: String, onFinished: ((successCount: Int, failedCount: Int) -> Unit)? = null) {
        scope.launch(Dispatchers.IO) {
            val (successCount, failedCount) = authenticationService.importBatch(rawText)
            if (successCount > 0 && failedCount == 0) {
                showNotice(s.noticeBatchImportSuccess(successCount), NoticeKind.SUCCESS)
                quotaPoller.refreshAllNow(accountStore.currentAccounts(), currentActiveAccounts())
            } else if (successCount > 0 && failedCount > 0) {
                showNotice(s.noticeBatchImportPartial(successCount, failedCount), NoticeKind.SUCCESS)
                quotaPoller.refreshAllNow(accountStore.currentAccounts(), currentActiveAccounts())
            } else if (failedCount > 0) {
                showNotice(s.noticeBatchImportFailedAll(failedCount), NoticeKind.ERROR)
            }
            onFinished?.invoke(successCount, failedCount)
        }
    }

    /**
     * 获取宿主（IDE 与 App&CLI）当前真实登录并运行的主账号列表
     */
    fun currentHostActiveAccounts(): List<AccountInfo> =
        hostAccountService.currentHostActiveAccounts()

    /**
     * 获取所有需要高频轮询的活跃账号列表（包含宿主正在登录的主账号、会话中账号与接力账号，保持相同的高频刷新周期）
     */
    fun currentActiveAccounts(): List<AccountInfo> = activeAccountsProvider()

    fun refreshAllQuotas(isManual: Boolean = false, onFinished: (() -> Unit)? = null) {
        scope.launch(Dispatchers.IO) {
            val result = quotaPoller.refreshAllNow(accountStore.currentAccounts(), currentActiveAccounts())
            if (isManual) {
                result.fold(
                    onSuccess = { showNotice(s.noticeQuotasUpdatedAll, NoticeKind.SUCCESS) },
                    onFailure = {
                        showNotice(
                            s.noticeQuotasUpdateFailedAll(it.message ?: s.commonUnknown),
                            NoticeKind.ERROR
                        )
                    }
                )
            }
            onFinished?.invoke()
        }
    }

    fun refreshSingleAccountQuota(accountId: String, isManual: Boolean = false, onFinished: (() -> Unit)? = null) {
        val account = accountStore.currentAccounts().firstOrNull { it.id == accountId } ?: return
        val activeIds = currentActiveAccounts().map { it.id }.toSet()
        val isActive = account.id in activeIds
        scope.launch(Dispatchers.IO) {
            val result = quotaPoller.refreshSingle(account, isActive)
            if (isManual) {
                result.fold(
                    onSuccess = { snapshot ->
                        if (snapshot.isForbidden) {
                            showNotice(s.noticeQuotaNeedsVerification, NoticeKind.WARNING)
                        } else {
                            showNotice(s.noticeQuotaRefreshedSingle, NoticeKind.SUCCESS)
                        }
                    },
                    onFailure = {
                        showNotice(
                            s.noticeQuotaRefreshFailedSingle(it.message ?: s.commonError),
                            NoticeKind.ERROR
                        )
                    }
                )
            }
            onFinished?.invoke()
        }
    }

    fun updateAccountProxyConfig(accountId: String, proxyConfig: com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig?) {
        scope.launch(Dispatchers.IO) {
            accountStore.updateAccountProxyConfig(accountId, proxyConfig).fold(
                onSuccess = { showNotice("专属代理配置已更新", NoticeKind.SUCCESS) },
                onFailure = { showNotice(it.message ?: s.commonError, NoticeKind.ERROR) }
            )
        }
    }
}
