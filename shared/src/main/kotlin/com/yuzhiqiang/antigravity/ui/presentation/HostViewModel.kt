package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.host.model.HostDetailedStatus
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch

/**
 * 宗主 (Host) 生命周期管理 ViewModel —— 从 AppViewModel 拆分。
 *
 * 负责所有宿主环境的检测、接入/断开、重启/启动/终止操作，
 * 以及版本更新检查和路径迁移。
 */
class HostViewModel(
    val configStore: ConfigStore,
    val proxyServer: LocalProxyServer,
    val hostDelegate: HostLifecycleDelegate,
    private val runtime: AppRuntime? = null
) : ViewModel() {

    constructor(runtime: AppRuntime) : this(
        configStore = runtime.configStore,
        proxyServer = runtime.proxyServer,
        hostDelegate = runtime.hostDelegate,
        runtime = runtime
    )

    val config: StateFlow<AppConfig> = configStore.configState
    val isProxyRunning: StateFlow<Boolean> = proxyServer.isRunning
    val actualProxyPort: StateFlow<Int> = proxyServer.actualPort

    fun startProxy() {
        viewModelScope.launch(Dispatchers.IO) {
            proxyServer.start(configStore.currentConfig.proxyPort)
        }
    }

    fun stopProxy() {
        viewModelScope.launch(Dispatchers.IO) {
            proxyServer.stop()
        }
    }

    // --- 代理概览指标 ---
    val proxySummaryMetrics: StateFlow<ProxySummaryMetrics> = ActivityRecorder.logs
        .map { logs ->
            if (logs.isEmpty()) {
                ProxySummaryMetrics()
            } else {
                val total = logs.size
                val failedCount = logs.count { it.statusCode >= 400 }
                val rate = ((total - failedCount) * 100f / total).toInt()
                val completed = logs.filter { !it.isPending && it.durationMs > 0 }
                val avgLatency = if (completed.isEmpty()) 0L else completed.map { it.durationMs }.average().toLong()
                ProxySummaryMetrics(
                    totalRequests = total,
                    successRateText = "$rate%",
                    avgLatencyText = com.yuzhiqiang.antigravity.ui.utils.formatDuration(avgLatency)
                )
            }
        }
        .stateIn(
            scope = viewModelScope,
            started = SharingStarted.WhileSubscribed(5000),
            initialValue = ProxySummaryMetrics()
        )

    // --- 宿主详细状态 ---
    val ideDetailedStatus: StateFlow<HostDetailedStatus> get() = hostDelegate.ideDetailedStatus
    val appDetailedStatus: StateFlow<HostDetailedStatus> get() = hostDelegate.appDetailedStatus
    val cliDetailedStatus: StateFlow<HostDetailedStatus> get() = hostDelegate.cliDetailedStatus
    val extensionDetailedStatus: StateFlow<HostDetailedStatus> get() = hostDelegate.extensionDetailedStatus
    val ideHostError: StateFlow<String?> get() = hostDelegate.ideHostError

    // --- 派生便利状态 ---
    val isIdeHostActive: StateFlow<Boolean> = runtime?.isIdeHostActive
        ?: hostDelegate.ideDetailedStatus.map { it.isProxyActive }.stateIn(viewModelScope, SharingStarted.Eagerly, false)
    val isIdeRunning: StateFlow<Boolean> = runtime?.isIdeRunning
        ?: hostDelegate.ideDetailedStatus.map { it.isRunning }.stateIn(viewModelScope, SharingStarted.Eagerly, false)
    val isIdeInstalled: StateFlow<Boolean> = runtime?.isIdeInstalled
        ?: hostDelegate.ideDetailedStatus.map { it.isInstalled }.stateIn(viewModelScope, SharingStarted.Eagerly, false)

    val isAppHostActive: StateFlow<Boolean> = runtime?.isAppHostActive
        ?: hostDelegate.appDetailedStatus.map { it.isProxyActive }.stateIn(viewModelScope, SharingStarted.Eagerly, false)
    val isAppRunning: StateFlow<Boolean> = runtime?.isAppRunning
        ?: hostDelegate.appDetailedStatus.map { it.isRunning }.stateIn(viewModelScope, SharingStarted.Eagerly, false)
    val isAppInstalled: StateFlow<Boolean> = runtime?.isAppInstalled
        ?: hostDelegate.appDetailedStatus.map { it.isInstalled }.stateIn(viewModelScope, SharingStarted.Eagerly, false)

    val isCliInstalled: StateFlow<Boolean> = runtime?.isCliInstalled
        ?: hostDelegate.cliDetailedStatus.map { it.isInstalled }.stateIn(viewModelScope, SharingStarted.Eagerly, false)
    val isCliHostActive: StateFlow<Boolean> = runtime?.isCliHostActive
        ?: hostDelegate.cliDetailedStatus.map { it.isProxyActive }.stateIn(viewModelScope, SharingStarted.Eagerly, false)

    val isExtensionInstalled: StateFlow<Boolean> = runtime?.isExtensionInstalled
        ?: hostDelegate.extensionDetailedStatus.map { it.isInstalled }.stateIn(viewModelScope, SharingStarted.Eagerly, false)
    val isExtensionHostActive: StateFlow<Boolean> = runtime?.isExtensionHostActive
        ?: hostDelegate.extensionDetailedStatus.map { it.isProxyActive }.stateIn(viewModelScope, SharingStarted.Eagerly, false)
    val isExtensionRunning: StateFlow<Boolean> = runtime?.isExtensionRunning
        ?: hostDelegate.extensionDetailedStatus.map { it.isRunning }.stateIn(viewModelScope, SharingStarted.Eagerly, false)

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
    private val _localHostPathDialogState = MutableStateFlow<AppRuntime.HostPathDialogState?>(null)
    val hostPathDialogState: StateFlow<AppRuntime.HostPathDialogState?> get() = runtime?.hostPathDialogState ?: _localHostPathDialogState

    fun openHostPathDialog(hostKey: String, hostTitle: String) {
        if (runtime != null) {
            runtime.openHostPathDialog(hostKey, hostTitle)
        } else {
            val currentPath = configStore.currentConfig.customHostPaths[hostKey].orEmpty()
            _localHostPathDialogState.value = AppRuntime.HostPathDialogState(hostKey, hostTitle, currentPath)
        }
    }

    fun closeHostPathDialog() {
        if (runtime != null) {
            runtime.closeHostPathDialog()
        } else {
            _localHostPathDialogState.value = null
        }
    }

    fun saveCustomHostPath(hostKey: String, path: String?) {
        if (runtime != null) {
            runtime.saveCustomHostPath(hostKey, path)
        } else {
            viewModelScope.launch(Dispatchers.IO) {
                val normalized = path?.trim()?.takeIf { it.isNotEmpty() }
                configStore.updateConfig { current ->
                    val nextPaths = current.customHostPaths.toMutableMap()
                    if (normalized == null) {
                        nextPaths.remove(hostKey)
                    } else {
                        nextPaths[hostKey] = normalized
                    }
                    current.copy(customHostPaths = nextPaths)
                }
                refreshHost(hostKey, forceVersionCheck = true)
            }
            closeHostPathDialog()
        }
    }
}
