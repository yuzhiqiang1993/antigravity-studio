package com.yuzhiqiang.antigravity.session.ui.components

import com.yuzhiqiang.antigravity.session.data.source.SessionTitleGenerator

/**
 * 格式化字节数大小为紧凑人类可读字符串 (B / KB / MB / GB)
 */
fun formatBytes(bytes: Long): String {
    if (bytes <= 0L) return "0 B"
    val units = arrayOf("B", "KB", "MB", "GB", "TB")
    var value = bytes.toDouble()
    var unitIndex = 0
    while (value >= 1024.0 && unitIndex < units.lastIndex) {
        value /= 1024.0
        unitIndex++
    }
    return if (unitIndex == 0) "$bytes B" else "${(value * 10).toLong() / 10.0} ${units[unitIndex]}"
}

/**
 * 防御性会话标题清洗：全面基于 SessionTitleGenerator 清洗各类 XML/系统标签，
 * 杜绝裸 XML 标签在 UI 界面裸露呈现，空标题优雅回退。
 */
fun cleanDisplayTitle(
    rawTitle: String,
    sessionId: String,
    language: com.yuzhiqiang.antigravity.i18n.AppLanguage = com.yuzhiqiang.antigravity.i18n.I18nManager.currentLanguage
): String {
    val cleaned = SessionTitleGenerator.cleanRawPrompt(rawTitle)
    val formatted = SessionTitleGenerator.formatCleanTitle(cleaned)
    val fallback = if (language == com.yuzhiqiang.antigravity.i18n.AppLanguage.ZH_CN) "研发任务 ${sessionId.take(8)}" else "Dev Task ${sessionId.take(8)}"
    return formatted.ifBlank { fallback }
}

/**
 * 路径紧凑格式化（将长用户根目录替换为 ~，便于在桌面紧凑空间中展示）
 */
fun formatDisplayPath(rawPath: String): String {
    val clean = rawPath.removePrefix("file://")
    val userHome = System.getProperty("user.home") ?: ""
    return if (userHome.isNotBlank() && clean.startsWith(userHome)) {
        "~" + clean.substring(userHome.length)
    } else {
        clean
    }
}

/**
 * 格式化会话活跃耗时（毫秒跨度 -> 紧凑文字，如 "12m", "1h 24m", "45s"）
 */
fun formatDuration(durationMillis: Long): String {
    if (durationMillis <= 0L) return "< 1m"
    val seconds = durationMillis / 1000L
    val minutes = seconds / 60L
    val hours = minutes / 60L
    val days = hours / 24L

    return when {
        days > 0 -> "${days}d ${hours % 24}h"
        hours > 0 -> "${hours}h ${minutes % 60}m"
        minutes > 0 -> "${minutes}m"
        else -> "${seconds.coerceAtLeast(1)}s"
    }
}
