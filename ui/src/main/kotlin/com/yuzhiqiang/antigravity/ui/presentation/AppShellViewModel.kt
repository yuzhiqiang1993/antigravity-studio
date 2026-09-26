package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.app.doctor.DoctorService
import com.yuzhiqiang.antigravity.doctor.model.DoctorFixAction
import com.yuzhiqiang.antigravity.doctor.model.DoctorReport
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.session.ui.presentation.SessionIntent
import com.yuzhiqiang.antigravity.update.model.AppUpdateDownloadState
import com.yuzhiqiang.antigravity.update.model.AppVersion
import com.yuzhiqiang.antigravity.update.model.DownloadedUpdateArtifact
import com.yuzhiqiang.antigravity.update.model.ReleaseInfo
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/**
 * 顶层应用外壳 ViewModel (AppShellViewModel)：
 * 专职负责顶层导航 Tab 切换、侧边栏折叠/展开、Doctor 诊断弹窗状态、Onboarding 引导蒙层与更新检查。
 * 彻底淘汰 10 参数上帝构造器与中间胶水层。
 */
class AppShellViewModel(
    val configStore: ConfigRepository,
    val doctorService: DoctorService,
    val runtime: AppRuntime,
    updateDelegate: UpdateDelegate? = null
) : ViewModel() {

    val config: StateFlow<AppConfig> = configStore.configState

    private val _currentTab = MutableStateFlow(NavTab.OVERVIEW)
    val currentTab: StateFlow<NavTab> = _currentTab.asStateFlow()

    private val _isSidebarCollapsed = MutableStateFlow(false)
    val isSidebarCollapsed: StateFlow<Boolean> = _isSidebarCollapsed.asStateFlow()

    private val _doctorReport = MutableStateFlow<DoctorReport?>(null)
    val doctorReport: StateFlow<DoctorReport?> = _doctorReport.asStateFlow()

    private val _isDoctorRunning = MutableStateFlow(false)
    val isDoctorRunning: StateFlow<Boolean> = _isDoctorRunning.asStateFlow()

    private val _showDoctorDialog = MutableStateFlow(false)
    val showDoctorDialog: StateFlow<Boolean> = _showDoctorDialog.asStateFlow()

    private val _showOnboardingDialog = MutableStateFlow(false)
    val showOnboardingDialog: StateFlow<Boolean> = _showOnboardingDialog.asStateFlow()

    val hostService get() = runtime.hostService
    val hostPathDialogState: StateFlow<HostLifecycleDelegate.HostPathDialogState?> = runtime.hostPathDialogState

    val updateDelegate: UpdateDelegate = updateDelegate ?: runtime.updateDelegate

    val showUpdateDialog: StateFlow<Boolean> get() = updateDelegate.showUpdateDialog
    val showUpdateRestrictedDialog: StateFlow<Boolean> get() = updateDelegate.showUpdateRestrictedDialog
    val updateRestrictedError: StateFlow<String?> get() = updateDelegate.updateRestrictedError
    val hasNewVersionBadge: StateFlow<Boolean> get() = updateDelegate.hasNewVersionBadge
    val activeRelease: StateFlow<ReleaseInfo?> get() = updateDelegate.activeRelease
    val downloadState: StateFlow<AppUpdateDownloadState> get() = updateDelegate.downloadState

    private val doctorDelegate by lazy {
        DoctorDelegate(
            scope = viewModelScope,
            doctorService = doctorService,
            isDoctorRunningFlow = _isDoctorRunning,
            doctorReportFlow = _doctorReport,
            showDoctorDialogFlow = _showDoctorDialog,
            onOpenAddProvider = {
                selectTab(NavTab.MODELS)
            },
            onOpenNetworkSettings = {
                openNetworkSettings()
            },
            onRefreshHostStatus = {
                runtime.hostDelegate.refreshHostStatus(runtime.actualProxyPort.value)
            }
        )
    }

    init {
        runtime.start(
            onCheckForUpdates = { this.updateDelegate.checkForUpdates(isManual = false) },
            onShowOnboarding = { _showOnboardingDialog.value = true }
        )
    }

    fun selectTab(tab: NavTab) {
        _currentTab.value = tab
        if (tab == NavTab.SESSIONS && runtime.sessionDelegate.uiState.value.sessions.isEmpty()) {
            runtime.sessionDelegate.onIntent(SessionIntent.Refresh())
        }
    }

    fun navigateToSession(sessionId: String) {
        selectTab(NavTab.SESSIONS)
        runtime.sessionDelegate.onIntent(SessionIntent.SelectSession(sessionId))
    }

    fun toggleSidebar() {
        _isSidebarCollapsed.value = !_isSidebarCollapsed.value
    }

    fun expandSidebar() {
        _isSidebarCollapsed.value = false
    }

    fun collapseSidebar() {
        _isSidebarCollapsed.value = true
    }

    fun openDoctorDialog() = doctorDelegate.openDoctorDialog()
    fun closeDoctorDialog() = doctorDelegate.closeDoctorDialog()
    fun runDoctor() = doctorDelegate.runDoctor()
    suspend fun runDoctorAutoFix(action: DoctorFixAction) = doctorDelegate.runDoctorAutoFix(action)

    fun openNetworkSettings() {
        _showDoctorDialog.value = false
        _currentTab.value = NavTab.SETTINGS
    }

    fun openHostPathDialog(hostKey: String, hostTitle: String) =
        runtime.openHostPathDialog(hostKey, hostTitle)

    fun closeHostPathDialog() = runtime.closeHostPathDialog()

    fun saveCustomHostPath(hostKey: String, path: String?) =
        runtime.saveCustomHostPath(hostKey, path)

    fun openOnboardingDialog() {
        _showOnboardingDialog.value = true
    }

    fun completeOnboarding() {
        _showOnboardingDialog.value = false
        viewModelScope.launch(Dispatchers.IO) {
            configStore.updateConfig { current ->
                current.copy(hasCompletedOnboarding = true)
            }
        }
    }

    fun onWindowFocusGained() {
        runtime.accountDelegate.onWindowFocusGained()
    }

    fun startDownloadUpdate(release: ReleaseInfo) = updateDelegate.startDownloadUpdate(release)
    fun cancelDownloadUpdate() = updateDelegate.cancelDownloadUpdate()
    fun installUpdate(artifact: DownloadedUpdateArtifact) = updateDelegate.installUpdate(artifact)
    fun showDownloadedFileInFolder(filePath: String) = updateDelegate.showDownloadedFileInFolder(filePath)
    fun dismissUpdateDialog() = updateDelegate.dismissUpdateDialog()
    fun ignoreUpdateVersion(version: String) = updateDelegate.ignoreUpdateVersion(version)
    fun quitAppForInstallation() = updateDelegate.quitAppForInstallation()
    fun dismissUpdateRestrictedDialog() = updateDelegate.dismissUpdateRestrictedDialog()

    fun openGithubRepo() = DesktopPlatformService.openBrowser(AppVersion.GITHUB_REPO_URL)
    fun openGithubReleases() = DesktopPlatformService.openBrowser(AppVersion.RELEASES_PAGE_URL)
}
