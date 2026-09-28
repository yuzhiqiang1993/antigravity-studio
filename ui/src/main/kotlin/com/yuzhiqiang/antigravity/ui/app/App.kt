package com.yuzhiqiang.antigravity.ui.app

import androidx.compose.animation.core.animateDpAsState

import androidx.compose.animation.*
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.graphics.toArgb
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.ui.i18n.LocalAppLanguage
import com.yuzhiqiang.antigravity.ui.i18n.LocalStrings
import com.yuzhiqiang.antigravity.i18n.StringsEn
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.components.AppSidebar
import com.yuzhiqiang.antigravity.ui.components.AppSnackbarHost
import com.yuzhiqiang.antigravity.ui.components.StudioAmbientBackground
import com.yuzhiqiang.antigravity.ui.dialogs.ConfirmDialog
import com.yuzhiqiang.antigravity.ui.dialogs.CustomHostPathDialog
import com.yuzhiqiang.antigravity.ui.dialogs.DoctorDialog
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
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import org.koin.compose.KoinContext
import com.yuzhiqiang.antigravity.ui.presentation.UiNotificationCenter
import org.koin.compose.koinInject
import org.koin.compose.viewmodel.koinViewModel
import java.awt.Window as AwtWindow

@Composable
fun App(
    viewModel: AppShellViewModel = koinViewModel(),
    notificationCenter: UiNotificationCenter = koinInject(),
    window: AwtWindow? = null
) {
    val config by viewModel.config.collectAsState()
    val currentLang = AppLanguage.fromCode(config.language)
    SideEffect {
        I18nManager.currentLanguage = currentLang
    }
    val currentStrings = if (currentLang == AppLanguage.ZH_CN) StringsZh else StringsEn
    val currentTab by viewModel.currentTab.collectAsState()
    val showOnboarding by viewModel.showOnboardingDialog.collectAsState()

    // 窗口焦点感知：恢复可见时立即刷新宿主账号与运行状态
    DisposableEffect(window) {
        val focusListener = object : java.awt.event.WindowFocusListener {
            override fun windowGainedFocus(e: java.awt.event.WindowEvent?) {
                viewModel.onWindowFocusGained()
            }
            override fun windowLostFocus(e: java.awt.event.WindowEvent?) {}
        }
        window?.addWindowFocusListener(focusListener)
        onDispose {
            window?.removeWindowFocusListener(focusListener)
        }
    }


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

    KoinContext {
    CompositionLocalProvider(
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
                window?.let { w ->
                    val awtColor = java.awt.Color(backgroundColor.toArgb())
                    if (w.background != awtColor) {
                        w.background = awtColor
                    }
                }
            }
            Surface(
                modifier = Modifier.fillMaxSize(),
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
                                AnimatedContent(
                                    targetState = currentTab,
                                    transitionSpec = {
                                        fadeIn(animationSpec = tween(160, easing = AppTokens.Motion.fastOutSlowIn))
                                            .togetherWith(
                                                fadeOut(animationSpec = tween(120, easing = AppTokens.Motion.fastOutSlowIn))
                                            )
                                    },
                                    modifier = Modifier.fillMaxSize()
                                ) { tab ->
                                    when (tab) {
                                        NavTab.OVERVIEW -> OverviewScreen(
                                            onOpenDiagnostics = { viewModel.openDoctorDialog() }
                                        )
                                        NavTab.ACCOUNTS -> AccountsScreen(
                                            onNavigateToSession = { sessionId ->
                                                viewModel.navigateToSession(sessionId)
                                            }
                                        )
                                        NavTab.MODELS -> ModelsScreen(
                                            onNavigateToAccounts = {
                                                viewModel.selectTab(NavTab.ACCOUNTS)
                                            }
                                        )
                                        NavTab.USAGE -> UsageScreen()
                                        NavTab.ACTIVITY -> ActivityScreen(
                                            onOpenNetworkSettings = {
                                                viewModel.openNetworkSettings()
                                            }
                                        )
                                        NavTab.SESSIONS -> SessionScreen(
                                            onNavigateToAccounts = {
                                                viewModel.selectTab(NavTab.ACCOUNTS)
                                            }
                                        )
                                        NavTab.SETTINGS -> SettingsScreen(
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
                DoctorDialogHost(viewModel = viewModel)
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
}

@Composable
private fun NoticeSnackbarHost(
    notificationCenter: UiNotificationCenter,
    modifier: Modifier = Modifier
) {
    val notice by notificationCenter.notice.collectAsState()
    AppSnackbarHost(
        notice = notice,
        onDismiss = { notificationCenter.dismissNotice() },
        modifier = modifier
    )
}

@Composable
private fun DoctorDialogHost(viewModel: AppShellViewModel) {
    val showDoctor by viewModel.showDoctorDialog.collectAsState()
    if (showDoctor) {
        DoctorDialog(
            viewModel = viewModel,
            onDismiss = { viewModel.closeDoctorDialog() }
        )
    }
}

@Composable
private fun ConfirmDialogHost(notificationCenter: UiNotificationCenter) {
    val confirmState by notificationCenter.confirmDialog.collectAsState()
    confirmState?.let { state ->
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
    val hostPathDialogState by viewModel.hostPathDialogState.collectAsState()
    hostPathDialogState?.let { state ->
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
    val showUpdateDialog by viewModel.showUpdateDialog.collectAsState()
    val activeRelease by viewModel.activeRelease.collectAsState()
    val downloadState by viewModel.downloadState.collectAsState()

    val releaseToUpdate = activeRelease
    if (showUpdateDialog && releaseToUpdate != null) {
        UpdateDialog(
            release = releaseToUpdate,
            currentVersion = AppVersion.CURRENT,
            downloadState = downloadState,
            onStartDownload = { viewModel.startDownloadUpdate(releaseToUpdate) },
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
    val showUpdateRestrictedDialog by viewModel.showUpdateRestrictedDialog.collectAsState()
    val updateRestrictedError by viewModel.updateRestrictedError.collectAsState()
    if (showUpdateRestrictedDialog) {
        com.yuzhiqiang.antigravity.ui.dialogs.UpdateRestrictedDialog(
            errorMessage = updateRestrictedError,
            onOpenGithub = { viewModel.openGithubRepo() },
            onOpenReleases = { viewModel.openGithubReleases() },
            onDismiss = { viewModel.dismissUpdateRestrictedDialog() }
        )
    }
}
