package com.yuzhiqiang.antigravity.studio.platform

import com.yuzhiqiang.antigravity.contracts.app.platform.DesktopPlatform
import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle
import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import com.yuzhiqiang.antigravity.domain.model.platform.DesktopEnvironment
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.awt.GraphicsEnvironment
import java.io.File
import kotlin.system.exitProcess

/** 桌面平台适配器：原生选择器归 EDT，文件操作归 IO，UI 不接触 JVM 资源类型。 */
class JvmDesktopPlatform : DesktopPlatform {
    override val environment = DesktopEnvironment(
        osName = System.getProperty("os.name", ""),
        osArch = System.getProperty("os.arch", ""),
        userHome = System.getProperty("user.home", ""),
        processorCount = Runtime.getRuntime().availableProcessors(),
        maxMemoryMb = Runtime.getRuntime().maxMemory() / (1024 * 1024),
        renderApi = System.getProperty("skiko.renderApi"),
        isHeadless = GraphicsEnvironment.isHeadless() || System.getProperty("java.awt.headless") == "true",
        isBatterySaver = System.getProperty("antigravity.render.batteryMode")?.toBoolean() == true,
        forceLowSpec = System.getProperty("antigravity.render.forceLowSpec")?.takeIf { it.isNotBlank() }?.toBoolean(),
    )

    override fun openBrowser(url: String) = DesktopPlatformService.openBrowser(url)
    override fun copyToClipboard(text: String) = DesktopPlatformService.copyToClipboard(text)
    override fun readFromClipboard() = DesktopPlatformService.readFromClipboard()
    override suspend fun showDesktopNotification(title: String, message: String) = withContext(Dispatchers.IO) {
        DesktopPlatformService.showDesktopNotification(title, message)
    }

    override suspend fun pickFile(title: String, filterExtension: String?) = withContext(Dispatchers.Main) {
        DesktopPlatformService.pickFile(title, filterExtension)?.absolutePath.also { currentCoroutineContext().ensureActive() }
    }

    override suspend fun pickSaveFile(title: String, defaultName: String?, filterExtension: String?) =
        withContext(Dispatchers.Main) {
            DesktopPlatformService.pickSaveFile(title, defaultName, filterExtension)?.absolutePath.also { currentCoroutineContext().ensureActive() }
        }

    override suspend fun pickPath(title: String, forDirectory: Boolean) = withContext(Dispatchers.Main) {
        DesktopPlatformService.pickPath(title, forDirectory)?.absolutePath.also { currentCoroutineContext().ensureActive() }
    }

    override suspend fun readText(path: String): String = withContext(Dispatchers.IO) { File(path).readText() }

    override suspend fun readFirstLines(path: String, limit: Int): List<String> = withContext(Dispatchers.IO) {
        require(limit >= 0) { "读取行数不能小于零" }
        val file = File(path)
        if (file.isFile) file.useLines { it.take(limit).toList() } else emptyList()
    }

    override suspend fun writePrivateText(path: String, text: String): Unit = withContext(Dispatchers.IO) {
        AtomicFileWriter.writeText(
            target = File(path),
            content = text,
            permissionPolicy = AtomicFileWriter.PermissionPolicy.OWNER_ONLY,
            disallowSymlinks = true,
        ).getOrThrow()
    }

    override suspend fun isDirectory(path: String) = withContext(Dispatchers.IO) { File(path).isDirectory }

    override suspend fun openDirectory(path: String, createIfMissing: Boolean) = withContext(Dispatchers.IO) {
        val directory = File(path)
        if (createIfMissing && !directory.exists() && !directory.mkdirs()) false
        else directory.isDirectory && DesktopPlatformService.openDirectory(directory)
    }

    override suspend fun openDirectoryOrParent(path: String) = withContext(Dispatchers.IO) {
        val file = File(path)
        val directory = if (file.exists()) file else file.parentFile?.takeIf { it.exists() }
        directory != null && DesktopPlatformService.openDirectory(directory)
    }

    override fun quitAfterUpdate() {
        // 更新器可能正在等待文件句柄释放；保留独立看门狗，避免关闭钩子阻塞退出。
        Thread({
            try {
                Thread.sleep(1500L)
            } finally {
                Runtime.getRuntime().halt(0)
            }
        }, "update-quit-watchdog").apply {
            isDaemon = true
            start()
        }
        Thread({
            try {
                AppLifecycle.shutdown()
            } finally {
                exitProcess(0)
            }
        }, "update-quit-thread").start()
    }
}
