package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.contracts.port.AccountTokenRefresher

import com.yuzhiqiang.antigravity.contracts.port.SystemCredentialOperations
import com.yuzhiqiang.antigravity.domain.model.account.AccountSwitchOverallStatus
import com.yuzhiqiang.antigravity.domain.model.account.AccountSwitchReport
import com.yuzhiqiang.antigravity.contracts.port.AccountPersistence
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.host.app.AppHostManager
import com.yuzhiqiang.antigravity.host.ide.IdeHostManager
import com.yuzhiqiang.antigravity.host.credentials.SystemCredentialInjector
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay

/**
 * 执行单次账号切换事务，负责宿主启停、共享凭据写入、运行态确认和失败回滚。
 */
internal class AccountSwitchSession(
    private val accountStore: AccountPersistence,
    private val officialCredentialsStore: com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore,
    private val googleAuthService: AccountTokenRefresher,
    private val systemCredentialStore: SystemCredentialOperations = SystemCredentialInjector
) {
    private val credentialApplier = AccountSwitchCredentialApplier(
        accountStore,
        officialCredentialsStore,
        googleAuthService::refreshAccessToken,
        systemCredentialStore
    )
    private val verifier = AccountSwitchVerifier(officialCredentialsStore)
    private val rollbackHandler = AccountSwitchRollbackHandler(officialCredentialsStore, systemCredentialStore)

    private fun log(stage: String, message: String) {
        AppLog.i("Auth/Switch") { "[$stage] $message" }
    }

    data class Request(
        val targetAccount: AccountInfo,
        val applyToIde: Boolean,
        val applyToAppCli: Boolean,
        val restartIde: Boolean,
        val restartApp: Boolean,
        val ideInstallationPath: String?,
        val appInstallationPath: String?,
        val proxyPort: Int?,
        val progressCallback: ((phase: String) -> Unit)?
    )

    suspend fun execute(request: Request): Result<AccountSwitchReport> {
        if (!request.applyToIde && !request.applyToAppCli) {
            return Result.failure(IllegalArgumentException("至少选择一个账号生效目标"))
        }

        val preparedRequest = try {
            request.copy(targetAccount = credentialApplier.prepareTargetAccount(request))
        } catch (error: CancellationException) {
            throw error
        } catch (error: Exception) {
            return Result.failure(IllegalStateException("目标账号 Token 预处理失败", error))
        }

        val ideWasRunning = IdeHostManager.isRunning(preparedRequest.ideInstallationPath)
        val appWasRunning = AppHostManager.isRunning(preparedRequest.appInstallationPath)
        val vsCodeWasRunning = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager.isVsCodeRunning()
        val originalState = try {
            credentialApplier.captureOriginalState(preparedRequest)
        } catch (error: CancellationException) {
            throw error
        } catch (error: Exception) {
            return Result.failure(IllegalStateException("切号前物理状态快照失败", error))
        }
        val changes = AppliedChanges()
        return try {
            stopRequestedHosts(preparedRequest, ideWasRunning, appWasRunning, vsCodeWasRunning, changes)
            val updatedTargetAccount = credentialApplier.applyCredentials(
                request = preparedRequest,
                ideWasRunning = ideWasRunning,
                appWasRunning = appWasRunning,
                changes = changes,
                sharedCredentialsSnapshot = originalState.sharedCredentialsSnapshot
            )
            val activeRequest = if (updatedTargetAccount != preparedRequest.targetAccount) {
                preparedRequest.copy(targetAccount = updatedTargetAccount)
            } else {
                preparedRequest
            }
            launchRequestedHosts(activeRequest, changes)
            activeRequest.progressCallback?.invoke("4/4 正在确认 IDE 与 App & CLI 共享账号...")
            val report = verifier.verifyTargets(activeRequest, ideWasRunning, appWasRunning, changes)
            if (report.overallStatus == AccountSwitchOverallStatus.ERROR) {
                throw IllegalStateException(verifier.buildVerificationError(report))
            }
            val appliedAccount = if (activeRequest.applyToAppCli) {
                accountStore.commitSwitchedAccount(activeRequest.targetAccount).getOrThrow()
            } else {
                activeRequest.targetAccount
            }
            Result.success(report.copy(appliedAccount = appliedAccount))
        } catch (error: CancellationException) {
            val rollbackErrors = rollbackHandler.rollbackNonCancellable(
                preparedRequest,
                originalState,
                ideWasRunning,
                appWasRunning,
                changes
            )
            if (rollbackErrors.isNotEmpty()) {
                error.addSuppressed(
                    IllegalStateException("切号取消后的回滚不完整：" + rollbackErrors.joinToString("、"))
                )
            }
            throw error
        } catch (error: Exception) {
            val rollbackErrors = rollbackHandler.rollbackNonCancellable(
                preparedRequest,
                originalState,
                ideWasRunning,
                appWasRunning,
                changes
            )
            val rollbackSuffix = if (rollbackErrors.isEmpty()) {
                "；已恢复切换前状态"
            } else {
                "；回滚不完整：" + rollbackErrors.joinToString("、")
            }
            Result.failure(
                IllegalStateException(
                    "切号执行失败：" + (error.message ?: "未知错误") + rollbackSuffix,
                    error
                )
            )
        } finally {
            originalState.close()
        }
    }

    private suspend fun stopRequestedHosts(
        request: Request,
        ideWasRunning: Boolean,
        appWasRunning: Boolean,
        vsCodeWasRunning: Boolean,
        changes: AppliedChanges
    ) {
        if (request.applyToIde && request.restartIde && ideWasRunning) {
            request.progressCallback?.invoke("1/4 正在安全停止 Antigravity IDE...")
            log("停止IDE", "检测到 IDE 正在运行，正在请求安全退出...")
            requireStep(
                IdeHostManager.terminate(request.ideInstallationPath, force = true),
                "Antigravity IDE 退出失败，已取消切号"
            )
            changes.ideTerminated = true
            log("停止IDE完成", "Antigravity IDE 进程已安全退出")
        }

        if (request.applyToAppCli && request.restartApp) {
            if (appWasRunning) {
                request.progressCallback?.invoke("1/4 正在安全停止 Antigravity App...")
                log("停止App", "正在请求安全退出 Antigravity App 及其语言服务...")
                val terminated = AppHostManager.terminate(request.appInstallationPath, force = true)
                requireStep(terminated, "Antigravity App 退出失败，已取消切号")
                changes.appTerminated = true
                log("停止App完成", "Antigravity App 已安全退出")
                delay(100)
            }

            if (vsCodeWasRunning) {
                request.progressCallback?.invoke("1/4 正在安全停止 VS Code...")
                log("停止VSCode", "检测到 VS Code 正在运行，正在请求安全退出并保存会话...")
                val vsCodeTerminated = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager.terminateVsCode(force = true)
                if (vsCodeTerminated) {
                    changes.vsCodeTerminated = true
                    log("停止VSCode完成", "VS Code 进程已安全退出")
                } else {
                    log("停止VSCode警告", "VS Code 退出超时或未完全停止，继续执行切号")
                }
                delay(100)
            }
        }
    }

    private suspend fun launchRequestedHosts(request: Request, changes: AppliedChanges) {
        if (request.applyToIde && request.restartIde && IdeHostManager.isInstalled(request.ideInstallationPath)) {
            val shouldLaunch = changes.ideTerminated
            if (shouldLaunch) {
                request.progressCallback?.invoke(
                    if (changes.ideTerminated) "3/4 正在重启 Antigravity IDE..." else "3/4 正在启动 Antigravity IDE..."
                )
                log("启动IDE", "正在拉起 Antigravity IDE...")
                changes.ideLaunchAttempted = true
                requireStep(IdeHostManager.launch(request.ideInstallationPath), "Antigravity IDE 启动请求失败")
                requireStep(
                    waitUntilRunning { IdeHostManager.isRunning(request.ideInstallationPath) },
                    "Antigravity IDE 启动后未进入运行状态"
                )
                log("启动IDE完成", "Antigravity IDE 已进入运行状态")
            }
        }

        if (request.applyToAppCli && request.restartApp && AppHostManager.isInstalled(request.appInstallationPath)) {
            val shouldLaunch = changes.appTerminated
            if (shouldLaunch) {
                request.progressCallback?.invoke(
                    if (changes.appTerminated) "3/4 正在重启 Antigravity App..." else "3/4 正在启动 Antigravity App..."
                )
                log("启动App", "正在拉起 Antigravity App (open -n)...")
                changes.appLaunchAttempted = true
                requireStep(
                    AppHostManager.launch(request.appInstallationPath, request.proxyPort),
                    "Antigravity App 启动请求失败"
                )
                requireStep(
                    waitUntilRunning { AppHostManager.isRunning(request.appInstallationPath) },
                    "Antigravity App 启动后未进入运行状态"
                )
                log("启动App完成", "Antigravity App 已进入运行状态")
            }
        }

        if (changes.vsCodeTerminated) {
            request.progressCallback?.invoke("3/4 正在重启 VS Code...")
            log("启动VSCode", "正在拉起 VS Code (恢复会话并以新账号加载扩展)...")
            changes.vsCodeLaunchAttempted = true
            val launched = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager.launchVsCode()
            log("启动VSCode完成", "已触发 VS Code 启动 (success=$launched)")
        } else if (request.applyToAppCli && request.restartApp && com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager.isRunning()) {
            request.progressCallback?.invoke("3/4 正在刷新 IDE 扩展语言服务...")
            log("刷新扩展后台", "检测到官方 IDE 扩展后台正在运行，正在重启扩展语言服务以生效新账号...")
            com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager.restartRunningExtensionBackend()
            changes.extensionRestarted = true
            log("刷新扩展后台完成", "已触发扩展后台进程刷新")
        }
    }

    private suspend fun waitUntilRunning(isRunning: () -> Boolean): Boolean {
        var waitedMillis = 0L
        while (waitedMillis < HOST_START_TIMEOUT_MS) {
            if (isRunning()) {
                return true
            }
            delay(HOST_START_INTERVAL_MS)
            waitedMillis += HOST_START_INTERVAL_MS
        }
        return isRunning()
    }


    private fun requireStep(isSuccess: Boolean, message: String) {
        if (!isSuccess) {
            throw IllegalStateException(message)
        }
    }

    private companion object {
        private const val HOST_START_TIMEOUT_MS = 8_000L
        private const val HOST_START_INTERVAL_MS = 100L
    }
}
