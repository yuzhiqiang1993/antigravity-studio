package com.yuzhiqiang.antigravity.studio.tray

import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.graphics.painter.Painter
import androidx.compose.ui.window.ApplicationScope
import androidx.compose.ui.window.Tray
import com.yuzhiqiang.antigravity.core.platform.ProcessCommand
import java.awt.BasicStroke
import java.awt.Color
import java.awt.Component
import java.awt.Cursor
import java.awt.Dimension
import java.awt.Font
import java.awt.Graphics
import java.awt.Graphics2D
import java.awt.GraphicsEnvironment
import java.awt.MouseInfo
import java.awt.Point
import java.awt.RenderingHints
import java.awt.SystemTray
import java.awt.Toolkit
import java.awt.event.KeyEvent
import java.awt.event.MouseAdapter
import java.awt.event.MouseEvent
import java.awt.event.WindowEvent
import java.awt.event.WindowFocusListener
import javax.swing.BoxLayout
import javax.swing.Icon
import javax.swing.JComponent
import javax.swing.JDialog
import javax.swing.JLabel
import javax.swing.JPanel
import javax.swing.JSeparator
import javax.swing.KeyStroke
import javax.swing.border.EmptyBorder

private object WindowsTrayColors {
    val Transparent = Color(0x00000000, true)
    fun shadow(i: Int) = Color(((2 - i) * 12) shl 24, true)

    val BgDark = Color(0xFC1E2026.toInt(), true)
    val BgLight = Color(0xFCFFFFFF.toInt(), true)

    val BorderDark = Color(0xFF3C404C.toInt())
    val BorderLight = Color(0xFFE2E8F0.toInt())

    val TitleForegroundDark = Color(0xFF9CA3AF.toInt())
    val TitleForegroundLight = Color(0xFF64748B.toInt())

    val StatusOnline = Color(0xFF22C55E.toInt())

    val SeparatorDark = Color(0xFF323640.toInt())
    val SeparatorLight = Color(0xFFF1F5F9.toInt())

    val ItemHoverDangerBgDark = Color(0xFF451A1E.toInt())
    val ItemHoverDangerBgLight = Color(0xFFFEF2F2.toInt())
    val ItemHoverBgDark = Color(0xFF30343E.toInt())
    val ItemHoverBgLight = Color(0xFFF1F5F9.toInt())

    val ItemDangerHoverTextDark = Color(0xFFF87171.toInt())
    val ItemDangerHoverTextLight = Color(0xFFE11D48.toInt())
    val ItemDangerMutedTextDark = Color(0xFF9CA3AF.toInt())
    val ItemDangerMutedTextLight = Color(0xFF94A3B8.toInt())

    val ItemPrimaryHoverIconDark = Color(0xFF60A5FA.toInt())
    val ItemPrimaryHoverIconLight = Color(0xFF2563EB.toInt())
    val ItemPrimaryMutedIconDark = Color(0xFF9CA3AF.toInt())
    val ItemPrimaryMutedIconLight = Color(0xFF64748B.toInt())

    val ItemHoverTextDark = Color(0xFFF3F4F6.toInt())
    val ItemHoverTextLight = Color(0xFF0F172A.toInt())
    val ItemMutedTextDark = Color(0xFFD1D5DB.toInt())
    val ItemMutedTextLight = Color(0xFF334155.toInt())
}

/**
 * Windows 专属托盘实现：
 * 1. 彻底解决 Windows 下 AWT PopupMenu / MenuItem 的 Win32 中文字符编码乱码（???）顽疾。
 * 2. 避免常驻弹出菜单拦截左键单击，左键点击直接拉起并聚焦主窗口。
 * 3. 鼠标右键单击时弹出自绘 Fluent 风格卡片菜单，支持深/浅色主题自适应、微阴影、圆角、悬停特效与边缘贴合防溢出。
 */
@Composable
internal fun ApplicationScope.WindowsSystemTray(
    icon: Painter,
    tooltip: String,
    appName: String,
    showText: String,
    quitText: String,
    onAction: () -> Unit,
    onQuit: () -> Unit
) {
    val currentOnAction by rememberUpdatedState(onAction)
    val currentOnQuit by rememberUpdatedState(onQuit)

    Tray(
        icon = icon,
        tooltip = tooltip,
        onAction = currentOnAction
    )

    DisposableEffect(icon) {
        val systemTray = if (SystemTray.isSupported()) SystemTray.getSystemTray() else null
        val installedTrayIcon = systemTray?.trayIcons?.lastOrNull()
        installedTrayIcon?.popupMenu = null

        val menuDialog = JDialog().apply {
            isUndecorated = true
            background = WindowsTrayColors.Transparent
            isAlwaysOnTop = true
            type = java.awt.Window.Type.POPUP
            focusableWindowState = true
            addWindowFocusListener(object : WindowFocusListener {
                override fun windowLostFocus(e: WindowEvent) {
                    isVisible = false
                }
                override fun windowGainedFocus(e: WindowEvent) = Unit
            })
            val escapeKey = KeyStroke.getKeyStroke(KeyEvent.VK_ESCAPE, 0)
            rootPane.registerKeyboardAction(
                { isVisible = false },
                escapeKey,
                JComponent.WHEN_IN_FOCUSED_WINDOW
            )
        }

        var lastActionTime = 0L
        val mouseListener = object : MouseAdapter() {
            override fun mouseReleased(e: MouseEvent) {
                if (e.button == MouseEvent.BUTTON1 && !e.isPopupTrigger) {
                    val now = System.currentTimeMillis()
                    if (now - lastActionTime > 200L) {
                        lastActionTime = now
                        menuDialog.isVisible = false
                        currentOnAction()
                    }
                } else if (e.button == MouseEvent.BUTTON3 || e.isPopupTrigger) {
                    val mousePoint = try {
                        MouseInfo.getPointerInfo()?.location ?: Point(e.x, e.y)
                    } catch (_: Exception) {
                        Point(e.x, e.y)
                    }
                    val mouseX = mousePoint.x
                    val mouseY = mousePoint.y

                    val isDark = ModernTrayMenu.isWindowsSystemDark()
                    val panel = ModernTrayMenu.createMenuPanel(
                        appName = appName,
                        showText = showText,
                        quitText = quitText,
                        isDark = isDark,
                        onShow = {
                            menuDialog.isVisible = false
                            currentOnAction()
                        },
                        onQuit = {
                            menuDialog.isVisible = false
                            currentOnQuit()
                        }
                    )

                    menuDialog.contentPane = panel
                    menuDialog.pack()
                    val prefSize = menuDialog.preferredSize

                    val ge = GraphicsEnvironment.getLocalGraphicsEnvironment()
                    val screenDevice = ge.screenDevices.firstOrNull { device ->
                        device.defaultConfiguration.bounds.contains(mousePoint)
                    } ?: ge.defaultScreenDevice
                    val gc = screenDevice.defaultConfiguration
                    val bounds = gc.bounds
                    val insets = Toolkit.getDefaultToolkit().getScreenInsets(gc)

                    val workAreaLeft = bounds.x + insets.left
                    val workAreaTop = bounds.y + insets.top
                    val workAreaRight = bounds.x + bounds.width - insets.right
                    val workAreaBottom = bounds.y + bounds.height - insets.bottom

                    val x = if (mouseX + prefSize.width > workAreaRight) {
                        maxOf(workAreaLeft, mouseX - prefSize.width)
                    } else {
                        mouseX
                    }

                    val y = if (mouseY + prefSize.height > workAreaBottom) {
                        maxOf(workAreaTop, mouseY - prefSize.height)
                    } else {
                        mouseY
                    }

                    menuDialog.location = Point(x, y)
                    menuDialog.isVisible = true
                    menuDialog.toFront()
                    menuDialog.requestFocus()
                }
            }
        }
        installedTrayIcon?.addMouseListener(mouseListener)
        onDispose {
            installedTrayIcon?.removeMouseListener(mouseListener)
            menuDialog.dispose()
        }
    }
}

private object ModernTrayMenu {
    @Volatile
    private var cachedIsDark: Boolean = false
    @Volatile
    private var lastCheckedMs: Long = 0L
    private val isChecking = java.util.concurrent.atomic.AtomicBoolean(false)

    fun isWindowsSystemDark(): Boolean {
        val now = System.currentTimeMillis()
        if (now - lastCheckedMs > 10_000L && isChecking.compareAndSet(false, true)) {
            Thread({
                try {
                    val result = ProcessCommand.runCommand(
                        "reg", "query",
                        "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Themes\\Personalize",
                        "/v", "AppsUseLightTheme",
                        timeoutSeconds = 1
                    )
                    cachedIsDark = result.output.contains("0x0")
                    lastCheckedMs = System.currentTimeMillis()
                } catch (_: Exception) {
                } finally {
                    isChecking.set(false)
                }
            }, "TrayMenuThemeChecker").apply {
                isDaemon = true
                start()
            }
        }
        return cachedIsDark
    }

    fun createMenuPanel(
        appName: String,
        showText: String,
        quitText: String,
        isDark: Boolean,
        onShow: () -> Unit,
        onQuit: () -> Unit
    ): JPanel {
        val container = object : JPanel() {
            override fun paintComponent(g: Graphics) {
                val g2 = g.create() as Graphics2D
                g2.setRenderingHint(RenderingHints.KEY_ANTIALIASING, RenderingHints.VALUE_ANTIALIAS_ON)
                val w = width
                val h = height

                // 柔和外阴影 (2 阶外阴影)
                for (i in 0 until 2) {
                    g2.color = WindowsTrayColors.shadow(i)
                    g2.drawRoundRect(i, i, w - 1 - i * 2, h - 1 - i * 2, 14, 14)
                }

                // 主体背景 (2px 偶数内缩起始)
                g2.color = if (isDark) WindowsTrayColors.BgDark else WindowsTrayColors.BgLight
                g2.fillRoundRect(2, 2, w - 4, h - 4, 12, 12)

                // 极细微边框
                g2.color = if (isDark) WindowsTrayColors.BorderDark else WindowsTrayColors.BorderLight
                g2.drawRoundRect(2, 2, w - 5, h - 5, 12, 12)
                g2.dispose()
            }
        }
        container.layout = BoxLayout(container, BoxLayout.Y_AXIS)
        container.border = EmptyBorder(8, 8, 8, 8)
        container.isOpaque = false

        // Header 标题
        val titleLabel = JLabel(appName).apply {
            font = Font("Microsoft YaHei UI", Font.BOLD, 12)
            foreground = if (isDark) WindowsTrayColors.TitleForegroundDark else WindowsTrayColors.TitleForegroundLight
            border = EmptyBorder(2, 6, 4, 6)
            icon = object : Icon {
                override fun getIconWidth(): Int = 12
                override fun getIconHeight(): Int = 12
                override fun paintIcon(c: Component?, g: Graphics?, x: Int, y: Int) {
                    if (g == null) return
                    val g2 = g.create() as Graphics2D
                    g2.setRenderingHint(RenderingHints.KEY_ANTIALIASING, RenderingHints.VALUE_ANTIALIAS_ON)
                    g2.color = WindowsTrayColors.StatusOnline
                    g2.fillOval(x + 2, y + 2, 8, 8)
                    g2.dispose()
                }
            }
            alignmentX = Component.LEFT_ALIGNMENT
        }
        container.add(titleLabel)

        // 分隔线
        val sep = object : JSeparator() {
            override fun paintComponent(g: Graphics) {
                g.color = if (isDark) WindowsTrayColors.SeparatorDark else WindowsTrayColors.SeparatorLight
                g.drawLine(4, height / 2, width - 4, height / 2)
            }
        }.apply {
            maximumSize = Dimension(Int.MAX_VALUE, 6)
            preferredSize = Dimension(170, 6)
            alignmentX = Component.LEFT_ALIGNMENT
        }
        container.add(sep)

        // 菜单项
        val itemShow = createMenuItem(showText, isDanger = false, isDark = isDark, onClick = onShow)
        itemShow.alignmentX = Component.LEFT_ALIGNMENT
        container.add(itemShow)

        val itemQuit = createMenuItem(quitText, isDanger = true, isDark = isDark, onClick = onQuit)
        itemQuit.alignmentX = Component.LEFT_ALIGNMENT
        container.add(itemQuit)

        return container
    }

    private fun createMenuItem(
        text: String,
        isDanger: Boolean,
        isDark: Boolean,
        onClick: () -> Unit
    ): JComponent {
        var isHovered = false
        val item = object : JPanel() {
            override fun paintComponent(g: Graphics) {
                val g2 = g.create() as Graphics2D
                g2.setRenderingHint(RenderingHints.KEY_ANTIALIASING, RenderingHints.VALUE_ANTIALIAS_ON)
                g2.setRenderingHint(RenderingHints.KEY_TEXT_ANTIALIASING, RenderingHints.VALUE_TEXT_ANTIALIAS_ON)

                val w = width
                val h = height

                if (isHovered) {
                    g2.color = if (isDanger) {
                        if (isDark) WindowsTrayColors.ItemHoverDangerBgDark else WindowsTrayColors.ItemHoverDangerBgLight
                    } else {
                        if (isDark) WindowsTrayColors.ItemHoverBgDark else WindowsTrayColors.ItemHoverBgLight
                    }
                    g2.fillRoundRect(2, 2, w - 4, h - 4, 8, 8)
                }

                val iconY = (h - 12) / 2
                if (isDanger) {
                    g2.color = if (isHovered) {
                        if (isDark) WindowsTrayColors.ItemDangerHoverTextDark else WindowsTrayColors.ItemDangerHoverTextLight
                    } else {
                        if (isDark) WindowsTrayColors.ItemDangerMutedTextDark else WindowsTrayColors.ItemDangerMutedTextLight
                    }
                    g2.stroke = BasicStroke(1.0f)
                    g2.drawArc(8, iconY, 12, 12, 130, 280)
                    g2.drawLine(14, iconY, 14, iconY + 6)
                } else {
                    g2.color = if (isHovered) {
                        if (isDark) WindowsTrayColors.ItemPrimaryHoverIconDark else WindowsTrayColors.ItemPrimaryHoverIconLight
                    } else {
                        if (isDark) WindowsTrayColors.ItemPrimaryMutedIconDark else WindowsTrayColors.ItemPrimaryMutedIconLight
                    }
                    g2.stroke = BasicStroke(1.0f)
                    g2.drawRoundRect(8, iconY, 12, 12, 2, 2)
                    g2.drawLine(8, iconY + 4, 20, iconY + 4)
                }

                g2.font = Font("Microsoft YaHei UI", Font.PLAIN, 12)
                val fm = g2.fontMetrics
                val textY = (h - fm.height) / 2 + fm.ascent
                g2.color = if (isHovered) {
                    if (isDanger) {
                        if (isDark) WindowsTrayColors.ItemDangerHoverTextDark else WindowsTrayColors.ItemDangerHoverTextLight
                    } else {
                        if (isDark) WindowsTrayColors.ItemHoverTextDark else WindowsTrayColors.ItemHoverTextLight
                    }
                } else {
                    if (isDark) WindowsTrayColors.ItemMutedTextDark else WindowsTrayColors.ItemMutedTextLight
                }
                g2.drawString(text, 28, textY)
                g2.dispose()
            }
        }

        item.isOpaque = false
        item.cursor = Cursor.getPredefinedCursor(Cursor.HAND_CURSOR)
        item.preferredSize = Dimension(176, 32)
        item.maximumSize = Dimension(Int.MAX_VALUE, 32)

        item.addMouseListener(object : MouseAdapter() {
            override fun mouseEntered(e: MouseEvent) {
                isHovered = true
                item.repaint()
            }

            override fun mouseExited(e: MouseEvent) {
                isHovered = false
                item.repaint()
            }

            override fun mouseReleased(e: MouseEvent) {
                if (e.button == MouseEvent.BUTTON1) {
                    onClick()
                }
            }
        })

        return item
    }
}
