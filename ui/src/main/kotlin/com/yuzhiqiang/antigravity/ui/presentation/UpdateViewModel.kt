package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseInfo

class UpdateViewModel(
    val delegate: UpdateDelegate
) : ViewModel() {

    val updateState get() = delegate.updateState
    val showUpdateDialog get() = delegate.showUpdateDialog
    val showUpdateRestrictedDialog get() = delegate.showUpdateRestrictedDialog
    val updateRestrictedError get() = delegate.updateRestrictedError
    val hasNewVersionBadge get() = delegate.hasNewVersionBadge
    val activeRelease get() = delegate.activeRelease
    val downloadState get() = delegate.downloadState

    fun checkForUpdates(isManual: Boolean = true) = delegate.checkForUpdates(isManual)
    fun dismissUpdateDialog() = delegate.dismissUpdateDialog()
    fun dismissUpdateRestrictedDialog() = delegate.dismissUpdateRestrictedDialog()
    fun openUpdateDialog() = delegate.openUpdateDialog()
    fun startDownloadUpdate(release: ReleaseInfo) = delegate.startDownloadUpdate(release)
    fun cancelDownloadUpdate() = delegate.cancelDownloadUpdate()
    fun installUpdate(artifact: com.yuzhiqiang.antigravity.domain.model.update.DownloadedUpdateArtifact) =
        delegate.installUpdate(artifact)
    fun quitAppForInstallation(
        shutdown: () -> Unit = { com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle.shutdown() },
        exitProcess: (Int) -> Unit = { kotlin.system.exitProcess(it) },
        forceHalt: (Int) -> Unit = { Runtime.getRuntime().halt(it) }
    ) = delegate.quitAppForInstallation(shutdown, exitProcess, forceHalt)
    fun showDownloadedFileInFolder(filePath: String) = delegate.showDownloadedFileInFolder(filePath)
    fun resetDownloadState() = delegate.resetDownloadState()
    fun ignoreUpdateVersion(version: String) = delegate.ignoreUpdateVersion(version)
    fun updateAutoCheckUpdate(enabled: Boolean) = delegate.updateAutoCheckUpdate(enabled)
    fun updateIncludePrerelease(enabled: Boolean) = delegate.updateIncludePrerelease(enabled)
}
