package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.host.model.HostDetailedStatus
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn

/**
 * 宗主 (Host) 生命周期管理 ViewModel —— 从 AppViewModel 拆分。
 *
 * 负责所有宿主环境的检测、接入/断开、重启/启动/终止操作，
 * 以及版本更新检查和路径迁移。
 */
class HostViewModel(
    val configStore: ConfigStore,
    val proxyServer: LocalProxyServer
) : ViewModel() {

    val hostDelegate = HostLifecycleDelegate(
        scope = viewModelScope,
        configStore = configStore,
        proxyServer = proxyServer
    )

    val actualProxyPort: StateFlow<Int> = proxyServer.actualPort

    // --- 宿主详细状态 ---
    val ideDetailedStatus: StateFlow<HostDetailedStatus> get() = hostDelegate.ideDetailedStatus
    val appDetailedStatus: StateFlow<HostDetailedStatus> get() = hostDelegate.appDetailedStatus
    val cliDetailedStatus: StateFlow<HostDetailedStatus> get() = hostDelegate.cliDetailedStatus
    val extensionDetailedStatus: StateFlow<HostDetailedStatus> get() = hostDelegate.extensionDetailedStatus
    val ideHostError: StateFlow<String?> get() = hostDelegate.ideHostError

    // --- 派生便利状态 ---
    val isIdeHostActive: StateFlow<Boolean> = hostDelegate.ideDetailedStatus.map { it.isProxyActive }.stateIn(viewModelScope, SharingStarted.Eagerly, false)
    val isIdeRunning: StateFlow<Boolean> = hostDelegate.ideDetailedStatus.map { it.isRunning }.stateIn(viewModelScope, SharingStarted.Eagerly, false)
    val isIdeInstalled: StateFlow<Boolean> = hostDelegate.ideDetailedStatus.map { it.isInstalled }.stateIn(viewModelScope, SharingStarted.Eagerly, false)

    val isAppHostActive: StateFlow<Boolean> = hostDelegate.appDetailedStatus.map { it.isProxyActive }.stateIn(viewModelScope, SharingStarted.Eagerly, false)
    val isAppRunning: StateFlow<Boolean> = hostDelegate.appDetailedStatus.map { it.isRunning }.stateIn(viewModelScope, SharingStarted.Eagerly, false)
    val isAppInstalled: StateFlow<Boolean> = hostDelegate.appDetailedStatus.map { it.isInstalled }.stateIn(viewModelScope, SharingStarted.Eagerly, false)

    val isCliInstalled: StateFlow<Boolean> = hostDelegate.cliDetailedStatus.map { it.isInstalled }.stateIn(viewModelScope, SharingStarted.Eagerly, false)
    val isCliHostActive: StateFlow<Boolean> = hostDelegate.cliDetailedStatus.map { it.isProxyActive }.stateIn(viewModelScope, SharingStarted.Eagerly, false)

    val isExtensionInstalled: StateFlow<Boolean> = hostDelegate.extensionDetailedStatus.map { it.isInstalled }.stateIn(viewModelScope, SharingStarted.Eagerly, false)
    val isExtensionHostActive: StateFlow<Boolean> = hostDelegate.extensionDetailedStatus.map { it.isProxyActive }.stateIn(viewModelScope, SharingStarted.Eagerly, false)
    val isExtensionRunning: StateFlow<Boolean> = hostDelegate.extensionDetailedStatus.map { it.isRunning }.stateIn(viewModelScope, SharingStarted.Eagerly, false)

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
    data class HostPathDialogState(
        val hostKey: String,
        val hostTitle: String,
        val currentPath: String
    )

    private val _hostPathDialogState = MutableStateFlow<HostPathDialogState?>(null)
    val hostPathDialogState: StateFlow<HostPathDialogState?> = _hostPathDialogState.asStateFlow()

    fun openHostPathDialog(hostKey: String, hostTitle: String) {
        val currentPath = configStore.currentConfig.customHostPaths[hostKey].orEmpty()
        _hostPathDialogState.value = HostPathDialogState(hostKey, hostTitle, currentPath)
    }

    fun closeHostPathDialog() {
        _hostPathDialogState.value = null
    }

    fun saveCustomHostPath(hostKey: String, path: String?) {
        val cleanPath = path?.trim()?.takeIf { it.isNotEmpty() }
        configStore.updateConfig { current ->
            val updatedPaths = current.customHostPaths.toMutableMap()
            if (cleanPath != null) {
                updatedPaths[hostKey] = cleanPath
            } else {
                updatedPaths.remove(hostKey)
            }
            current.copy(customHostPaths = updatedPaths)
        }
        refreshHostStatus()
        UiEventBus.showNotice(if (cleanPath != null) s.hostPathSavedCustom else s.hostPathResetNotice, NoticeKind.SUCCESS)
        closeHostPathDialog()
    }
}

