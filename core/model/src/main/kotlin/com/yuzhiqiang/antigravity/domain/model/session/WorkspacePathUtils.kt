package com.yuzhiqiang.antigravity.domain.model.session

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
        if (cleaned.any { it < ' ' || it.code == 127 }) {
            cleaned = cleaned.filter { it >= ' ' && it.code != 127 }.trim()
        }
        if (cleaned.isBlank()) return ""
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

    /**
     * 将本地路径或已有 URI 转换为合规的标准 file:// 协议 URI（遵循 RFC 8089 规范）：
     * 1. 保持 vscode-remote://、ssh:// 等远程协议原样；
     * 2. 对本地路径统一清洗；
     * 3. 针对 Unix/macOS 路径（如 /Users/foo）生成 3 个斜杠：file:///Users/foo；
     * 4. 针对 Windows 盘符路径（如 C:/foo）生成 3 个斜杠：file:///C:/foo（杜绝 2 个斜杠被 VS Code 误判为 UNC 共享主机名）。
     */
    fun toFileUri(path: String): String {
        if (path.isBlank()) return ""
        val trimmed = path.trim()
        if (trimmed.startsWith("vscode-remote://", ignoreCase = true) ||
            trimmed.startsWith("ssh://", ignoreCase = true)
        ) {
            return trimmed
        }
        val sanitized = sanitizeWorkspacePath(trimmed)
        if (sanitized.isBlank()) return ""
        return if (sanitized.startsWith("/")) "file://$sanitized" else "file:///$sanitized"
    }

    /** 仅按路径字符提取末段，同时支持正反斜杠；根目录没有文件名。 */
    fun fileName(path: String): String {
        val normalized = path.replace('\\', '/').trimEnd('/')
        if (normalized.length == 2 && normalized[0].isLetter() && normalized[1] == ':') return ""
        return normalized.substringAfterLast('/')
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

    /**
     * 路径紧凑格式化（将长用户根目录替换为 ~，便于在紧凑空间中展示）
     */
    fun formatDisplayPath(rawPath: String, rawUserHome: String): String {
        val clean = sanitizeWorkspacePath(rawPath)
        val userHome = rawUserHome.replace('\\', '/').trimEnd('/')
        return if (userHome.isNotBlank() && clean.startsWith(userHome, ignoreCase = true)) {
            "~" + clean.substring(userHome.length)
        } else {
            clean
        }
    }
}
