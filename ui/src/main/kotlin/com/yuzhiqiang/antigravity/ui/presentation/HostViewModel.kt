package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.ProxySummaryMetrics
import com.yuzhiqiang.antigravity.contracts.app.host.HostService
import com.yuzhiqiang.antigravity.contracts.app.activity.ActivityRepository
import com.yuzhiqiang.antigravity.domain.model.host.HostDetailedStatus
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch

/**
 * 宗主 (Host) 生命周期管理 ViewModel —— 从 AppViewModel 拆分。
 *
 * 负责所有宿主环境的检测、接入/断开、重启/启动/终止操作，
 * 以及版本更新检查和路径迁移。
 */
class HostViewModel(
    val service: HostService,
    val hostDelegate: HostLifecycleDelegate,
    val activityRepository: ActivityRepository
) : ViewModel() {
    val config: StateFlow<AppConfig> = service.config
    val isProxyRunning: StateFlow<Boolean> = service.isProxyRunning
    val actualProxyPort: StateFlow<Int> = service.actualProxyPort

    fun startProxy() = viewModelScope.launch(Dispatchers.IO) {
        val result = service.startProxy()
        result.onFailure { error ->
            UiEventBus.showNotice(
                error.message ?: s.commonError,
                NoticeKind.ERROR
            )
        }
    }
    fun stopProxy() = viewModelScope.launch(Dispatchers.IO) { service.stopProxy() }

    fun restartProxy() = viewModelScope.launch(Dispatchers.IO) {
        service.stopProxy()
        kotlinx.coroutines.delay(200L)
        val result = service.startProxy()
        result.onFailure { error ->
            UiEventBus.showNotice(
                error.message ?: s.commonError,
                NoticeKind.ERROR
            )
        }
    }

    fun syncAllHostsPendingUpdate() = viewModelScope.launch(Dispatchers.IO) {
        val port = actualProxyPort.value
        val needsApp = appDetailedStatus.value.needsUpdate
        val needsExt = extensionDetailedStatus.value.needsUpdate
        val needsCli = cliDetailedStatus.value.needsUpdate
        val needsIde = ideDetailedStatus.value.needsUpdate

        var updatedCount = 0
        if (needsApp) {
            hostDelegate.requestToggleAppHost(port)
            updatedCount++
        }
        if (needsExt) {
            hostDelegate.requestToggleExtensionHost(port)
            updatedCount++
        }
        if (needsCli) {
            hostDelegate.requestToggleCliHost(port)
            updatedCount++
        }
        if (needsIde) {
            hostDelegate.requestToggleIdeHost(port)
            updatedCount++
        }
        if (updatedCount > 0) {
            val s = com.yuzhiqiang.antigravity.i18n.currentStrings()
            UiEventBus.showNotice(
                s.overviewPortDriftSyncSuccessNotice(updatedCount),
                NoticeKind.SUCCESS
            )
        }
    }

    val proxySummaryMetrics: StateFlow<ProxySummaryMetrics> = activityRepository.proxySummaryMetrics
    val ideDetailedStatus: StateFlow<HostDetailedStatus> get() = hostDelegate.ideDetailedStatus
    val appDetailedStatus: StateFlow<HostDetailedStatus> get() = hostDelegate.appDetailedStatus
    val cliDetailedStatus: StateFlow<HostDetailedStatus> get() = hostDelegate.cliDetailedStatus
    val extensionDetailedStatus: StateFlow<HostDetailedStatus> get() = hostDelegate.extensionDetailedStatus
    val ideHostError: StateFlow<String?> get() = hostDelegate.ideHostError

    val isIdeHostActive: StateFlow<Boolean> = hostDelegate.isIdeHostActive
    val isIdeRunning: StateFlow<Boolean> = hostDelegate.isIdeRunning
    val isIdeInstalled: StateFlow<Boolean> = hostDelegate.isIdeInstalled
    val isAppHostActive: StateFlow<Boolean> = hostDelegate.isAppHostActive
    val isAppRunning: StateFlow<Boolean> = hostDelegate.isAppRunning
    val isAppInstalled: StateFlow<Boolean> = hostDelegate.isAppInstalled
    val isCliInstalled: StateFlow<Boolean> = hostDelegate.isCliInstalled
    val isCliHostActive: StateFlow<Boolean> = hostDelegate.isCliHostActive
    val isExtensionInstalled: StateFlow<Boolean> = hostDelegate.isExtensionInstalled
    val isExtensionHostActive: StateFlow<Boolean> = hostDelegate.isExtensionHostActive
    val isExtensionRunning: StateFlow<Boolean> = hostDelegate.isExtensionRunning

    val isInitialHostDetecting = hostDelegate.isInitialDetecting
    val operatingHostKeys = hostDelegate.operatingHostKeys
    val refreshingHostKeys = hostDelegate.refreshingHostKeys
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

    val hostPathDialogState get() = hostDelegate.hostPathDialogState
    fun openHostPathDialog(hostKey: String, hostTitle: String) = hostDelegate.openHostPathDialog(hostKey, hostTitle)
    fun closeHostPathDialog() = hostDelegate.closeHostPathDialog()
    fun saveCustomHostPath(hostKey: String, path: String?) = hostDelegate.saveCustomHostPath(hostKey, path)
}
