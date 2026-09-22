package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import com.yuzhiqiang.antigravity.host.model.HostDetailedStatus
import kotlinx.coroutines.flow.StateFlow

/**
 * 宗主 (Host) 生命周期管理 ViewModel —— 从 AppViewModel 拆分。
 *
 * 负责所有宿主环境的检测、接入/断开、重启/启动/终止操作，
 * 以及版本更新检查和路径迁移。
 */
class HostViewModel(private val runtime: AppRuntime) : ViewModel() {
    val configStore = runtime.configStore
    val proxyServer = runtime.proxyServer
    val hostDelegate = runtime.hostDelegate

    val actualProxyPort: StateFlow<Int> = proxyServer.actualPort

    // --- 宿主详细状态 ---
    val ideDetailedStatus: StateFlow<HostDetailedStatus> get() = hostDelegate.ideDetailedStatus
    val appDetailedStatus: StateFlow<HostDetailedStatus> get() = hostDelegate.appDetailedStatus
    val cliDetailedStatus: StateFlow<HostDetailedStatus> get() = hostDelegate.cliDetailedStatus
    val extensionDetailedStatus: StateFlow<HostDetailedStatus> get() = hostDelegate.extensionDetailedStatus
    val ideHostError: StateFlow<String?> get() = hostDelegate.ideHostError

    // --- 派生便利状态 ---
    val isIdeHostActive: StateFlow<Boolean> = runtime.isIdeHostActive
    val isIdeRunning: StateFlow<Boolean> = runtime.isIdeRunning
    val isIdeInstalled: StateFlow<Boolean> = runtime.isIdeInstalled

    val isAppHostActive: StateFlow<Boolean> = runtime.isAppHostActive
    val isAppRunning: StateFlow<Boolean> = runtime.isAppRunning
    val isAppInstalled: StateFlow<Boolean> = runtime.isAppInstalled

    val isCliInstalled: StateFlow<Boolean> = runtime.isCliInstalled
    val isCliHostActive: StateFlow<Boolean> = runtime.isCliHostActive

    val isExtensionInstalled: StateFlow<Boolean> = runtime.isExtensionInstalled
    val isExtensionHostActive: StateFlow<Boolean> = runtime.isExtensionHostActive
    val isExtensionRunning: StateFlow<Boolean> = runtime.isExtensionRunning

    val isInitialHostDetecting: StateFlow<Boolean> = hostDelegate.isInitialDetecting
    val operatingHostKeys: StateFlow<Set<String>> = hostDelegate.operatingHostKeys
    val refreshingHostKeys: StateFlow<Set<String>> = hostDelegate.refreshingHostKeys
    val hostVersionUpdates = hostDelegate.hostVersionUpdates

    // --- I18n ---
    private val s get() = com.yuzhiqiang.antigravity.i18n.I18nManager.strings

    // --- 宿主操作方法 ---
    fun refreshHostStatus(forceVersionCheck: Boolean = false) = hostDelegate.refreshHostStatus(actualProxyPort.value, forceVersionCheck)
    fun refreshHost(hostKey: String, forceVersionCheck: Boolean = true) = hostDelegate.refreshHost(hostKey, actualProxyPort.value, forceVersionCheck)

    fun toggleIdeHost() = hostDelegate.requestToggleIdeHost(actualProxyPort.value)
    fun requestToggleIdeHost() = hostDelegate.requestToggleIdeHost(actualProxyPort.value)
    fun requestRestartOrLaunchIde(isIdeRunning: Boolean) {
        if (isIdeRunning) {
            UiEventBus.showConfirmDialog(
                UiEventBus.ConfirmDialogState(
                    title = s.hostRestartConfirmTitle(s.hostIdeTitle),
                    message = s.hostRestartConfirmMessage(s.hostIdeTitle),
                    confirmLabel = s.hostRestart,
                    cancelLabel = s.commonCancel,
                    isDestructive = false,
                    onConfirm = { hostDelegate.restartIde(actualProxyPort.value) }
                )
            )
        } else {
            hostDelegate.launchIde(actualProxyPort.value)
        }
    }
    fun restartIde() = hostDelegate.restartIde(actualProxyPort.value)
    fun launchIde() = hostDelegate.launchIde(actualProxyPort.value)
    fun requestKillIde() {
        UiEventBus.showConfirmDialog(
            UiEventBus.ConfirmDialogState(
                title = s.hostKillConfirmTitle(s.hostIdeTitle),
                message = s.hostKillConfirmMessage(s.hostIdeTitle),
                confirmLabel = s.hostKill,
                cancelLabel = s.commonCancel,
                isDestructive = true,
                onConfirm = { hostDelegate.killIde(actualProxyPort.value) }
            )
        )
    }
    fun killIde() = hostDelegate.killIde(actualProxyPort.value)

    fun toggleCliHost() = hostDelegate.requestToggleCliHost(actualProxyPort.value)
    fun requestToggleCliHost() = hostDelegate.requestToggleCliHost(actualProxyPort.value)
    fun copyCliLaunchCommand() = hostDelegate.copyCliLaunchCommand(actualProxyPort.value)
    fun migrateSharedHostEnvironment() = hostDelegate.requestMigrateSharedEnvironment(actualProxyPort.value)

    fun toggleAppHost() = hostDelegate.requestToggleAppHost(actualProxyPort.value)
    fun requestToggleAppHost() = hostDelegate.requestToggleAppHost(actualProxyPort.value)
    fun requestRestartOrLaunchApp(isAppRunning: Boolean) {
        if (isAppRunning) {
            UiEventBus.showConfirmDialog(
                UiEventBus.ConfirmDialogState(
                    title = s.hostRestartConfirmTitle(s.hostAppTitle),
                    message = s.hostRestartConfirmMessage(s.hostAppTitle),
                    confirmLabel = s.hostRestart,
                    cancelLabel = s.commonCancel,
                    isDestructive = false,
                    onConfirm = { hostDelegate.restartApp(actualProxyPort.value) }
                )
            )
        } else {
            hostDelegate.launchApp(actualProxyPort.value)
        }
    }
    fun restartApp() = hostDelegate.restartApp(actualProxyPort.value)
    fun launchApp() = hostDelegate.launchApp(actualProxyPort.value)
    fun requestKillApp() {
        UiEventBus.showConfirmDialog(
            UiEventBus.ConfirmDialogState(
                title = s.hostKillConfirmTitle(s.hostAppTitle),
                message = s.hostKillConfirmMessage(s.hostAppTitle),
                confirmLabel = s.hostKill,
                cancelLabel = s.commonCancel,
                isDestructive = true,
                onConfirm = { hostDelegate.killApp(actualProxyPort.value) }
            )
        )
    }
    fun killApp() = hostDelegate.killApp(actualProxyPort.value)

    fun toggleExtensionHost() = hostDelegate.requestToggleExtensionHost(actualProxyPort.value)
    fun requestToggleExtensionHost() = hostDelegate.requestToggleExtensionHost(actualProxyPort.value)
    fun requestRestartOrLaunchExtension(isExtensionRunning: Boolean) {
        if (isExtensionRunning) {
            UiEventBus.showConfirmDialog(
                UiEventBus.ConfirmDialogState(
                    title = s.hostRestartConfirmTitle(s.hostExtensionTitle),
                    message = s.hostRestartConfirmMessage(s.hostExtensionTitle),
                    confirmLabel = s.hostRestart,
                    cancelLabel = s.commonCancel,
                    isDestructive = false,
                    onConfirm = { hostDelegate.restartExtension(actualProxyPort.value) }
                )
            )
        } else {
            hostDelegate.launchExtension(actualProxyPort.value)
        }
    }
    fun restartExtension() = hostDelegate.restartExtension(actualProxyPort.value)
    fun launchExtension() = hostDelegate.launchExtension(actualProxyPort.value)
    fun requestKillExtension() {
        UiEventBus.showConfirmDialog(
            UiEventBus.ConfirmDialogState(
                title = s.hostKillConfirmTitle(s.hostExtensionTitle),
                message = s.hostKillConfirmMessage(s.hostExtensionTitle),
                confirmLabel = s.hostKill,
                cancelLabel = s.commonCancel,
                isDestructive = true,
                onConfirm = { hostDelegate.killExtension(actualProxyPort.value) }
            )
        )
    }
    fun killExtension() = hostDelegate.killExtension(actualProxyPort.value)

    fun forceResetHost(hostKey: String) = hostDelegate.requestForceResetHost(hostKey, actualProxyPort.value)

    // --- 宿主路径对话框 ---
    val hostPathDialogState get() = runtime.hostPathDialogState
    fun openHostPathDialog(hostKey: String, hostTitle: String) = runtime.openHostPathDialog(hostKey, hostTitle)
    fun closeHostPathDialog() = runtime.closeHostPathDialog()
    fun saveCustomHostPath(hostKey: String, path: String?) = runtime.saveCustomHostPath(hostKey, path)
}
