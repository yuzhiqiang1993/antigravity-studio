package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.host.app.AppHostManager
import com.yuzhiqiang.antigravity.host.cli.CliHostManager
import com.yuzhiqiang.antigravity.host.ide.IdeHostManager
import com.yuzhiqiang.antigravity.host.HostInspectionResult
import com.yuzhiqiang.antigravity.host.HostProcessOperations
import com.yuzhiqiang.antigravity.host.HostStatusInspector
import com.yuzhiqiang.antigravity.host.model.ClientConfigurationState
import com.yuzhiqiang.antigravity.host.model.ClientIntegrationState
import com.yuzhiqiang.antigravity.host.model.HostDetailedStatus
import com.yuzhiqiang.antigravity.host.model.HostType
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/**
 * 宿主环境生命周期外观 Delegate：
 * 负责 IDE、App、CLI、Extension 四大宿主的状态探测与操作分发，委托 HostLifecycleManager 执行统一调度。
 */
class HostLifecycleDelegate(
    private val scope: CoroutineScope,
    private val configStore: ConfigStore,
    private val proxyServer: LocalProxyServer
) {
    private val _ideDetailedStatus = MutableStateFlow(
        HostDetailedStatus(
            HostType.IDE,
            isInstalled = false,
            isRunning = false,
            integrationState = ClientIntegrationState.UNAVAILABLE,
            configurationState = ClientConfigurationState.UNAVAILABLE
        )
    )
    val ideDetailedStatus: StateFlow<HostDetailedStatus> = _ideDetailedStatus.asStateFlow()

    private val _isInitialDetecting = MutableStateFlow(true)
    val isInitialDetecting: StateFlow<Boolean> = _isInitialDetecting.asStateFlow()

    private val _appDetailedStatus = MutableStateFlow(
        HostDetailedStatus(
            HostType.APP,
            isInstalled = false,
            isRunning = false,
            integrationState = ClientIntegrationState.UNAVAILABLE,
            configurationState = ClientConfigurationState.UNAVAILABLE
        )
    )
    val appDetailedStatus: StateFlow<HostDetailedStatus> = _appDetailedStatus.asStateFlow()

    private val _cliDetailedStatus = MutableStateFlow(
        HostDetailedStatus(
            HostType.CLI,
            isInstalled = false,
            isRunning = false,
            integrationState = ClientIntegrationState.UNAVAILABLE,
            configurationState = ClientConfigurationState.UNAVAILABLE
        )
    )
    val cliDetailedStatus: StateFlow<HostDetailedStatus> = _cliDetailedStatus.asStateFlow()

    private val _extensionDetailedStatus = MutableStateFlow(
        HostDetailedStatus(
            HostType.EXTENSION,
            isInstalled = false,
            isRunning = false,
            integrationState = ClientIntegrationState.UNAVAILABLE,
            configurationState = ClientConfigurationState.UNAVAILABLE
        )
    )
    val extensionDetailedStatus: StateFlow<HostDetailedStatus> = _extensionDetailedStatus.asStateFlow()

    private val _ideHostError = MutableStateFlow<String?>(null)
    val ideHostError: StateFlow<String?> = _ideHostError.asStateFlow()

    private val _operatingHostKeys = MutableStateFlow<Set<String>>(emptySet())
    val operatingHostKeys: StateFlow<Set<String>> = _operatingHostKeys.asStateFlow()

    private val _refreshingHostKeys = MutableStateFlow<Set<String>>(emptySet())
    val refreshingHostKeys: StateFlow<Set<String>> = _refreshingHostKeys.asStateFlow()

    val hostVersionUpdates = com.yuzhiqiang.antigravity.host.version.HostVersionChecker.versionUpdates

    private val inspector = HostStatusInspector(configStore, proxyServer)
    private val operations = HostProcessOperations(configStore)

    private val lifecycleManager = HostLifecycleManager(
        scope = scope,
        configStore = configStore,
        proxyServer = proxyServer,
        operations = operations,
        operatingHostKeys = _operatingHostKeys,
        refreshCallback = { refreshHostStatus(it) }
    )

    private val s get() = com.yuzhiqiang.antigravity.i18n.I18nManager.strings
    private fun showNotice(message: String, kind: NoticeKind) = UiEventBus.showNotice(message, kind)
    private fun showConfirmDialog(state: UiEventBus.ConfirmDialogState) = UiEventBus.showConfirmDialog(state)

    fun refreshHost(hostKey: String, actualPort: Int, forceVersionCheck: Boolean = true) {
        scope.launch(Dispatchers.IO) {
            _refreshingHostKeys.value = _refreshingHostKeys.value + hostKey
            val minDelayJob = launch { kotlinx.coroutines.delay(400L) }
            try {
                val status = inspector.inspectSingle(hostKey, actualPort)
                when (hostKey) {
                    "ide" -> _ideDetailedStatus.value = status
                    "app" -> _appDetailedStatus.value = status
                    "cli" -> _cliDetailedStatus.value = status
                    "extension" -> _extensionDetailedStatus.value = status
                }

                if (forceVersionCheck) {
                    val currentVer = when (hostKey) {
                        "ide" -> _ideDetailedStatus.value.version
                        "app" -> _appDetailedStatus.value.version
                        "cli" -> _cliDetailedStatus.value.version
                        "extension" -> _extensionDetailedStatus.value.version
                        else -> null
                    }
                    com.yuzhiqiang.antigravity.host.version.HostVersionChecker.checkSingle(hostKey, currentVer, force = true)
                }

                minDelayJob.join()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                AppLog.w("Host/Lifecycle", e) { "检查组件 $hostKey 状态异常: ${e.message}" }
            } finally {
                _refreshingHostKeys.value = _refreshingHostKeys.value - hostKey
            }
        }
    }

    fun refreshHostStatus(actualPort: Int, forceVersionCheck: Boolean = false) {
        scope.launch(Dispatchers.IO) {
            val isProxyRunning = proxyServer.isRunning.value
            val result = inspector.inspectAll(actualPort)

            // 原子化统一提交，消除多重异步时差导致的 UI 频繁重组与动画闪烁
            _ideDetailedStatus.value = result.ideStatus
            _appDetailedStatus.value = result.appStatus
            _cliDetailedStatus.value = result.cliStatus
            _extensionDetailedStatus.value = result.extensionStatus

            if (result.appStatus.isRunning && isProxyRunning && result.appStatus.isProxyActive) {
                val targetEndpoint = "http://127.0.0.1:$actualPort"
                scope.launch(Dispatchers.IO) {
                    runCatching {
                        com.yuzhiqiang.antigravity.host.ipc.LanguageServerRpcNotifier.broadcastCloudCodeUrl(
                            targetEndpoint,
                            HostType.APP
                        )
                    }
                }
            }

            if (result.extensionStatus.isRunning && isProxyRunning && result.extensionStatus.isProxyActive) {
                val targetEndpoint = "http://127.0.0.1:$actualPort"
                scope.launch(Dispatchers.IO) {
                    runCatching {
                        com.yuzhiqiang.antigravity.host.ipc.LanguageServerRpcNotifier.broadcastCloudCodeUrl(
                            targetEndpoint,
                            HostType.EXTENSION
                        )
                    }
                }
            }

            try {
                val versions = mapOf(
                    "ide" to result.ideStatus.version,
                    "app" to result.appStatus.version,
                    "cli" to result.cliStatus.version,
                    "extension" to result.extensionStatus.version
                )
                com.yuzhiqiang.antigravity.host.version.HostVersionChecker.checkAllAsync(scope, versions, force = forceVersionCheck)
            } finally {
                _isInitialDetecting.value = false
            }
        }
    }

    // --- IDE 宿主 ---

    fun requestToggleIdeHost(actualPort: Int) {
        val currentStatus = _ideDetailedStatus.value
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
            val customInstallation = configStore.currentConfig.customHostPaths["ide"]
            val isCurrentlyRunning = wasRunning || IdeHostManager.isRunning(customInstallation)
            val operationSucceeded = IdeHostManager.enable(actualPort)
            val newStatus = IdeHostManager.inspect(actualPort, proxyServer.isRunning.value, customInstallation)
            _ideDetailedStatus.value = newStatus
            val succeeded = operationSucceeded && newStatus.isProxyActive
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
            val customInstallation = configStore.currentConfig.customHostPaths["ide"]
            val isCurrentlyRunning = wasRunning || IdeHostManager.isRunning(customInstallation)
            val operationSucceeded = IdeHostManager.forceReset()
            val newStatus = IdeHostManager.inspect(actualPort, proxyServer.isRunning.value, customInstallation)
            _ideDetailedStatus.value = newStatus
            val succeeded = operationSucceeded && !newStatus.isProxyActive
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
        val currentStatus = _appDetailedStatus.value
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
            val customInstallation = configStore.currentConfig.customHostPaths["app"]
            val isCurrentlyRunning = wasRunning || AppHostManager.isRunning(customInstallation)
            val result = AppHostManager.enableDetailed(actualPort, customInstallation)
            val noticeMessage = if (result.isSuccess) {
                if (isCurrentlyRunning) s.hostAppEnabledRunning else s.hostAppEnabledPendingStart
            } else {
                result.exceptionOrNull()?.message ?: s.hostAppEnableFailed
            }
            showNotice(noticeMessage, if (result.isSuccess) NoticeKind.SUCCESS else NoticeKind.ERROR)
        }
    }

    fun disableAppHostInternal(wasRunning: Boolean, actualPort: Int) {
        lifecycleManager.launchHostAction("app", actualPort) {
            val customInstallation = configStore.currentConfig.customHostPaths["app"]
            val isCurrentlyRunning = wasRunning || AppHostManager.isRunning(customInstallation)
            val success = AppHostManager.disable(customInstallation)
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
        val currentStatus = _cliDetailedStatus.value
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
            val customPath = configStore.currentConfig.customHostPaths["cli"]
            val success = if (enabled) CliHostManager.enable(actualPort, customPath) else CliHostManager.disable()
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
                        val result = com.yuzhiqiang.antigravity.host.ownership.HostOwnershipStore.migrateLegacyEnvironment()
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

    fun copyCliLaunchCommand(actualPort: Int) {
        if (!proxyServer.isRunning.value) {
            showNotice(s.hostCliLaunchCommandRequiresProxy, NoticeKind.ERROR)
            return
        }
        scope.launch(Dispatchers.IO) {
            val command = CliHostManager.buildLaunchCommand(actualPort, configStore.currentConfig.customHostPaths["cli"])
            command.fold(
                onSuccess = { text ->
                    val copied = com.yuzhiqiang.antigravity.ui.utils.copyToClipboard(text)
                    val updated = copied && CliHostManager.enable(actualPort)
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
        val currentStatus = _extensionDetailedStatus.value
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
            val customInstallation = configStore.currentConfig.customHostPaths["extension"]
            val isCurrentlyRunning = wasRunning || com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager.isRunning(customInstallation)
            val operationSucceeded = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager.enable(actualPort)
            val newStatus = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager.inspect(actualPort, proxyServer.isRunning.value, customInstallation)
            _extensionDetailedStatus.value = newStatus
            val succeeded = operationSucceeded && newStatus.isProxyActive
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
            val customInstallation = configStore.currentConfig.customHostPaths["extension"]
            val isCurrentlyRunning = wasRunning || com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager.isRunning(customInstallation)
            val operationSucceeded = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager.forceReset()
            val newStatus = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager.inspect(actualPort, proxyServer.isRunning.value, customInstallation)
            _extensionDetailedStatus.value = newStatus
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
                "app" -> disableAppHostInternal(_appDetailedStatus.value.isRunning, actualPort)
                "cli" -> disableCliHostInternal(actualPort)
                "extension" -> disableExtensionHostInternal(_extensionDetailedStatus.value.isRunning, actualPort)
                "ide" -> lifecycleManager.launchHostAction("ide", actualPort) {
                    val isRunning = operations.isIdeRunning()
                    operations.forceResetIde()
                    if (isRunning) {
                        operations.restartIde()
                    }
                    showNotice(s.hostForceResetSuccess(s.hostIdeTitle), NoticeKind.SUCCESS)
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
        action = { operations.restartIde() }
    )

    fun launchIde(actualPort: Int) {
        if (operations.isIdeActive(actualPort) && !proxyServer.isRunning.value) {
            showNotice(s.hostLaunchProxyNotRunning(s.hostIdeTitle), NoticeKind.ERROR)
            return
        }
        lifecycleManager.executeProcessAction(
            hostKey = "ide",
            hostTitle = s.hostIdeTitle,
            actualPort = actualPort,
            actionType = HostLifecycleManager.ProcessActionType.LAUNCH,
            action = { operations.launchIde() }
        )
    }

    fun killIde(actualPort: Int) = lifecycleManager.executeProcessAction(
        hostKey = "ide",
        hostTitle = s.hostIdeTitle,
        actualPort = actualPort,
        actionType = HostLifecycleManager.ProcessActionType.KILL,
        action = { operations.killIde() }
    )

    fun restartApp(actualPort: Int) {
        if (!canLaunchApp()) return
        lifecycleManager.executeProcessAction(
            hostKey = "app",
            hostTitle = s.hostAppTitle,
            actualPort = actualPort,
            actionType = HostLifecycleManager.ProcessActionType.RESTART,
            action = { operations.restartApp(actualPort) }
        )
    }

    private fun canLaunchApp(): Boolean {
        val configured = com.yuzhiqiang.antigravity.host.ownership.HostOwnershipStore
            .configuredLaunchEndpoint(com.yuzhiqiang.antigravity.host.ownership.HostOwnershipStore.EnvironmentOwner.APP)
        if (configured.isFailure) {
            showNotice(configured.exceptionOrNull()?.message ?: s.hostLaunchFailed(s.hostAppTitle), NoticeKind.ERROR)
            return false
        }
        if (configured.getOrNull() != null && !proxyServer.isRunning.value) {
            showNotice(s.hostLaunchProxyNotRunning(s.hostAppTitle), NoticeKind.ERROR)
            return false
        }
        return true
    }

    fun launchApp(actualPort: Int) {
        if (!canLaunchApp()) return
        lifecycleManager.executeProcessAction(
            hostKey = "app",
            hostTitle = s.hostAppTitle,
            actualPort = actualPort,
            actionType = HostLifecycleManager.ProcessActionType.LAUNCH,
            action = { operations.launchApp(actualPort) }
        )
    }

    fun killApp(actualPort: Int) = lifecycleManager.executeProcessAction(
        hostKey = "app",
        hostTitle = s.hostAppTitle,
        actualPort = actualPort,
        actionType = HostLifecycleManager.ProcessActionType.KILL,
        action = { operations.killApp() }
    )

    fun restartExtension(actualPort: Int) = lifecycleManager.executeProcessAction(
        hostKey = "extension",
        hostTitle = s.hostExtensionTitle,
        actualPort = actualPort,
        actionType = HostLifecycleManager.ProcessActionType.RESTART,
        action = { operations.restartExtension(actualPort) }
    )

    fun launchExtension(actualPort: Int) = lifecycleManager.executeProcessAction(
        hostKey = "extension",
        hostTitle = s.hostExtensionTitle,
        actualPort = actualPort,
        actionType = HostLifecycleManager.ProcessActionType.LAUNCH,
        action = { operations.launchExtension(actualPort) }
    )

    fun killExtension(actualPort: Int) = lifecycleManager.executeProcessAction(
        hostKey = "extension",
        hostTitle = s.hostExtensionTitle,
        actualPort = actualPort,
        actionType = HostLifecycleManager.ProcessActionType.KILL,
        action = { operations.killExtension() }
    )
}
