package com.yuzhiqiang.antigravity.domain.model

import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType
import com.yuzhiqiang.antigravity.domain.model.session.displayName

/** 展示归属与登录凭据归属分开，第三方编辑器不冒充官方宿主。 */
private val SOURCE_TOKENS = Regex("[^a-z0-9]+")
private val PLUGIN_TOKENS = setOf("cockpit", "plugin")
private val SOURCE_SEPARATORS = Regex("""[\s_-]+""")

private fun normalizeSource(value: String): String = value.lowercase().replace(SOURCE_SEPARATORS, "_")

data class ActivityClientSource(val type: SessionSourceType?, val rawName: String) {
    val isPlugin: Boolean get() = type == SessionSourceType.IDE && rawName.lowercase().split(SOURCE_TOKENS).any { it in PLUGIN_TOKENS }
    val displayName: String get() = when {
        isPlugin -> "Cockpit Plugin"
        type == SessionSourceType.STANDALONE_APP -> "Antigravity 2.0"
        type == SessionSourceType.CLI -> "Antigravity CLI"
        type == SessionSourceType.VSCODE -> "VS Code"
        type == SessionSourceType.IDE -> "Antigravity IDE"
        type == SessionSourceType.JETBRAINS -> when (normalizeSource(rawName)) {
            "pycharm" -> "PyCharm"
            "webstorm" -> "WebStorm"
            else -> type.displayName()
        }
        else -> type?.displayName() ?: rawName
    }
    val hostType: HostType? get() = when (type) {
        SessionSourceType.STANDALONE_APP -> HostType.APP
        SessionSourceType.VSCODE -> HostType.EXTENSION
        SessionSourceType.CLI -> HostType.CLI
        SessionSourceType.IDE -> HostType.IDE
        else -> null
    }
    val usesAppCliCredentials: Boolean? get() = when (type) {
        SessionSourceType.STANDALONE_APP, SessionSourceType.VSCODE, SessionSourceType.CLI -> true
        null -> null
        else -> false
    }
}

fun resolveActivityClientSource(value: String?): ActivityClientSource {
    val raw = value?.trim()?.takeIf { it.isNotEmpty() } ?: "Unknown Client"
    val tokens = raw.lowercase().split(SOURCE_TOKENS).toSet()
    val type = SessionSourceType.fromStringOrNull(raw) ?: when {
        normalizeSource(raw) == "antigravity_extension" -> SessionSourceType.VSCODE
        "cockpit" in tokens -> SessionSourceType.IDE
        "vscode" in tokens || normalizeSource(raw).contains("visual_studio_code") -> SessionSourceType.VSCODE
        "intellij" in tokens || "idea" in tokens -> SessionSourceType.INTELLIJ_IDEA
        tokens.any { it in setOf("jetbrains", "pycharm", "webstorm") } -> SessionSourceType.JETBRAINS
        "zed" in tokens -> SessionSourceType.ZED
        "xcode" in tokens -> SessionSourceType.XCODE
        "plugin" in tokens || "ide" in tokens -> SessionSourceType.IDE
        tokens.any { it in setOf("app", "hub", "desktop", "electron") } -> SessionSourceType.STANDALONE_APP
        tokens.any { it in setOf("cli", "agy", "terminal") } -> SessionSourceType.CLI
        else -> null
    }
    return ActivityClientSource(type, raw)
}

fun ActivityLog.resolvedClientSource(): ActivityClientSource = resolveActivityClientSource(clientSource)

/** 只展示真实生成链路；目录、探针和后台辅助请求使用同一准入条件。 */
fun ActivityLog.isTopologyGenerationRequest(): Boolean {
    if (!method.equals("POST", ignoreCase = true)) return false
    if (compressionState in setOf(ContextCompressionState.TITLE_GENERATION,
            ContextCompressionState.TERMINAL_CLASSIFIER, ContextCompressionState.WEB_SEARCH,
            ContextCompressionState.COMPRESSION_TASK)) return false
    val endpoint = path.substringBefore('?').trimEnd('/').substringAfterLast('/').substringAfterLast(':').lowercase()
    return endpoint in setOf("chat", "completions", "responses", "messages", "generatecontent",
        "streamgeneratecontent", "completecode", "inlinecompletion", "getcompletions")
}
