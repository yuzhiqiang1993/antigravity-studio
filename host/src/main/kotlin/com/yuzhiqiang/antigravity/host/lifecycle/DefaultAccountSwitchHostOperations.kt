package com.yuzhiqiang.antigravity.host.lifecycle

import com.yuzhiqiang.antigravity.contracts.port.AccountSwitchHostOperations
import com.yuzhiqiang.antigravity.host.app.AppHostManager
import com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager
import com.yuzhiqiang.antigravity.host.ide.IdeHostManager

/**
 * 宿主生命周期在 host 层的具体适配实现。
 * 委托至 IDE、App 与 Extension 的各宿主管理器。
 */
object DefaultAccountSwitchHostOperations : AccountSwitchHostOperations {
    override fun isIdeRunning(installationPath: String?): Boolean =
        IdeHostManager.isRunning(installationPath)

    override fun isIdeInstalled(installationPath: String?): Boolean =
        IdeHostManager.isInstalled(installationPath)

    override suspend fun terminateIde(installationPath: String?, force: Boolean): Boolean =
        IdeHostManager.terminate(installationPath, force = force)

    override fun launchIde(installationPath: String?): Boolean =
        IdeHostManager.launch(installationPath)

    override fun isAppRunning(installationPath: String?): Boolean =
        AppHostManager.isRunning(installationPath)

    override fun isAppInstalled(installationPath: String?): Boolean =
        AppHostManager.isInstalled(installationPath)

    override suspend fun terminateApp(installationPath: String?, force: Boolean): Boolean =
        AppHostManager.terminate(installationPath, force = force)

    override fun launchApp(installationPath: String?, proxyPort: Int?): Boolean =
        AppHostManager.launch(installationPath, proxyPort = proxyPort)

    override fun isVsCodeRunning(): Boolean =
        ExtensionHostManager.isVsCodeRunning()

    override suspend fun terminateVsCode(force: Boolean): Boolean =
        ExtensionHostManager.terminateVsCode(force = force)

    override fun launchVsCode(): Boolean =
        ExtensionHostManager.launchVsCode()

    override fun isExtensionRunning(): Boolean =
        ExtensionHostManager.isRunning()

    override suspend fun restartRunningExtensionBackend() =
        ExtensionHostManager.restartRunningExtensionBackend()
}
