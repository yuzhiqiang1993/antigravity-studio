package com.yuzhiqiang.antigravity.contracts.testing

import com.yuzhiqiang.antigravity.contracts.app.platform.DesktopPlatform
import com.yuzhiqiang.antigravity.domain.model.platform.DesktopEnvironment

/** 仅记录调用；文件读写须由用例显式提供，避免测试访问真实桌面或用户数据。 */
open class FakeDesktopPlatform(
    override val environment: DesktopEnvironment = DesktopEnvironment(
        osName = "Linux",
        osArch = "x86_64",
        userHome = "/home/test",
        processorCount = 8,
        maxMemoryMb = 4096
    )
) : DesktopPlatform {
    var clipboardText: String? = null
    var clipboardSucceeds = true
    val copiedTexts = mutableListOf<String>()
    val openedUrls = mutableListOf<String>()
    val notifications = mutableListOf<Pair<String, String>>()
    var quitRequests = 0
        private set

    override fun openBrowser(url: String): Boolean {
        openedUrls += url
        return true
    }

    override fun copyToClipboard(text: String): Boolean {
        copiedTexts += text
        if (clipboardSucceeds) clipboardText = text
        return clipboardSucceeds
    }

    override fun readFromClipboard(): String? = clipboardText

    override suspend fun showDesktopNotification(title: String, message: String): Boolean {
        notifications += title to message
        return true
    }

    override suspend fun pickFile(title: String, filterExtension: String?): String? = null
    override suspend fun pickSaveFile(title: String, defaultName: String?, filterExtension: String?): String? = null
    override suspend fun pickPath(title: String, forDirectory: Boolean): String? = null
    override suspend fun readText(path: String): String = error("测试未配置文件读取：$path")
    override suspend fun readFirstLines(path: String, limit: Int): List<String> = error("测试未配置文件读取：$path")
    override suspend fun writePrivateText(path: String, text: String): Unit = error("测试未配置文件写入：$path")
    override suspend fun isDirectory(path: String): Boolean = false
    override suspend fun openDirectory(path: String, createIfMissing: Boolean): Boolean = false
    override suspend fun openDirectoryOrParent(path: String): Boolean = false

    override fun quitAfterUpdate() {
        quitRequests++
    }
}
