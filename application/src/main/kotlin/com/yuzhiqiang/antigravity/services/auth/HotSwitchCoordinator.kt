package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.domain.model.account.AccountSwitchLockException
import com.yuzhiqiang.antigravity.contracts.port.AccountSwitchCredentialOperations
import com.yuzhiqiang.antigravity.contracts.port.AccountSwitchHostOperations
import com.yuzhiqiang.antigravity.contracts.port.AccountSwitchLock
import com.yuzhiqiang.antigravity.contracts.port.AccountTokenRefresher
import com.yuzhiqiang.antigravity.contracts.port.AccountPersistence
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.contracts.app.account.AccountSwitchService
import com.yuzhiqiang.antigravity.domain.model.account.AccountSwitchReport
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
    private val accountStore: AccountPersistence,
    private val credentialOperations: AccountSwitchCredentialOperations,
    private val customHostPathsProvider: () -> Map<String, String?> = { emptyMap() },
    private val proxyPortProvider: () -> Int? = { null },
    private val googleAuthService: AccountTokenRefresher,
    private val hostOperations: AccountSwitchHostOperations,
    private val crossProcessLock: AccountSwitchLock
) : AccountSwitchService {
    private val switchMutex = Mutex()

    private val _isSwitching = MutableStateFlow(false)
    override val isSwitching: StateFlow<Boolean> = _isSwitching.asStateFlow()

    private val _ideActiveAccount = MutableStateFlow<AccountInfo?>(null)
    override val ideActiveAccount: StateFlow<AccountInfo?> = _ideActiveAccount.asStateFlow()

    init {
        _ideActiveAccount.value = accountStore.currentActiveAccount()
    }

    /**
     * 执行一次分目标账号切换；已有任务执行时立即拒绝新请求。
     */
    override suspend fun switchAccountWithRestart(
        targetAccount: AccountInfo,
        applyToIde: Boolean,
        applyToAppCli: Boolean,
        restartIde: Boolean,
        restartApp: Boolean,
        progressCallback: ((phase: String) -> Unit)?
    ): Result<AccountSwitchReport> {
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
                        credentialOperations = credentialOperations,
                        googleAuthService = googleAuthService,
                        hostOperations = hostOperations
                    ).execute(request)
                }
                result.onSuccess { report ->
                    if (report.ide.isConfirmed) {
                        _ideActiveAccount.value = report.appliedAccount
                    }
                }
                result
            }
        } catch (e: AccountSwitchLockException) {
            Result.failure(e)
        } finally {
            _isSwitching.value = false
            switchMutex.unlock()
        }
    }
}
