package com.yuzhiqiang.antigravity.host.macos

import com.yuzhiqiang.antigravity.core.platform.ProcessCommand

object MacHostManager {

    private const val ENV_CACHE_TTL_MS = 5_000L
    @Volatile
    private var cachedEnvUrl: String? = null
    @Volatile
    private var cachedEnvTime: Long = 0L

    /** 写入当前 macOS 登录会话的 CLOUD_CODE_URL。 */
    fun setEnvironmentUrl(endpoint: String): Boolean {
        cachedEnvTime = 0L
        cachedEnvUrl = null
        return try {
            ProcessCommand.runCommand("launchctl", "setenv", "CLOUD_CODE_URL", endpoint).isSuccess
        } catch (error: Exception) {
            false
        }
    }

    /** 删除当前 macOS 登录会话的 CLOUD_CODE_URL。 */
    fun unsetEnvironmentUrl(): Boolean {
        cachedEnvTime = 0L
        cachedEnvUrl = null
        return try {
            ProcessCommand.runCommand("launchctl", "unsetenv", "CLOUD_CODE_URL").isSuccess || getEnvironmentUrl() == null
        } catch (error: Exception) {
            false
        }
    }

    /** 读取当前 macOS 登录会话的 CLOUD_CODE_URL（带 5 秒轻量缓存）。 */
    fun getEnvironmentUrl(): String? {
        val now = System.currentTimeMillis()
        if (cachedEnvTime > 0L && (now - cachedEnvTime) < ENV_CACHE_TTL_MS) {
            return cachedEnvUrl
        }
        val url = try {
            val result = ProcessCommand.runCommand("launchctl", "getenv", "CLOUD_CODE_URL")
            if (result.isSuccess && result.outputTrimmed.isNotEmpty()) {
                result.outputTrimmed
            } else {
                null
            }
        } catch (error: Exception) {
            null
        }
        cachedEnvUrl = url
        cachedEnvTime = now
        return url
    }
}
