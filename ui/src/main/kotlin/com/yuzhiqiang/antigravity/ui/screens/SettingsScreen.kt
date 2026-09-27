package com.yuzhiqiang.antigravity.ui.screens

import androidx.compose.animation.*
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyInspection
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyTestResult
import com.yuzhiqiang.antigravity.ui.components.PageHeader
import com.yuzhiqiang.antigravity.ui.components.StudioSlidingTabLayout
import com.yuzhiqiang.antigravity.ui.components.StudioTabItem
import com.yuzhiqiang.antigravity.ui.components.tour.LocalSpotlightTourManager
import com.yuzhiqiang.antigravity.ui.components.tour.TourStep
import com.yuzhiqiang.antigravity.ui.presentation.SettingsViewModel
import com.yuzhiqiang.antigravity.ui.screens.settings.*
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import androidx.lifecycle.viewModelScope
import org.koin.compose.viewmodel.koinViewModel
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File

@Composable
fun SettingsScreen(
    onConfigureHostPath: (String, String) -> Unit = { _, _ -> },
    onOpenOnboarding: () -> Unit = {},
    settingsViewModel: SettingsViewModel = koinViewModel(),
    modifier: Modifier = Modifier
) {
    val s = strings()
    val scope = rememberCoroutineScope()
    val tourManager = LocalSpotlightTourManager.current
    val config by settingsViewModel.config.collectAsState()
    val loadError by settingsViewModel.configLoadError.collectAsState()
    val updateState by settingsViewModel.updateState.collectAsState()
    val networkSettingsRequest by settingsViewModel.networkSettingsRequest.collectAsState()
    val isTestingOutboundProxy by settingsViewModel.isTestingOutboundProxy.collectAsState()
    val outboundProxyTestResult by settingsViewModel.outboundProxyTestResult.collectAsState()
    val databaseFileSizeFormatted by settingsViewModel.databaseFileSizeFormatted.collectAsState()

    var selectedSection by remember { mutableStateOf(SettingsSection.GENERAL) }
    var portInput by remember(config.proxyPort) { mutableStateOf(config.proxyPort.toString()) }
    var portError by remember { mutableStateOf<String?>(null) }
    var openDirectoryError by remember { mutableStateOf<String?>(null) }
    val scrollState = rememberScrollState()

    LaunchedEffect(Unit) {
        settingsViewModel.refreshDatabaseFileSize()
    }

    LaunchedEffect(networkSettingsRequest) {
        if (networkSettingsRequest > 0L) {
            selectedSection = SettingsSection.NETWORK
            scrollState.scrollTo(0)
        }
    }

    LaunchedEffect(tourManager.currentStep, tourManager.isActive) {
        if (tourManager.isActive && tourManager.currentStep == TourStep.ABOUT_REOPEN) {
            selectedSection = SettingsSection.ABOUT
            scrollState.scrollTo(0)
        }
    }

    val hasUpdateBadge by settingsViewModel.hasNewVersionBadge.collectAsState()
    val sections = remember { SettingsSection.values() }
    val tabItems = remember(s, hasUpdateBadge) {
        sections.map { section ->
            StudioTabItem(
                key = section,
                title = section.title(s),
                icon = section.icon(),
                showDot = section == SettingsSection.ABOUT && hasUpdateBadge
            )
        }
    }

    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(scrollState)
            .padding(horizontal = AppTokens.Spacing.pageHorizontal, vertical = AppTokens.Spacing.pageVertical),
        verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.pageSection)
    ) {
        PageHeader(title = s.settingsTitle)

        // 现代滑动药丸 TabLayout
        StudioSlidingTabLayout(
            items = tabItems,
            selectedKey = selectedSection,
            onSelect = { selectedSection = it },
            tabHeight = 40.dp
        )

        // 通栏内容区（带 ViewPager 级方向感知水平滑动动画）
        AnimatedContent(
            targetState = selectedSection,
            transitionSpec = {
                val direction = if (targetState.ordinal >= initialState.ordinal) {
                    AnimatedContentTransitionScope.SlideDirection.Left
                } else {
                    AnimatedContentTransitionScope.SlideDirection.Right
                }

                slideIntoContainer(
                    towards = direction,
                    animationSpec = spring(dampingRatio = 0.86f, stiffness = Spring.StiffnessMediumLow)
                ) + fadeIn(animationSpec = tween(200)) togetherWith
                        slideOutOfContainer(
                            towards = direction,
                            animationSpec = spring(dampingRatio = 0.86f, stiffness = Spring.StiffnessMediumLow)
                        ) + fadeOut(animationSpec = tween(160))
            },
            modifier = Modifier.fillMaxWidth()
        ) { targetSection ->
            SettingsContent(
                selectedSection = targetSection,
                config = config,
                loadError = loadError,
                portInput = portInput,
                portError = portError,
                openDirectoryError = openDirectoryError,
                databaseFileSizeFormatted = databaseFileSizeFormatted,
                onUpdateLanguage = { settingsViewModel.updateLanguage(it) },
                onUpdateThemeMode = { settingsViewModel.updateThemeMode(it) },
                onUpdateThemePalette = { settingsViewModel.updateThemePalette(it) },
                onUpdateAutoCheckUpdate = { settingsViewModel.updateAutoCheckUpdate(it) },
                onUpdateDefaultSwitchTarget = { settingsViewModel.updateDefaultSwitchTarget(it) },
                onUpdateAiTitleModel = { settingsViewModel.updateAiTitleModel(it) },
                onUpdateDeveloperMode = { settingsViewModel.updateDeveloperMode(it) },
                onToggleDeveloperMode = { settingsViewModel.toggleDeveloperMode() },
                updateState = updateState,
                onCheckUpdate = { settingsViewModel.checkForUpdates(isManual = true) },
                onOpenUpdateDialog = { settingsViewModel.openUpdateDialog() },
                onPortInputChange = {
                    portInput = it
                    portError = null
                },
                onSavePort = {
                    val port = portInput.toIntOrNull()
                    if (port == null || port !in 1024..65535) {
                        portError = s.settingsPortInvalid
                    } else {
                        portError = null
                        settingsViewModel.updateProxyPort(port)
                    }
                },
                outboundProxyTestResult = outboundProxyTestResult,
                isTestingOutboundProxy = isTestingOutboundProxy,
                onInspectOutboundProxy = settingsViewModel::inspectOutboundProxy,
                onSaveOutboundProxy = settingsViewModel::saveOutboundProxy,
                onTestOutboundProxy = settingsViewModel::testOutboundProxy,
                onClearOutboundProxyTestResult = settingsViewModel::clearOutboundProxyTestResult,
                onOpenDirectory = {
                    openConfigDirectory(File(settingsViewModel.configDirectoryPath), scope) { openDirectoryError = it }
                },
                onUpdateCustomPricing = { settingsViewModel.updateCustomPricingPath(it) },
                onUpdateCollectNonChatLogs = { settingsViewModel.updateCollectNonChatLogs(it) },
                onUpdateActivityPersistenceEnabled = settingsViewModel::updateActivityPersistenceEnabled,
                onUpdateActivityRetentionDays = settingsViewModel::updateActivityRetentionDays,
                onClearActivityHistoryDatabase = settingsViewModel::clearActivityHistoryDatabase,
                onConfigureHostPath = onConfigureHostPath,
                onOpenOnboarding = onOpenOnboarding,
                s = s
            )
        }
    }
}

@Composable
private fun SettingsContent(
    selectedSection: SettingsSection,
    config: AppConfig,
    loadError: String?,
    portInput: String,
    portError: String?,
    openDirectoryError: String?,
    databaseFileSizeFormatted: String = "0 B",
    onUpdateLanguage: (com.yuzhiqiang.antigravity.i18n.AppLanguage) -> Unit,
    onUpdateThemeMode: (String) -> Unit,
    onUpdateThemePalette: (String) -> Unit,
    onUpdateAutoCheckUpdate: (Boolean) -> Unit,
    onUpdateDefaultSwitchTarget: (String) -> Unit,
    onUpdateAiTitleModel: (String) -> Unit = {},
    onUpdateDeveloperMode: (Boolean) -> Unit,
    onToggleDeveloperMode: () -> Unit,
    updateState: com.yuzhiqiang.antigravity.domain.model.update.UpdateState,
    onCheckUpdate: () -> Unit,
    onOpenUpdateDialog: () -> Unit,
    onPortInputChange: (String) -> Unit,
    onSavePort: () -> Unit,
    outboundProxyTestResult: OutboundProxyTestResult?,
    isTestingOutboundProxy: Boolean,
    onInspectOutboundProxy: (OutboundProxyConfig) -> OutboundProxyInspection,
    onSaveOutboundProxy: (OutboundProxyConfig) -> Unit,
    onTestOutboundProxy: (OutboundProxyConfig) -> Unit,
    onClearOutboundProxyTestResult: () -> Unit,
    onOpenDirectory: () -> Unit,
    onUpdateCustomPricing: (String?) -> Unit,
    onUpdateCollectNonChatLogs: (Boolean) -> Unit = {},
    onUpdateActivityPersistenceEnabled: (Boolean) -> Unit = {},
    onUpdateActivityRetentionDays: (Int) -> Unit = {},
    onClearActivityHistoryDatabase: () -> Unit = {},
    onConfigureHostPath: ((String, String) -> Unit)? = null,
    onOpenOnboarding: () -> Unit = {},
    s: Strings,
    modifier: Modifier = Modifier
) {
    Column(modifier = modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.md)) {
        when (selectedSection) {
            SettingsSection.GENERAL -> GeneralSettingsSection(
                config = config,
                onUpdateLanguage = onUpdateLanguage,
                onUpdateThemeMode = onUpdateThemeMode,
                onUpdateThemePalette = onUpdateThemePalette,
                onUpdateAutoCheckUpdate = onUpdateAutoCheckUpdate,
                onUpdateDefaultSwitchTarget = onUpdateDefaultSwitchTarget,
                onUpdateAiTitleModel = onUpdateAiTitleModel,
                onConfigureHostPath = onConfigureHostPath,
                s = s
            )

            SettingsSection.NETWORK -> NetworkSettingsSection(
                portInput = portInput,
                portError = portError,
                outboundProxy = config.outboundProxy,
                isTestingOutboundProxy = isTestingOutboundProxy,
                outboundProxyTestResult = outboundProxyTestResult,
                onPortInputChange = onPortInputChange,
                onSavePort = onSavePort,
                onInspectOutboundProxy = onInspectOutboundProxy,
                onSaveOutboundProxy = onSaveOutboundProxy,
                onTestOutboundProxy = onTestOutboundProxy,
                onClearOutboundProxyTestResult = onClearOutboundProxyTestResult,
                s = s
            )

            SettingsSection.DATA -> DataSettingsSection(
                loadError = loadError,
                openDirectoryError = openDirectoryError,
                customPricingPath = config.customPricingPath,
                collectNonChatLogs = config.collectNonChatLogs,
                activityPersistenceEnabled = config.activityPersistenceEnabled,
                activityRetentionDays = config.activityRetentionDays,
                databaseFileSizeFormatted = databaseFileSizeFormatted,
                onUpdateCustomPricing = onUpdateCustomPricing,
                onUpdateCollectNonChatLogs = onUpdateCollectNonChatLogs,
                onUpdateActivityPersistenceEnabled = onUpdateActivityPersistenceEnabled,
                onUpdateActivityRetentionDays = onUpdateActivityRetentionDays,
                onClearActivityHistoryDatabase = onClearActivityHistoryDatabase,
                onOpenDirectory = onOpenDirectory,
                s = s
            )



            SettingsSection.ABOUT -> AboutSettingsSection(
                updateState = updateState,
                isDeveloperMode = config.developerMode,
                onCheckUpdate = onCheckUpdate,
                onOpenUpdateDialog = onOpenUpdateDialog,
                onSetDeveloperMode = onUpdateDeveloperMode,
                onOpenConfigDirectory = onOpenDirectory,
                onOpenOnboarding = onOpenOnboarding,
                s = s
            )
        }
    }
}

private fun openConfigDirectory(parentDir: File?, scope: CoroutineScope, onResult: (String?) -> Unit) {
    val s = com.yuzhiqiang.antigravity.i18n.currentStrings()
    scope.launch(Dispatchers.IO) {
        val err = try {
            val dir = parentDir ?: File(System.getProperty("user.home"))
            if (!dir.exists()) dir.mkdirs()
            val opened = DesktopPlatformService.openDirectory(dir)
            if (opened) null else s.settingsUnsupportedPlatform
        } catch (e: Exception) {
            s.settingsOpenDirFailed(e.message ?: s.commonUnknown)
        }
        withContext(Dispatchers.Main) {
            onResult(err)
        }
    }
}
