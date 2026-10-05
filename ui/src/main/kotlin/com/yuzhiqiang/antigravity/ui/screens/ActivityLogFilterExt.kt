package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.domain.model.resolvedClientSource

internal fun ActivityLog.clientKind(): ActivityClientKind {
    val source = resolvedClientSource()
    return when (source.type) {
        com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType.STANDALONE_APP -> ActivityClientKind.APP
        com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType.CLI -> ActivityClientKind.CLI
        com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType.VSCODE -> ActivityClientKind.VSCODE
        com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType.IDE ->
            if (source.isPlugin)
                ActivityClientKind.PLUGIN else ActivityClientKind.IDE
        else -> ActivityClientKind.OTHER
    }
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
