package com.yuzhiqiang.antigravity.proxy.activity

import io.ktor.server.application.*
import io.ktor.server.request.*

object ClientSourceDetector {
    const val CLIENT_IDE = "Antigravity IDE"
    const val CLIENT_APP = "Antigravity 2.0"
    const val CLIENT_APP_LEGACY = "Antigravity App"
    const val CLIENT_CLI = "Antigravity CLI"
    const val CLIENT_VSCODE = "VS Code"
    const val CLIENT_PLUGIN = "Cockpit Plugin"
    const val CLIENT_JETBRAINS = "JetBrains"
    const val CLIENT_ZED = "Zed"
    const val CLIENT_XCODE = "Xcode"
    const val CLIENT_UNKNOWN = "Unknown Client"

    fun detect(call: ApplicationCall, sessionId: String? = null, remotePort: Int? = null): String {
        val explicitClient = call.request.header("X-Antigravity-Client")
            ?: call.request.header("X-Client-Type")
            ?: call.request.header("X-Client-Name")
        val effectivePort = remotePort ?: runCatching { call.request.local.remotePort }.getOrNull()
        return detect(
            explicitClient = explicitClient,
            userAgent = call.request.header("User-Agent"),
            hasCodeiumCsrfToken = call.request.header("x-codeium-csrf-token") != null,
            sessionId = sessionId,
            remotePort = effectivePort
        )
    }

    private val sessionSourceCache = java.util.concurrent.ConcurrentHashMap<String, String>()

    fun rememberSessionSource(sessionId: String?, source: String) {
        if (!sessionId.isNullOrBlank() && source.isNotBlank() && source != CLIENT_UNKNOWN) {
            sessionSourceCache[sessionId.trim().lowercase()] = source
        }
    }

    fun getSessionSource(sessionId: String?): String? {
        if (sessionId.isNullOrBlank()) return null
        return sessionSourceCache[sessionId.trim().lowercase()]
    }

    fun clearSessionCache() {
        sessionSourceCache.clear()
    }

    internal fun detect(
        explicitClient: String?,
        userAgent: String?,
        hasCodeiumCsrfToken: Boolean = false,
        sessionId: String? = null,
        remotePort: Int? = null
    ): String {
        val result = detectInternal(
            explicitClient = explicitClient,
            userAgent = userAgent,
            hasCodeiumCsrfToken = hasCodeiumCsrfToken,
            sessionId = sessionId,
            remotePort = remotePort
        )
        if (!sessionId.isNullOrBlank() && result != CLIENT_UNKNOWN) {
            rememberSessionSource(sessionId, result)
        }
        return result
    }

    private fun detectInternal(
        explicitClient: String?,
        userAgent: String?,
        hasCodeiumCsrfToken: Boolean = false,
        sessionId: String? = null,
        remotePort: Int? = null
    ): String {
        // 1. 显式客户端声明（最高优先级）
        explicitClient?.trim()?.takeIf { it.isNotEmpty() }?.let { client ->
            return normalizeExplicitClient(client)
        }

        val normalizedUserAgent = userAgent?.trim().orEmpty()
        val lowerUserAgent = normalizedUserAgent.lowercase()

        // 2. 官方标准子系统非歧义 UA 正向精准匹配
        if (lowerUserAgent.isNotEmpty()) {
            when {
                lowerUserAgent.contains("antigravity/cockpit/") ||
                        lowerUserAgent.contains("antigravity-cockpit") -> return CLIENT_PLUGIN

                lowerUserAgent.contains("antigravity/cli/") ||
                        lowerUserAgent.contains("antigravity-cli") -> return CLIENT_CLI

                lowerUserAgent.contains("vscode") ||
                        lowerUserAgent.contains("visual_studio_code") -> return CLIENT_VSCODE

                lowerUserAgent.contains("jetbrains") ||
                        lowerUserAgent.contains("intellij") -> return CLIENT_JETBRAINS

                lowerUserAgent.contains("zed") -> return CLIENT_ZED

                lowerUserAgent.contains("xcode") -> return CLIENT_XCODE

                lowerUserAgent.contains("antigravity/ide/") ||
                        lowerUserAgent.contains("antigravity-ide") ||
                        lowerUserAgent.contains("codeium") ||
                        hasCodeiumCsrfToken ||
                        OFFICIAL_IDE_NODE_CLIENT_REGEX.containsMatchIn(normalizedUserAgent) -> return CLIENT_IDE
            }
        }

        // 3. 歧义客户端（包含 antigravity/hub/、antigravity-app 等）或未命中明确 UA 的客户端：
        // 优先利用本地 TCP Socket 临时端口反查发起端真实活动进程（100% 物理级精准区分 VS Code 与 Antigravity 2.0，且前瞻性支持多宿主）
        val isHubOrAppUa = lowerUserAgent.contains("antigravity/hub/") ||
                lowerUserAgent.contains("antigravity-app") ||
                lowerUserAgent.contains("antigravityapp")

        if (remotePort != null && remotePort > 0) {
            val resolvedFromPort = PortHostTracker.resolveClient(remotePort)
            if (!resolvedFromPort.isNullOrBlank() && resolvedFromPort != CLIENT_UNKNOWN) {
                return resolvedFromPort
            }
        }

        // 4. 若端口反查未命中（如连接已断开或并发时序）：
        // 4.1 优先使用内存中的会话粘性缓存（确保同一 Session 内来源绝对稳固，不来回跳变）
        if (!sessionId.isNullOrBlank()) {
            val cachedSource = getSessionSource(sessionId)
            if (!cachedSource.isNullOrBlank()) {
                return cachedSource
            }
        }

        // 4.2 检查 sessionId 文件特征兜底判断是否属于 VS Code 扩展会话
        if (!sessionId.isNullOrBlank() && isVsCodeSession(sessionId)) {
            return CLIENT_VSCODE
        }

        // 4.3 针对歧义的 hub/app UA 回退
        if (isHubOrAppUa) {
            return CLIENT_APP
        }

        // 5. 真实提取首段标识（如 curl/8.7, custom-agent/1.0 等），诚实呈现为独立来源
        if (normalizedUserAgent.isNotEmpty()) {
            return normalizedUserAgent.substringBefore(' ').take(MAX_FALLBACK_LENGTH)
        }

        return CLIENT_UNKNOWN
    }

    fun isVsCodeSession(sessionId: String?): Boolean {
        if (sessionId.isNullOrBlank()) return false
        val cleanId = sessionId.trim().lowercase()
        return runCatching {
            com.yuzhiqiang.antigravity.session.data.source.IdeSessionStorageHelper
                .loadVsCodeExtensionSessionIds()
                .contains(cleanId)
        }.getOrDefault(false)
    }

    private fun normalizeExplicitClient(client: String): String {
        val lower = client.lowercase()
        return when {
            lower.containsClientToken("cockpit") ||
                    lower.containsClientToken("plugin") -> CLIENT_PLUGIN

            lower.contains("vscode") ||
                    lower.contains("visual_studio_code") -> CLIENT_VSCODE

            lower.containsClientToken("jetbrains") ||
                    lower.containsClientToken("intellij") ||
                    lower.containsClientToken("idea") ||
                    lower.containsClientToken("pycharm") -> CLIENT_JETBRAINS

            lower.containsClientToken("zed") -> CLIENT_ZED

            lower.containsClientToken("xcode") -> CLIENT_XCODE

            lower.containsClientToken("ide") -> CLIENT_IDE

            lower.containsClientToken("app") ||
                    lower.containsClientToken("hub") ||
                    lower.containsClientToken("desktop") ||
                    lower.containsClientToken("electron") -> CLIENT_APP

            lower.containsClientToken("cli") ||
                    lower.containsClientToken("agy") ||
                    lower.containsClientToken("terminal") -> CLIENT_CLI

            else -> client
        }
    }

    private fun String.containsClientToken(token: String): Boolean {
        return split(NON_ALPHANUMERIC_REGEX).any { it == token }
    }

    private const val MAX_FALLBACK_LENGTH = 64
    private val NON_ALPHANUMERIC_REGEX = Regex("[^a-z0-9]+")
    private val OFFICIAL_IDE_NODE_CLIENT_REGEX = Regex("""^antigravity/\d+(\.\d+)+.*google-api-nodejs-client""", RegexOption.IGNORE_CASE)
}


