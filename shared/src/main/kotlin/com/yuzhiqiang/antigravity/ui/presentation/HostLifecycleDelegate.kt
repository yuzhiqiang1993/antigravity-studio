package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.host.app.AppHostManager
import com.yuzhiqiang.antigravity.host.cli.CliHostManager
import com.yuzhiqiang.antigravity.host.ide.IdeHostManager
import com.yuzhiqiang.antigravity.host.model.ClientConfigurationState
import com.yuzhiqiang.antigravity.host.model.ClientIntegrationState
import com.yuzhiqiang.antigravity.host.model.HostDetailedStatus
import com.yuzhiqiang.antigravity.host.model.HostType
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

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

    private fun showNotice(message: String, kind: NoticeKind) = UiEventBus.showNotice(message, kind)
    private fun showConfirmDialog(state: UiEventBus.ConfirmDialogState) = UiEventBus.showConfirmDialog(state)

    fun refreshHost(hostKey: String, actualPort: Int, forceVersionCheck: Boolean = true) {
        scope.launch(Dispatchers.IO) {
            _refreshingHostKeys.value = _refreshingHostKeys.value + hostKey
            val minDelayJob = launch { kotlinx.coroutines.delay(400L) }
            try {
                val hostPaths = configStore.currentConfig.customHostPaths
                val isProxyRunning = proxyServer.isRunning.value

                when (hostKey) {
                    "ide" -> {
                        val status = IdeHostManager.inspect(actualPort, isProxyRunning, hostPaths["ide"])
                        _ideDetailedStatus.value = status
                        if (status.isRunning) {
                            com.yuzhiqiang.antigravity.services.events.HostProcessWatcher.trackPids(
                                "Antigravity IDE",
                                IdeHostManager.findPids(hostPaths["ide"])
                            )
                        }
                    }
                    "app" -> {
                        val status = AppHostManager.inspect(actualPort, isProxyRunning, hostPaths["app"])
                        _appDetailedStatus.value = status
                        if (status.isRunning) {
                            com.yuzhiqiang.antigravity.services.events.HostProcessWatcher.trackPids(
                                "Antigravity App",
                                AppHostManager.findPids(hostPaths["app"])
                            )
                        }
                    }
                    "cli" -> {
                        val status = CliHostManager.inspect(actualPort, isProxyRunning, hostPaths["cli"])
                        _cliDetailedStatus.value = status
                    }
                    "extension" -> {
                        val status = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager.inspect(actualPort, isProxyRunning, hostPaths["extension"])
                        _extensionDetailedStatus.value = status
                        if (status.isRunning) {
                            com.yuzhiqiang.antigravity.services.events.HostProcessWatcher.trackPids(
                                "Visual Studio Code",
                                com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager.findPids(hostPaths["extension"])
                            )
                        }
                    }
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
            } catch (_: Throwable) {
            } finally {
                _refreshingHostKeys.value = _refreshingHostKeys.value - hostKey
            }
        }
    }

    fun refreshHostStatus(actualPort: Int, forceVersionCheck: Boolean = false) {
        scope.launch(Dispatchers.IO) {
            val hostPaths = configStore.currentConfig.customHostPaths
            val isProxyRunning = proxyServer.isRunning.value

            val ideStatus = IdeHostManager.inspect(actualPort, isProxyRunning, hostPaths["ide"])
            val appStatus = AppHostManager.inspect(actualPort, isProxyRunning, hostPaths["app"])
            val cliStatus = CliHostManager.inspect(actualPort, isProxyRunning, hostPaths["cli"])
            val extensionStatus = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager.inspect(actualPort, isProxyRunning, hostPaths["extension"])

            // 原子化统一提交，消除多重异步时差导致的 UI 频繁重组与动画闪烁
            _ideDetailedStatus.value = ideStatus
            _appDetailedStatus.value = appStatus
            _cliDetailedStatus.value = cliStatus
            _extensionDetailedStatus.value = extensionStatus

            if (ideStatus.isRunning) {
                com.yuzhiqiang.antigravity.services.events.HostProcessWatcher.trackPids(
                    "Antigravity IDE",
                    IdeHostManager.findPids(hostPaths["ide"])
                )
            }

            if (appStatus.isRunning) {
                com.yuzhiqiang.antigravity.services.events.HostProcessWatcher.trackPids(
                    "Antigravity App",
                    AppHostManager.findPids(hostPaths["app"])
                )
                if (isProxyRunning && appStatus.isProxyActive) {
                    val targetEndpoint = "http://127.0.0.1:$actualPort"
                    scope.launch(Dispatchers.IO) {
                        runCatching {
                            com.yuzhiqiang.antigravity.session.data.sync.LanguageServerRpcNotifier.broadcastCloudCodeUrl(
                                targetEndpoint,
                                com.yuzhiqiang.antigravity.host.model.HostType.APP
                            )
                        }
                    }
                }
            }

            if (extensionStatus.isRunning) {
                com.yuzhiqiang.antigravity.services.events.HostProcessWatcher.trackPids(
                    "Visual Studio Code",
                    com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager.findPids(hostPaths["extension"])
                )
                if (isProxyRunning && extensionStatus.isProxyActive) {
                    val targetEndpoint = "http://127.0.0.1:$actualPort"
                    scope.launch(Dispatchers.IO) {
                        runCatching {
                            com.yuzhiqiang.antigravity.session.data.sync.LanguageServerRpcNotifier.broadcastCloudCodeUrl(
                                targetEndpoint,
                                com.yuzhiqiang.antigravity.host.model.HostType.EXTENSION
                            )
                        }
                    }
                }
            }

            try {
                val versions = mapOf(
                    "ide" to ideStatus.version,
                    "app" to appStatus.version,
                    "cli" to cliStatus.version,
                    "extension" to extensionStatus.version
                )
                com.yuzhiqiang.antigravity.host.version.HostVersionChecker.checkAllAsync(scope, versions, force = forceVersionCheck)
            } finally {
                _isInitialDetecting.value = false
            }
        }
    }

    private val s get() = com.yuzhiqiang.antigravity.i18n.I18nManager.strings

    fun requestToggleIdeHost(actualPort: Int) {
        val currentStatus = _ideDetailedStatus.value
        val isRunning = currentStatus.isRunning
        val needsUpdate = currentStatus.needsUpdate

        if (needsUpdate) {
            val endpoint = currentStatus.configuredEndpoint ?: s.commonUnknown
            showConfirmDialog(
                UiEventBus.ConfirmDialogState(
                    title = s.hostIdeUpdateConfirmTitle,
                    message = if (isRunning) {
                        s.hostIdeUpdateConfirmMessageRunning(endpoint, actualPort)
                    } else {
                        s.hostIdeUpdateConfirmMessageStopped(endpoint, actualPort)
                    },
                    confirmLabel = s.hostUpdateAction,
                    cancelLabel = s.commonCancel,
                    isDestructive = false,
                    onConfirm = { enableIdeHostInternal(isRunning, actualPort, isUpdate = true) }
                )
            )
            return
        }

        val shouldBeActive = !currentStatus.isProxyActive
        if (shouldBeActive && !proxyServer.isRunning.value) {
            showNotice(s.hostStartProxyFirstNotice(s.hostIdeTitle), NoticeKind.ERROR)
            return
        }
        if (shouldBeActive) {
            showConfirmDialog(
                UiEventBus.ConfirmDialogState(
                    title = s.hostIdeEnableConfirmTitle,
                    message = if (isRunning) s.hostIdeEnableConfirmMessageRunning else s.hostIdeEnableConfirmMessageStopped,
                    confirmLabel = s.hostEnable,
                    cancelLabel = s.commonCancel,
                    isDestructive = false,
                    onConfirm = { enableIdeHostInternal(isRunning, actualPort, isUpdate = false) }
                )
            )
        } else {
            showConfirmDialog(
                UiEventBus.ConfirmDialogState(
                    title = s.hostIdeDisableConfirmTitle,
                    message = if (isRunning) s.hostIdeDisableConfirmMessageRunning else s.hostIdeDisableConfirmMessageStopped,
                    confirmLabel = s.hostDisable,
                    cancelLabel = s.commonCancel,
                    isDestructive = false,
                    onConfirm = { disableIdeHostInternal(isRunning, actualPort) }
                )
            )
        }
    }

    fun enableIdeHostInternal(wasRunning: Boolean, actualPort: Int, isUpdate: Boolean = false) {
        scope.launch(Dispatchers.IO) {
            _operatingHostKeys.value = _operatingHostKeys.value + "ide"
            try {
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
                refreshHostStatus(actualPort)
            } finally {
                _operatingHostKeys.value = _operatingHostKeys.value - "ide"
            }
        }
    }

    fun disableIdeHostInternal(wasRunning: Boolean, actualPort: Int) {
        scope.launch(Dispatchers.IO) {
            _operatingHostKeys.value = _operatingHostKeys.value + "ide"
            try {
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
                refreshHostStatus(actualPort)
            } finally {
                _operatingHostKeys.value = _operatingHostKeys.value - "ide"
            }
        }
    }

    fun requestToggleAppHost(actualPort: Int) {
        val currentStatus = _appDetailedStatus.value
        if (!currentStatus.isInstalled) {
            showNotice(s.hostAppNotInstalled, NoticeKind.ERROR)
            return
        }
        val isRunning = currentStatus.isRunning
        val needsUpdate = currentStatus.needsUpdate

        if (needsUpdate) {
            val endpoint = currentStatus.configuredEndpoint ?: s.commonUnknown
            showConfirmDialog(
                UiEventBus.ConfirmDialogState(
                    title = s.hostAppUpdateConfirmTitle,
                    message = if (isRunning) {
                        s.hostAppUpdateConfirmMessageRunning(endpoint, actualPort)
                    } else {
                        s.hostAppUpdateConfirmMessageStopped(endpoint, actualPort)
                    },
                    confirmLabel = s.hostUpdateAction,
                    cancelLabel = s.commonCancel,
                    isDestructive = false,
                    onConfirm = { enableAppHostInternal(isRunning, actualPort, isUpdate = true) }
                )
            )
            return
        }

        val shouldBeActive = !currentStatus.isProxyActive
        if (shouldBeActive && !proxyServer.isRunning.value) {
            showNotice(s.hostStartProxyFirstNotice(s.hostAppTitle), NoticeKind.ERROR)
            return
        }
        if (shouldBeActive) {
            showConfirmDialog(
                UiEventBus.ConfirmDialogState(
                    title = s.hostAppEnableConfirmTitle,
                    message = if (isRunning) s.hostAppEnableConfirmMessageRunning else s.hostAppEnableConfirmMessageStopped,
                    confirmLabel = s.hostEnable,
                    cancelLabel = s.commonCancel,
                    isDestructive = false,
                    onConfirm = { enableAppHostInternal(isRunning, actualPort, isUpdate = false) }
                )
            )
        } else {
            showConfirmDialog(
                UiEventBus.ConfirmDialogState(
                    title = s.hostAppDisableConfirmTitle,
                    message = if (isRunning) s.hostAppDisableConfirmMessageRunning else s.hostAppDisableConfirmMessageStopped,
                    confirmLabel = s.hostDisable,
                    cancelLabel = s.commonCancel,
                    isDestructive = false,
                    onConfirm = { disableAppHostInternal(isRunning, actualPort) }
                )
            )
        }
    }

    fun enableAppHostInternal(wasRunning: Boolean, actualPort: Int, isUpdate: Boolean = false) {
        scope.launch(Dispatchers.IO) {
            _operatingHostKeys.value = _operatingHostKeys.value + "app"
            try {
                val customInstallation = configStore.currentConfig.customHostPaths["app"]
                val isCurrentlyRunning = wasRunning || AppHostManager.isRunning(customInstallation)
                val result = AppHostManager.enableDetailed(actualPort, customInstallation)
                val noticeMessage = if (result.isSuccess) {
                    if (isCurrentlyRunning) s.hostAppEnabledRunning else s.hostAppEnabledPendingStart
                } else {
                    result.exceptionOrNull()?.message ?: s.hostAppEnableFailed
                }
                showNotice(
                    noticeMessage,
                    if (result.isSuccess) NoticeKind.SUCCESS else NoticeKind.ERROR
                )
                refreshHostStatus(actualPort)
            } finally {
                _operatingHostKeys.value = _operatingHostKeys.value - "app"
            }
        }
    }

    fun disableAppHostInternal(wasRunning: Boolean, actualPort: Int) {
        scope.launch(Dispatchers.IO) {
            _operatingHostKeys.value = _operatingHostKeys.value + "app"
            try {
                val customInstallation = configStore.currentConfig.customHostPaths["app"]
                val isCurrentlyRunning = wasRunning || AppHostManager.isRunning(customInstallation)
                val success = AppHostManager.disable(customInstallation)
                val noticeMessage = if (success) {
                    if (isCurrentlyRunning) s.hostAppRestoredRunning else s.hostAppRestored
                } else {
                    s.hostAppDisableFailed
                }
                showNotice(noticeMessage, if (success) NoticeKind.SUCCESS else NoticeKind.ERROR)
                refreshHostStatus(actualPort)
            } finally {
                _operatingHostKeys.value = _operatingHostKeys.value - "app"
            }
        }
    }

    fun requestToggleCliHost(actualPort: Int) {
        val currentStatus = _cliDetailedStatus.value
        if (!currentStatus.isInstalled) {
            showNotice(s.hostCliNotInstalled, NoticeKind.ERROR)
            return
        }
        val needsUpdate = currentStatus.needsUpdate
        if (needsUpdate) {
            val endpoint = currentStatus.configuredEndpoint ?: s.commonUnknown
            showConfirmDialog(
                UiEventBus.ConfirmDialogState(
                    title = s.hostCliUpdateConfirmTitle,
                    message = s.hostCliUpdateConfirmMessage(endpoint, actualPort),
                    confirmLabel = s.hostUpdateAction,
                    cancelLabel = s.commonCancel,
                    isDestructive = false,
                    onConfirm = { enableCliHostInternal(actualPort) }
                )
            )
            return
        }

        val shouldBeActive = !currentStatus.isProxyActive
        if (shouldBeActive && !proxyServer.isRunning.value) {
            showNotice(s.hostStartProxyFirstNotice(s.hostCliTitle), NoticeKind.ERROR)
            return
        }
        if (shouldBeActive) {
            showConfirmDialog(
                UiEventBus.ConfirmDialogState(
                    title = s.hostCliEnableConfirmTitle,
                    message = s.hostCliEnableConfirmMessage,
                    confirmLabel = s.hostEnable,
                    cancelLabel = s.commonCancel,
                    isDestructive = false,
                    onConfirm = { enableCliHostInternal(actualPort) }
                )
            )
        } else {
            showConfirmDialog(
                UiEventBus.ConfirmDialogState(
                    title = s.hostCliDisableConfirmTitle,
                    message = s.hostCliDisableConfirmMessage,
                    confirmLabel = s.hostDisable,
                    cancelLabel = s.commonCancel,
                    isDestructive = false,
                    onConfirm = { disableCliHostInternal(actualPort) }
                )
            )
        }
    }

    fun enableCliHostInternal(actualPort: Int) = updateCliIntegration(actualPort, enabled = true)

    fun disableCliHostInternal(actualPort: Int) = updateCliIntegration(actualPort, enabled = false)

    private fun updateCliIntegration(actualPort: Int, enabled: Boolean) {
        scope.launch(Dispatchers.IO) {
            _operatingHostKeys.value = _operatingHostKeys.value + "cli"
            try {
                val customPath = configStore.currentConfig.customHostPaths["cli"]
                val success = if (enabled) CliHostManager.enable(actualPort, customPath) else CliHostManager.disable()
                showNotice(
                    if (success) {
                        if (enabled) s.hostCliEnabledNotice else s.hostCliDisabledNotice
                    } else if (enabled) s.hostCliEnableFailed else s.hostCliDisableFailed,
                    if (success) NoticeKind.SUCCESS else NoticeKind.ERROR
                )
                refreshHostStatus(actualPort)
            } finally {
                _operatingHostKeys.value = _operatingHostKeys.value - "cli"
            }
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

    fun requestToggleExtensionHost(actualPort: Int) {
        val currentStatus = _extensionDetailedStatus.value
        if (!currentStatus.isInstalled) {
            showNotice(s.hostExtensionNotInstalled, NoticeKind.ERROR)
            return
        }
        val isRunning = currentStatus.isRunning
        val needsUpdate = currentStatus.needsUpdate

        if (needsUpdate) {
            val endpoint = currentStatus.configuredEndpoint ?: s.commonUnknown
            showConfirmDialog(
                UiEventBus.ConfirmDialogState(
                    title = s.hostExtensionUpdateConfirmTitle,
                    message = if (isRunning) {
                        s.hostExtensionUpdateConfirmMessageRunning(endpoint, actualPort)
                    } else {
                        s.hostExtensionUpdateConfirmMessageStopped(endpoint, actualPort)
                    },
                    confirmLabel = s.hostUpdateAction,
                    cancelLabel = s.commonCancel,
                    isDestructive = false,
                    onConfirm = { enableExtensionHostInternal(isRunning, actualPort, isUpdate = true) }
                )
            )
            return
        }

        val shouldBeActive = !currentStatus.isProxyActive
        if (shouldBeActive && !proxyServer.isRunning.value) {
            showNotice(s.hostStartProxyFirstNotice(s.hostExtensionTitle), NoticeKind.ERROR)
            return
        }
        if (shouldBeActive) {
            showConfirmDialog(
                UiEventBus.ConfirmDialogState(
                    title = s.hostExtensionEnableConfirmTitle,
                    message = if (isRunning) s.hostExtensionEnableConfirmMessageRunning else s.hostExtensionEnableConfirmMessageStopped,
                    confirmLabel = s.hostEnable,
                    cancelLabel = s.commonCancel,
                    isDestructive = false,
                    onConfirm = { enableExtensionHostInternal(isRunning, actualPort, isUpdate = false) }
                )
            )
        } else {
            showConfirmDialog(
                UiEventBus.ConfirmDialogState(
                    title = s.hostExtensionDisableConfirmTitle,
                    message = if (isRunning) s.hostExtensionDisableConfirmMessageRunning else s.hostExtensionDisableConfirmMessageStopped,
                    confirmLabel = s.hostDisable,
                    cancelLabel = s.commonCancel,
                    isDestructive = false,
                    onConfirm = { disableExtensionHostInternal(isRunning, actualPort) }
                )
            )
        }
    }

    fun enableExtensionHostInternal(wasRunning: Boolean = false, actualPort: Int, isUpdate: Boolean = false) {
        scope.launch(Dispatchers.IO) {
            _operatingHostKeys.value = _operatingHostKeys.value + "extension"
            try {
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
                refreshHostStatus(actualPort)
            } finally {
                _operatingHostKeys.value = _operatingHostKeys.value - "extension"
            }
        }
    }

    fun disableExtensionHostInternal(wasRunning: Boolean = false, actualPort: Int) {
        scope.launch(Dispatchers.IO) {
            _operatingHostKeys.value = _operatingHostKeys.value + "extension"
            try {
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
                refreshHostStatus(actualPort)
            } finally {
                _operatingHostKeys.value = _operatingHostKeys.value - "extension"
            }
        }
    }

    /**
     * 强制重置指定宿主为纯净官方直连模式（无视所有历史收据与冲突设置）。
     */
    fun requestForceResetHost(hostKey: String, actualPort: Int) {
        val hostName = when (hostKey) {
            "ide" -> s.hostIdeTitle
            "app" -> s.hostAppTitle
            "cli" -> s.hostCliTitle
            "extension" -> s.hostExtensionTitle
            else -> hostKey
        }
        showConfirmDialog(
            UiEventBus.ConfirmDialogState(
                title = if (hostKey == "ide") s.hostForceResetConfirmTitle(hostName) else s.hostLaunchResetConfirmTitle(hostName),
                message = if (hostKey == "ide") s.hostForceResetConfirmMessage(hostName) else s.hostLaunchResetConfirmMessage(hostName),
                confirmLabel = s.hostForceReset,
                cancelLabel = s.commonCancel,
                isDestructive = true,
                onConfirm = { forceResetHostInternal(hostKey, actualPort) }
            )
        )
    }

    private fun forceResetHostInternal(hostKey: String, actualPort: Int) {
        if (hostKey == "app") {
            disableAppHostInternal(_appDetailedStatus.value.isRunning, actualPort)
            return
        }
        if (hostKey == "cli") {
            disableCliHostInternal(actualPort)
            return
        }
        if (hostKey == "extension") {
            disableExtensionHostInternal(_extensionDetailedStatus.value.isRunning, actualPort)
            return
        }
        scope.launch(Dispatchers.IO) {
            _operatingHostKeys.value = _operatingHostKeys.value + hostKey
            try {
                when (hostKey) {
                    "ide" -> {
                        val customPath = configStore.currentConfig.customHostPaths["ide"]
                        val isRunning = IdeHostManager.isRunning(customPath)
                        IdeHostManager.forceReset()
                        if (isRunning) {
                            IdeHostManager.restart(customPath)
                        }
                        showNotice(s.hostForceResetSuccess(s.hostIdeTitle), NoticeKind.SUCCESS)
                    }

                }
                refreshHostStatus(actualPort)
            } finally {
                _operatingHostKeys.value = _operatingHostKeys.value - hostKey
            }
        }
    }

    fun restartIde(actualPort: Int) {
        scope.launch(Dispatchers.IO) {
            _operatingHostKeys.value = _operatingHostKeys.value + "ide"
            try {
                val customInstallation = configStore.currentConfig.customHostPaths["ide"]
                val ok = IdeHostManager.restart(customInstallation)
                if (ok) {
                    showNotice(s.hostRestartSuccess(s.hostIdeTitle), NoticeKind.SUCCESS)
                } else {
                    showNotice(s.hostRestartFailed(s.hostIdeTitle), NoticeKind.ERROR)
                }
                refreshHostStatus(actualPort)
            } finally {
                _operatingHostKeys.value = _operatingHostKeys.value - "ide"
            }
        }
    }

    fun launchIde(actualPort: Int) {
        if (IdeHostManager.isActive(actualPort) && !proxyServer.isRunning.value) {
            showNotice(s.hostLaunchProxyNotRunning(s.hostIdeTitle), NoticeKind.ERROR)
            return
        }
        scope.launch(Dispatchers.IO) {
            val ok = IdeHostManager.launch(configStore.currentConfig.customHostPaths["ide"])
            if (ok) {
                showNotice(s.hostLaunchSuccess(s.hostIdeTitle), NoticeKind.SUCCESS)
            } else {
                showNotice(s.hostLaunchFailed(s.hostIdeTitle), NoticeKind.ERROR)
            }
            refreshHostStatus(actualPort)
        }
    }

    fun killIde(actualPort: Int) {
        scope.launch(Dispatchers.IO) {
            _operatingHostKeys.value = _operatingHostKeys.value + "ide"
            try {
                val customInstallation = configStore.currentConfig.customHostPaths["ide"]
                val ok = IdeHostManager.terminate(customInstallation, force = true)
                if (ok) {
                    showNotice(s.hostKillSuccess(s.hostIdeTitle), NoticeKind.SUCCESS)
                } else {
                    showNotice(s.hostKillFailed(s.hostIdeTitle), NoticeKind.ERROR)
                }
                refreshHostStatus(actualPort)
            } finally {
                _operatingHostKeys.value = _operatingHostKeys.value - "ide"
            }
        }
    }

    fun restartApp(actualPort: Int) {
        if (!canLaunchApp()) return
        scope.launch(Dispatchers.IO) {
            _operatingHostKeys.value = _operatingHostKeys.value + "app"
            try {
                val customInstallation = configStore.currentConfig.customHostPaths["app"]
                val ok = AppHostManager.restart(customInstallation, actualPort)
                if (ok) {
                    showNotice(s.hostRestartSuccess(s.hostAppTitle), NoticeKind.SUCCESS)
                } else {
                    showNotice(s.hostRestartFailed(s.hostAppTitle), NoticeKind.ERROR)
                }
                refreshHostStatus(actualPort)
            } finally {
                _operatingHostKeys.value = _operatingHostKeys.value - "app"
            }
        }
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
        scope.launch(Dispatchers.IO) {
            val ok = AppHostManager.launch(configStore.currentConfig.customHostPaths["app"], actualPort)
            if (ok) {
                showNotice(s.hostLaunchSuccess(s.hostAppTitle), NoticeKind.SUCCESS)
            } else {
                showNotice(s.hostLaunchFailed(s.hostAppTitle), NoticeKind.ERROR)
            }
            refreshHostStatus(actualPort)
        }
    }

    fun killApp(actualPort: Int) {
        scope.launch(Dispatchers.IO) {
            _operatingHostKeys.value = _operatingHostKeys.value + "app"
            try {
                val customInstallation = configStore.currentConfig.customHostPaths["app"]
                val ok = AppHostManager.terminate(customInstallation, force = true)
                if (ok) {
                    showNotice(s.hostKillSuccess(s.hostAppTitle), NoticeKind.SUCCESS)
                } else {
                    showNotice(s.hostKillFailed(s.hostAppTitle), NoticeKind.ERROR)
                }
                refreshHostStatus(actualPort)
            } finally {
                _operatingHostKeys.value = _operatingHostKeys.value - "app"
            }
        }
    }

    fun restartExtension(actualPort: Int) {
        scope.launch(Dispatchers.IO) {
            _operatingHostKeys.value = _operatingHostKeys.value + "extension"
            try {
                val customInstallation = configStore.currentConfig.customHostPaths["extension"]
                val ok = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager.restart(customInstallation, actualPort)
                if (ok) {
                    showNotice(s.hostRestartSuccess(s.hostExtensionTitle), NoticeKind.SUCCESS)
                } else {
                    showNotice(s.hostRestartFailed(s.hostExtensionTitle), NoticeKind.ERROR)
                }
                refreshHostStatus(actualPort)
            } finally {
                _operatingHostKeys.value = _operatingHostKeys.value - "extension"
            }
        }
    }

    fun launchExtension(actualPort: Int) {
        scope.launch(Dispatchers.IO) {
            val ok = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager.launch(
                configStore.currentConfig.customHostPaths["extension"],
                actualPort
            )
            if (ok) {
                showNotice(s.hostLaunchSuccess(s.hostExtensionTitle), NoticeKind.SUCCESS)
            } else {
                showNotice(s.hostLaunchFailed(s.hostExtensionTitle), NoticeKind.ERROR)
            }
            refreshHostStatus(actualPort)
        }
    }

    fun killExtension(actualPort: Int) {
        scope.launch(Dispatchers.IO) {
            _operatingHostKeys.value = _operatingHostKeys.value + "extension"
            try {
                val customInstallation = configStore.currentConfig.customHostPaths["extension"]
                val ok = com.yuzhiqiang.antigravity.host.extension.ExtensionHostManager.terminate(customInstallation, force = true)
                if (ok) {
                    showNotice(s.hostKillSuccess(s.hostExtensionTitle), NoticeKind.SUCCESS)
                } else {
                    showNotice(s.hostKillFailed(s.hostExtensionTitle), NoticeKind.ERROR)
                }
                refreshHostStatus(actualPort)
            } finally {
                _operatingHostKeys.value = _operatingHostKeys.value - "extension"
            }
        }
    }
}
