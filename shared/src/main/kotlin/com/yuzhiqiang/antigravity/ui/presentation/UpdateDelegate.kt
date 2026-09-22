package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.update.engine.AppUpdateDownloader
import com.yuzhiqiang.antigravity.update.engine.AppUpdateInstaller
import com.yuzhiqiang.antigravity.update.engine.DownloadProgress
import com.yuzhiqiang.antigravity.update.engine.UpdateChecker
import com.yuzhiqiang.antigravity.update.model.AppUpdateDownloadState
import com.yuzhiqiang.antigravity.update.model.AppVersion
import com.yuzhiqiang.antigravity.update.model.ReleaseInfo
import com.yuzhiqiang.antigravity.update.model.UpdateState
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch

/**
 * 负责版本检查、下载、安装以及更新弹窗状态。
 *
 * 下载任务仍使用传入的 ViewModel scope，生命周期和原实现保持一致。
 */
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

class UpdateDelegate(
    private val scope: CoroutineScope,
    private val configStore: ConfigStore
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
    private var downloadJob: Job? = null
    private var preloadJob: Job? = null

    private val _hasNewVersionBadge = MutableStateFlow(false)
    val hasNewVersionBadge: kotlinx.coroutines.flow.StateFlow<Boolean> = _hasNewVersionBadge

    fun checkForUpdates(isManual: Boolean = true) {
        scope.launch(Dispatchers.IO) {
            _updateState.value = UpdateState.Checking(isManual)
            val result = UpdateChecker.checkUpdate(currentVersion = AppVersion.CURRENT)
            val now = System.currentTimeMillis()
            configStore.updateConfig { it.copy(lastCheckUpdateTimestamp = now) }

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
                            configStore.currentConfig.ignoredVersion.equals(release.cleanVersion, ignoreCase = true)
                        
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
        val asset = release.resolvePlatformAsset() ?: return
        val completed = _downloadState.value as? AppUpdateDownloadState.Completed
        if (completed?.targetFile?.name == asset.name) return
        preloadJob?.cancel()
        preloadJob = scope.launch(Dispatchers.IO) {
            try {
                val targetFile = AppUpdateDownloader.resolveTargetFile(asset.name)
                val artifact = AppUpdateDownloader.tryValidateExistingArtifact(asset, release.cleanVersion, targetFile)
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

    fun quitAppForInstallation() {
        try {
            kotlin.system.exitProcess(0)
        } catch (_: Throwable) {
            kotlin.system.exitProcess(0)
        }
    }

    fun startDownloadUpdate(release: ReleaseInfo) {
        val asset = release.resolvePlatformAsset()
        if (asset == null) {
            val message = "No update asset matches the current platform"
            _downloadState.value = AppUpdateDownloadState.Failed(message)
            showNotice(s.updateDownloadFailed(message), NoticeKind.ERROR)
            return
        }
        preloadJob?.cancel()
        downloadJob?.cancel()
        downloadJob = scope.launch(Dispatchers.IO) {
            _downloadState.value = AppUpdateDownloadState.Downloading(
                bytesDownloaded = 0L,
                totalBytes = -1L,
                progressRatio = 0f,
                speedBytesPerSec = 0L
            )
            try {
                val targetFile = AppUpdateDownloader.resolveTargetFile(asset.name)
                if (targetFile.exists()) {
                    val existingArtifact = AppUpdateDownloader.tryValidateExistingArtifact(asset, release.cleanVersion, targetFile)
                    if (existingArtifact != null) {
                        _downloadState.value = AppUpdateDownloadState.Completed(existingArtifact)
                        showNotice(s.updatePackageReady, NoticeKind.SUCCESS)
                        return@launch
                    }
                    require(targetFile.isFile && targetFile.delete()) { "无法清理已有更新文件：${targetFile.absolutePath}" }
                }
                AppUpdateDownloader.download(asset, release.cleanVersion, targetFile)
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
                                showNotice(s.updateDownloadCompleted, NoticeKind.SUCCESS)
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

    fun installUpdate(artifact: com.yuzhiqiang.antigravity.update.engine.DownloadedUpdateArtifact) {
        scope.launch(Dispatchers.IO) {
            val result = AppUpdateInstaller.launchInstaller(artifact)
            result.onFailure { error ->
                showNotice(s.updateDownloadFailed(error.message ?: s.commonUnknown), NoticeKind.ERROR)
            }
        }
    }

    fun showDownloadedFileInFolder(file: File) {
        scope.launch(Dispatchers.IO) {
            AppUpdateInstaller.showInFolder(file)
        }
    }

    fun resetDownloadState() {
        preloadJob?.cancel()
        downloadJob?.cancel()
        downloadJob = null
        _downloadState.value = AppUpdateDownloadState.Idle
    }

    fun ignoreUpdateVersion(version: String) {
        configStore.updateConfig { it.copy(ignoredVersion = version) }
        _showUpdateDialog.value = false
        showNotice(s.updateIgnoredNotice, NoticeKind.INFO)
    }

    fun updateAutoCheckUpdate(enabled: Boolean) {
        configStore.updateConfig { it.copy(autoCheckUpdate = enabled) }
    }

    fun updateIncludePrerelease(enabled: Boolean) {
        configStore.updateConfig { it.copy(includePrerelease = enabled) }
    }
}
