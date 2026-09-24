package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.host.app.AppHostManager
import com.yuzhiqiang.antigravity.host.cli.CliHostManager
import com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager
import com.yuzhiqiang.antigravity.host.ide.IdeHostManager

/**
 * 宿主底层进程控制与接管操作器。
 * 负责执行各宿主客户端的启动、退出、重启以及注入配置变更与重置。
 */
class HostProcessOperations(
    private val configStore: ConfigStore
) {
    private val customHostPaths get() = configStore.currentConfig.customHostPaths

    // --- IDE 操作 ---
    suspend fun restartIde(): Boolean = IdeHostManager.restart(customHostPaths["ide"])
    fun launchIde(): Boolean = IdeHostManager.launch(customHostPaths["ide"])
    suspend fun killIde(): Boolean = IdeHostManager.terminate(customHostPaths["ide"], force = true)
    fun isIdeRunning(): Boolean = IdeHostManager.isRunning(customHostPaths["ide"])
    fun isIdeActive(actualPort: Int): Boolean = IdeHostManager.isActive(actualPort)
    fun enableIde(actualPort: Int): Boolean = IdeHostManager.enable(actualPort)
    fun disableIde(): Boolean = IdeHostManager.forceReset()
    fun forceResetIde(): Boolean = IdeHostManager.forceReset()

    // --- APP 操作 ---
    suspend fun restartApp(actualPort: Int? = null): Boolean = AppHostManager.restart(customHostPaths["app"], actualPort)
    fun launchApp(actualPort: Int? = null): Boolean = AppHostManager.launch(customHostPaths["app"], actualPort)
    suspend fun killApp(): Boolean = AppHostManager.terminate(customHostPaths["app"], force = true)
    fun isAppRunning(): Boolean = AppHostManager.isRunning(customHostPaths["app"])
    fun isAppActive(actualPort: Int): Boolean = AppHostManager.isActive(actualPort, customHostPaths["app"])
    fun enableApp(actualPort: Int): Boolean = AppHostManager.enable(actualPort, customHostPaths["app"])
    fun disableApp(): Boolean = AppHostManager.forceReset(customHostPaths["app"])
    fun forceResetApp(): Boolean = AppHostManager.forceReset(customHostPaths["app"])

    // --- CLI 操作 ---
    fun enableCli(actualPort: Int): Boolean = CliHostManager.enable(actualPort, customHostPaths["cli"])
    fun disableCli(): Boolean = CliHostManager.disable()
    fun forceResetCli(): Boolean = CliHostManager.forceReset()
    fun isCliActive(actualPort: Int): Boolean = CliHostManager.isActive(actualPort)

    // --- EXTENSION 操作 ---
    suspend fun restartExtension(actualPort: Int? = null): Boolean = ExtensionHostManager.restart(customHostPaths["extension"], actualPort)
    fun launchExtension(actualPort: Int? = null): Boolean = ExtensionHostManager.launch(customHostPaths["extension"], actualPort)
    suspend fun killExtension(): Boolean = ExtensionHostManager.terminate(customHostPaths["extension"], force = true)
    fun isExtensionRunning(): Boolean = ExtensionHostManager.isRunning(customHostPaths["extension"])
    fun enableExtension(actualPort: Int): Boolean = ExtensionHostManager.enable(actualPort)
    fun disableExtension(): Boolean = ExtensionHostManager.forceReset()
    fun forceResetExtension(): Boolean = ExtensionHostManager.forceReset()
}
