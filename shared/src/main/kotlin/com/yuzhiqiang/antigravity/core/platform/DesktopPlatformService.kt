package com.yuzhiqiang.antigravity.core.platform

import java.awt.Desktop
import java.awt.FileDialog
import java.awt.Frame
import java.io.File
import java.net.URI
import javax.swing.JFileChooser

/**
 * JVM 桌面平台底层实现，提供安全的浏览器调用、目录浏览与文件定位服务。
 */
internal object DesktopPlatformService {

    private val osName = System.getProperty("os.name", "").lowercase()
    internal val isMac: Boolean = osName.contains("mac") || osName.contains("darwin")
    internal val isWindows: Boolean = !isMac && osName.contains("win")

    internal fun openBrowser(url: String): Boolean {
        if (url.isBlank()) return false
        if (tryDesktop(Desktop.Action.BROWSE) { desktop -> desktop.browse(URI(url)) }) {
            return true
        }
        return runCatching {
            when {
                isMac -> ProcessCommand.fireAndForget("open", url)
                isWindows -> ProcessCommand.fireAndForget("rundll32", "url.dll,FileProtocolHandler", url)
                else -> ProcessCommand.fireAndForget("xdg-open", url)
            }
            true
        }.getOrDefault(false)
    }

    internal fun openFile(file: File): Boolean {
        if (tryDesktop(Desktop.Action.OPEN) { desktop -> desktop.open(file) }) {
            return true
        }
        return runCatching {
            when {
                isMac -> ProcessCommand.fireAndForget("open", file.absolutePath)
                isWindows -> ProcessCommand.fireAndForget("cmd.exe", "/c", "start", "", file.absolutePath)
                else -> ProcessCommand.fireAndForget("xdg-open", file.absolutePath)
            }
            true
        }.getOrDefault(false)
    }

    internal fun launchInstaller(file: File): Boolean {
        return runCatching {
            if (tryDesktop(Desktop.Action.OPEN) { desktop -> desktop.open(file) }) {
                return true
            }
            when {
                isMac -> {
                    ProcessCommand.runCommand("open", file.absolutePath, timeoutSeconds = 3)
                }

                isWindows -> {
                    ProcessCommand.fireAndForget("cmd.exe", "/c", "start", "", file.absolutePath)
                }

                else -> {
                    ProcessCommand.fireAndForget("xdg-open", file.absolutePath)
                }
            }
            true
        }.getOrDefault(false)
    }

    internal fun openDirectory(directory: File): Boolean {
        return openFile(directory)
    }

    internal fun revealInFileManager(file: File): Boolean {
        return runCatching {
            when {
                isMac -> {
                    ProcessCommand.fireAndForget("open", "-R", file.absolutePath)
                    true
                }

                isWindows -> {
                    if (tryDesktop(Desktop.Action.BROWSE_FILE_DIR) { it.browseFileDirectory(file) }) {
                        true
                    } else {
                        ProcessCommand.fireAndForget("explorer.exe", "/select,", file.absolutePath)
                        true
                    }
                }

                else -> {
                    val parent = file.parentFile ?: file
                    openDirectory(parent)
                }
            }
        }.getOrDefault(false)
    }

    private fun tryDesktop(action: Desktop.Action, operation: (Desktop) -> Unit): Boolean {
        return runCatching {
            if (!Desktop.isDesktopSupported()) return@runCatching false
            val desktop = Desktop.getDesktop()
            if (!desktop.isSupported(action)) return@runCatching false
            operation(desktop)
            true
        }.getOrDefault(false)
    }

    internal fun pickFile(title: String, filterExtension: String?): File? {
        return runCatching {
            val fileDialog = FileDialog(null as Frame?, title, FileDialog.LOAD)
            if (!filterExtension.isNullOrBlank()) {
                fileDialog.file = "*.$filterExtension"
                fileDialog.setFilenameFilter { _, name -> name.endsWith(".$filterExtension", ignoreCase = true) }
            }
            fileDialog.isVisible = true
            val file = fileDialog.file
            val dir = fileDialog.directory
            if (file != null && dir != null) File(dir, file) else null
        }.getOrNull()
    }

    internal fun pickSaveFile(title: String, defaultName: String?, filterExtension: String?): File? {
        return runCatching {
            val fileDialog = FileDialog(null as Frame?, title, FileDialog.SAVE)
            if (!defaultName.isNullOrBlank()) {
                fileDialog.file = defaultName
            } else if (!filterExtension.isNullOrBlank()) {
                fileDialog.file = "*.$filterExtension"
            }
            if (!filterExtension.isNullOrBlank()) {
                fileDialog.setFilenameFilter { _, name -> name.endsWith(".$filterExtension", ignoreCase = true) }
            }
            fileDialog.isVisible = true
            val file = fileDialog.file
            val dir = fileDialog.directory
            if (file != null && dir != null) File(dir, file) else null
        }.getOrNull()
    }

    internal fun pickPath(title: String, forDirectory: Boolean): File? {
        return runCatching {
            if (isMac) {
                if (forDirectory) {
                    System.setProperty("apple.awt.fileDialogForDirectories", "true")
                }
                val dialog = FileDialog(null as Frame?, title, FileDialog.LOAD)
                dialog.isVisible = true
                val dir = dialog.directory
                val file = dialog.file
                if (forDirectory) {
                    System.setProperty("apple.awt.fileDialogForDirectories", "false")
                }
                when {
                    dir != null && file != null -> File(dir, file)
                    dir != null -> File(dir)
                    else -> null
                }
            } else {
                val chooser = JFileChooser()
                chooser.dialogTitle = title
                chooser.fileSelectionMode = if (forDirectory) {
                    JFileChooser.DIRECTORIES_ONLY
                } else {
                    JFileChooser.FILES_AND_DIRECTORIES
                }
                val result = chooser.showOpenDialog(null)
                if (result == JFileChooser.APPROVE_OPTION) chooser.selectedFile else null
            }
        }.getOrNull()
    }

    internal fun showDesktopNotification(title: String, message: String): Boolean {
        if (title.isBlank() && message.isBlank()) return false
        return runCatching {
            when {
                isMac -> {
                    // macOS 原生系统通知中心调用 (无需依赖 AWT 托盘图标处于显示状态)
                    val escapedTitle = title.replace("\\", "\\\\").replace("\"", "\\\"").replace("'", "\\'")
                    val escapedMsg = message.replace("\\", "\\\\").replace("\"", "\\\"").replace("'", "\\'")
                    val script = "display notification \"$escapedMsg\" with title \"$escapedTitle\""
                    ProcessCommand.runCommand("osascript", "-e", script, timeoutSeconds = 3).isSuccess
                }
                isWindows -> {
                    // Windows 托盘气泡通知兜底
                    if (java.awt.SystemTray.isSupported()) {
                        val tray = java.awt.SystemTray.getSystemTray()
                        val trayIcon = tray.trayIcons.firstOrNull()
                        if (trayIcon != null) {
                            trayIcon.displayMessage(title, message, java.awt.TrayIcon.MessageType.INFO)
                            true
                        } else false
                    } else false
                }
                else -> {
                    // Linux 使用 notify-send
                    ProcessCommand.runCommand("notify-send", title, message, timeoutSeconds = 2).isSuccess
                }
            }
        }.getOrDefault(false)
    }

    private var inMemoryClipboard: String? = null

    internal fun copyToClipboard(text: String): Boolean {
        inMemoryClipboard = text
        return runCatching {
            if (!java.awt.GraphicsEnvironment.isHeadless()) {
                java.awt.Toolkit.getDefaultToolkit().systemClipboard.setContents(java.awt.datatransfer.StringSelection(text), null)
            }
            true
        }.getOrDefault(true)
    }

    internal fun readFromClipboard(): String? {
        return runCatching {
            if (!java.awt.GraphicsEnvironment.isHeadless()) {
                val clipboard = java.awt.Toolkit.getDefaultToolkit().systemClipboard
                if (clipboard.isDataFlavorAvailable(java.awt.datatransfer.DataFlavor.stringFlavor)) {
                    clipboard.getData(java.awt.datatransfer.DataFlavor.stringFlavor) as? String
                } else {
                    inMemoryClipboard
                }
            } else {
                inMemoryClipboard
            }
        }.getOrNull() ?: inMemoryClipboard
    }
}
