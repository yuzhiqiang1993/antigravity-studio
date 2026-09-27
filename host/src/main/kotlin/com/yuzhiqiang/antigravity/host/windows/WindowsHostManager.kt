package com.yuzhiqiang.antigravity.host.windows

import com.sun.jna.Library
import com.sun.jna.Native
import com.sun.jna.Pointer
import com.sun.jna.WString
import com.sun.jna.ptr.LongByReference
import com.sun.jna.win32.W32APIOptions
import com.yuzhiqiang.antigravity.core.platform.ProcessCommand
import java.util.concurrent.TimeUnit

object WindowsHostManager {

    private const val REG_TIMEOUT_SECONDS = 5L
    private const val BROADCAST_TIMEOUT_MS = 5000

    @Volatile
    private var cachedEnvironmentUrl: String? = null
    @Volatile
    private var lastQueryTimeMs: Long = 0L
    private const val CACHE_TTL_MS = 200L

    internal interface WindowsUser32 : Library {
        fun SendMessageTimeoutW(
            hWnd: Pointer?,
            msg: Int,
            wParam: Pointer?,
            lParam: WString?,
            fuFlags: Int,
            uTimeout: Int,
            lpdwResult: LongByReference?
        ): Long

        companion object {
            val INSTANCE: WindowsUser32? by lazy {
                if (System.getProperty("os.name", "").lowercase().contains("win")) {
                    runCatching {
                        Native.load("user32", WindowsUser32::class.java, W32APIOptions.UNICODE_OPTIONS)
                    }.getOrNull()
                } else {
                    null
                }
            }
        }
    }

    /** 写入 Windows 当前用户的 CLOUD_CODE_URL。 */
    fun setEnvironmentUrl(endpoint: String): Boolean {
        return try {
            // setx 会截断较长值且不会明确写入当前用户注册表；与 byok 一样直接更新 HKCU。
            val result = ProcessCommand.runCommand(
                "reg", "add", "HKCU\\Environment",
                "/v", "CLOUD_CODE_URL",
                "/t", "REG_SZ",
                "/d", endpoint,
                "/f",
                timeoutSeconds = REG_TIMEOUT_SECONDS,
                mergeStderr = true
            )
            val success = result.isSuccess
            if (success) {
                cachedEnvironmentUrl = endpoint
                lastQueryTimeMs = System.currentTimeMillis()
                // 已启动的宿主不会自动读取新环境；异步广播变更供新进程和宿主发现逻辑刷新，不阻塞主流程。
                broadcastEnvironmentChangeAsync()
            }
            success
        } catch (error: Exception) {
            false
        }
    }

    /** 删除 Windows 当前用户的 CLOUD_CODE_URL。 */
    fun unsetEnvironmentUrl(): Boolean {
        return try {
            val result = ProcessCommand.runCommand(
                "reg", "delete", "HKCU\\Environment", "/F", "/V", "CLOUD_CODE_URL",
                timeoutSeconds = REG_TIMEOUT_SECONDS,
                mergeStderr = true
            )
            val success = result.isSuccess || getEnvironmentUrl() == null
            if (success) {
                cachedEnvironmentUrl = null
                lastQueryTimeMs = System.currentTimeMillis()
                broadcastEnvironmentChangeAsync()
            }
            success
        } catch (error: Exception) {
            false
        }
    }

    /** 读取 Windows 当前用户的 CLOUD_CODE_URL。 */
    fun getEnvironmentUrl(): String? {
        val now = System.currentTimeMillis()
        if (now - lastQueryTimeMs < CACHE_TTL_MS) {
            return cachedEnvironmentUrl
        }
        return try {
            val result = ProcessCommand.runCommand(
                "reg", "query", "HKCU\\Environment", "/v", "CLOUD_CODE_URL",
                timeoutSeconds = REG_TIMEOUT_SECONDS,
                mergeStderr = true
            )
            val parsed = if (result.isSuccess) {
                parseCloudCodeUrl(result.output)
            } else {
                null
            }
            cachedEnvironmentUrl = parsed
            lastQueryTimeMs = now
            parsed
        } catch (error: Exception) {
            null
        }
    }

    internal fun parseCloudCodeUrl(output: String): String? {
        return output.lineSequence()
            .firstOrNull { line -> line.contains("CLOUD_CODE_URL", ignoreCase = true) }
            ?.let { line ->
                val parts = line.trim().split(Regex("\\s+"), limit = 3)
                if (parts.size >= 3) {
                    parts[2].trim()
                } else {
                    line.substringAfter("REG_EXPAND_SZ", "")
                        .ifBlank { line.substringAfter("REG_SZ", "") }
                        .trim()
                }
            }
            ?.takeIf { value -> value.isNotEmpty() }
    }

    internal fun broadcastEnvironmentChangeAsync() {
        if (!System.getProperty("os.name", "").lowercase().contains("win")) {
            return
        }
        java.util.concurrent.CompletableFuture.runAsync {
            runCatching {
                val user32 = WindowsUser32.INSTANCE
                if (user32 != null) {
                    val result = LongByReference()
                    // HWND_BROADCAST = 0xffff, WM_SETTINGCHANGE = 0x001A, SMTO_ABORTIFHUNG = 0x0002
                    user32.SendMessageTimeoutW(
                        Pointer.createConstant(0xffffL),
                        0x001A,
                        null,
                        WString("Environment"),
                        0x0002,
                        BROADCAST_TIMEOUT_MS,
                        result
                    )
                } else {
                    ProcessCommand.runCommand(
                        "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command",
                        "\$signature = '[DllImport(\"user32.dll\", CharSet=CharSet.Unicode)] public static extern IntPtr SendMessageTimeout(IntPtr hWnd, uint Msg, UIntPtr wParam, string lParam, uint flags, uint timeout, out UIntPtr result);'; Add-Type -MemberDefinition \$signature -Name NativeMethods -Namespace Win32; \$result = [UIntPtr]::Zero; [Win32.NativeMethods]::SendMessageTimeout([IntPtr]0xffff, 0x001A, [UIntPtr]::Zero, 'Environment', 2, 5000, [ref]\$result) | Out-Null",
                        timeoutSeconds = 5
                    )
                }
            }
        }
    }
}
