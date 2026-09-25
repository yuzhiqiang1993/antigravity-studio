package com.yuzhiqiang.antigravity.host.macos

import com.yuzhiqiang.antigravity.core.platform.ProcessCommand

object MacHostManager {

    /** 写入当前 macOS 登录会话的 CLOUD_CODE_URL。 */
    fun setEnvironmentUrl(endpoint: String): Boolean {
        return try {
            ProcessCommand.runCommand("launchctl", "setenv", "CLOUD_CODE_URL", endpoint).isSuccess
        } catch (error: Exception) {
            false
        }
    }

    /** 删除当前 macOS 登录会话的 CLOUD_CODE_URL。 */
    fun unsetEnvironmentUrl(): Boolean {
        return try {
            ProcessCommand.runCommand("launchctl", "unsetenv", "CLOUD_CODE_URL").isSuccess || getEnvironmentUrl() == null
        } catch (error: Exception) {
            false
        }
    }

    /** 读取当前 macOS 登录会话的 CLOUD_CODE_URL。 */
    fun getEnvironmentUrl(): String? {
        return try {
            val result = ProcessCommand.runCommand("launchctl", "getenv", "CLOUD_CODE_URL")
            if (result.isSuccess && result.outputTrimmed.isNotEmpty()) {
                result.outputTrimmed
            } else {
                null
            }
        } catch (error: Exception) {
            null
        }
    }
}

