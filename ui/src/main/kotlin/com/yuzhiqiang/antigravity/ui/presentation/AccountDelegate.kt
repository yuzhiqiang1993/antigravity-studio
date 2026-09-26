package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.account.AccountSwitchTargetStatus
import com.yuzhiqiang.antigravity.domain.model.account.AccountSwitchOverallStatus
import com.yuzhiqiang.antigravity.domain.model.account.AccountSwitchTargetResult
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore

import com.yuzhiqiang.antigravity.domain.model.account.*
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.contracts.app.account.AccountSwitchService
import com.yuzhiqiang.antigravity.contracts.app.account.HostAccountService
import com.yuzhiqiang.antigravity.contracts.app.host.HostObservationService
import com.yuzhiqiang.antigravity.contracts.app.account.TokenRenewalService
import com.yuzhiqiang.antigravity.services.quota.QuotaPoller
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
    private val configStore: ConfigStore,
    private val accountStore: AccountStore,
    private val googleAuthService: GoogleAuthService,
    private val hotSwitchCoordinator: AccountSwitchService,
    private val tokenRenewalManager: TokenRenewalService,
    val quotaPoller: QuotaPoller,
    val hostAccountService: HostAccountService,
    private val hostObservationService: HostObservationService,
    val isAccountSwitchingFlow: MutableStateFlow<Boolean>,
    val isOAuthAuthorizingFlow: MutableStateFlow<Boolean>,
    val oauthAuthUrlFlow: MutableStateFlow<String?>,
    private val onRefreshHostStatus: () -> Unit,
    private val onFetchOfficialModels: () -> Job,
    private val activeAccountsProvider: () -> List<AccountInfo>
) {
    val appCliActiveEmailFlow: StateFlow<String?> get() = hostAccountService.appCliActiveEmail
    val ideActiveEmailFlow: StateFlow<String?> get() = hostAccountService.ideActiveEmail

    private fun showNotice(message: String, kind: NoticeKind) = UiEventBus.showNotice(message, kind)

    private val accountSwitchRequestActive = AtomicBoolean(false)
    private val s get() = com.yuzhiqiang.antigravity.i18n.I18nManager.strings

    fun syncHostAccounts(): Job = hostAccountService.syncHostAccounts()

    fun onWindowFocusGained() { hostObservationService.onWindowFocusGained() }

    fun submitManualOAuthCallback(callbackUrl: String): Boolean {
        return googleAuthService.submitManualCallback(callbackUrl)
    }

    fun cancelOAuthFlow() {
        googleAuthService.cancelOAuthFlow()
        isOAuthAuthorizingFlow.value = false
        oauthAuthUrlFlow.value = null
    }

    fun startGoogleOAuthFlow(
        openBrowserDirectly: Boolean = true,
        onFinished: ((Boolean) -> Unit)? = null
    ) {
        if (isOAuthAuthorizingFlow.value) {
            val url = oauthAuthUrlFlow.value
            if (!url.isNullOrBlank()) {
                if (openBrowserDirectly) {
                    googleAuthService.openBrowser(url)
                } else if (copyToClipboard(url)) {
                    showNotice(s.noticeAuthLinkCopied, NoticeKind.SUCCESS)
                }
            }
            return
        }
        isOAuthAuthorizingFlow.value = true
        oauthAuthUrlFlow.value = null

        scope.launch(Dispatchers.IO) {
            val result = googleAuthService.startOAuthFlow(openBrowserDirectly = openBrowserDirectly) { authUrl ->
                oauthAuthUrlFlow.value = authUrl
                if (!openBrowserDirectly && copyToClipboard(authUrl)) {
                    showNotice(s.noticeAuthLinkCopiedBrowser, NoticeKind.SUCCESS)
                }
            }
            isOAuthAuthorizingFlow.value = false
            oauthAuthUrlFlow.value = null

            val saved = result.fold(
                onSuccess = { account -> accountStore.importAuthenticatedAccount(account) },
                onFailure = { Result.failure(it) }
            )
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
            val result = googleAuthService.importViaRefreshToken(token)
            val saved = result.fold(
                onSuccess = { account -> accountStore.importAuthenticatedAccount(account) },
                onFailure = { Result.failure(it) }
            )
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

    fun removeAccount(idOrEmail: String) {
        scope.launch(Dispatchers.IO) {
            accountStore.removeAccount(idOrEmail)
            showNotice(s.noticeAccountRemoved, NoticeKind.INFO)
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
            accountStore.updateAccountNote(id, note)
            showNotice(s.noticeRemarkUpdated, NoticeKind.SUCCESS)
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
            val results = googleAuthService.importBatch(rawText)
            var successCount = 0
            var failedCount = 0
            for (res in results) {
                res.fold(
                    onSuccess = { acc ->
                        if (accountStore.importAuthenticatedAccount(acc).isSuccess) successCount++ else failedCount++
                    },
                    onFailure = {
                        failedCount++
                    }
                )
            }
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

    fun refreshAllQuotas(isManual: Boolean = false) {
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
        }
    }

    fun refreshSingleAccountQuota(accountId: String, isManual: Boolean = false) {
        val account = accountStore.currentAccounts().firstOrNull { it.id == accountId } ?: return
        val activeIds = currentActiveAccounts().map { it.id }.toSet()
        val isActive = account.id in activeIds
        scope.launch(Dispatchers.IO) {
            val result = quotaPoller.refreshSingle(account, isActive)
            if (isManual) {
                result.fold(
                    onSuccess = { showNotice(s.noticeQuotaRefreshedSingle, NoticeKind.SUCCESS) },
                    onFailure = {
                        showNotice(
                            s.noticeQuotaRefreshFailedSingle(it.message ?: s.commonError),
                            NoticeKind.ERROR
                        )
                    }
                )
            }
        }
    }

    fun updateAccountProxyConfig(accountId: String, proxyConfig: com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig?) {
        scope.launch(Dispatchers.IO) {
            val target = accountStore.currentAccounts().firstOrNull { it.id == accountId } ?: return@launch
            val updated = target.copy(proxyConfig = proxyConfig)
            accountStore.upsertAccount(updated)
            showNotice("专属代理配置已更新", NoticeKind.SUCCESS)
        }
    }
}
