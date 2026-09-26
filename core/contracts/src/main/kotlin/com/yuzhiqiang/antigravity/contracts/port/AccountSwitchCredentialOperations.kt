package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.HostAccountObservation

/**
 * 账号切换过程中底层凭据与状态快照操作端口。
 * 实现下沉至 :host，消除 :application 对具体文件系统、StateDb、Keychain 及凭据存储的直接依赖。
 */
interface AccountSwitchCredentialOperations {
    /**
     * 捕获切换前的凭据与数据库原始快照。
     */
    fun captureOriginalState(applyToIde: Boolean, applyToAppCli: Boolean): Result<AutoCloseable>

    /**
     * 检查 IDE 是否具备可注入的 StateDb
     */
    fun hasIdeStateDb(): Boolean

    /**
     * 检查 App 是否具备可注入的 StateDb
     */
    fun hasAppStateDb(): Boolean

    /**
     * 注入 IDE 凭据 (state.vscdb)
     */
    fun injectIdeCredentials(account: AccountInfo): Result<Unit>

    /**
     * 同步 App & CLI 共享凭据文件 (~/.gemini/oauth_creds.json 等)
     */
    fun syncSharedCredentials(account: AccountInfo, snapshot: AutoCloseable?): Result<Unit>

    /**
     * 注入系统钥匙串凭据
     */
    fun injectSystemCredentials(account: AccountInfo): Result<Unit>

    /**
     * 注入 App CLI 独立凭据投影 (jetski standalone token + App state.vscdb)
     */
    fun injectAppCliCredentials(account: AccountInfo): Result<Unit>

    /**
     * 回滚 IDE 凭据
     */
    fun restoreIdeCredentials(snapshot: AutoCloseable): Result<Unit>

    /**
     * 回滚 App 凭据 (jetski standalone token + App state.vscdb)
     */
    fun restoreAppCredentials(snapshot: AutoCloseable, jetskiAttempted: Boolean, appDbAttempted: Boolean): Result<Unit>

    /**
     * 回滚系统钥匙串凭据
     */
    fun restoreSystemCredentials(snapshot: AutoCloseable): Result<Unit>

    /**
     * 回滚 App & CLI 共享凭据文件
     */
    fun restoreSharedCredentials(snapshot: AutoCloseable): Result<Unit>

    /**
     * 验证共享凭据文件中的 Refresh Token 是否匹配目标账号
     */
    fun verifyCredentialTokenMatches(targetAccount: AccountInfo): Boolean

    /**
     * 探测 IDE 账号观测 (Runtime + Configured)
     */
    suspend fun detectIdeObservations(ideInstallationPath: String?): HostAccountObservation

    /**
     * 探测 App CLI 账号观测 (Runtime + Configured)
     */
    suspend fun detectAppCliObservations(appInstallationPath: String?): HostAccountObservation
}

