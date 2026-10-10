package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.host.ClientConfigurationState
import com.yuzhiqiang.antigravity.domain.model.host.ClientIntegrationState
import com.yuzhiqiang.antigravity.domain.model.host.HostDetailedStatus
import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.host.HostProcessAction
import com.yuzhiqiang.antigravity.contracts.app.host.HostObservationService
import com.yuzhiqiang.antigravity.contracts.app.host.HostService
import com.yuzhiqiang.antigravity.contracts.app.platform.DesktopPlatform
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.launch

/**
 * 宿主环境生命周期外观 Delegate：
 * 负责 IDE、App、CLI、Extension 四大宿主的状态探测与操作分发，委托 HostLifecycleManager 执行统一调度。
 */
class HostLifecycleDelegate(
    private val scope: CoroutineScope,
    val service: HostService,
    private val platform: DesktopPlatform,
    private val observationService: HostObservationService? = null
) {
    private val _fallbackIdeDetailedStatus = MutableStateFlow(
        HostDetailedStatus(
            HostType.IDE,
            isInstalled = false,
            isRunning = false,
            integrationState = ClientIntegrationState.UNAVAILABLE,
            configurationState = ClientConfigurationState.UNAVAILABLE
        )
    )
    val ideDetailedStatus: StateFlow<HostDetailedStatus> =
        observationService?.ideStatus ?: _fallbackIdeDetailedStatus.asStateFlow()

    private val _isInitialDetecting = MutableStateFlow(true)
    val isInitialDetecting: StateFlow<Boolean> = _isInitialDetecting.asStateFlow()

    private val _fallbackAppDetailedStatus = MutableStateFlow(
        HostDetailedStatus(
            HostType.APP,
            isInstalled = false,
            isRunning = false,
            integrationState = ClientIntegrationState.UNAVAILABLE,
            configurationState = ClientConfigurationState.UNAVAILABLE
        )
    )
    val appDetailedStatus: StateFlow<HostDetailedStatus> =
        observationService?.appStatus ?: _fallbackAppDetailedStatus.asStateFlow()

    private val _fallbackCliDetailedStatus = MutableStateFlow(
        HostDetailedStatus(
            HostType.CLI,
            isInstalled = false,
            isRunning = false,
            integrationState = ClientIntegrationState.UNAVAILABLE,
            configurationState = ClientConfigurationState.UNAVAILABLE
        )
    )
    val cliDetailedStatus: StateFlow<HostDetailedStatus> =
        observationService?.cliStatus ?: _fallbackCliDetailedStatus.asStateFlow()

    private val _fallbackExtensionDetailedStatus = MutableStateFlow(
        HostDetailedStatus(
            HostType.EXTENSION,
            isInstalled = false,
            isRunning = false,
            integrationState = ClientIntegrationState.UNAVAILABLE,
            configurationState = ClientConfigurationState.UNAVAILABLE
        )
    )
    val extensionDetailedStatus: StateFlow<HostDetailedStatus> =
        observationService?.extensionStatus ?: _fallbackExtensionDetailedStatus.asStateFlow()

    private fun updateDetailedStatus(status: HostDetailedStatus) {
        if (observationService != null) {
            observationService.updateHostStatus(status)
        } else {
            when (status.type) {
                HostType.IDE -> _fallbackIdeDetailedStatus.value = status
                HostType.APP -> _fallbackAppDetailedStatus.value = status
                HostType.CLI -> _fallbackCliDetailedStatus.value = status
                HostType.EXTENSION -> _fallbackExtensionDetailedStatus.value = status
            }
        }
    }

    private val _ideHostError = MutableStateFlow<String?>(null)
    val ideHostError: StateFlow<String?> = _ideHostError.asStateFlow()

    private val _operatingHostKeys = MutableStateFlow<Set<String>>(emptySet())
    val operatingHostKeys: StateFlow<Set<String>> = _operatingHostKeys.asStateFlow()

    private val _refreshingHostKeys = MutableStateFlow<Set<String>>(emptySet())
    val refreshingHostKeys: StateFlow<Set<String>> = _refreshingHostKeys.asStateFlow()

    val hostVersionUpdates = service.versionUpdates

    private val lifecycleManager = HostLifecycleManager(
        scope = scope,
        isProxyRunning = service.isProxyRunning,
        operatingHostKeys = _operatingHostKeys,
        refreshCallback = { refreshHostStatus(it) }
    )

    private val whileSubscribed = SharingStarted.WhileSubscribed(stopTimeoutMillis = 5_000)

    val isIdeHostActive: StateFlow<Boolean> = ideDetailedStatus.map { it.isProxyActive }.stateIn(scope, whileSubscribed, false)
    val isIdeRunning: StateFlow<Boolean> = ideDetailedStatus.map { it.isRunning }.stateIn(scope, whileSubscribed, false)
    val isIdeInstalled: StateFlow<Boolean> = ideDetailedStatus.map { it.isInstalled }.stateIn(scope, whileSubscribed, false)
    val isAppHostActive: StateFlow<Boolean> = appDetailedStatus.map { it.isProxyActive }.stateIn(scope, whileSubscribed, false)
    val isAppRunning: StateFlow<Boolean> = appDetailedStatus.map { it.isRunning }.stateIn(scope, whileSubscribed, false)
    val isAppInstalled: StateFlow<Boolean> = appDetailedStatus.map { it.isInstalled }.stateIn(scope, whileSubscribed, false)
    val isCliInstalled: StateFlow<Boolean> = cliDetailedStatus.map { it.isInstalled }.stateIn(scope, whileSubscribed, false)
    val isCliHostActive: StateFlow<Boolean> = cliDetailedStatus.map { it.isProxyActive }.stateIn(scope, whileSubscribed, false)
    val isExtensionInstalled: StateFlow<Boolean> = extensionDetailedStatus.map { it.isInstalled }.stateIn(scope, whileSubscribed, false)
    val isExtensionHostActive: StateFlow<Boolean> = extensionDetailedStatus.map { it.isProxyActive }.stateIn(scope, whileSubscribed, false)
    val isExtensionRunning: StateFlow<Boolean> = extensionDetailedStatus.map { it.isRunning }.stateIn(scope, whileSubscribed, false)


    data class HostPathDialogState(
        val hostKey: String,
        val hostTitle: String,
        val currentPath: String
    )

    private val _hostPathDialogState = MutableStateFlow<HostPathDialogState?>(null)
    val hostPathDialogState: StateFlow<HostPathDialogState?> = _hostPathDialogState.asStateFlow()

    fun openHostPathDialog(hostKey: String, hostTitle: String) {
        val currentPath = service.config.value.customHostPaths[hostKey].orEmpty()
        _hostPathDialogState.value = HostPathDialogState(hostKey, hostTitle, currentPath)
    }

    fun closeHostPathDialog() {
        _hostPathDialogState.value = null
    }

    fun saveCustomHostPath(hostKey: String, path: String?) = pathCommands.submit {
        val cleanPath = path?.trim()?.takeIf { it.isNotEmpty() }
        service.saveCustomHostPath(hostKey, cleanPath)
        currentCoroutineContext().ensureActive()
        refreshHostStatus(service.actualProxyPort.value)
        UiEventBus.showNotice(if (cleanPath != null) s.hostPathSavedCustom else s.hostPathResetNotice, NoticeKind.SUCCESS)
        closeHostPathDialog()
    }

    private val pathCommands = SettingCommandRunner(scope) { error ->
        showNotice(error.message ?: s.commonUnknown, NoticeKind.ERROR)
    }

    private val s get() = com.yuzhiqiang.antigravity.i18n.I18nManager.strings
    private fun showNotice(message: String, kind: NoticeKind) = UiEventBus.showNotice(message, kind)
    private fun showConfirmDialog(state: UiEventBus.ConfirmDialogState) = UiEventBus.showConfirmDialog(state)

    fun refreshHost(hostKey: String, actualPort: Int, forceVersionCheck: Boolean = true) = scope.launch(Dispatchers.IO) {
        while (true) {
            val current = _refreshingHostKeys.value
            if (hostKey in current) return@launch
            if (_refreshingHostKeys.compareAndSet(current, current + hostKey)) break
        }
        val minDelayJob = launch { kotlinx.coroutines.delay(400.milliseconds) }
        try {
            val status = service.inspectHost(hostKey, actualPort)
            currentCoroutineContext().ensureActive()
            when (hostKey) {
                "ide", "app", "cli", "extension" -> updateDetailedStatus(status)
            }
            if (forceVersionCheck) service.checkVersions(mapOf(hostKey to status.version), force = true)
            minDelayJob.join()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            AppLog.w("Host/Lifecycle", e) { "检查组件 $hostKey 状态异常: ${e.message}" }
        } finally {
            _refreshingHostKeys.update { it - hostKey }
        }
    }

    fun refreshHostStatus(actualPort: Int, forceVersionCheck: Boolean = false) = scope.launch(Dispatchers.IO) {
        try {
            if (observationService != null) {
                observationService.refreshHostStatus(actualPort, forceVersionCheck)
            } else {
                val result = service.inspectAll(actualPort)
                currentCoroutineContext().ensureActive()
                _fallbackIdeDetailedStatus.value = result.ideStatus
                _fallbackAppDetailedStatus.value = result.appStatus
                _fallbackCliDetailedStatus.value = result.cliStatus
                _fallbackExtensionDetailedStatus.value = result.extensionStatus
                val versions = mapOf(
                    "ide" to result.ideStatus.version,
                    "app" to result.appStatus.version,
                    "cli" to result.cliStatus.version,
                    "extension" to result.extensionStatus.version
                )
                scope.launch { service.checkVersions(versions, forceVersionCheck) }
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            AppLog.w("Host/Lifecycle", e) { "检查宿主状态异常: ${e.message}" }
        } finally {
            _isInitialDetecting.value = false
        }
    }

    // --- IDE 宿主 ---

    fun requestToggleIdeHost(actualPort: Int) {
        val currentStatus = ideDetailedStatus.value
        lifecycleManager.requestToggleHost(
            hostKey = "ide",
            hostTitle = s.hostIdeTitle,
            status = currentStatus.copy(isInstalled = true), // IDE 始终视为已安装
            actualPort = actualPort,
            updateConfirmTitle = s.hostIdeUpdateConfirmTitle,
            updateConfirmMessage = { endpoint, port ->
                if (currentStatus.isRunning) s.hostIdeUpdateConfirmMessageRunning(endpoint, port)
                else s.hostIdeUpdateConfirmMessageStopped(endpoint, port)
            },
            enableConfirmTitle = s.hostIdeEnableConfirmTitle,
            enableConfirmMessageRunning = s.hostIdeEnableConfirmMessageRunning,
            enableConfirmMessageStopped = s.hostIdeEnableConfirmMessageStopped,
            disableConfirmTitle = s.hostIdeDisableConfirmTitle,
            disableConfirmMessageRunning = s.hostIdeDisableConfirmMessageRunning,
            disableConfirmMessageStopped = s.hostIdeDisableConfirmMessageStopped,
            onEnable = { isRunning, isUpdate -> enableIdeHostInternal(isRunning, actualPort, isUpdate) },
            onDisable = { isRunning -> disableIdeHostInternal(isRunning, actualPort) }
        )
    }

    fun enableIdeHostInternal(wasRunning: Boolean, actualPort: Int, isUpdate: Boolean = false) {
        lifecycleManager.launchHostAction("ide", actualPort) {
            val result = service.setIntegration("ide", true, wasRunning, actualPort)
            currentCoroutineContext().ensureActive()
            result.status?.let { updateDetailedStatus(it) }
            val isCurrentlyRunning = result.wasRunning
            val succeeded = result.succeeded
            _ideHostError.value = if (succeeded) null else "host_update_failed"
            showNotice(
                when {
                    succeeded && isCurrentlyRunning && isUpdate -> s.hostIdeUpdatedAndRestarted
                    succeeded && isCurrentlyRunning -> s.hostIdeEnabledAndRestarted
                    succeeded -> s.hostIdeEnabledPendingStart
                    else -> s.hostIdeEnableFailed
                },
                if (succeeded) NoticeKind.SUCCESS else NoticeKind.ERROR
            )
        }
    }

    fun disableIdeHostInternal(wasRunning: Boolean, actualPort: Int) {
        lifecycleManager.launchHostAction("ide", actualPort) {
            val result = service.setIntegration("ide", false, wasRunning, actualPort)
            currentCoroutineContext().ensureActive()
            result.status?.let { updateDetailedStatus(it) }
            val isCurrentlyRunning = result.wasRunning
            val succeeded = result.succeeded
            _ideHostError.value = if (succeeded) null else "host_update_failed"
            showNotice(
                when {
                    succeeded && isCurrentlyRunning -> s.hostIdeRestoredAndRestarted
                    succeeded -> s.hostIdeRestored
                    else -> s.hostIdeDisableFailed
                },
                if (succeeded) NoticeKind.SUCCESS else NoticeKind.ERROR
            )
        }
    }

    // --- App 宿主 ---

    fun requestToggleAppHost(actualPort: Int) {
        val currentStatus = appDetailedStatus.value
        lifecycleManager.requestToggleHost(
            hostKey = "app",
            hostTitle = s.hostAppTitle,
            status = currentStatus,
            actualPort = actualPort,
            updateConfirmTitle = s.hostAppUpdateConfirmTitle,
            updateConfirmMessage = { endpoint, port ->
                if (currentStatus.isRunning) s.hostAppUpdateConfirmMessageRunning(endpoint, port)
                else s.hostAppUpdateConfirmMessageStopped(endpoint, port)
            },
            enableConfirmTitle = s.hostAppEnableConfirmTitle,
            enableConfirmMessageRunning = s.hostAppEnableConfirmMessageRunning,
            enableConfirmMessageStopped = s.hostAppEnableConfirmMessageStopped,
            disableConfirmTitle = s.hostAppDisableConfirmTitle,
            disableConfirmMessageRunning = s.hostAppDisableConfirmMessageRunning,
            disableConfirmMessageStopped = s.hostAppDisableConfirmMessageStopped,
            onEnable = { isRunning, isUpdate -> enableAppHostInternal(isRunning, actualPort, isUpdate) },
            onDisable = { isRunning -> disableAppHostInternal(isRunning, actualPort) }
        )
    }

    fun enableAppHostInternal(wasRunning: Boolean, actualPort: Int, isUpdate: Boolean = false) {
        lifecycleManager.launchHostAction("app", actualPort) {
            val result = service.setIntegration("app", true, wasRunning, actualPort)
            currentCoroutineContext().ensureActive()
            val isCurrentlyRunning = result.wasRunning
            val noticeMessage = if (result.succeeded) {
                if (isCurrentlyRunning) s.hostAppEnabledRunning else s.hostAppEnabledPendingStart
            } else {
                result.error ?: s.hostAppEnableFailed
            }
            showNotice(noticeMessage, if (result.succeeded) NoticeKind.SUCCESS else NoticeKind.ERROR)
        }
    }

    fun disableAppHostInternal(wasRunning: Boolean, actualPort: Int) {
        lifecycleManager.launchHostAction("app", actualPort) {
            val result = service.setIntegration("app", false, wasRunning, actualPort)
            currentCoroutineContext().ensureActive()
            val isCurrentlyRunning = result.wasRunning
            val success = result.succeeded
            val noticeMessage = if (success) {
                if (isCurrentlyRunning) s.hostAppRestoredRunning else s.hostAppRestored
            } else {
                s.hostAppDisableFailed
            }
            showNotice(noticeMessage, if (success) NoticeKind.SUCCESS else NoticeKind.ERROR)
        }
    }

    // --- CLI 宿主 ---

    fun requestToggleCliHost(actualPort: Int) {
        val currentStatus = cliDetailedStatus.value
        lifecycleManager.requestToggleHost(
            hostKey = "cli",
            hostTitle = s.hostCliTitle,
            status = currentStatus,
            actualPort = actualPort,
            updateConfirmTitle = s.hostCliUpdateConfirmTitle,
            updateConfirmMessage = { endpoint, port -> s.hostCliUpdateConfirmMessage(endpoint, port) },
            enableConfirmTitle = s.hostCliEnableConfirmTitle,
            enableConfirmMessageRunning = s.hostCliEnableConfirmMessage,
            enableConfirmMessageStopped = s.hostCliEnableConfirmMessage,
            disableConfirmTitle = s.hostCliDisableConfirmTitle,
            disableConfirmMessageRunning = s.hostCliDisableConfirmMessage,
            disableConfirmMessageStopped = s.hostCliDisableConfirmMessage,
            onEnable = { _, _ -> enableCliHostInternal(actualPort) },
            onDisable = { _ -> disableCliHostInternal(actualPort) }
        )
    }

    fun enableCliHostInternal(actualPort: Int) = updateCliIntegration(actualPort, enabled = true)

    fun disableCliHostInternal(actualPort: Int) = updateCliIntegration(actualPort, enabled = false)

    private fun updateCliIntegration(actualPort: Int, enabled: Boolean) {
        lifecycleManager.launchHostAction("cli", actualPort) {
            val success = service.setIntegration("cli", enabled, false, actualPort).succeeded
            currentCoroutineContext().ensureActive()
            showNotice(
                if (success) {
                    if (enabled) s.hostCliEnabledNotice else s.hostCliDisabledNotice
                } else if (enabled) s.hostCliEnableFailed else s.hostCliDisableFailed,
                if (success) NoticeKind.SUCCESS else NoticeKind.ERROR
            )
        }
    }

    fun requestMigrateSharedEnvironment(actualPort: Int) {
        showConfirmDialog(
            UiEventBus.ConfirmDialogState(
                title = s.hostMigrateSharedEnvironment,
                message = s.hostMigrateSharedEnvironmentConfirmMessage,
                confirmLabel = s.hostMigrateSharedEnvironment,
                cancelLabel = s.commonCancel,
                isDestructive = false,
                onConfirm = {
                    scope.launch(Dispatchers.IO) {
                        val result = service.migrateSharedEnvironment()
                        currentCoroutineContext().ensureActive()
                        showNotice(
                            if (result.isSuccess) s.hostMigrateSharedEnvironmentSuccess else result.exceptionOrNull()?.message ?: s.hostCliDisableFailed,
                            if (result.isSuccess) NoticeKind.SUCCESS else NoticeKind.ERROR
                        )
                        refreshHostStatus(actualPort)
                    }
                }
            )
        )
    }

    fun copyCliLaunchCommand(actualPort: Int): kotlinx.coroutines.Job? {
        if (!service.isProxyRunning.value) {
            showNotice(s.hostCliLaunchCommandRequiresProxy, NoticeKind.ERROR)
            return null
        }
        return scope.launch(Dispatchers.IO) {
            val command = service.buildCliLaunchCommand(actualPort)
            command.fold(
                onSuccess = { text ->
                    currentCoroutineContext().ensureActive()
                    val copied = platform.copyToClipboard(text)
                    val updated = copied && service.markCliLaunchCommandCopied(actualPort)
                    currentCoroutineContext().ensureActive()
                    showNotice(if (updated) s.hostCliLaunchCommandCopied else s.hostCliEnableFailed, if (updated) NoticeKind.SUCCESS else NoticeKind.ERROR)
                    refreshHostStatus(actualPort)
                },
                onFailure = { error ->
                    val isNotIntegrated = error is IllegalStateException && (error.message?.contains("接入代理") == true || error.message?.contains("Studio 专属启动") == true)
                    val message = if (isNotIntegrated) s.hostCliLaunchCommandRequiresIntegration else (error.message ?: s.hostCliLaunchCommandRequiresIntegration)
                    showNotice(message, NoticeKind.ERROR)
                }
            )
        }
    }

    // --- Extension 宿主 ---

    fun requestToggleExtensionHost(actualPort: Int) {
        val currentStatus = extensionDetailedStatus.value
        lifecycleManager.requestToggleHost(
            hostKey = "extension",
            hostTitle = s.hostExtensionTitle,
            status = currentStatus,
            actualPort = actualPort,
            updateConfirmTitle = s.hostExtensionUpdateConfirmTitle,
            updateConfirmMessage = { endpoint, port ->
                if (currentStatus.isRunning) s.hostExtensionUpdateConfirmMessageRunning(endpoint, port)
                else s.hostExtensionUpdateConfirmMessageStopped(endpoint, port)
            },
            enableConfirmTitle = s.hostExtensionEnableConfirmTitle,
            enableConfirmMessageRunning = s.hostExtensionEnableConfirmMessageRunning,
            enableConfirmMessageStopped = s.hostExtensionEnableConfirmMessageStopped,
            disableConfirmTitle = s.hostExtensionDisableConfirmTitle,
            disableConfirmMessageRunning = s.hostExtensionDisableConfirmMessageRunning,
            disableConfirmMessageStopped = s.hostExtensionDisableConfirmMessageStopped,
            onEnable = { isRunning, isUpdate -> enableExtensionHostInternal(isRunning, actualPort, isUpdate) },
            onDisable = { isRunning -> disableExtensionHostInternal(isRunning, actualPort) }
        )
    }

    fun enableExtensionHostInternal(wasRunning: Boolean = false, actualPort: Int, isUpdate: Boolean = false) {
        lifecycleManager.launchHostAction("extension", actualPort) {
            val result = service.setIntegration("extension", true, wasRunning, actualPort)
            currentCoroutineContext().ensureActive()
            result.status?.let { updateDetailedStatus(it) }
            val isCurrentlyRunning = result.wasRunning
            val succeeded = result.succeeded
            showNotice(
                when {
                    succeeded && isCurrentlyRunning && isUpdate -> s.hostExtensionEnabledRunning
                    succeeded && isCurrentlyRunning -> s.hostExtensionEnabledRunning
                    succeeded -> s.hostExtensionEnabledPendingStart
                    else -> s.hostExtensionEnableFailed
                },
                if (succeeded) NoticeKind.SUCCESS else NoticeKind.ERROR
            )
        }
    }

    fun disableExtensionHostInternal(wasRunning: Boolean = false, actualPort: Int) {
        lifecycleManager.launchHostAction("extension", actualPort) {
            val result = service.setIntegration("extension", false, wasRunning, actualPort)
            currentCoroutineContext().ensureActive()
            result.status?.let { updateDetailedStatus(it) }
            val isCurrentlyRunning = result.wasRunning
            val operationSucceeded = result.succeeded
            val noticeMessage = if (operationSucceeded) {
                if (isCurrentlyRunning) s.hostExtensionRestoredRunning else s.hostExtensionRestored
            } else {
                s.hostExtensionDisableFailed
            }
            showNotice(noticeMessage, if (operationSucceeded) NoticeKind.SUCCESS else NoticeKind.ERROR)
        }
    }

    // --- 强制重置宿主 ---

    fun requestForceResetHost(hostKey: String, actualPort: Int) {
        val hostTitle = when (hostKey) {
            "ide" -> s.hostIdeTitle
            "app" -> s.hostAppTitle
            "cli" -> s.hostCliTitle
            "extension" -> s.hostExtensionTitle
            else -> hostKey
        }
        lifecycleManager.requestForceReset(hostKey, hostTitle, actualPort) {
            when (hostKey) {
                "app" -> disableAppHostInternal(appDetailedStatus.value.isRunning, actualPort)
                "cli" -> disableCliHostInternal(actualPort)
                "extension" -> disableExtensionHostInternal(extensionDetailedStatus.value.isRunning, actualPort)
                "ide" -> lifecycleManager.launchHostAction("ide", actualPort) {
                    val result = service.executeProcess("ide", HostProcessAction.RESET, actualPort)
                    currentCoroutineContext().ensureActive()
                    showNotice(
                        if (result.succeeded) s.hostForceResetSuccess(s.hostIdeTitle) else s.hostForceResetFailed(s.hostIdeTitle),
                        if (result.succeeded) NoticeKind.SUCCESS else NoticeKind.ERROR
                    )
                }
            }
        }
    }

    // --- 进程生命周期操作（重启 / 启动 / 终止） ---

    fun restartIde(actualPort: Int) = lifecycleManager.executeProcessAction(
        hostKey = "ide",
        hostTitle = s.hostIdeTitle,
        actualPort = actualPort,
        actionType = HostLifecycleManager.ProcessActionType.RESTART,
        action = { service.executeProcess("ide", HostProcessAction.RESTART, actualPort) }
    )

    fun launchIde(actualPort: Int) {
        lifecycleManager.executeProcessAction(
            hostKey = "ide",
            hostTitle = s.hostIdeTitle,
            actualPort = actualPort,
            actionType = HostLifecycleManager.ProcessActionType.LAUNCH,
            action = { service.executeProcess("ide", HostProcessAction.LAUNCH, actualPort) }
        )
    }

    fun killIde(actualPort: Int) = lifecycleManager.executeProcessAction(
        hostKey = "ide",
        hostTitle = s.hostIdeTitle,
        actualPort = actualPort,
        actionType = HostLifecycleManager.ProcessActionType.KILL,
        action = { service.executeProcess("ide", HostProcessAction.KILL, actualPort) }
    )

    fun restartApp(actualPort: Int) {
        lifecycleManager.executeProcessAction(
            hostKey = "app",
            hostTitle = s.hostAppTitle,
            actualPort = actualPort,
            actionType = HostLifecycleManager.ProcessActionType.RESTART,
            action = { service.executeProcess("app", HostProcessAction.RESTART, actualPort) }
        )
    }

    fun launchApp(actualPort: Int) {
        lifecycleManager.executeProcessAction(
            hostKey = "app",
            hostTitle = s.hostAppTitle,
            actualPort = actualPort,
            actionType = HostLifecycleManager.ProcessActionType.LAUNCH,
            action = { service.executeProcess("app", HostProcessAction.LAUNCH, actualPort) }
        )
    }

    fun killApp(actualPort: Int) = lifecycleManager.executeProcessAction(
        hostKey = "app",
        hostTitle = s.hostAppTitle,
        actualPort = actualPort,
        actionType = HostLifecycleManager.ProcessActionType.KILL,
        action = { service.executeProcess("app", HostProcessAction.KILL, actualPort) }
    )

    fun restartExtension(actualPort: Int) = lifecycleManager.executeProcessAction(
        hostKey = "extension",
        hostTitle = s.hostExtensionTitle,
        actualPort = actualPort,
        actionType = HostLifecycleManager.ProcessActionType.RESTART,
        action = { service.executeProcess("extension", HostProcessAction.RESTART, actualPort) }
    )

    fun launchExtension(actualPort: Int) = lifecycleManager.executeProcessAction(
        hostKey = "extension",
        hostTitle = s.hostExtensionTitle,
        actualPort = actualPort,
        actionType = HostLifecycleManager.ProcessActionType.LAUNCH,
        action = { service.executeProcess("extension", HostProcessAction.LAUNCH, actualPort) }
    )

    fun killExtension(actualPort: Int) = lifecycleManager.executeProcessAction(
        hostKey = "extension",
        hostTitle = s.hostExtensionTitle,
        actualPort = actualPort,
        actionType = HostLifecycleManager.ProcessActionType.KILL,
        action = { service.executeProcess("extension", HostProcessAction.KILL, actualPort) }
    )
}
