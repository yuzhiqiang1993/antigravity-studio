package com.yuzhiqiang.antigravity.ui.app

import com.yuzhiqiang.antigravity.ui.animation.StudioDialogHost


import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.*
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.input.key.onPreviewKeyEvent
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.ui.i18n.LocalAppLanguage
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.components.AppSidebar
import com.yuzhiqiang.antigravity.ui.components.AppSnackbarHost
import com.yuzhiqiang.antigravity.ui.components.NoticeState
import com.yuzhiqiang.antigravity.ui.components.StudioAmbientBackground
import com.yuzhiqiang.antigravity.ui.dialogs.ConfirmDialog
import com.yuzhiqiang.antigravity.ui.dialogs.CustomHostPathDialog
import com.yuzhiqiang.antigravity.ui.dialogs.UpdateDialog
import com.yuzhiqiang.antigravity.domain.model.update.AppVersion
import com.yuzhiqiang.antigravity.ui.presentation.AppShellViewModel
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus
import com.yuzhiqiang.antigravity.ui.presentation.NavTab
import com.yuzhiqiang.antigravity.ui.screens.AccountsScreen
import com.yuzhiqiang.antigravity.ui.screens.ActivityScreen
import com.yuzhiqiang.antigravity.ui.screens.ModelsScreen
import com.yuzhiqiang.antigravity.ui.screens.OverviewScreen
import com.yuzhiqiang.antigravity.ui.screens.SettingsScreen
import com.yuzhiqiang.antigravity.ui.screens.UsageScreen
import com.yuzhiqiang.antigravity.ui.session.screens.SessionScreen

import com.yuzhiqiang.antigravity.ui.theme.AntigravityTheme
import com.yuzhiqiang.antigravity.ui.presentation.UiNotificationCenter
import org.koin.compose.koinInject
import org.koin.compose.viewmodel.koinViewModel
import com.yuzhiqiang.antigravity.contracts.app.platform.DesktopPlatform
import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import androidx.lifecycle.compose.collectAsStateWithLifecycle

@Composable
fun App(
    modifier: Modifier = Modifier,
    viewModel: AppShellViewModel = koinViewModel(),
    notificationCenter: UiNotificationCenter = koinInject(),
    platform: DesktopPlatform = koinInject(),
    windowVisible: Boolean = true,
    windowFocused: Boolean = true,
    onBackgroundColorChanged: (Int) -> Unit = {}
) {
    val config by viewModel.config.collectAsStateWithLifecycle()
    val currentLang = AppLanguage.fromCode(config.language)
    SideEffect {
        I18nManager.currentLanguage = currentLang
    }
    val currentStrings = if (currentLang == AppLanguage.ZH_CN) StringsZh else StringsEn
    val currentTab by viewModel.currentTab.collectAsStateWithLifecycle()
    val showOnboarding by viewModel.showOnboardingDialog.collectAsStateWithLifecycle()

    val tourManager = remember {
        com.yuzhiqiang.antigravity.ui.components.tour.SpotlightTourManager().apply {
            onNavigateTab = { tab -> viewModel.selectTab(tab) }
            onPrepareStep = { step ->
                if (step.isSidePlacement) {
                    viewModel.expandSidebar()
                }
            }
            onDismiss = {
                if (wasSidebarCollapsed) {
                    viewModel.collapseSidebar()
                }
            }
        }
    }

    LaunchedEffect(showOnboarding) {
        if (showOnboarding && !tourManager.isActive) {
            val wasCollapsed = viewModel.isSidebarCollapsed.value
            viewModel.expandSidebar()
            tourManager.startTour(sidebarCollapsed = wasCollapsed)
        }
    }

    CompositionLocalProvider(
        com.yuzhiqiang.antigravity.ui.animation.LocalStudioMotion provides
            com.yuzhiqiang.antigravity.ui.animation.StudioMotionPolicy(config.reduceMotion, windowVisible, windowFocused),
        LocalDesktopPlatform provides platform,
        LocalAppLanguage provides currentLang,
        LocalStrings provides currentStrings,
        com.yuzhiqiang.antigravity.ui.components.tour.LocalSpotlightTourManager provides tourManager
    ) {
        AntigravityTheme(
            themeMode = config.themeMode,
            themePalette = config.themePalette
        ) {
            val backgroundColor = MaterialTheme.colorScheme.background
            SideEffect {
                onBackgroundColorChanged(backgroundColor.toArgb())
            }
            val rootFocusRequester = remember { FocusRequester() }
            LaunchedEffect(windowVisible) {
                if (windowVisible) {
                    rootFocusRequester.requestFocus()
                }
            }
            Surface(
                modifier = modifier
                    .fillMaxSize()
                    .focusRequester(rootFocusRequester)
                    .focusable()
                    .onPreviewKeyEvent { event ->
                        AppKeyboardShortcuts.handleKeyEvent(event, viewModel)
                    },
                color = backgroundColor
            ) {
                StudioAmbientBackground(modifier = Modifier.fillMaxSize()) {
                    Box(modifier = Modifier.fillMaxSize()) {
                        Row(modifier = Modifier.fillMaxSize()) {
                            AppSidebar(
                                viewModel = viewModel,
                                modifier = Modifier.fillMaxHeight()
                            )

                            Box(
                                modifier = Modifier
                                    .weight(1f)
                                    .fillMaxHeight()
                            ) {
                                com.yuzhiqiang.antigravity.ui.animation.StudioPageTransition(
                                    targetState = currentTab,
                                    order = { listOf(NavTab.OVERVIEW, NavTab.ACCOUNTS, NavTab.MODELS, NavTab.SESSIONS, NavTab.USAGE, NavTab.ACTIVITY, NavTab.SETTINGS).indexOf(it) },
                                    modifier = Modifier.fillMaxSize()
                                ) { tab ->
                                    when (tab) {
                                        NavTab.OVERVIEW -> OverviewScreen(
                                            modifier = Modifier.fillMaxSize(),
                                            onNavigateToActivity = { viewModel.selectTab(NavTab.ACTIVITY) }
                                        )
                                        NavTab.ACCOUNTS -> AccountsScreen(
                                            modifier = Modifier.fillMaxSize(),
                                            onNavigateToSession = { sessionId ->
                                                viewModel.navigateToSession(sessionId)
                                            }
                                        )
                                        NavTab.MODELS -> ModelsScreen(
                                            modifier = Modifier.fillMaxSize(),
                                            onNavigateToAccounts = {
                                                viewModel.selectTab(NavTab.ACCOUNTS)
                                            }
                                        )
                                        NavTab.USAGE -> UsageScreen(
                                            modifier = Modifier.fillMaxSize()
                                        )
                                        NavTab.ACTIVITY -> ActivityScreen(
                                            modifier = Modifier.fillMaxSize(),
                                            onOpenNetworkSettings = {
                                                viewModel.openNetworkSettings()
                                            }
                                        )
                                        NavTab.SESSIONS -> SessionScreen(
                                            modifier = Modifier.fillMaxSize(),
                                            onNavigateToAccounts = {
                                                viewModel.selectTab(NavTab.ACCOUNTS)
                                            }
                                        )
                                        NavTab.SETTINGS -> SettingsScreen(
                                            modifier = Modifier.fillMaxSize(),
                                            onConfigureHostPath = { key, title ->
                                                viewModel.openHostPathDialog(key, title)
                                            },
                                            onOpenOnboarding = {
                                                viewModel.openOnboardingDialog()
                                            }
                                        )
                                    }
                                }
                            }
                        }

                        // 全局 Toast 通知（隔离重组）
                        NoticeSnackbarHost(
                            notificationCenter = notificationCenter,
                            modifier = Modifier.align(Alignment.BottomCenter)
                        )
                    }
                }

                // 对话框宿主层（状态下沉，避免触发全 App 树级联重组）
                ConfirmDialogHost(notificationCenter = notificationCenter)
                CustomHostPathDialogHost(viewModel = viewModel)
                UpdateDialogHost(viewModel = viewModel)
                UpdateRestrictedDialogHost(viewModel = viewModel)

                // 全屏镂空挖孔聚光灯新手指引蒙层
                if (tourManager.isActive) {
                    com.yuzhiqiang.antigravity.ui.components.tour.SpotlightTourOverlay(
                        manager = tourManager,
                        onComplete = {
                            viewModel.completeOnboarding()
                            UiEventBus.showNotice(currentStrings.onboardingCompletedToast, com.yuzhiqiang.antigravity.ui.components.NoticeKind.SUCCESS)
                        }
                    )
                }
            }
        }
    }
}

@Composable
private fun NoticeSnackbarHost(
    notificationCenter: UiNotificationCenter,
    modifier: Modifier = Modifier
) {
    var notice by remember { mutableStateOf<NoticeState?>(null) }
    LaunchedEffect(notificationCenter) {
        notificationCenter.noticeEvents.collect { incomingNotice ->
            notice = incomingNotice
        }
    }
    AppSnackbarHost(
        notice = notice,
        onDismiss = {
            notice = null
            notificationCenter.dismissNotice()
        },
        modifier = modifier
    )
}

@Composable
private fun ConfirmDialogHost(notificationCenter: UiNotificationCenter) {
    val confirmState by notificationCenter.confirmDialog.collectAsStateWithLifecycle()
    StudioDialogHost(value = confirmState) { state ->
        ConfirmDialog(
            title = state.title,
            message = state.message,
            confirmLabel = state.confirmLabel,
            cancelLabel = state.cancelLabel,
            isDestructive = state.isDestructive,
            onConfirm = state.onConfirm,
            onDismiss = {
                state.onDismiss?.invoke()
                notificationCenter.dismissConfirmDialog()
            }
        )
    }
}

@Composable
private fun CustomHostPathDialogHost(viewModel: AppShellViewModel) {
    val hostPathDialogState by viewModel.hostPathDialogState.collectAsStateWithLifecycle()
    StudioDialogHost(value = hostPathDialogState) { state ->
        CustomHostPathDialog(
            service = viewModel.hostService,
            hostKey = state.hostKey,
            hostTitle = state.hostTitle,
            initialPath = state.currentPath,
            onSave = { path -> viewModel.saveCustomHostPath(state.hostKey, path) },
            onDismiss = { viewModel.closeHostPathDialog() }
        )
    }
}

@Composable
private fun UpdateDialogHost(viewModel: AppShellViewModel) {
    val showUpdateDialog by viewModel.showUpdateDialog.collectAsStateWithLifecycle()
    val activeRelease by viewModel.activeRelease.collectAsStateWithLifecycle()
    val downloadState by viewModel.downloadState.collectAsStateWithLifecycle()

    val releaseToUpdate = activeRelease
    StudioDialogHost(value = releaseToUpdate?.takeIf { showUpdateDialog }) { displayedRelease ->
        UpdateDialog(
            release = displayedRelease,
            currentVersion = AppVersion.CURRENT,
            downloadState = downloadState,
            onStartDownload = { viewModel.startDownloadUpdate(displayedRelease) },
            onCancelDownload = { viewModel.cancelDownloadUpdate() },
            onInstall = { artifact -> viewModel.installUpdate(artifact) },
            onShowInFolder = { file -> viewModel.showDownloadedFileInFolder(file) },
            onDismiss = { viewModel.dismissUpdateDialog() },
            onIgnoreVersion = { version -> viewModel.ignoreUpdateVersion(version) },
            onQuitApp = { viewModel.quitAppForInstallation() }
        )
    }
}

@Composable
private fun UpdateRestrictedDialogHost(viewModel: AppShellViewModel) {
    val showUpdateRestrictedDialog by viewModel.showUpdateRestrictedDialog.collectAsStateWithLifecycle()
    val updateRestrictedError by viewModel.updateRestrictedError.collectAsStateWithLifecycle()
    StudioDialogHost(visible = showUpdateRestrictedDialog) {
        com.yuzhiqiang.antigravity.ui.dialogs.UpdateRestrictedDialog(
            errorMessage = updateRestrictedError,
            onOpenGithub = { viewModel.openGithubRepo() },
            onOpenReleases = { viewModel.openGithubReleases() },
            onDismiss = { viewModel.dismissUpdateRestrictedDialog() }
        )
    }
}
