package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.domain.model.resolveEffectiveClientSource

internal fun ActivityLog.clientKind(): ActivityClientKind {
    val src = resolveEffectiveClientSource()
    if (src.isEmpty() || src == "Unknown Client") return ActivityClientKind.OTHER

    val lower = src.lowercase()
    if ("vscode" in lower || "vs code" in lower) return ActivityClientKind.VSCODE

    var i = 0
    val len = src.length
    while (i < len) {
        while (i < len && !src[i].isLetterOrDigit()) i++
        val start = i
        while (i < len && src[i].isLetterOrDigit()) i++
        if (start < i) {
            val token = src.substring(start, i).lowercase()
            when (token) {
                "cockpit", "plugin" -> return ActivityClientKind.PLUGIN
                "ide", "codeium" -> return ActivityClientKind.IDE
                "cli", "agy", "terminal" -> return ActivityClientKind.CLI
                "app", "hub", "desktop", "electron", "2" -> return ActivityClientKind.APP
            }
        }
    }
    return ActivityClientKind.OTHER
}

internal fun ActivityLog.isAiChatRequest(): Boolean {
    if (compressionState == ContextCompressionState.TERMINAL_CLASSIFIER ||
        compressionState == ContextCompressionState.TITLE_GENERATION ||
        compressionState == ContextCompressionState.WEB_SEARCH
    ) {
        return false
    }
    val clean = cleanEndpointDisplayPath(path).lowercase()
    return clean.contains("streamgeneratecontent") ||
            clean.contains("generatecontent") ||
            clean.contains("completecode") ||
            clean.contains("inlinecompletion") ||
            clean.contains("getcompletions") ||
            clean.contains("chat")
}

internal fun ActivityLog.routeKey(): String {
    val provider = providerName
    return when {
        isOfficialPassthrough -> OFFICIAL_ROUTE_KEY
        provider.isNullOrBlank() -> UNKNOWN_ROUTE_KEY
        else -> provider.trim()
    }
}
