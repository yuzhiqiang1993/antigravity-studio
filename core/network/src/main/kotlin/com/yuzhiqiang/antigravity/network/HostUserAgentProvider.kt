package com.yuzhiqiang.antigravity.network

import java.io.File
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference

/**
 * 宿主环境 User-Agent 动态解析与分发中心。
 *
 * 核心目标与能力：
 * 1. 动态感知：优先从当前系统安装的实际 Antigravity 宿主（Antigravity 2.0 / CLI / IDE）元数据中动态解析真实版本号；
 * 2. 统一收敛：消除全工程分散在各业务模块（CatalogProbe、Quota、Title、Claude、Wake）中的硬编码 UA 常量；
 * 3. 灵活解耦：支持外部通过 [versionResolver] 显式注入宿主探测能力，单测或无宿主环境提供稳定安全的基线兜底；
 * 4. 极致性能：解析结果带 TTL（默认 5 分钟）内存缓存，零高频 I/O 损耗，且支持在宿主更新或配置切换时实时 [refresh]。
 */
object HostUserAgentProvider {

    const val DEFAULT_FALLBACK_VERSION = "2.23.1"
    private const val DEFAULT_CHROME_VERSION = "132.0.6834.160"
    private const val DEFAULT_ELECTRON_VERSION = "39.2.3"
    private const val CACHE_TTL_MS = 5 * 60 * 1000L // 5 分钟自动更新检测

    @Volatile
    var versionResolver: (() -> String?)? = null

    private val cachedVersion = AtomicReference<String?>(null)
    private val cachedUserAgent = AtomicReference<String?>(null)
    private val cacheExpiry = AtomicLong(0L)

    /**
     * 获取当前生效的宿主版本号（如 "2.23.1"）。
     */
    fun getInstalledHostVersion(): String {
        val now = System.currentTimeMillis()
        val cached = cachedVersion.get()
        if (cached != null && now < cacheExpiry.get()) {
            return cached
        }

        val resolved = resolveHostVersionInternal()
        cachedVersion.set(resolved)
        cacheExpiry.set(now + CACHE_TTL_MS)
        return resolved
    }

    /**
     * 获取标准格式的 User-Agent 字符串。
     * 例如："Antigravity/2.23.1 Chrome/132.0.6834.160 Electron/39.2.3"
     */
    fun getUserAgent(): String {
        val now = System.currentTimeMillis()
        val cachedUa = cachedUserAgent.get()
        if (cachedUa != null && now < cacheExpiry.get()) {
            return cachedUa
        }

        val version = getInstalledHostVersion()
        val ua = "Antigravity/$version Chrome/$DEFAULT_CHROME_VERSION Electron/$DEFAULT_ELECTRON_VERSION"
        cachedUserAgent.set(ua)
        return ua
    }

    /**
     * 清理缓存，触发下一轮动态探测。
     */
    fun refresh() {
        cachedVersion.set(null)
        cachedUserAgent.set(null)
        cacheExpiry.set(0L)
    }

    private fun resolveHostVersionInternal(): String {
        // 1. 优先调用外部注册的高阶解析器（例如 HostModule 注入的宿主探测器）
        try {
            versionResolver?.invoke()?.takeIf { it.isNotBlank() }?.let { return it.trim() }
        } catch (_: Throwable) {
        }

        // 2. 自包含快速轻量嗅探（macOS / Windows 标准安装路径）
        try {
            quickSniffInstalledVersion()?.takeIf { it.isNotBlank() }?.let { return it.trim() }
        } catch (_: Throwable) {
        }

        // 3. 安全基线兜底
        return DEFAULT_FALLBACK_VERSION
    }

    private fun quickSniffInstalledVersion(): String? {
        val osName = System.getProperty("os.name", "").lowercase()
        val userHome = System.getProperty("user.home", "")

        if (osName.contains("mac")) {
            val candidates = listOf(
                File("/Applications/Antigravity.app/Contents/Info.plist"),
                File("$userHome/Applications/Antigravity.app/Contents/Info.plist"),
                File("/Applications/Antigravity App.app/Contents/Info.plist"),
                File("$userHome/Applications/Antigravity App.app/Contents/Info.plist"),
                File("/Applications/Antigravity IDE.app/Contents/Info.plist")
            )
            for (plist in candidates) {
                if (plist.exists() && plist.isFile) {
                    val content = runCatching { plist.readText() }.getOrNull() ?: continue
                    val match = Regex("<key>CFBundleShortVersionString</key>\\s*<string>([^<]+)</string>").find(content)
                        ?: Regex("<key>CFBundleVersion</key>\\s*<string>([^<]+)</string>").find(content)
                    if (match != null) {
                        val ver = match.groupValues[1].trim()
                        if (ver.isNotEmpty()) return ver
                    }
                }
            }
        } else if (osName.contains("win")) {
            val localAppData = System.getenv("LOCALAPPDATA") ?: "$userHome/AppData/Local"
            val programFiles = System.getenv("ProgramFiles") ?: "C:\\Program Files"
            val candidates = listOf(
                File(localAppData, "Programs/Antigravity/resources/app/package.json"),
                File(programFiles, "Antigravity/resources/app/package.json"),
                File(localAppData, "Programs/antigravity/resources/app/package.json"),
                File(programFiles, "antigravity/resources/app/package.json"),
                File(localAppData, "Programs/Antigravity IDE/resources/app/package.json"),
                File(programFiles, "Antigravity IDE/resources/app/package.json")
            )
            for (pkg in candidates) {
                if (pkg.exists() && pkg.isFile) {
                    val content = runCatching { pkg.readText() }.getOrNull() ?: continue
                    val match = Regex("\"version\"\\s*:\\s*\"([^\"]+)\"").find(content)
                    if (match != null) {
                        val ver = match.groupValues[1].trim()
                        if (ver.isNotEmpty()) return ver
                    }
                }
            }
        }
        return null
    }
}
