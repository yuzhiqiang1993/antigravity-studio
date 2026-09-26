package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.contracts.port.AccountSwitchHostOperations
import com.yuzhiqiang.antigravity.host.credentials.HostAccountDetector
import com.yuzhiqiang.antigravity.domain.model.account.AccountSwitchTargetStatus
import com.yuzhiqiang.antigravity.domain.model.account.AccountSwitchTargetResult
import com.yuzhiqiang.antigravity.domain.model.account.AccountSwitchReport
import com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.delay
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import java.io.File

/**
 * 负责账号切换后的生效状态验证与多目标检测报告生成。
 */
internal class AccountSwitchVerifier(
    private val officialCredentialsStore: OfficialCredentialsStore,
    private val hostOperations: AccountSwitchHostOperations
) {
    private fun log(stage: String, message: String) {
        AppLog.i("Auth/Switch") { "[$stage] $message" }
    }

    suspend fun verifyTargets(
        request: AccountSwitchSession.Request,
        ideWasRunning: Boolean,
        appWasRunning: Boolean,
        changes: AppliedChanges
    ): AccountSwitchReport {
        log("开始验证", "正在分别探测运行态账号与静态凭据配置...")
        var ideObservations = AccountObservations()
        var appObservations = AccountObservations()
        var report: AccountSwitchReport? = null
        val startTime = System.currentTimeMillis()
        val deadline = startTime + VERIFY_TIMEOUT_MS

        do {
            if (request.applyToIde) {
                ideObservations = HostAccountDetector.detectIdeAccountProbes(
                    request.ideInstallationPath
                ).toObservations(
                    configuredSource = HostAccountDetector.AccountProbeSource.STATE_DB
                )
            }
            if (request.applyToAppCli) {
                appObservations = HostAccountDetector.detectAppCliAccountProbes(
                    credentialsFile = officialCredentialsStore.primaryFile(),
                    installationPath = request.appInstallationPath
                ).toObservations(
                    configuredSource = HostAccountDetector.AccountProbeSource.SHARED_CREDENTIALS
                )
            }

            val ideIsRunning = hostOperations.isIdeRunning(request.ideInstallationPath)
            val appIsRunning = hostOperations.isAppRunning(request.appInstallationPath)
            report = buildReport(
                request = request,
                ideWasRunning = ideWasRunning,
                appWasRunning = appWasRunning,
                ideIsRunning = ideIsRunning,
                appIsRunning = appIsRunning,
                ideObservations = ideObservations,
                appObservations = appObservations,
                sharedCredentialTokenMatches = credentialRefreshTokenMatches(
                    officialCredentialsStore.primaryFile(),
                    request.targetAccount
                ),
                changes = changes
            )

            val now = System.currentTimeMillis()
            val isWarmupElapsed = (now - startTime) >= CONFIGURED_GRACE_TIMEOUT_MS
            val ideConfiguredAndRunning = report.ide.status == AccountSwitchTargetStatus.CONFIGURED && ideIsRunning
            val appConfiguredAndRunning = (report.appCli.status == AccountSwitchTargetStatus.CONFIGURED ||
                    report.appCli.status == AccountSwitchTargetStatus.PENDING_RESTART) && appIsRunning

            val ideDone = !request.applyToIde ||
                    !request.restartIde ||
                    report.ide.isConfirmed ||
                    report.ide.status == AccountSwitchTargetStatus.NOT_AVAILABLE ||
                    !ideIsRunning ||
                    (ideConfiguredAndRunning && isWarmupElapsed)
            val appInstalled = hostOperations.isAppInstalled(request.appInstallationPath)
            val appDone = !request.applyToAppCli ||
                    !request.restartApp ||
                    !appInstalled ||
                    report.appCli.isConfirmed ||
                    !appIsRunning ||
                    (appConfiguredAndRunning && isWarmupElapsed)
            if (ideDone && appDone) {
                break
            }
            delay(VERIFY_INTERVAL_MS)
        } while (System.currentTimeMillis() < deadline)

        val finalReport = requireNotNull(report)
        log(
            "验证完成",
            "IDE(runtime=${ideObservations.runtimeEmail}, configured=${ideObservations.configuredEmail}), " +
                    "App(runtime=${appObservations.runtimeEmail}, configured=${appObservations.configuredEmail}), " +
                    "target=${request.targetAccount.email}"
        )
        return finalReport
    }

    internal fun buildReport(
        request: AccountSwitchSession.Request,
        ideWasRunning: Boolean,
        appWasRunning: Boolean,
        ideIsRunning: Boolean,
        appIsRunning: Boolean,
        ideObservations: AccountObservations,
        appObservations: AccountObservations,
        sharedCredentialTokenMatches: Boolean,
        changes: AppliedChanges
    ): AccountSwitchReport {
        val sharedCredentialsMatch = changes.sharedCredentialsWritten &&
                appObservations.configuredEmail?.equals(request.targetAccount.email, ignoreCase = true) == true &&
                sharedCredentialTokenMatches
        return AccountSwitchReport(
            targetEmail = request.targetAccount.email,
            appliedAccount = request.targetAccount,
            ide = AccountSwitchVerificationPolicy.ideResult(
                requested = request.applyToIde,
                targetEmail = request.targetAccount.email,
                observations = ideObservations,
                wasRunning = ideWasRunning,
                restartRequested = request.restartIde,
                isRunning = ideIsRunning,
                isUnavailable = changes.ideUnavailable
            ),
            appCli = AccountSwitchVerificationPolicy.appCliResult(
                requested = request.applyToAppCli,
                targetEmail = request.targetAccount.email,
                observations = appObservations,
                credentialsMatchTarget = sharedCredentialsMatch,
                wasRunning = appWasRunning,
                restartRequested = request.restartApp,
                isRunning = appIsRunning,
                isUnavailable = changes.appUnavailable,
                extensionRestarted = changes.vsCodeTerminated || changes.extensionRestarted
            ),
            ideWasRunning = ideWasRunning,
            appWasRunning = appWasRunning
        )
    }

    fun buildVerificationError(report: AccountSwitchReport): String {
        return listOf(report.ide, report.appCli)
            .filter { result -> result.status == AccountSwitchTargetStatus.FAILED }
            .mapNotNull { result -> result.message }
            .ifEmpty { listOf("目标应用未确认账号切换结果") }
            .joinToString("；")
    }

    private fun List<HostAccountDetector.AccountProbeResult>.toObservations(
        configuredSource: HostAccountDetector.AccountProbeSource
    ): AccountObservations {
        return AccountObservations(
            runtimeEmail = firstOrNull { probe ->
                probe.source == HostAccountDetector.AccountProbeSource.RUNTIME_API
            }?.profile?.email,
            configuredEmail = firstOrNull { probe ->
                probe.source == configuredSource
            }?.profile?.email
        )
    }

    private fun credentialRefreshTokenMatches(file: File, targetAccount: AccountInfo): Boolean {
        if (targetAccount.tokens.refreshToken.isBlank()) {
            return false
        }
        return try {
            val content = file.readText(Charsets.UTF_8)
            val expectedToken = kotlinx.serialization.json.Json.parseToJsonElement(content)
                .jsonObject["refresh_token"]
                ?.jsonPrimitive
                ?.contentOrNull
            expectedToken == targetAccount.tokens.refreshToken
        } catch (_: Exception) {
            false
        }
    }

    companion object {
        private const val VERIFY_TIMEOUT_MS = 6_000L
        private const val CONFIGURED_GRACE_TIMEOUT_MS = 3_500L
        private const val VERIFY_INTERVAL_MS = 300L
    }
}

/**
 * 同一宿主在运行态与静态配置面上的独立账号观测。
 */
internal data class AccountObservations(
    val runtimeEmail: String? = null,
    val configuredEmail: String? = null
)

/**
 * 将账号观测归约为切号状态。该策略不执行 IO，便于覆盖完整状态矩阵。
 */
internal object AccountSwitchVerificationPolicy {

    fun ideResult(
        requested: Boolean,
        targetEmail: String,
        observations: AccountObservations,
        wasRunning: Boolean,
        restartRequested: Boolean,
        isRunning: Boolean,
        isUnavailable: Boolean
    ): AccountSwitchTargetResult {
        if (!requested) {
            return result(AccountSwitchTargetStatus.NOT_REQUESTED)
        }

        val actualEmail = observations.runtimeEmail ?: observations.configuredEmail
        if (matches(observations.runtimeEmail, targetEmail)) {
            return result(
                AccountSwitchTargetStatus.CONFIRMED,
                actualEmail,
                "IDE 运行态已确认目标账号"
            )
        }
        if (isUnavailable) {
            return result(
                AccountSwitchTargetStatus.NOT_AVAILABLE,
                actualEmail,
                "IDE 未安装或尚未初始化账号数据库"
            )
        }

        val configured = matches(observations.configuredEmail, targetEmail)
        if (wasRunning && !restartRequested) {
            return if (configured) {
                result(
                    AccountSwitchTargetStatus.PENDING_RESTART,
                    actualEmail,
                    "IDE 账号数据库已配置，重启后加载目标账号"
                )
            } else {
                result(
                    AccountSwitchTargetStatus.FAILED,
                    actualEmail,
                    "IDE 正在运行且账号数据库未写入目标账号"
                )
            }
        }
        if (restartRequested && !isRunning) {
            return result(
                AccountSwitchTargetStatus.FAILED,
                actualEmail,
                "IDE 未进入或未保持运行状态"
            )
        }
        if (observations.runtimeEmail != null) {
            return result(
                AccountSwitchTargetStatus.FAILED,
                observations.runtimeEmail,
                "IDE 运行态仍为其他账号"
            )
        }
        if (configured) {
            return result(
                AccountSwitchTargetStatus.CONFIGURED,
                observations.configuredEmail,
                "IDE 账号数据库已配置，运行态尚未确认"
            )
        }
        return result(
            AccountSwitchTargetStatus.FAILED,
            actualEmail,
            "IDE 未确认目标账号"
        )
    }

    fun appCliResult(
        requested: Boolean,
        targetEmail: String,
        observations: AccountObservations,
        credentialsMatchTarget: Boolean,
        wasRunning: Boolean,
        restartRequested: Boolean,
        isRunning: Boolean,
        isUnavailable: Boolean,
        extensionRestarted: Boolean = false
    ): AccountSwitchTargetResult {
        if (!requested) {
            return result(AccountSwitchTargetStatus.NOT_REQUESTED)
        }

        val actualEmail = observations.runtimeEmail ?: observations.configuredEmail
        if (!credentialsMatchTarget) {
            return result(
                AccountSwitchTargetStatus.FAILED,
                actualEmail,
                "App & CLI 共享凭据文件未确认目标账号"
            )
        }
        if (matches(observations.runtimeEmail, targetEmail)) {
            return result(
                AccountSwitchTargetStatus.CONFIRMED,
                observations.runtimeEmail,
                "App & CLI 共享凭据已写入，App 运行态已确认"
            )
        }
        if (wasRunning && !restartRequested) {
            return result(
                AccountSwitchTargetStatus.PENDING_RESTART,
                actualEmail,
                "App & CLI 共享凭据已写入，App 重启后加载目标账号"
            )
        }
        if (isUnavailable) {
            return result(
                AccountSwitchTargetStatus.CONFIGURED,
                observations.configuredEmail,
                "CLI 共享凭据已配置；未安装 App，无法进行运行态确认"
            )
        }
        if (restartRequested && wasRunning && !isRunning) {
            return result(
                AccountSwitchTargetStatus.FAILED,
                actualEmail,
                "App & CLI 共享凭据已写入，但 App 未能保持运行"
            )
        }
        if (observations.runtimeEmail != null) {
            return result(
                AccountSwitchTargetStatus.FAILED,
                observations.runtimeEmail,
                "App 运行态仍为其他账号"
            )
        }
        if (!wasRunning && !isRunning) {
            return result(
                AccountSwitchTargetStatus.CONFIRMED,
                observations.configuredEmail,
                if (extensionRestarted) "App & CLI 共享凭据已配置，VS Code 扩展已就绪" else "App & CLI 共享凭据已配置并生效"
            )
        }
        return result(
            AccountSwitchTargetStatus.CONFIGURED,
            observations.configuredEmail,
            "App & CLI 共享凭据已配置，App 运行态尚未确认"
        )
    }

    private fun result(
        status: AccountSwitchTargetStatus,
        actualEmail: String? = null,
        message: String? = null
    ): AccountSwitchTargetResult {
        return AccountSwitchTargetResult(status, actualEmail, message)
    }

    private fun matches(actualEmail: String?, targetEmail: String): Boolean {
        return actualEmail?.equals(targetEmail, ignoreCase = true) == true
    }
}
