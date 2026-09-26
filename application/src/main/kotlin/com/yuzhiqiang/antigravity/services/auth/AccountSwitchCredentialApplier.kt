package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.contracts.port.AccountPersistence
import com.yuzhiqiang.antigravity.contracts.port.AccountSwitchCredentialOperations
import com.yuzhiqiang.antigravity.contracts.port.AccountSwitchHostOperations
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.logging.AppLog

/**
 * 负责账号切换过程中的凭据快照捕获、Token 刷新、系统钥匙串及各宿主凭据写入。
 */
internal class AccountSwitchCredentialApplier(
    private val accountStore: AccountPersistence,
    private val credentialOperations: AccountSwitchCredentialOperations,
    private val tokenRefresher: suspend (String) -> Result<OAuthTokens>,
    private val hostOperations: AccountSwitchHostOperations
) {
    private fun log(stage: String, message: String) {
        AppLog.i("Auth/Switch") { "[$stage] $message" }
    }

    fun captureOriginalState(request: AccountSwitchSession.Request): OriginalState {
        val snapshot = credentialOperations.captureOriginalState(
            applyToIde = request.applyToIde,
            applyToAppCli = request.applyToAppCli
        ).getOrThrow()
        return OriginalState(snapshot)
    }

    suspend fun prepareTargetAccount(request: AccountSwitchSession.Request): AccountInfo {
        val storedTargetAccount = accountStore.currentAccounts().firstOrNull { account ->
            account.id == request.targetAccount.id ||
                    account.email.equals(request.targetAccount.email, ignoreCase = true)
        } ?: request.targetAccount
        if (!request.applyToAppCli || storedTargetAccount.tokens.refreshToken.isBlank()) {
            return storedTargetAccount
        }

        log("联网刷新Token", "正在向 Google 刷新 " + storedTargetAccount.email + " 的最新 Access/ID Token...")
        val refreshResult = tokenRefresher(storedTargetAccount.tokens.refreshToken).getOrNull()
            ?: return storedTargetAccount.also {
                log("Token刷新失败", "使用当前缓存的 Token 继续切号")
            }
        val refreshedAccount = storedTargetAccount.copy(
            tokens = storedTargetAccount.tokens.mergeRefreshResult(refreshResult)
        )
        accountStore.updateTokens(
            email = refreshedAccount.email,
            tokens = refreshedAccount.tokens,
            name = refreshedAccount.profile.name,
            avatarUrl = refreshedAccount.profile.avatarUrl
        ).getOrThrow()
        log(
            "Token刷新成功",
            "已持久化最新 Token (idTokenLen=" + (refreshedAccount.tokens.idToken?.length ?: 0) + ")"
        )
        return accountStore.currentAccounts().firstOrNull { account -> account.id == refreshedAccount.id }
            ?: refreshedAccount
    }

    suspend fun applyCredentials(
        request: AccountSwitchSession.Request,
        ideWasRunning: Boolean,
        appWasRunning: Boolean,
        changes: AppliedChanges,
        originalSnapshot: AutoCloseable?
    ): AccountInfo {
        request.progressCallback?.invoke("2/4 正在写入目标账号与 App & CLI 共享凭据...")
        log(
            "切号开始",
            "目标账号: " + request.targetAccount.email + ", applyToIde=" + request.applyToIde + ", applyToAppCli=" + request.applyToAppCli
        )

        val targetAccount = request.targetAccount

        if (request.applyToIde && (!ideWasRunning || request.restartIde)) {
            val ideDbExists = credentialOperations.hasIdeStateDb()
            if (hostOperations.isIdeInstalled(request.ideInstallationPath) && ideDbExists) {
                log("IDE凭据注入", "正在向 IDE state.vscdb 写入账号数据...")
                credentialOperations.injectIdeCredentials(targetAccount).getOrThrow()
                changes.ideDbWritten = true
                log("IDE凭据注入完成", "已更新 IDE state.vscdb")
            } else {
                changes.ideUnavailable = true
            }
        }

        if (!request.applyToAppCli) {
            return targetAccount
        }

        // 同步写入官方与镜像 OAuth 凭据文件
        log("凭据文件同步", "正在写入 ~/.gemini/oauth_creds.json 及镜像文件...")
        changes.sharedCredentialsWriteAttempted = true
        credentialOperations.syncSharedCredentials(targetAccount, originalSnapshot).getOrThrow()
        changes.sharedCredentialsWritten = true
        changes.appUnavailable = !hostOperations.isAppInstalled(request.appInstallationPath)

        // 核心突破：注入系统级安全存储 (macOS Keychain: service=gemini, account=antigravity / Windows Credential Manager)
        log("Keychain注入", "正在向系统钥匙串静默写入 Antigravity 认证凭据...")
        changes.systemCredentialWriteAttempted = true
        val keychainResult = credentialOperations.injectSystemCredentials(targetAccount)
        requireStep(
            keychainResult.isSuccess,
            "系统钥匙串凭据注入失败: " + keychainResult.exceptionOrNull()?.message
        )

        if (appWasRunning && !request.restartApp) {
            return targetAccount
        }

        changes.jetskiTokenWriteAttempted = true
        credentialOperations.injectAppCliCredentials(targetAccount).getOrThrow()
        changes.jetskiTokenWritten = true
        if (credentialOperations.hasAppStateDb()) {
            changes.appDbWritten = true
        }

        log("App凭据写入完成", "所有文件与系统钥匙串已就绪")
        return targetAccount
    }

    private fun requireStep(isSuccess: Boolean, message: String) {
        if (!isSuccess) {
            throw IllegalStateException(message)
        }
    }
}
