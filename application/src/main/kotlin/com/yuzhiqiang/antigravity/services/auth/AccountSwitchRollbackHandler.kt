package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.contracts.port.AccountSwitchCredentialOperations
import com.yuzhiqiang.antigravity.contracts.port.AccountSwitchHostOperations
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext

/**
 * 负责账号切换异常或取消时的回滚与宿主状态恢复。
 */
internal class AccountSwitchRollbackHandler(
    private val credentialOperations: AccountSwitchCredentialOperations,
    private val hostOperations: AccountSwitchHostOperations
) {
    suspend fun rollbackNonCancellable(
        request: AccountSwitchSession.Request,
        originalState: OriginalState,
        ideWasRunning: Boolean,
        appWasRunning: Boolean,
        changes: AppliedChanges
    ): List<String> {
        return withContext(NonCancellable) {
            rollback(request, originalState, ideWasRunning, appWasRunning, changes)
        }
    }

    private suspend fun rollback(
        request: AccountSwitchSession.Request,
        originalState: OriginalState,
        ideWasRunning: Boolean,
        appWasRunning: Boolean,
        changes: AppliedChanges
    ): List<String> {
        val errors = mutableListOf<String>()
        val canRestoreIde = stopLaunchedIdeForRollback(request, changes, errors)
        val canRestoreApp = stopLaunchedAppForRollback(request, changes, errors)

        val snapshot = originalState.snapshot
        if (canRestoreIde && changes.ideDbWritten && snapshot != null) {
            credentialOperations.restoreIdeCredentials(snapshot).onFailure {
                errors.add(it.message ?: "IDE 原账号恢复失败")
            }
        }
        if (canRestoreApp && (changes.appDbWritten || changes.jetskiTokenWriteAttempted) && snapshot != null) {
            credentialOperations.restoreAppCredentials(
                snapshot = snapshot,
                jetskiAttempted = changes.jetskiTokenWriteAttempted,
                appDbAttempted = changes.appDbWritten
            ).onFailure {
                errors.add(it.message ?: "App 原账号恢复失败")
            }
        }
        if (changes.systemCredentialWriteAttempted && snapshot != null) {
            credentialOperations.restoreSystemCredentials(snapshot).onFailure {
                errors.add("系统安全凭据恢复失败")
            }
        }
        if (changes.sharedCredentialsWriteAttempted && snapshot != null) {
            credentialOperations.restoreSharedCredentials(snapshot).onFailure {
                errors.add("App & CLI 共享凭据恢复失败")
            }
        }

        ensureOriginalHostsRunning(request, ideWasRunning, appWasRunning, errors)
        if (changes.vsCodeTerminated && !hostOperations.isVsCodeRunning()) {
            hostOperations.launchVsCode()
        } else if (changes.extensionRestarted && hostOperations.isExtensionRunning()) {
            hostOperations.restartRunningExtensionBackend()
        }
        return errors
    }

    private suspend fun stopLaunchedIdeForRollback(
        request: AccountSwitchSession.Request,
        changes: AppliedChanges,
        errors: MutableList<String>
    ): Boolean {
        if (!changes.ideLaunchAttempted || !hostOperations.isIdeRunning(request.ideInstallationPath)) {
            return true
        }
        if (hostOperations.terminateIde(request.ideInstallationPath)) {
            return true
        }
        errors.add("无法停止已重新启动的 IDE")
        return false
    }

    private suspend fun stopLaunchedAppForRollback(
        request: AccountSwitchSession.Request,
        changes: AppliedChanges,
        errors: MutableList<String>
    ): Boolean {
        if (!changes.appLaunchAttempted || !hostOperations.isAppRunning(request.appInstallationPath)) {
            return true
        }
        if (hostOperations.terminateApp(request.appInstallationPath)) {
            return true
        }
        errors.add("无法停止已重新启动的 App")
        return false
    }

    private suspend fun ensureOriginalHostsRunning(
        request: AccountSwitchSession.Request,
        ideWasRunning: Boolean,
        appWasRunning: Boolean,
        errors: MutableList<String>
    ) {
        if (ideWasRunning && !hostOperations.isIdeRunning(request.ideInstallationPath)) {
            val launched = hostOperations.launchIde(request.ideInstallationPath) &&
                    waitUntilRunning { hostOperations.isIdeRunning(request.ideInstallationPath) }
            if (!launched) {
                errors.add("IDE 恢复启动失败")
            }
        }
        if (appWasRunning && !hostOperations.isAppRunning(request.appInstallationPath)) {
            val launched = hostOperations.launchApp(request.appInstallationPath, request.proxyPort) &&
                    waitUntilRunning { hostOperations.isAppRunning(request.appInstallationPath) }
            if (!launched) {
                errors.add("App 恢复启动失败")
            }
        }
    }

    private suspend fun waitUntilRunning(isRunning: () -> Boolean): Boolean {
        var waitedMillis = 0L
        while (waitedMillis < HOST_START_TIMEOUT_MS) {
            if (isRunning()) {
                return true
            }
            delay(HOST_START_INTERVAL_MS.milliseconds)
            waitedMillis += HOST_START_INTERVAL_MS
        }
        return isRunning()
    }

    companion object {
        private const val HOST_START_TIMEOUT_MS = 10_000L
        private const val HOST_START_INTERVAL_MS = 250L
    }
}
