package com.yuzhiqiang.antigravity.session.domain.model

/**
 * 校验逻辑会话来源与物理存储数据源类型的物理兼容性。
 * 例如：
 * - 物理存储在 STANDALONE_APP (~/.gemini/antigravity) 的会话只能是 STANDALONE_APP 或 VSCODE/VSCODE_EXTENSION；
 * - 物理存储在 CLI (~/.gemini/antigravity-cli) 的会话只能是 CLI；
 * - 物理存储在 IDE (~/.gemini/antigravity-ide) 的会话只能是 IDE。
 */
@Suppress("DEPRECATION")
fun SessionSourceType.isCompatibleWith(physicalSourceType: SessionSourceType): Boolean {
    val mappedPhysical = when (this) {
        SessionSourceType.VSCODE,
        SessionSourceType.VSCODE_EXTENSION -> SessionSourceType.STANDALONE_APP
        else -> this
    }
    return mappedPhysical == physicalSourceType
}

/** 统一宿主客户端对外的品牌名称规范 */
@Suppress("DEPRECATION")
fun SessionSourceType.displayName(hostDetail: String? = null): String {
    val cleanDetail = hostDetail?.trim()?.takeIf { it.isNotBlank() }
    val isGenericTypeAlias = cleanDetail != null && when (cleanDetail.lowercase().replace(Regex("""[\s\-_]+"""), "_")) {
        "standalone_app", "standalone", "app", "antigravity_app", "antigravity",
        "cli", "antigravity_cli", "agy", "terminal",
        "ide", "antigravity_ide", "cockpit",
        "vscode", "vs_code", "extension", "vscode_extension",
        "intellij", "idea", "intellij_idea", "intellijidea",
        "android_studio", "androidstudio",
        "xcode", "xcode_app",
        "jetbrains", "jet_brains",
        "zed", "zed_editor" -> true
        else -> false
    }

    if (cleanDetail != null && !isGenericTypeAlias) {
        return cleanDetail
    }

    return when (this) {
        SessionSourceType.STANDALONE_APP -> "Antigravity 2.0"
        SessionSourceType.IDE -> "Antigravity IDE"
        SessionSourceType.CLI -> "Antigravity CLI"
        SessionSourceType.VSCODE, SessionSourceType.VSCODE_EXTENSION -> "VS Code"
        SessionSourceType.INTELLIJ_IDEA -> "IntelliJ IDEA"
        SessionSourceType.ANDROID_STUDIO -> "Android Studio"
        SessionSourceType.XCODE -> "Xcode"
        SessionSourceType.ZED -> "Zed"
        SessionSourceType.JETBRAINS -> "JetBrains"
    }
}
