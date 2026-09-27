package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.app.update.UpdateService
import com.yuzhiqiang.antigravity.domain.model.update.DownloadProgress
import com.yuzhiqiang.antigravity.domain.model.update.AppUpdateDownloadState
import com.yuzhiqiang.antigravity.domain.model.update.AppVersion
import com.yuzhiqiang.antigravity.ui.utils.currentPlatformAsset
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseInfo
import com.yuzhiqiang.antigravity.domain.model.update.UpdateState
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/** 更新展示状态由共享 scope 持有；文件与更新服务操作经应用契约执行。 */
class UpdateDelegate(
    private val scope: CoroutineScope,
    private val service: UpdateService,
    private val ioDispatcher: CoroutineDispatcher = Dispatchers.IO
) {
    private val _updateState = MutableStateFlow<UpdateState>(UpdateState.Idle)
    val updateState: StateFlow<UpdateState> = _updateState.asStateFlow()

    private val _showUpdateDialog = MutableStateFlow(false)
    val showUpdateDialog: StateFlow<Boolean> = _showUpdateDialog.asStateFlow()

    private val _activeRelease = MutableStateFlow<ReleaseInfo?>(null)
    val activeRelease: StateFlow<ReleaseInfo?> = _activeRelease.asStateFlow()

    private val _downloadState = MutableStateFlow<AppUpdateDownloadState>(AppUpdateDownloadState.Idle)
    val downloadState: StateFlow<AppUpdateDownloadState> = _downloadState.asStateFlow()

    private val _showUpdateRestrictedDialog = MutableStateFlow(false)
    val showUpdateRestrictedDialog: StateFlow<Boolean> = _showUpdateRestrictedDialog.asStateFlow()

    private val _updateRestrictedError = MutableStateFlow<String?>(null)
    val updateRestrictedError: StateFlow<String?> = _updateRestrictedError.asStateFlow()

    private fun showNotice(message: String, kind: NoticeKind) = UiEventBus.showNotice(message, kind)

    private val s get() = com.yuzhiqiang.antigravity.i18n.I18nManager.strings
    private val settingCommands = SettingCommandRunner(scope) { error ->
        showNotice(s.commonError + ": " + (error.message ?: s.commonUnknown), NoticeKind.ERROR)
    }
    private var downloadJob: Job? = null
    private var preloadJob: Job? = null

    private val _hasNewVersionBadge = MutableStateFlow(false)
    val hasNewVersionBadge: kotlinx.coroutines.flow.StateFlow<Boolean> = _hasNewVersionBadge

    fun checkForUpdates(isManual: Boolean = true) {
        scope.launch(ioDispatcher) {
            _updateState.value = UpdateState.Checking(isManual)
            val result = try {
                service.checkUpdate(currentVersion = AppVersion.CURRENT)
            } catch (cancelled: kotlinx.coroutines.CancellationException) {
                _updateState.value = UpdateState.Idle
                throw cancelled
            } catch (error: Exception) {
                Result.failure(error)
            }
            val now = service.config.value.lastCheckUpdateTimestamp

            result.fold(
                onSuccess = { release ->
                    if (release != null) {
                        _updateState.value = UpdateState.Available(
                            release = release,
                            currentVersion = AppVersion.CURRENT,
                            isManual = isManual
                        )
                        _activeRelease.value = release
                        val isIgnored =
                            service.config.value.ignoredVersion.equals(release.cleanVersion, ignoreCase = true)
                        
                        if (!isIgnored) {
                            _hasNewVersionBadge.value = true
                        }

                        if (isManual) {
                            checkAndPreloadLocalArtifact(release)
                            _showUpdateDialog.value = true
                            showNotice(s.updateAvailableTitle + ": v${release.cleanVersion}", NoticeKind.SUCCESS)
                        } else if (!isIgnored) {
                            // 启动静默检查：不强弹全屏大窗打扰用户，仅激活侧边栏红点与轻量通知
                            checkAndPreloadLocalArtifact(release)
                            showNotice("${s.updateNewVersionNotice}: v${release.cleanVersion}", NoticeKind.INFO)
                        }
                    } else {
                        _updateState.value = UpdateState.UpToDate(
                            currentVersion = AppVersion.CURRENT,
                            lastCheckedTimestamp = now,
                            isManual = isManual
                        )
                        if (isManual) {
                            showNotice(s.updateUpToDate, NoticeKind.SUCCESS)
                        }
                    }
                },
                onFailure = { error ->
                    val msg = error.message ?: s.commonUnknown
                    _updateState.value = UpdateState.Error(msg, isManual)
                    if (isManual) {
                        _showUpdateRestrictedDialog.value = true
                        _updateRestrictedError.value = msg
                        showNotice(s.updateCheckFailed(msg), NoticeKind.ERROR)
                    }
                }
            )
        }
    }

    fun dismissUpdateDialog() {
        _showUpdateDialog.value = false
    }

    fun dismissUpdateRestrictedDialog() {
        _showUpdateRestrictedDialog.value = false
        _updateRestrictedError.value = null
    }

    fun openUpdateDialog() {
        _hasNewVersionBadge.value = false
        val release = _activeRelease.value
        if (release != null) {
            checkAndPreloadLocalArtifact(release)
            _showUpdateDialog.value = true
        } else {
            checkForUpdates(isManual = true)
        }
    }

    private fun checkAndPreloadLocalArtifact(release: ReleaseInfo) {
        if (_downloadState.value is AppUpdateDownloadState.Downloading) return
        val asset = release.currentPlatformAsset() ?: return
        val completed = _downloadState.value as? AppUpdateDownloadState.Completed
        if (completed?.artifact?.filePath?.substringAfterLast('/')?.substringAfterLast('\\') == asset.name) return
        preloadJob?.cancel()
        preloadJob = scope.launch(ioDispatcher) {
            try {
                val artifact = service.findCachedArtifact(asset, release.cleanVersion)
                if (_downloadState.value !is AppUpdateDownloadState.Downloading) {
                    _downloadState.value = artifact?.let(AppUpdateDownloadState::Completed) ?: AppUpdateDownloadState.Idle
                }
            } catch (cancelled: kotlinx.coroutines.CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                if (_downloadState.value !is AppUpdateDownloadState.Downloading) {
                    _downloadState.value = AppUpdateDownloadState.Failed(error.message ?: s.commonUnknown)
                }
            }
        }
    }

    fun quitAppForInstallation(
        shutdown: () -> Unit = { com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle.shutdown() },
        exitProcess: (Int) -> Unit = { kotlin.system.exitProcess(it) },
        forceHalt: (Int) -> Unit = { Runtime.getRuntime().halt(it) }
    ) {
        _showUpdateDialog.value = false
        // 1. 启动看门狗强杀守护：若 1.5 秒后尚未退出（例如遭遇 ShutdownHook 挂死），底层强制 halt 彻底终结，立即释放文件占用
        Thread({
            try {
                Thread.sleep(1500L)
                forceHalt(0)
            } catch (_: Throwable) {
                forceHalt(0)
            }
        }, "update-quit-watchdog").apply {
            isDaemon = true
            start()
        }

        // 2. 切到独立后台线程触发优雅退出，切断 AWT EventQueue 阻塞死锁
        Thread({
            try {
                shutdown()
            } catch (_: Throwable) {}
            exitProcess(0)
        }, "update-quit-thread").start()
    }

    fun startDownloadUpdate(release: ReleaseInfo) {
        val asset = release.currentPlatformAsset()
        if (asset == null) {
            val message = "No update asset matches the current platform"
            _downloadState.value = AppUpdateDownloadState.Failed(message)
            showNotice(s.updateDownloadFailed(message), NoticeKind.ERROR)
            return
        }
        preloadJob?.cancel()
        downloadJob?.cancel()
        downloadJob = scope.launch(ioDispatcher) {
            _downloadState.value = AppUpdateDownloadState.Downloading(
                bytesDownloaded = 0L,
                totalBytes = -1L,
                progressRatio = 0f,
                speedBytesPerSec = 0L
            )
            try {
                service.download(asset, release.cleanVersion)
                    .collect { progress ->
                        when (progress) {
                            is DownloadProgress.Progress -> {
                                _downloadState.value = AppUpdateDownloadState.Downloading(
                                    bytesDownloaded = progress.bytesDownloaded,
                                    totalBytes = progress.totalBytes,
                                    progressRatio = progress.progressRatio,
                                    speedBytesPerSec = progress.speedBytesPerSec
                                )
                            }

                            is DownloadProgress.Completed -> {
                                _downloadState.value = AppUpdateDownloadState.Completed(progress.artifact)
                                showNotice(if (progress.fromCache) s.updatePackageReady else s.updateDownloadCompleted, NoticeKind.SUCCESS)
                            }
                        }
                    }
            } catch (ce: kotlinx.coroutines.CancellationException) {
                _downloadState.value = AppUpdateDownloadState.Idle
                throw ce
            } catch (e: Exception) {
                val errMsg = e.message ?: s.commonUnknown
                _downloadState.value = AppUpdateDownloadState.Failed(errMsg)
                showNotice(s.updateDownloadFailed(errMsg), NoticeKind.ERROR)
            }
        }
    }

    fun cancelDownloadUpdate() {
        downloadJob?.cancel()
        downloadJob = null
        _downloadState.value = AppUpdateDownloadState.Idle
    }

    fun installUpdate(artifact: com.yuzhiqiang.antigravity.domain.model.update.DownloadedUpdateArtifact) {
        scope.launch(ioDispatcher) {
            val result = service.install(artifact)
            result.onFailure { error ->
                showNotice(s.updateDownloadFailed(error.message ?: s.commonUnknown), NoticeKind.ERROR)
            }
        }
    }

    fun showDownloadedFileInFolder(filePath: String) {
        scope.launch(ioDispatcher) {
            service.showInFolder(filePath)
        }
    }

    fun resetDownloadState() {
        preloadJob?.cancel()
        downloadJob?.cancel()
        downloadJob = null
        _downloadState.value = AppUpdateDownloadState.Idle
    }

    fun ignoreUpdateVersion(version: String): Job = settingCommands.submit {
        service.ignoreVersion(version)
        _showUpdateDialog.value = false
        showNotice(s.updateIgnoredNotice, NoticeKind.INFO)
    }

    fun updateAutoCheckUpdate(enabled: Boolean): Job = settingCommands.submit {
        service.updateAutoCheck(enabled)
    }

    fun updateIncludePrerelease(enabled: Boolean): Job = settingCommands.submit {
        service.updateIncludePrerelease(enabled)
    }
}
