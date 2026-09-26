package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.update.model.ReleaseInfo
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers

class UpdateViewModel(
    val delegate: UpdateDelegate
) : ViewModel() {

    constructor(runtime: AppRuntime) : this(runtime.updateDelegate)

    constructor(configStore: ConfigStore) : this(
        UpdateDelegate(
            scope = CoroutineScope(Dispatchers.Main),
            configStore = configStore
        )
    )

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
    fun installUpdate(artifact: com.yuzhiqiang.antigravity.update.model.DownloadedUpdateArtifact) =
        delegate.installUpdate(artifact)
    fun quitAppForInstallation() = delegate.quitAppForInstallation()
    fun showDownloadedFileInFolder(file: java.io.File) = delegate.showDownloadedFileInFolder(file)
    fun resetDownloadState() = delegate.resetDownloadState()
    fun ignoreUpdateVersion(version: String) = delegate.ignoreUpdateVersion(version)
    fun updateAutoCheckUpdate(enabled: Boolean) = delegate.updateAutoCheckUpdate(enabled)
    fun updateIncludePrerelease(enabled: Boolean) = delegate.updateIncludePrerelease(enabled)
}
