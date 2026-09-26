package com.yuzhiqiang.antigravity.contracts.port

/**
 * 账号切换宿主生命周期测试替身，记录所有方法调用并支持模拟启停失败。
 */
open class FakeAccountSwitchHostOperations(
    var ideRunning: Boolean = false,
    var ideInstalled: Boolean = true,
    var terminateIdeResult: Boolean = true,
    var launchIdeResult: Boolean = true,

    var appRunning: Boolean = false,
    var appInstalled: Boolean = true,
    var terminateAppResult: Boolean = true,
    var launchAppResult: Boolean = true,

    var vsCodeRunning: Boolean = false,
    var terminateVsCodeResult: Boolean = true,
    var launchVsCodeResult: Boolean = true,

    var extensionRunning: Boolean = false,
    var onRestartRunningExtensionBackend: () -> Unit = {}
) : AccountSwitchHostOperations {

    val recordedCalls = mutableListOf<String>()

    override fun isIdeRunning(installationPath: String?): Boolean {
        recordedCalls.add("isIdeRunning($installationPath)")
        return ideRunning
    }

    override fun isIdeInstalled(installationPath: String?): Boolean {
        recordedCalls.add("isIdeInstalled($installationPath)")
        return ideInstalled
    }

    override suspend fun terminateIde(installationPath: String?, force: Boolean): Boolean {
        recordedCalls.add("terminateIde($installationPath, force=$force)")
        if (terminateIdeResult) ideRunning = false
        return terminateIdeResult
    }

    override fun launchIde(installationPath: String?): Boolean {
        recordedCalls.add("launchIde($installationPath)")
        if (launchIdeResult) ideRunning = true
        return launchIdeResult
    }

    override fun isAppRunning(installationPath: String?): Boolean {
        recordedCalls.add("isAppRunning($installationPath)")
        return appRunning
    }

    override fun isAppInstalled(installationPath: String?): Boolean {
        recordedCalls.add("isAppInstalled($installationPath)")
        return appInstalled
    }

    override suspend fun terminateApp(installationPath: String?, force: Boolean): Boolean {
        recordedCalls.add("terminateApp($installationPath, force=$force)")
        if (terminateAppResult) appRunning = false
        return terminateAppResult
    }

    override fun launchApp(installationPath: String?, proxyPort: Int?): Boolean {
        recordedCalls.add("launchApp($installationPath, proxyPort=$proxyPort)")
        if (launchAppResult) appRunning = true
        return launchAppResult
    }

    override fun isVsCodeRunning(): Boolean {
        recordedCalls.add("isVsCodeRunning")
        return vsCodeRunning
    }

    override suspend fun terminateVsCode(force: Boolean): Boolean {
        recordedCalls.add("terminateVsCode(force=$force)")
        if (terminateVsCodeResult) vsCodeRunning = false
        return terminateVsCodeResult
    }

    override fun launchVsCode(): Boolean {
        recordedCalls.add("launchVsCode")
        if (launchVsCodeResult) vsCodeRunning = true
        return launchVsCodeResult
    }

    override fun isExtensionRunning(): Boolean {
        recordedCalls.add("isExtensionRunning")
        return extensionRunning
    }

    override suspend fun restartRunningExtensionBackend() {
        recordedCalls.add("restartRunningExtensionBackend")
        onRestartRunningExtensionBackend()
    }
}

object NoOpAccountSwitchHostOperations : FakeAccountSwitchHostOperations()
