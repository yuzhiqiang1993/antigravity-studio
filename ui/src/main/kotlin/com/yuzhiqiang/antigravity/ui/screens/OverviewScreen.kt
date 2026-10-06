package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.BuildInfo
import com.yuzhiqiang.antigravity.ui.animation.StudioDialogHost
import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Extension
import androidx.compose.material.icons.outlined.HealthAndSafety
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.Pause
import androidx.compose.material.icons.outlined.PlayArrow
import androidx.compose.material.icons.outlined.PlayCircle
import androidx.compose.material.icons.outlined.PowerSettingsNew
import androidx.compose.material.icons.outlined.RestartAlt
import androidx.compose.material.icons.outlined.StopCircle
import androidx.compose.material.icons.outlined.Sync
import androidx.compose.material.icons.outlined.WarningAmber
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.produceState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import com.yuzhiqiang.antigravity.ui.animation.rememberStudioShimmerBrush
import com.yuzhiqiang.antigravity.ui.screens.overview.HostCardSkeleton
import com.yuzhiqiang.antigravity.ui.components.PageHeader
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.components.BadgeTone
import com.yuzhiqiang.antigravity.ui.components.tour.LocalSpotlightTourManager
import com.yuzhiqiang.antigravity.ui.components.tour.TourStep
import com.yuzhiqiang.antigravity.ui.components.tour.tourAnchor
import com.yuzhiqiang.antigravity.ui.presentation.HostViewModel
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus
import com.yuzhiqiang.antigravity.ui.dialogs.HostDiscoveryDialog
import com.yuzhiqiang.antigravity.ui.dialogs.HostDiscoveryItemState
import com.yuzhiqiang.antigravity.ui.screens.overview.AddHostDiscoveryCard
import com.yuzhiqiang.antigravity.ui.components.StudioTonalButton
import com.yuzhiqiang.antigravity.ui.presentation.RouteTopologyViewModel
import com.yuzhiqiang.antigravity.ui.screens.overview.OverviewTopologySection
import com.yuzhiqiang.antigravity.ui.screens.overview.HostCardData
import com.yuzhiqiang.antigravity.ui.screens.overview.HostCardItem
import com.yuzhiqiang.antigravity.ui.screens.overview.HostOnboardingPanel
import com.yuzhiqiang.antigravity.ui.theme.AppStatusColors
import com.yuzhiqiang.antigravity.ui.components.StudioButton
import androidx.compose.ui.draw.clip
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark
import com.yuzhiqiang.antigravity.ui.theme.textColors
import kotlin.time.Duration.Companion.milliseconds

@Composable
fun OverviewScreen(
    onOpenDiagnostics: () -> Unit = {},
    hostViewModel: HostViewModel = org.koin.compose.viewmodel.koinViewModel(),
    routeTopologyViewModel: RouteTopologyViewModel = org.koin.compose.viewmodel.koinViewModel(),
    modifier: Modifier = Modifier
) {
    val platform = LocalDesktopPlatform.current
    val s = strings()
    val tourManager = LocalSpotlightTourManager.current
    val actualPort by hostViewModel.actualProxyPort.collectAsState()
    val isInitialDetecting by hostViewModel.isInitialHostDetecting.collectAsState()
    val isIdeActive by hostViewModel.isIdeHostActive.collectAsState()
    val isIdeRunning by hostViewModel.isIdeRunning.collectAsState()
    val isIdeInstalled by hostViewModel.isIdeInstalled.collectAsState()
    val isCliActive by hostViewModel.isCliHostActive.collectAsState()
    val isCliInstalled by hostViewModel.isCliInstalled.collectAsState()
    val isAppActive by hostViewModel.isAppHostActive.collectAsState()
    val isAppRunning by hostViewModel.isAppRunning.collectAsState()
    val isAppInstalled by hostViewModel.isAppInstalled.collectAsState()
    val isExtensionActive by hostViewModel.isExtensionHostActive.collectAsState()
    val isExtensionRunning by hostViewModel.isExtensionRunning.collectAsState()
    val isExtensionInstalled by hostViewModel.isExtensionInstalled.collectAsState()
    val ideDetailedStatus by hostViewModel.ideDetailedStatus.collectAsState()
    val appDetailedStatus by hostViewModel.appDetailedStatus.collectAsState()
    val cliDetailedStatus by hostViewModel.cliDetailedStatus.collectAsState()
    val extensionDetailedStatus by hostViewModel.extensionDetailedStatus.collectAsState()
    val config by hostViewModel.config.collectAsState()
    val hostVersions by hostViewModel.hostVersionUpdates.collectAsState()
    val operatingHostKeys by hostViewModel.operatingHostKeys.collectAsState()
    val refreshingHostKeys by hostViewModel.refreshingHostKeys.collectAsState()
    val proxyMetrics by hostViewModel.proxySummaryMetrics.collectAsState()
    val isProxyRunning by hostViewModel.isProxyRunning.collectAsState()
    val scrollState = rememberScrollState()
    val address = "127.0.0.1:$actualPort"
    var showDiscoveryDialog by remember { mutableStateOf(false) }

    val isDark = MaterialTheme.isDark
    val topologyState by routeTopologyViewModel.topologyState.collectAsState()
    val isPrivacy by routeTopologyViewModel.isPrivacyMode.collectAsState()

    LaunchedEffect(isIdeActive, isAppActive, isCliActive, isExtensionActive) {
        routeTopologyViewModel.updateHostProxyActiveStates(
            mapOf(
                com.yuzhiqiang.antigravity.domain.model.host.HostType.IDE to isIdeActive,
                com.yuzhiqiang.antigravity.domain.model.host.HostType.APP to isAppActive,
                com.yuzhiqiang.antigravity.domain.model.host.HostType.CLI to isCliActive,
                com.yuzhiqiang.antigravity.domain.model.host.HostType.EXTENSION to isExtensionActive
            )
        )
    }

    Column(
        modifier = modifier
            .fillMaxSize()
            .padding(horizontal = AppTokens.Spacing.pageHorizontal, vertical = AppTokens.Spacing.pageVertical),
        verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.pageSection)
    ) {
        // 顶部紧凑单行 Header: 页面标题及全局操作控制栏 (固定在顶部，不参与上下滚动)
        PageHeader(
            title = s.navOverview,
            badgeContent = {
                // 网关状态核心胶囊 (Status Capsule)
                Surface(
                    shape = RoundedCornerShape(AppTokens.Radius.pill),
                    color = if (isProxyRunning) {
                        AppStatusColors.success.copy(alpha = 0.12f)
                    } else {
                        MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.5f)
                    },
                    border = BorderStroke(
                        width = 1.dp,
                        color = if (isProxyRunning) {
                            AppStatusColors.success.copy(alpha = 0.35f)
                        } else {
                            MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f)
                        }
                    )
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Box(
                            modifier = Modifier
                                .size(6.dp)
                                .clip(CircleShape)
                                .background(
                                    if (isProxyRunning) AppStatusColors.success else MaterialTheme.colorScheme.outline
                                )
                        )
                        Text(
                            text = if (isProxyRunning) "127.0.0.1:$actualPort 运行中" else "代理已暂停",
                            fontSize = 11.sp,
                            fontWeight = FontWeight.Medium,
                            color = if (isProxyRunning) AppStatusColors.success else MaterialTheme.colorScheme.onSurfaceVariant
                        )
                        if (isProxyRunning && proxyMetrics.totalRequests > 0) {
                            Text(
                                text = "· 今日 ${proxyMetrics.totalRequests} 次 (${proxyMetrics.successRateText})",
                                fontSize = 11.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f)
                            )
                        }
                    }
                }
            },
            action = {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    if (isProxyRunning) {
                        StudioTonalButton(
                            text = s.overviewStopProxy,
                            onClick = { hostViewModel.stopProxy() },
                            icon = Icons.Outlined.Pause
                        )
                        StudioTonalButton(
                            text = s.hostRestart,
                            onClick = { hostViewModel.restartProxy() },
                            icon = Icons.Outlined.RestartAlt
                        )
                    } else {
                        StudioButton(
                            text = s.overviewStartProxy,
                            onClick = { hostViewModel.startProxy() },
                            icon = Icons.Outlined.PlayArrow
                        )
                    }

                    // 健康诊断按钮 (统一采用 App 标准次级色调按钮规范，默认 32.dp 高度)
                    StudioTonalButton(
                        text = s.overviewDiagnostics,
                        onClick = onOpenDiagnostics,
                        icon = Icons.Outlined.HealthAndSafety
                    )
                }
            }
        )

        // 主体内容滚动容器
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f)
                .verticalScroll(scrollState),
            verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.pageSection)
        ) {
            // 全局端口漂移自愈横幅 (Global Port Drift Banner)
            val needsUpdateHosts = listOfNotNull(
                if (appDetailedStatus.needsUpdate) s.hostAppTitle else null,
                if (extensionDetailedStatus.needsUpdate) s.hostExtensionTitle else null,
                if (cliDetailedStatus.needsUpdate) s.hostCliTitle else null,
                if (ideDetailedStatus.needsUpdate) s.hostIdeTitle else null
            )
            if (needsUpdateHosts.isNotEmpty()) {
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(10.dp),
                    color = AppStatusColors.warning.copy(alpha = 0.12f),
                    border = BorderStroke(1.dp, AppStatusColors.warning.copy(alpha = 0.45f))
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.WarningAmber,
                            contentDescription = null,
                            tint = AppStatusColors.warning,
                            modifier = Modifier.size(20.dp)
                        )
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = "网关当前端口为 $actualPort，检测到 ${needsUpdateHosts.size} 个已接管宿主配置需要更新（${needsUpdateHosts.joinToString("、")}）",
                                fontSize = 13.sp,
                                fontWeight = FontWeight.Medium,
                                color = MaterialTheme.colorScheme.onSurface
                            )
                            Text(
                                text = "系统端口漂移可能导致 IDE 代码补全脱节，点击右侧按钮可一键同步所有端点配置。",
                                fontSize = 11.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                        StudioButton(
                            text = "一键同步所有宿主配置",
                            onClick = { hostViewModel.syncAllHostsPendingUpdate() },
                            icon = Icons.Outlined.Sync,
                            modifier = Modifier.height(32.dp)
                        )
                    }
                }
            }

            // 顶部核心调度拓扑驾驶舱大盘
            OverviewTopologySection(
                state = topologyState,
                onCopyAddress = {
                    if (platform.copyToClipboard("http://$address")) {
                        UiEventBus.showNotice(s.overviewCopiedProxyAddress)
                    }
                },
                isPrivacy = isPrivacy,
                modifier = Modifier
                    .fillMaxWidth()
                    .tourAnchor(TourStep.OVERVIEW_PROXY, tourManager)
            )

        // 宿主环境卡片（每个客户端独立局部 remember，单客户端刷新不再触发其余客户端重组）
        val appCardData = remember(
            isAppActive, isAppRunning, isAppInstalled, appDetailedStatus,
            "app" in operatingHostKeys, "app" in refreshingHostKeys,
            config.customHostPaths["app"], actualPort, hostVersions["app"], s
        ) {
            val appVer = hostVersions["app"]
            HostCardData(
                title = s.hostAppTitle,
                subtitle = s.hostAppSubtitle,
                hostType = com.yuzhiqiang.antigravity.domain.model.host.HostType.APP,
                statusLabel = when {
                    appDetailedStatus.needsUpdate -> s.hostStatusNeedsUpdate
                    isAppRunning -> s.hostStatusRunning
                    isAppInstalled -> s.hostStatusInstalled
                    else -> s.hostStatusNotInstalled
                },
                statusTone = when {
                    appDetailedStatus.needsUpdate -> BadgeTone.WARNING
                    isAppRunning -> BadgeTone.SUCCESS
                    isAppInstalled -> BadgeTone.INFO
                    else -> BadgeTone.NEUTRAL
                },
                desc = when {
                    isAppRunning -> s.hostAppRunning
                    isAppInstalled -> s.hostAppReady
                    else -> s.hostAppNotDetected
                },
                isProxyActive = isAppActive,
                isInstalled = isAppInstalled,
                needsUpdate = appDetailedStatus.needsUpdate,
                version = appDetailedStatus.version,
                latestVersion = appVer?.latestVersion,
                hasVersionUpdate = appVer?.hasUpdate == true,
                versionUpdateUrl = appVer?.releaseUrl,
                officialUrl = com.yuzhiqiang.antigravity.domain.model.host.HostType.APP.officialUrl,
                configuredEndpoint = appDetailedStatus.configuredEndpoint,
                targetEndpoint = appDetailedStatus.targetEndpoint,
                integrationDetail = when {
                    appDetailedStatus.needsUpdate -> s.hostAppPendingUpdate(actualPort)
                    isAppRunning && isAppActive -> s.hostAppActiveRunningDesc
                    isAppActive -> s.hostAppActiveDesc
                    else -> s.hostAppOfficialDirectDesc
                },
                onToggle = { hostViewModel.toggleAppHost() },
                actionLabel = if (isAppRunning) s.hostRestart else if (isAppInstalled) s.hostLaunch else null,
                onAction = if (isAppInstalled) ({ hostViewModel.requestRestartOrLaunchApp(isAppRunning) }) else null,
                onKill = if (isAppRunning) ({ hostViewModel.requestKillApp() }) else null,
                killLabel = s.hostKill,
                onRefresh = { hostViewModel.refreshHost("app", forceVersionCheck = true) },
                onConfigurePath = { hostViewModel.openHostPathDialog("app", s.hostAppTitle) },
                customPath = config.customHostPaths["app"],
                isLoading = "app" in operatingHostKeys,
                isRefreshing = "app" in refreshingHostKeys
            )
        }

        val extensionCardData = remember(
            isExtensionActive, isExtensionRunning, isExtensionInstalled, extensionDetailedStatus,
            "extension" in operatingHostKeys, "extension" in refreshingHostKeys,
            config.customHostPaths["extension"], actualPort, hostVersions["extension"], s
        ) {
            val extVer = hostVersions["extension"]
            HostCardData(
                title = s.hostExtensionTitle,
                subtitle = s.hostExtensionSubtitle,
                hostType = com.yuzhiqiang.antigravity.domain.model.host.HostType.EXTENSION,
                statusLabel = when {
                    extensionDetailedStatus.needsUpdate -> s.hostStatusNeedsUpdate
                    isExtensionRunning -> s.hostStatusRunning
                    isExtensionInstalled -> s.hostStatusInstalled
                    else -> s.hostStatusNotInstalled
                },
                statusTone = when {
                    extensionDetailedStatus.needsUpdate -> BadgeTone.WARNING
                    isExtensionRunning -> BadgeTone.SUCCESS
                    isExtensionInstalled -> BadgeTone.INFO
                    else -> BadgeTone.NEUTRAL
                },
                desc = when {
                    isExtensionRunning -> s.hostExtensionRunning
                    isExtensionInstalled -> s.hostExtensionReady
                    else -> s.hostExtensionNotDetected
                },
                isProxyActive = isExtensionActive,
                isInstalled = isExtensionInstalled,
                needsUpdate = extensionDetailedStatus.needsUpdate,
                version = extensionDetailedStatus.version,
                latestVersion = extVer?.latestVersion,
                hasVersionUpdate = extVer?.hasUpdate == true,
                versionUpdateUrl = extVer?.releaseUrl,
                officialUrl = com.yuzhiqiang.antigravity.domain.model.host.HostType.EXTENSION.officialUrl,
                configuredEndpoint = extensionDetailedStatus.configuredEndpoint,
                targetEndpoint = extensionDetailedStatus.targetEndpoint,
                integrationDetail = when {
                    extensionDetailedStatus.needsUpdate -> s.hostExtensionPendingUpdate(actualPort)
                    isExtensionRunning && isExtensionActive -> s.hostExtensionActiveRunningDesc
                    isExtensionActive -> s.hostExtensionActiveDesc
                    else -> s.hostExtensionOfficialDirectDesc
                },
                onToggle = { hostViewModel.toggleExtensionHost() },
                actionLabel = if (isExtensionRunning) s.hostRestart else if (isExtensionInstalled) s.hostLaunch else null,
                onAction = if (isExtensionInstalled) ({ hostViewModel.requestRestartOrLaunchExtension(isExtensionRunning) }) else null,
                onKill = if (isExtensionRunning) ({ hostViewModel.requestKillExtension() }) else null,
                killLabel = s.hostKill,
                onRefresh = { hostViewModel.refreshHost("extension", forceVersionCheck = true) },
                onConfigurePath = { hostViewModel.openHostPathDialog("extension", s.hostExtensionTitle) },
                customPath = config.customHostPaths["extension"],
                isLoading = "extension" in operatingHostKeys,
                isRefreshing = "extension" in refreshingHostKeys
            )
        }

        val cliCardData = remember(
            isCliActive, isCliInstalled, cliDetailedStatus,
            "cli" in operatingHostKeys, "cli" in refreshingHostKeys,
            config.customHostPaths["cli"], actualPort, hostVersions["cli"], s
        ) {
            val cliVer = hostVersions["cli"]
            HostCardData(
                title = s.hostCliTitle,
                subtitle = s.hostCliSubtitle,
                hostType = com.yuzhiqiang.antigravity.domain.model.host.HostType.CLI,
                statusLabel = when {
                    cliDetailedStatus.needsUpdate -> s.hostStatusNeedsUpdate
                    isCliInstalled -> s.hostStatusInstalled
                    else -> s.hostStatusNotInstalled
                },
                statusTone = when {
                    cliDetailedStatus.needsUpdate -> BadgeTone.WARNING
                    isCliInstalled -> BadgeTone.INFO
                    else -> BadgeTone.NEUTRAL
                },
                desc = when {
                    isCliInstalled -> s.hostCliInstalledDesc
                    else -> s.hostCliNotDetected
                },
                isProxyActive = isCliActive,
                isInstalled = isCliInstalled,
                needsUpdate = cliDetailedStatus.needsUpdate,
                version = cliDetailedStatus.version,
                latestVersion = cliVer?.latestVersion,
                hasVersionUpdate = cliVer?.hasUpdate == true,
                versionUpdateUrl = cliVer?.releaseUrl,
                officialUrl = com.yuzhiqiang.antigravity.domain.model.host.HostType.CLI.officialUrl,
                configuredEndpoint = cliDetailedStatus.configuredEndpoint,
                targetEndpoint = cliDetailedStatus.targetEndpoint,
                integrationDetail = when {
                    cliDetailedStatus.needsUpdate -> s.hostCliPendingUpdate(actualPort)
                    isCliActive -> s.hostCliActiveDesc
                    else -> s.hostCliOfficialDirectDesc
                },
                onToggle = { hostViewModel.toggleCliHost() },
                actionLabel = s.hostCopyCliLaunchCommand,
                onAction = { hostViewModel.copyCliLaunchCommand() },
                onRefresh = { hostViewModel.refreshHost("cli", forceVersionCheck = true) },
                onConfigurePath = { hostViewModel.openHostPathDialog("cli", s.hostCliTitle) },
                customPath = config.customHostPaths["cli"],
                isLoading = "cli" in operatingHostKeys,
                isRefreshing = "cli" in refreshingHostKeys
            )
        }

        val ideCardData = remember(
            isIdeActive, isIdeRunning, isIdeInstalled, ideDetailedStatus,
            "ide" in operatingHostKeys, "ide" in refreshingHostKeys,
            config.customHostPaths["ide"], actualPort, hostVersions["ide"], s
        ) {
            val ideVer = hostVersions["ide"]
            HostCardData(
                title = s.hostIdeTitle,
                subtitle = s.hostIdeSubtitle,
                hostType = com.yuzhiqiang.antigravity.domain.model.host.HostType.IDE,
                statusLabel = when {
                    ideDetailedStatus.needsUpdate -> s.hostStatusNeedsUpdate
                    isIdeRunning -> s.hostStatusRunning
                    isIdeInstalled -> s.hostStatusInstalled
                    else -> s.hostStatusNotInstalled
                },
                statusTone = when {
                    ideDetailedStatus.needsUpdate -> BadgeTone.WARNING
                    isIdeRunning -> BadgeTone.SUCCESS
                    isIdeInstalled -> BadgeTone.INFO
                    else -> BadgeTone.NEUTRAL
                },
                desc = when {
                    isIdeRunning -> s.hostIdeRunning
                    isIdeInstalled -> s.hostIdeReady
                    else -> s.hostIdeNotDetected
                },
                isProxyActive = isIdeActive,
                isInstalled = isIdeInstalled,
                needsUpdate = ideDetailedStatus.needsUpdate,
                version = ideDetailedStatus.version,
                latestVersion = ideVer?.latestVersion,
                hasVersionUpdate = ideVer?.hasUpdate == true,
                versionUpdateUrl = ideVer?.releaseUrl,
                officialUrl = com.yuzhiqiang.antigravity.domain.model.host.HostType.IDE.officialUrl,
                configuredEndpoint = ideDetailedStatus.configuredEndpoint,
                targetEndpoint = ideDetailedStatus.targetEndpoint,
                integrationDetail = when {
                    ideDetailedStatus.needsUpdate -> s.hostIdePendingUpdate(actualPort)
                    isIdeRunning && isIdeActive -> s.hostIdeActiveRunningDesc
                    isIdeActive -> s.hostIdeActiveDesc
                    else -> s.hostOfficialDirectDesc
                },
                onToggle = { hostViewModel.toggleIdeHost() },
                actionLabel = if (isIdeRunning) s.hostRestart else if (isIdeInstalled) s.hostLaunch else null,
                onAction = if (isIdeInstalled) ({ hostViewModel.requestRestartOrLaunchIde(isIdeRunning) }) else null,
                onKill = if (isIdeRunning) ({ hostViewModel.requestKillIde() }) else null,
                killLabel = s.hostKill,
                onRefresh = { hostViewModel.refreshHost("ide", forceVersionCheck = true) },
                onConfigurePath = { hostViewModel.openHostPathDialog("ide", s.hostIdeTitle) },
                customPath = config.customHostPaths["ide"],
                isLoading = "ide" in operatingHostKeys,
                isRefreshing = "ide" in refreshingHostKeys
            )
        }

        // 区分已安装宿主（保持稳定固定顺序，避免操作或状态变化时卡片跳动）
        val installedHosts = remember(appCardData, extensionCardData, cliCardData, ideCardData) {
            listOf(appCardData, extensionCardData, cliCardData, ideCardData).filter { it.isInstalled }
        }

        // 已安装宿主标题序列（仅当安装集合变动时才触发串行入场动效，后台客户端心跳刷新不会误触发动效）
        val installedHostTitles = remember(installedHosts) {
            installedHosts.map { it.title }
        }

        // 目前支持 4 个客户端。若已安装 1~3 个，使用占位卡片表达支持更多客户端（与单客户端体验一致），而非另起折叠行
        val hostGridEntries = remember(installedHosts) {
            val list = mutableListOf<HostGridEntry>()
            installedHosts.forEach { list.add(HostGridEntry.Installed(it)) }
            if (installedHosts.isNotEmpty() && installedHosts.size < 4) {
                list.add(HostGridEntry.DiscoveryPlaceholder)
            }
            list
        }

        // 宿主环境卡片自适应容器
        val shimmerBrush = rememberStudioShimmerBrush()

        // 串行执行动画控制器：集中调度卡片按序入场，彻底消除并发时差与抖动闪烁
        val revealedCardKeys = remember { mutableStateListOf<String>() }

        LaunchedEffect(installedHostTitles) {
            if (installedHostTitles.isEmpty()) {
                revealedCardKeys.clear()
                return@LaunchedEffect
            }
            // 严格串行执行：前一张卡片开始浮现后，等待 110ms 再点亮下一张，形成节奏鲜明、绝不冲突的阶梯波浪
            installedHostTitles.forEach { key ->
                if (key !in revealedCardKeys) {
                    revealedCardKeys.add(key)
                    kotlinx.coroutines.delay(110.milliseconds)
                }
            }
        }

        BoxWithConstraints(
            modifier = Modifier
                .fillMaxWidth()
                .tourAnchor(TourStep.OVERVIEW_HOSTS, tourManager)
        ) {
            val columns = when {
                maxWidth >= 1360.dp -> 3 // 仅在窗口宽度足够宽时（大宽屏/大窗口），一行最多显示 3 个
                maxWidth >= 640.dp -> 2  // 标准桌面窗口与一般状态：保持舒适宽敞的 2 列
                else -> 1                // 极端窄窗口：单列自适应
            }

            val currentGridState = when {
                installedHosts.isEmpty() && isInitialDetecting -> HostGridState.INITIAL_DETECTING
                installedHosts.isEmpty() -> HostGridState.ONBOARDING
                else -> HostGridState.HOSTS_GRID
            }

            AnimatedContent(
                targetState = currentGridState,
                transitionSpec = {
                    fadeIn(animationSpec = tween(AppTokens.Motion.navigationEnter, easing = AppTokens.Motion.fastOutSlowIn))
                        .togetherWith(fadeOut(animationSpec = tween(AppTokens.Motion.stepTransitionExit)))
                },
                label = "HostCardsGridAnimation"
            ) { gridState ->
                when (gridState) {
                    HostGridState.INITIAL_DETECTING -> {
                        Column(
                            modifier = Modifier.fillMaxWidth(),
                            verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.card)
                        ) {
                            val skeletonCount = 4
                            (0 until skeletonCount).chunked(columns).forEach { rowIndices ->
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .height(IntrinsicSize.Max),
                                    horizontalArrangement = Arrangement.spacedBy(AppTokens.Spacing.card)
                                ) {
                                    rowIndices.forEach { _ ->
                                        HostCardSkeleton(
                                            brush = shimmerBrush,
                                            modifier = Modifier
                                                .weight(1f)
                                                .fillMaxHeight()
                                        )
                                    }
                                    val remainingSpacers = columns - rowIndices.size
                                    repeat(remainingSpacers) {
                                        Spacer(modifier = Modifier.weight(1f))
                                    }
                                }
                            }
                        }
                    }

                    HostGridState.ONBOARDING -> {
                        HostOnboardingPanel(
                            onDownloadOfficial = {
                                platform.openBrowser(
                                    "https://antigravity.google"
                                )
                            },
                            onExploreAll = { showDiscoveryDialog = true },
                            onConfigurePath = { hostViewModel.openHostPathDialog("extension", s.hostExtensionTitle) },
                            onCopyCliCommand = { hostViewModel.copyCliLaunchCommand() }
                        )
                    }

                    HostGridState.HOSTS_GRID -> {
                        Column(
                            modifier = Modifier.fillMaxWidth(),
                            verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.card)
                        ) {
                            hostGridEntries.chunked(columns).forEach { rowEntries ->
                                val rowModifier = if (columns == 1) {
                                    Modifier.fillMaxWidth()
                                } else {
                                    Modifier
                                        .fillMaxWidth()
                                        .height(IntrinsicSize.Max)
                                }
                                val itemModifier = if (columns == 1) {
                                    Modifier.fillMaxWidth()
                                } else {
                                    Modifier
                                        .weight(1f)
                                        .fillMaxHeight()
                                }

                                Row(
                                    modifier = rowModifier,
                                    horizontalArrangement = Arrangement.spacedBy(AppTokens.Spacing.card)
                                ) {
                                    rowEntries.forEach { entry ->
                                        when (entry) {
                                            is HostGridEntry.Installed -> {
                                                key(entry.data.title) {
                                                    HostCardItem(
                                                        data = entry.data,
                                                        modifier = itemModifier,
                                                        isVisible = entry.data.title in revealedCardKeys
                                                    )
                                                }
                                            }
                                            HostGridEntry.DiscoveryPlaceholder -> {
                                                key("host_discovery_placeholder") {
                                                    AddHostDiscoveryCard(
                                                        onClick = { showDiscoveryDialog = true },
                                                        modifier = itemModifier
                                                    )
                                                }
                                            }
                                        }
                                    }
                                    val remainingSpacers = columns - rowEntries.size
                                    repeat(remainingSpacers) {
                                        Spacer(modifier = Modifier.weight(1f))
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }

        listOfNotNull(
            appDetailedStatus.externalEndpoint,
            cliDetailedStatus.externalEndpoint,
            extensionDetailedStatus.externalEndpoint
        ).distinct().forEach { endpoint ->
            ExternalEnvironmentNoticeBanner(
                endpoint = endpoint,
                onMigrate = { hostViewModel.migrateSharedHostEnvironment() }
            )
        }

        // 底部生态联动卡片：仅在用户安装了 IDE 且未安装 Cockpit 插件时显示，避免打扰用户
        if (isIdeInstalled) {
            EcosystemCockpitBanner()
        }
    }

        // 宿主生态全景对话框
        StudioDialogHost(visible = showDiscoveryDialog) {
            HostDiscoveryDialog(
                items = listOf(
                    HostDiscoveryItemState(
                        key = "app",
                        title = s.hostAppTitle,
                        subtitle = s.hostAppSubtitle,
                        isInstalled = isAppInstalled,
                        downloadUrl = "https://antigravity.google/product/antigravity-2",
                        onConfigurePath = { hostViewModel.openHostPathDialog("app", s.hostAppTitle) }
                    ),
                    HostDiscoveryItemState(
                        key = "extension",
                        title = s.hostExtensionTitle,
                        subtitle = s.hostExtensionSubtitle,
                        isInstalled = isExtensionInstalled,
                        downloadUrl = "http://antigravity.google/docs/ide/extensions",
                        onConfigurePath = { hostViewModel.openHostPathDialog("extension", s.hostExtensionTitle) }
                    ),
                    HostDiscoveryItemState(
                        key = "cli",
                        title = s.hostCliTitle,
                        subtitle = s.hostCliSubtitle,
                        isInstalled = isCliInstalled,
                        downloadUrl = "https://antigravity.google/product/antigravity-cli",
                        onCopyCommand = { hostViewModel.copyCliLaunchCommand() },
                        onConfigurePath = { hostViewModel.openHostPathDialog("cli", s.hostCliTitle) }
                    ),
                    HostDiscoveryItemState(
                        key = "ide",
                        title = s.hostIdeTitle,
                        subtitle = s.hostIdeSubtitle,
                        isInstalled = isIdeInstalled,
                        downloadUrl = "https://antigravity.google/product/antigravity-ide",
                        onConfigurePath = { hostViewModel.openHostPathDialog("ide", s.hostIdeTitle) }
                    )
                ),
                onDismiss = { showDiscoveryDialog = false }
            )
        }
    }
}

@Composable
private fun EcosystemCockpitBanner(
    modifier: Modifier = Modifier,
    hostViewModel: HostViewModel = org.koin.compose.viewmodel.koinViewModel()
) {
    val platform = LocalDesktopPlatform.current
    val s = strings()
    val isDark = MaterialTheme.isDark
    val isIdeInstalled by hostViewModel.isIdeInstalled.collectAsState()
    val isInstalled by produceState<Boolean?>(null, hostViewModel.service) {
        value = hostViewModel.service.isCockpitPluginInstalled()
    }
    var isDismissed by remember { mutableStateOf(false) }
    // 只有检测到用户安装了 IDE 并且没安装插件时，才显示此横幅，否则不打扰用户
    if (!isIdeInstalled || isInstalled != false || isDismissed) return

    val brandColor = MaterialTheme.colorScheme.primary
    val cardBg = if (isDark) {
        MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.35f)
    } else {
        MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.55f)
    }
    val borderColor = if (isDark) {
        brandColor.copy(alpha = 0.35f)
    } else {
        brandColor.copy(alpha = 0.25f)
    }

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .border(
                width = 1.dp,
                color = borderColor,
                shape = RoundedCornerShape(14.dp)
            ),
        shape = RoundedCornerShape(14.dp),
        color = cardBg
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 18.dp, vertical = 14.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Row(
                modifier = Modifier.weight(1f),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(14.dp)
            ) {
                // 左侧 Logo 容器
                Surface(
                    shape = RoundedCornerShape(10.dp),
                    color = brandColor.copy(alpha = if (isDark) 0.25f else 0.15f),
                    border = BorderStroke(1.dp, brandColor.copy(alpha = 0.4f)),
                    modifier = Modifier.size(42.dp)
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Icon(
                            imageVector = Icons.Outlined.Extension,
                            contentDescription = null,
                            tint = brandColor,
                            modifier = Modifier.size(22.dp)
                        )
                    }
                }

                // 中间标题与特性亮点
                Column(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.xs)
                ) {
                    Text(
                        text = s.ecosystemCockpitTitle,
                        style = MaterialTheme.typography.titleSmall.copy(
                            fontWeight = FontWeight.SemiBold,
                            fontSize = StudioDesignTokens.TextSize.cardTitle
                        ),
                        color = MaterialTheme.textColors.primary
                    )
                    Text(
                        text = s.ecosystemCockpitSubtitle,
                        style = MaterialTheme.typography.bodySmall.copy(
                            fontSize = StudioDesignTokens.TextSize.bodySmall
                        ),
                        color = MaterialTheme.textColors.secondary,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis
                    )

                    Row(
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        modifier = Modifier.padding(top = 2.dp)
                    ) {
                        listOf(
                            s.ecosystemCockpitFeature1,
                            s.ecosystemCockpitFeature2,
                            s.ecosystemCockpitFeature3
                        ).forEach { feature ->
                            Surface(
                                shape = RoundedCornerShape(AppTokens.Radius.pill),
                                color = brandColor.copy(alpha = if (isDark) 0.18f else 0.10f),
                                border = BorderStroke(1.dp, brandColor.copy(alpha = 0.3f))
                            ) {
                                Text(
                                    text = feature,
                                    style = MaterialTheme.typography.labelSmall.copy(
                                        fontSize = StudioDesignTokens.TextSize.micro,
                                        fontWeight = FontWeight.SemiBold
                                    ),
                                    color = if (isDark) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onPrimaryContainer,
                                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp)
                                )
                            }
                        }
                    }
                }
            }

            Spacer(Modifier.width(16.dp))

            // 右侧操作区
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                OutlinedButton(
                    onClick = {
                        platform.openBrowser(
                            "https://open-vsx.org/extension/yuzhiqiang/antigravity-ide-cockpit"
                        )
                    },
                    shape = RoundedCornerShape(8.dp),
                    contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp),
                    modifier = Modifier.height(32.dp),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f))
                ) {
                    Text(
                        text = s.ecosystemCockpitOpenVsxBtn,
                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp)
                    )
                }

                Button(
                    onClick = {
                        platform.openBrowser(
                            "https://agycockpit.com/"
                        )
                    },
                    shape = RoundedCornerShape(8.dp),
                    contentPadding = PaddingValues(horizontal = 14.dp, vertical = 0.dp),
                    modifier = Modifier.height(32.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = brandColor)
                ) {
                    Text(
                        text = s.ecosystemCockpitWebsiteBtn,
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Bold,
                            color = Color.White
                        )
                    )
                }

                IconButton(
                    onClick = { isDismissed = true },
                    modifier = Modifier.size(28.dp)
                ) {
                    Icon(
                        imageVector = Icons.Outlined.Close,
                        contentDescription = s.commonClose,
                        tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.6f),
                        modifier = Modifier.size(16.dp)
                    )
                }
            }
        }
    }
}

@Composable
private fun ExternalEnvironmentNoticeBanner(
    endpoint: String,
    onMigrate: () -> Unit,
    modifier: Modifier = Modifier
) {
    val s = strings()
    val isDark = MaterialTheme.isDark
    val warningColor = com.yuzhiqiang.antigravity.ui.theme.AppStatusColors.warning
    val bg = if (isDark) warningColor.copy(alpha = 0.12f) else warningColor.copy(alpha = 0.08f)
    val border = if (isDark) warningColor.copy(alpha = 0.35f) else warningColor.copy(alpha = 0.25f)

    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(12.dp),
        color = bg,
        border = BorderStroke(1.dp, border)
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 10.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Row(
                modifier = Modifier.weight(1f),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.Info,
                    contentDescription = null,
                    tint = warningColor,
                    modifier = Modifier.size(18.dp)
                )
                Text(
                    text = s.hostExternalEnvironmentNotice(endpoint),
                    style = MaterialTheme.typography.bodySmall.copy(
                        fontSize = StudioDesignTokens.TextSize.bodySecondary,
                        lineHeight = 18.sp
                    ),
                    color = MaterialTheme.textColors.primary
                )
            }
            Spacer(Modifier.width(12.dp))
            OutlinedButton(
                onClick = onMigrate,
                shape = RoundedCornerShape(8.dp),
                contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp),
                modifier = Modifier.height(30.dp),
                border = BorderStroke(1.dp, warningColor.copy(alpha = 0.5f))
            ) {
                Text(
                    text = s.hostMigrateSharedEnvironment,
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold
                    ),
                    color = warningColor
                )
            }
        }
    }
}

private sealed interface HostGridEntry {
    data class Installed(val data: HostCardData) : HostGridEntry
    data object DiscoveryPlaceholder : HostGridEntry
}

private enum class HostGridState {
    INITIAL_DETECTING,
    ONBOARDING,
    HOSTS_GRID
}
