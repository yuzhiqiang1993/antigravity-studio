package com.yuzhiqiang.antigravity.session.data.source

import java.net.URLDecoder

/**
 * 工作区路径解析与归一化工具类
 */
object WorkspacePathUtils {

    /**
     * 规范化并清洗工作区路径：
     * 1. 保护 `+` 符号避免被 URLDecoder 误替换为空格（如 C++、ssh-remote+host）；
     * 2. 剥离 file:// 协议与 localhost/ 前缀；
     * 3. 统一正反斜杠；
     * 4. 纠正 Windows 盘符前导多余斜杠（如 /C:/ -> C:/）；
     * 5. 去除末尾斜杠。
     */
    fun sanitizeWorkspacePath(rawUri: String): String {
        if (rawUri.isBlank()) return ""
        var cleaned = rawUri.trim()
        if (cleaned.startsWith("file://", ignoreCase = true)) {
            cleaned = cleaned.substring(7)
            if (cleaned.startsWith("localhost/")) {
                cleaned = cleaned.substring(9)
            }
        }
        try {
            // 保护加号不被 URLDecoder 误转为空格
            val safe = cleaned.replace("+", "%2B")
            cleaned = URLDecoder.decode(safe, "UTF-8")
        } catch (_: Throwable) {}

        cleaned = cleaned.replace('\\', '/')

        // 对齐 Windows 盘符如 /C:/foo -> C:/foo
        if (cleaned.length >= 3 && cleaned[0] == '/' && cleaned[1].isLetter() && cleaned[2] == ':') {
            cleaned = cleaned.substring(1)
        }

        return cleaned.trimEnd('/')
    }

    const val UNCATEGORIZED_WORKSPACE_KEY = "未归类工作区"

    /**
     * 对齐 Cockpit 分组 Key 归一化逻辑：
     * 抹平大小写盘符差异与尾部斜杠，保证同一项目的分组 Key 绝对稳定。
     */
    fun normalizeWorkspaceKey(raw: String): String {
        val sanitized = sanitizeWorkspacePath(raw)
        if (sanitized.isBlank()) return UNCATEGORIZED_WORKSPACE_KEY
        var normalized = sanitized
        if (normalized.length >= 2 && normalized[1] == ':' && (normalized[0] in 'a'..'z' || normalized[0] in 'A'..'Z')) {
            normalized = normalized.replaceFirstChar { it.lowercase() }
        }
        return normalized.ifBlank { UNCATEGORIZED_WORKSPACE_KEY }
    }
}
