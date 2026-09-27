package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.app.doctor.DoctorService
import com.yuzhiqiang.antigravity.contracts.app.host.HostService
import com.yuzhiqiang.antigravity.domain.model.doctor.DoctorFixAction
import com.yuzhiqiang.antigravity.domain.model.doctor.DoctorReport
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.ui.session.presentation.SessionDelegate
import com.yuzhiqiang.antigravity.ui.session.presentation.SessionIntent
import com.yuzhiqiang.antigravity.domain.model.update.AppUpdateDownloadState
import com.yuzhiqiang.antigravity.domain.model.update.AppVersion
import com.yuzhiqiang.antigravity.domain.model.update.DownloadedUpdateArtifact
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseInfo
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/**
 * 顶层应用外壳 ViewModel (AppShellViewModel)：
 * 专职负责顶层导航 Tab 切换、侧边栏折叠/展开、Doctor 诊断弹窗状态、Onboarding 引导蒙层与更新检查。
 * 消费契约与专用委托，不耦合具体的 AppRuntime 上帝类。
 */
class AppShellViewModel(
    val configStore: ConfigRepository,
    val doctorService: DoctorService,
    val hostService: HostService,
    val hostLifecycleDelegate: HostLifecycleDelegate,
    val updateDelegate: UpdateDelegate,
    val sessionDelegate: SessionDelegate? = null,
    val accountDelegate: AccountDelegate? = null,
    val proxyPortProvider: () -> Int = { configStore.currentConfig.proxyPort },
    onStart: ((onCheckForUpdates: suspend () -> Unit, onShowOnboarding: () -> Unit) -> Unit)? = null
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

    val hostPathDialogState: StateFlow<HostLifecycleDelegate.HostPathDialogState?> = hostLifecycleDelegate.hostPathDialogState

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
                hostLifecycleDelegate.refreshHostStatus(proxyPortProvider())
            }
        )
    }

    init {
        onStart?.invoke(
            { this.updateDelegate.checkForUpdates(isManual = false) },
            { _showOnboardingDialog.value = true }
        )
    }

    fun selectTab(tab: NavTab) {
        _currentTab.value = tab
        if (tab == NavTab.SESSIONS && sessionDelegate?.uiState?.value?.sessions?.isEmpty() == true) {
            sessionDelegate.onIntent(SessionIntent.Refresh())
        }
    }

    fun navigateToSession(sessionId: String) {
        selectTab(NavTab.SESSIONS)
        sessionDelegate?.onIntent(SessionIntent.SelectSession(sessionId))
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
        hostLifecycleDelegate.openHostPathDialog(hostKey, hostTitle)

    fun closeHostPathDialog() = hostLifecycleDelegate.closeHostPathDialog()

    fun saveCustomHostPath(hostKey: String, path: String?) =
        hostLifecycleDelegate.saveCustomHostPath(hostKey, path)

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
        accountDelegate?.onWindowFocusGained()
    }

    fun startDownloadUpdate(release: ReleaseInfo) = updateDelegate.startDownloadUpdate(release)
    fun cancelDownloadUpdate() = updateDelegate.cancelDownloadUpdate()
    fun installUpdate(artifact: DownloadedUpdateArtifact) = updateDelegate.installUpdate(artifact)
    fun showDownloadedFileInFolder(filePath: String) = updateDelegate.showDownloadedFileInFolder(filePath)
    fun dismissUpdateDialog() = updateDelegate.dismissUpdateDialog()
    fun ignoreUpdateVersion(version: String) = updateDelegate.ignoreUpdateVersion(version)
    fun quitAppForInstallation(
        shutdown: () -> Unit = { com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle.shutdown() },
        exitProcess: (Int) -> Unit = { kotlin.system.exitProcess(it) },
        forceHalt: (Int) -> Unit = { Runtime.getRuntime().halt(it) }
    ) = updateDelegate.quitAppForInstallation(shutdown, exitProcess, forceHalt)
    fun dismissUpdateRestrictedDialog() = updateDelegate.dismissUpdateRestrictedDialog()

    fun openGithubRepo() = DesktopPlatformService.openBrowser(AppVersion.GITHUB_REPO_URL)
    fun openGithubReleases() = DesktopPlatformService.openBrowser(AppVersion.RELEASES_PAGE_URL)
}
