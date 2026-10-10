package com.yuzhiqiang.antigravity.studio

import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.awt.ComposeWindow
import androidx.compose.ui.graphics.painter.BitmapPainter
import androidx.compose.ui.graphics.painter.Painter
import androidx.compose.ui.platform.LocalDensity
import org.jetbrains.compose.resources.decodeToImageBitmap
import org.jetbrains.compose.resources.decodeToSvgPainter
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Window
import androidx.compose.ui.window.WindowPosition
import androidx.compose.ui.window.application
import androidx.compose.ui.window.rememberWindowState
import com.yuzhiqiang.antigravity.contracts.app.account.AccountPoolService
import com.yuzhiqiang.antigravity.contracts.app.account.AccountRepository
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.data.storage.WindowStateStore
import com.yuzhiqiang.antigravity.studio.di.applicationModule
import com.yuzhiqiang.antigravity.ui.di.uiModule
import com.yuzhiqiang.antigravity.ui.app.App
import com.yuzhiqiang.antigravity.ui.presentation.AppShellViewModel
import kotlin.time.Duration.Companion.milliseconds
import org.koin.compose.viewmodel.koinViewModel
import com.yuzhiqiang.antigravity.data.activity.db.coreDatabaseModule
import com.yuzhiqiang.antigravity.studio.tray.AppTray
import org.koin.core.component.KoinComponent
import org.koin.core.component.inject
import org.koin.core.context.startKoin
import com.yuzhiqiang.antigravity.BuildInfo
import com.yuzhiqiang.antigravity.studio.platform.AppInstanceLock
import java.awt.Desktop
import java.awt.Frame
import java.awt.Taskbar
import java.awt.desktop.AppReopenedListener
import javax.imageio.ImageIO
import javax.swing.SwingUtilities
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.debounce
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

private object AppIconCache {
    private val isMac: Boolean
        get() = System.getProperty("os.name", "").lowercase().contains("mac")

    val appIconImage: java.awt.Image? by lazy {
        try {
            val stream = Thread.currentThread().contextClassLoader.getResourceAsStream("drawable/app-icon.png")
                ?: Thread.currentThread().contextClassLoader.getResourceAsStream("app-icon.png")
                ?: Thread.currentThread().contextClassLoader.getResourceAsStream("icon.png")
            stream?.use { ImageIO.read(it) }
        } catch (_: Exception) {
            null
        }
    }

    val appIconPainter: Painter? by lazy {
        try {
            val stream = Thread.currentThread().contextClassLoader.getResourceAsStream("drawable/app-icon.png")
                ?: Thread.currentThread().contextClassLoader.getResourceAsStream("app-icon.png")
                ?: Thread.currentThread().contextClassLoader.getResourceAsStream("icon.png")
            stream?.use { BitmapPainter(it.readAllBytes().decodeToImageBitmap()) }
        } catch (_: Exception) {
            null
        }
    }

    // 托盘图标：macOS 使用专为菜单栏设计的模板图标 tray-icon-solid.png，其他平台使用彩色 tray-icon-solid-color.png
    val trayIconPainter: Painter? by lazy {
        try {
            val resName = if (isMac) "tray-icon-solid.png" else "tray-icon-solid-color.png"
            val stream = Thread.currentThread().contextClassLoader.getResourceAsStream("drawable/$resName")
                ?: Thread.currentThread().contextClassLoader.getResourceAsStream(resName)
                ?: Thread.currentThread().contextClassLoader.getResourceAsStream("drawable/app-icon.png")
                ?: Thread.currentThread().contextClassLoader.getResourceAsStream("app-icon.png")
            stream?.use { BitmapPainter(it.readAllBytes().decodeToImageBitmap()) } ?: appIconPainter
        } catch (_: Exception) {
            appIconPainter
        }
    }

    fun loadTraySvgPainter(density: Density): Painter? {
        val resourceName = if (isMac) "tray-icon-solid-mac.svg" else "tray-icon-solid.svg"
        val stream = Thread.currentThread().contextClassLoader.getResourceAsStream(resourceName)
            ?: Thread.currentThread().contextClassLoader.getResourceAsStream("drawable/$resourceName")
            ?: return null
        return try {
            stream.use { it.readAllBytes().decodeToSvgPainter(density) }
        } catch (_: Exception) {
            null
        }
    }
}

private fun setupPlatformAppIcon() {
    try {
        val isMac = System.getProperty("os.name", "").lowercase().contains("mac")
        // macOS 下由系统原生 Bundle (icon.icns) 负责 Dock 栏圆角遮罩与渲染；
        // 运行时调用 Taskbar.iconImage 会以直角位图强制覆盖，破坏 macOS 原生的 Squircle 视觉规范。
        if (!isMac) {
            val icon = AppIconCache.appIconImage
            if (icon != null && Taskbar.isTaskbarSupported()) {
                val taskbar = Taskbar.getTaskbar()
                if (taskbar.isSupported(Taskbar.Feature.ICON_IMAGE)) {
                    taskbar.iconImage = icon
                }
            }
        }
    } catch (_: Exception) {
    }
}

private fun cleanupAppResources() {
    AppInstanceLock.release()
    com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle.shutdown()
}

internal fun configureDesktopSystemProperties() {
    val osName = System.getProperty("os.name", "").lowercase()
    if (osName.contains("mac")) {
        // macOS 原生 Skiko Metal 硬件加速与系统外观同步
        System.setProperty("skiko.renderApi", "METAL")
        System.setProperty("apple.awt.application.appearance", "system")
        // 启用 macOS 原生模板图标模式，使托盘图标在深色/浅色菜单栏及壁纸下自适应反色（黑/白切换与高亮状态）
        System.setProperty("apple.awt.enableTemplateImages", "true")
    } else if (osName.contains("win")) {
        // Windows 原生 Direct3D 加速
        System.setProperty("skiko.renderApi", "DIRECT3D")
    }
    System.setProperty("skiko.vsync", "true")
    if (System.getProperty("skiko.gpu.resourceCacheLimit").isNullOrBlank()) {
        System.setProperty("skiko.gpu.resourceCacheLimit", "16777216")
    }
    if (System.getProperty("skiko.buffering").isNullOrBlank()) {
        System.setProperty("skiko.buffering", "DOUBLE")
    }
    System.setProperty("skiko.metal.gpu.priority", "integrated")
    com.yuzhiqiang.antigravity.network.PlatformNetworkConfig.applySystemProperties()
}

private object DesktopAppController : KoinComponent {
    val windowStateStore: WindowStateStore by inject()
    val configStore: ConfigRepository by inject()
    val poolManager: AccountPoolService by inject()
    val accountStore: AccountRepository by inject()
}

private const val MIN_WINDOW_WIDTH = 1280
private const val MIN_WINDOW_HEIGHT = 720

@OptIn(kotlinx.coroutines.FlowPreview::class)
fun main() {
    val lockAcquired = AppInstanceLock.tryAcquire()
    if (!BuildInfo.DEBUG && !lockAcquired) {
        // Release 生产环境下禁止多实例并行踩踏配置与端口，直接请求前台并退出
        try {
            if (Desktop.isDesktopSupported()) {
                Desktop.getDesktop().requestForeground(true)
            }
        } catch (_: Exception) {}
        return
    }

    configureDesktopSystemProperties()

    startKoin {
        modules(coreDatabaseModule, applicationModule, desktopRuntimeModule, uiModule)
    }
    com.yuzhiqiang.antigravity.studio.di.registerDefaultAppCloseables()

    Runtime.getRuntime().addShutdownHook(Thread {
        cleanupAppResources()
    })

    Thread({
        setupPlatformAppIcon()
    }, "PlatformAppIconSetup").apply {
        isDaemon = true
        start()
    }

    application {
        val exitScope = rememberCoroutineScope()
        var isExiting by remember { mutableStateOf(false) }
        val windowStateStore = DesktopAppController.windowStateStore
        val configStore = DesktopAppController.configStore
        val poolManager = DesktopAppController.poolManager
        val accountStore = DesktopAppController.accountStore
        val savedBounds = remember { windowStateStore.currentWindowState }

        // 获取屏幕可用工作区 (避让任务栏、Dock 与菜单栏)，自适应笔记本高分屏与缩放场景
        val workArea = remember {
            try {
                java.awt.GraphicsEnvironment.getLocalGraphicsEnvironment().maximumWindowBounds
            } catch (_: Throwable) {
                null
            }
        }

        val isDefaultState = savedBounds.x == null && savedBounds.y == null && savedBounds.width == 1280 && savedBounds.height == 820

        val initialWidth = remember(savedBounds, workArea) {
            val baseTarget = if (isDefaultState) MIN_WINDOW_WIDTH else savedBounds.width
            val baseWidth = baseTarget.coerceAtLeast(MIN_WINDOW_WIDTH)
            if (workArea != null && workArea.width > 0) {
                baseWidth.coerceAtMost(workArea.width).coerceAtLeast(minOf(MIN_WINDOW_WIDTH, workArea.width))
            } else {
                baseWidth
            }
        }

        val initialHeight = remember(savedBounds, workArea) {
            val baseTarget = if (isDefaultState) MIN_WINDOW_HEIGHT else savedBounds.height
            val baseHeight = baseTarget.coerceAtLeast(MIN_WINDOW_HEIGHT)
            if (workArea != null && workArea.height > 0) {
                baseHeight.coerceAtMost(workArea.height).coerceAtLeast(minOf(MIN_WINDOW_HEIGHT, workArea.height))
            } else {
                baseHeight
            }
        }

        val savedX = savedBounds.x
        val savedY = savedBounds.y
        val initialPosition = remember(savedX, savedY, workArea, initialWidth, initialHeight) {
            if (savedX != null && savedY != null) {
                if (workArea != null && workArea.width > 0 && workArea.height > 0) {
                    val maxX = (workArea.x + workArea.width - initialWidth).coerceAtLeast(workArea.x)
                    val maxY = (workArea.y + workArea.height - initialHeight).coerceAtLeast(workArea.y)
                    val clampedX = savedX.coerceIn(workArea.x, maxX)
                    val clampedY = savedY.coerceIn(workArea.y, maxY)
                    WindowPosition(clampedX.dp, clampedY.dp)
                } else {
                    WindowPosition(savedX.dp, savedY.dp)
                }
            } else {
                WindowPosition(Alignment.Center)
            }
        }

        val windowState = rememberWindowState(
            placement = if (savedBounds.isMaximized) androidx.compose.ui.window.WindowPlacement.Maximized else androidx.compose.ui.window.WindowPlacement.Floating,
            position = initialPosition,
            size = androidx.compose.ui.unit.DpSize(
                width = initialWidth.dp,
                height = initialHeight.dp
            )
        )

        val persistScope = rememberCoroutineScope()
        val persistWindowState = remember(windowState, workArea) {
            {
                try {
                    val isMaximized = windowState.placement == androidx.compose.ui.window.WindowPlacement.Maximized
                    val minW = if (workArea != null && workArea.width > 0) minOf(MIN_WINDOW_WIDTH, workArea.width) else MIN_WINDOW_WIDTH
                    val minH = if (workArea != null && workArea.height > 0) minOf(MIN_WINDOW_HEIGHT, workArea.height) else MIN_WINDOW_HEIGHT
                    val widthPx = windowState.size.width.value.toInt().coerceAtLeast(minW)
                    val heightPx = windowState.size.height.value.toInt().coerceAtLeast(minH)
                    val posX = (windowState.position as? WindowPosition.Absolute)?.x?.value?.toInt()
                    val posY = (windowState.position as? WindowPosition.Absolute)?.y?.value?.toInt()

                    val newState = com.yuzhiqiang.antigravity.domain.model.WindowStateConfig(
                        width = widthPx,
                        height = heightPx,
                        x = posX,
                        y = posY,
                        isMaximized = isMaximized
                    )
                    persistScope.launch(Dispatchers.IO) {
                        windowStateStore.saveWindowState(newState)
                    }
                } catch (_: Throwable) {}
            }
        }

        LaunchedEffect(windowState) {
            snapshotFlow {
                val pos = windowState.position
                val posX = (pos as? WindowPosition.Absolute)?.x?.value?.toInt()
                val posY = (pos as? WindowPosition.Absolute)?.y?.value?.toInt()
                Triple(windowState.size, posX to posY, windowState.placement)
            }
                .drop(1)
                .debounce(300.milliseconds)
                .collect {
                    persistWindowState()
                }
        }

        var isVisible by remember { mutableStateOf(true) }
        var windowRef by remember { mutableStateOf<ComposeWindow?>(null) }
        val appIcon = AppIconCache.appIconPainter
        val density = LocalDensity.current
        val trayIcon = remember(density) {
            AppIconCache.loadTraySvgPainter(density)
                ?: AppIconCache.trayIconPainter
                ?: appIcon
        }

        val showAndFocusWindow = remember {
            {
                isVisible = true
                try {
                    if (Desktop.isDesktopSupported()) {
                        Desktop.getDesktop().requestForeground(true)
                    }
                } catch (_: Exception) {
                }
                SwingUtilities.invokeLater {
                    windowRef?.let { win ->
                        if ((win.extendedState and Frame.ICONIFIED) != 0) {
                            win.extendedState = win.extendedState and Frame.ICONIFIED.inv()
                        }
                        win.isVisible = true
                        win.toFront()
                        win.requestFocus()
                    }
                }
            }
        }

        DisposableEffect(Unit) {
            val listener = AppReopenedListener {
                showAndFocusWindow()
            }
            try {
                if (Desktop.isDesktopSupported()) {
                    val desktop = Desktop.getDesktop()
                    if (desktop.isSupported(Desktop.Action.APP_EVENT_REOPENED)) {
                        desktop.addAppEventListener(listener)
                    }
                }
            } catch (_: Exception) {
            }
            onDispose {
                try {
                    if (Desktop.isDesktopSupported()) {
                        val desktop = Desktop.getDesktop()
                        if (desktop.isSupported(Desktop.Action.APP_EVENT_REOPENED)) {
                            desktop.removeAppEventListener(listener)
                        }
                    }
                } catch (_: Exception) {
                }
            }
        }

        val hostServingAccounts by poolManager.hostServingAccounts.collectAsState()
        val servingAccountId = hostServingAccounts.values.firstOrNull()
        val configState by configStore.configState.collectAsState()
        val accounts by accountStore.accountsState.collectAsState()
        val activeAccount by accountStore.activeAccountState.collectAsState()

        if (trayIcon != null) {
            val s = com.yuzhiqiang.antigravity.i18n.I18nManager.strings
            val isRelayEnabled = configState.accountPoolRelayConfig.enabled
            val strategy = configState.accountPoolRelayConfig.strategy
            val hostAccount = activeAccount ?: accounts.firstOrNull()
            val isFailoverRelaying = isRelayEnabled &&
                    strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.FAILOVER_RELAY &&
                    servingAccountId != null && servingAccountId != hostAccount?.id
            val servingAccount = accounts.firstOrNull { it.id == servingAccountId }

            val trayTooltip = remember(isRelayEnabled, strategy, isFailoverRelaying, servingAccount, hostAccount, accounts.size, s) {
                when {
                    isFailoverRelaying && servingAccount != null -> {
                        s.trayTooltipRelaying(servingAccount.email, hostAccount?.email ?: "--")
                    }
                    isRelayEnabled && strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.RESET_FIRST -> {
                        s.trayTooltipExpiring(servingAccount?.email ?: hostAccount?.email ?: "--", hostAccount?.email ?: "--")
                    }
                    isRelayEnabled && strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.ROUND_ROBIN -> {
                        s.trayTooltipRoundRobin(servingAccount?.email ?: hostAccount?.email ?: "--", accounts.size)
                    }
                    isRelayEnabled && strategy == com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayStrategy.STICKY_SESSION -> {
                        s.trayTooltipSticky(servingAccount?.email ?: hostAccount?.email ?: "--", hostAccount?.email ?: "--")
                    }
                    hostAccount != null -> {
                        s.trayTooltipNormal(hostAccount.email)
                    }
                    else -> s.appName
                }
            }

            AppTray(
                trayIcon = trayIcon,
                density = density,
                appName = s.appName,
                showText = s.trayShowMainWindow,
                quitText = s.trayQuitApplication,
                tooltip = trayTooltip,
                onAction = showAndFocusWindow,
                onQuit = {
                    if (!isExiting) {
                        isExiting = true
                        persistWindowState()
                        exitScope.launch {
                            withContext(Dispatchers.IO) { cleanupAppResources() }
                            exitApplication()
                        }
                    }
                }
            )
        }

        Window(
            visible = isVisible,
            onCloseRequest = {
                persistWindowState()
                isVisible = false
            },
            state = windowState,
            title = if (BuildInfo.DEBUG) "Antigravity Studio (Dev)" else "Antigravity Studio",
            icon = appIcon
        ) {
            DisposableEffect(window) {
                windowRef = window
                SwingUtilities.invokeLater {
                    if ((window.extendedState and Frame.ICONIFIED) != 0) {
                        window.extendedState = window.extendedState and Frame.ICONIFIED.inv()
                    }
                    window.toFront()
                    window.requestFocus()
                }

                // 顶部标题栏区域双击最大化 / 还原监听器 (仅针对 macOS 无原生标题栏全窗口模式模拟原生双击 Zoom 行为)
                val isMac = System.getProperty("os.name", "").lowercase().contains("mac")
                val titleBarDoubleClickListener = if (isMac) {
                    java.awt.event.AWTEventListener { event ->
                        if (event is java.awt.event.MouseEvent &&
                            event.id == java.awt.event.MouseEvent.MOUSE_CLICKED &&
                            event.clickCount == 2 &&
                            event.button == java.awt.event.MouseEvent.BUTTON1
                        ) {
                            val component = event.component ?: return@AWTEventListener
                            if (SwingUtilities.getWindowAncestor(component) == window) {
                                val pt = SwingUtilities.convertPoint(component, event.point, window)
                                val isControlArea = pt.x in 0..86
                                // 位于顶部 42px 内且避让系统原生控制按钮区
                                if (pt.y in 0..42 && !isControlArea) {
                                    SwingUtilities.invokeLater {
                                        if (windowState.placement == androidx.compose.ui.window.WindowPlacement.Maximized) {
                                            windowState.placement = androidx.compose.ui.window.WindowPlacement.Floating
                                        } else {
                                            windowState.placement = androidx.compose.ui.window.WindowPlacement.Maximized
                                        }
                                    }
                                }
                            }
                        }
                    }
                } else null

                if (titleBarDoubleClickListener != null) {
                    try {
                        java.awt.Toolkit.getDefaultToolkit().addAWTEventListener(
                            titleBarDoubleClickListener,
                            java.awt.AWTEvent.MOUSE_EVENT_MASK
                        )
                    } catch (_: Exception) {}
                }

                onDispose {
                    if (titleBarDoubleClickListener != null) {
                        try {
                            java.awt.Toolkit.getDefaultToolkit().removeAWTEventListener(titleBarDoubleClickListener)
                        } catch (_: Exception) {}
                    }
                    persistWindowState()
                    windowRef = null
                }
            }

            LaunchedEffect(window, workArea) {
                val minW = if (workArea != null && workArea.width > 0) minOf(MIN_WINDOW_WIDTH, workArea.width) else MIN_WINDOW_WIDTH
                val minH = if (workArea != null && workArea.height > 0) minOf(MIN_WINDOW_HEIGHT, workArea.height) else MIN_WINDOW_HEIGHT
                window.minimumSize = java.awt.Dimension(minW, minH)
                try {
                    val rootPane = window.rootPane
                    rootPane.putClientProperty("apple.awt.fullWindowContent", true)
                    rootPane.putClientProperty("apple.awt.transparentTitleBar", true)
                    rootPane.putClientProperty("apple.awt.windowTitleVisible", false)
                } catch (_: Exception) {
                }
            }

            val shellViewModel: AppShellViewModel = koinViewModel()
            DisposableEffect(window, shellViewModel) {
                val focusListener = object : java.awt.event.WindowFocusListener {
                    override fun windowGainedFocus(e: java.awt.event.WindowEvent?) = shellViewModel.onWindowFocusGained()
                    override fun windowLostFocus(e: java.awt.event.WindowEvent?) = Unit
                }
                window.addWindowFocusListener(focusListener)
                onDispose { window.removeWindowFocusListener(focusListener) }
            }
            App(
                viewModel = shellViewModel,
                windowVisible = isVisible && !windowState.isMinimized,
                onBackgroundColorChanged = { argb ->
                    val color = java.awt.Color(argb)
                    if (window.background != color) window.background = color
                },
            )
        }
    }
}

