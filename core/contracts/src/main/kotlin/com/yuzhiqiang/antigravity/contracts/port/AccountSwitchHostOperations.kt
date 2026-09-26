package com.yuzhiqiang.antigravity.contracts.port

/**
 * 账号切换过程中所需的宿主生命周期原语端口。
 * 供切号事务与回滚机制调用，解耦对具体 host 实现类的直接依赖。
 */
interface AccountSwitchHostOperations {
    fun isIdeRunning(installationPath: String?): Boolean
    fun isIdeInstalled(installationPath: String?): Boolean
    suspend fun terminateIde(installationPath: String?, force: Boolean = true): Boolean
    fun launchIde(installationPath: String?): Boolean

    fun isAppRunning(installationPath: String?): Boolean
    fun isAppInstalled(installationPath: String?): Boolean
    suspend fun terminateApp(installationPath: String?, force: Boolean = true): Boolean
    fun launchApp(installationPath: String?, proxyPort: Int?): Boolean

    fun isVsCodeRunning(): Boolean
    suspend fun terminateVsCode(force: Boolean = true): Boolean
    fun launchVsCode(): Boolean

    fun isExtensionRunning(): Boolean
    suspend fun restartRunningExtensionBackend()
}
