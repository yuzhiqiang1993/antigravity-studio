package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.host.app.AppHostManager
import com.yuzhiqiang.antigravity.host.ide.IdeHostManager
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.withContext

/**
 * 管理账号切换互斥状态，并将单次宿主切换交给 [AccountSwitchSession] 执行。
 */
class HotSwitchCoordinator(
    private val accountStore: AccountStore,
    private val customHostPathsProvider: () -> Map<String, String?> = { emptyMap() },
    private val proxyPortProvider: () -> Int? = { null },
    private val googleAuthService: GoogleAuthService = GoogleAuthService()
) {
    private val switchMutex = Mutex()

    private val _isSwitching = MutableStateFlow(false)
    val isSwitching: StateFlow<Boolean> = _isSwitching.asStateFlow()

    private val _ideActiveAccount = MutableStateFlow<AccountInfo?>(null)
    val ideActiveAccount: StateFlow<AccountInfo?> = _ideActiveAccount.asStateFlow()

    init {
        _ideActiveAccount.value = accountStore.currentActiveAccount()
    }

    enum class TargetStatus {
        NOT_REQUESTED,
        NOT_AVAILABLE,
        CONFIGURED,
        CONFIRMED,
        PENDING_RESTART,
        FAILED
    }

    enum class OverallStatus {
        SUCCESS,
        WARNING,
        ERROR
    }

    data class TargetResult(
        val status: TargetStatus,
        val actualEmail: String? = null,
        val message: String? = null
    ) {
        val isConfirmed: Boolean
            get() = status == TargetStatus.CONFIRMED
        val isApplied: Boolean
            get() = status == TargetStatus.CONFIRMED || status == TargetStatus.CONFIGURED
    }

    data class SwitchResultReport(
        val targetEmail: String,
        val appliedAccount: AccountInfo,
        val ide: TargetResult,
        val appCli: TargetResult,
        val ideWasRunning: Boolean,
        val appWasRunning: Boolean
    ) {
        val overallStatus: OverallStatus
            get() {
                val statuses = listOf(ide.status, appCli.status)
                    .filter { it != TargetStatus.NOT_REQUESTED }
                return when {
                    statuses.any { it == TargetStatus.FAILED } -> OverallStatus.ERROR
                    statuses.any {
                        it == TargetStatus.CONFIGURED ||
                                it == TargetStatus.PENDING_RESTART ||
                                it == TargetStatus.NOT_AVAILABLE
                    } -> OverallStatus.WARNING

                    else -> OverallStatus.SUCCESS
                }
            }

        val ideConfirmed: Boolean get() = ide.isConfirmed
        val appCliConfirmed: Boolean get() = appCli.isConfirmed
        val actualIdeEmail: String? get() = ide.actualEmail
        val actualAppCliEmail: String? get() = appCli.actualEmail
    }

    private val crossProcessLock: CrossProcessAccountSwitchLock = CrossProcessAccountSwitchLock()

    /**
     * 执行一次分目标账号切换；已有任务执行时立即拒绝新请求。
     */
    suspend fun switchAccountWithRestart(
        targetAccount: AccountInfo,
        applyToIde: Boolean = true,
        applyToAppCli: Boolean = true,
        restartIde: Boolean = true,
        restartApp: Boolean = true,
        progressCallback: ((phase: String) -> Unit)? = null
    ): Result<SwitchResultReport> {
        val s = com.yuzhiqiang.antigravity.i18n.currentStrings()
        if (!switchMutex.tryLock()) {
            return Result.failure(IllegalStateException(s.hotSwitchTaskAlreadyRunning))
        }

        _isSwitching.value = true
        return try {
            crossProcessLock.withCrossProcessLock(owner = "antigravity-studio") {
                val paths = customHostPathsProvider()
                val request = AccountSwitchSession.Request(
                    targetAccount = targetAccount,
                    applyToIde = applyToIde,
                    applyToAppCli = applyToAppCli,
                    restartIde = restartIde,
                    restartApp = restartApp,
                    ideInstallationPath = paths["ide"],
                    appInstallationPath = paths["app"],
                    proxyPort = proxyPortProvider(),
                    progressCallback = progressCallback
                )
                val result = withContext(Dispatchers.IO) {
                    AccountSwitchSession(
                        accountStore = accountStore,
                        googleAuthService = googleAuthService
                    ).execute(request)
                }
                result.onSuccess { report ->
                    if (report.ide.isConfirmed) {
                        _ideActiveAccount.value = report.appliedAccount
                    }
                }
                result
            }
        } catch (e: CrossProcessAccountSwitchLock.LockAcquisitionException) {
            Result.failure(e)
        } finally {
            _isSwitching.value = false
            switchMutex.unlock()
        }
    }
}
