package com.yuzhiqiang.antigravity.contracts.app.platform

import com.yuzhiqiang.antigravity.domain.model.platform.DesktopEnvironment

/** UI 可用的平台能力；路径仅作为值传递，文件访问由桌面适配器切换到 IO 调度器。 */
interface DesktopPlatform {
    val environment: DesktopEnvironment
    fun openBrowser(url: String): Boolean
    fun copyToClipboard(text: String): Boolean
    fun readFromClipboard(): String?
    suspend fun showDesktopNotification(title: String, message: String): Boolean
    suspend fun pickFile(title: String, filterExtension: String? = null): String?
    suspend fun pickSaveFile(title: String, defaultName: String? = null, filterExtension: String? = null): String?
    suspend fun pickPath(title: String, forDirectory: Boolean): String?
    suspend fun readText(path: String): String
    suspend fun readFirstLines(path: String, limit: Int): List<String>
    suspend fun writePrivateText(path: String, text: String)
    suspend fun isDirectory(path: String): Boolean
    suspend fun openDirectory(path: String, createIfMissing: Boolean = false): Boolean
    suspend fun openDirectoryOrParent(path: String): Boolean
    fun quitAfterUpdate()
}
