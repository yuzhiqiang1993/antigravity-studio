package com.yuzhiqiang.antigravity.session.domain.model

import androidx.compose.runtime.Immutable
import kotlinx.serialization.Serializable

/** 会话所属客户端来源类型 */
enum class SessionSourceType {
    IDE,
    STANDALONE_APP,
    CLI,
    VSCODE,
    INTELLIJ_IDEA,
    ANDROID_STUDIO,
    XCODE,
    ZED,
    JETBRAINS,
    ACP,
    @Deprecated("Use VSCODE instead")
    VSCODE_EXTENSION;

    companion object {
        fun fromStringOrNull(value: String?): SessionSourceType? {
            if (value.isNullOrBlank()) return null
            val normalized = value.trim().lowercase()
                .replace(Regex("""[\s\-_]+"""), "_")

            return when (normalized) {
                // STANDALONE_APP (Antigravity 2.0 / App / AgyHub)
                "standalone_app", "standalone", "app",
                "antigravity", "antigravity_2.0", "antigravity2.0", "antigravity_2", "antigravity2", "antigravity_2_0",
                "antigravity_app", "antigravityapp",
                "agyhub", "agy_hub", "hub" -> STANDALONE_APP

                // CLI
                "cli", "antigravity_cli", "antigravitycli",
                "agy", "terminal" -> CLI

                // IDE
                "ide", "antigravity_ide", "antigravityide",
                "cockpit", "cockpit_plugin", "plugin" -> IDE

                // VSCODE
                "vscode", "vs_code", "visual_studio_code", "visual_studio", "visualstudio",
                "extension", "vscode_extension",
                "cursor", "windsurf", "vscodium", "codium", "code" -> VSCODE

                // ANDROID STUDIO
                "android_studio", "androidstudio", "android-studio", "as" -> ANDROID_STUDIO

                // INTELLIJ IDEA
                "intellij", "idea", "intellij_idea", "intellijidea" -> INTELLIJ_IDEA

                // XCODE
                "xcode", "xcode_app", "xcodeapp" -> XCODE

                // ZED
                "zed", "zed_editor", "zededitor" -> ZED

                // JETBRAINS (通用 / 其他 JetBrains IDE)
                "jetbrains", "jet_brains",
                "webstorm", "pycharm",
                "clion", "goland", "rider", "rubymine", "appcode", "fleet",
                "rustrover", "rust_rover", "datagrip", "data_grip", "phpstorm", "php_storm", "aqua" -> JETBRAINS

                // ACP
                "acp", "acp_agent", "acp_agents" -> ACP

                else -> null
            }
        }

        fun fromString(value: String?, fallback: SessionSourceType = IDE): SessionSourceType =
            fromStringOrNull(value) ?: fallback
    }
}

/**
 * 校验逻辑会话来源与物理存储数据源类型的物理兼容性。
 * 例如：
 * - 物理存储在 STANDALONE_APP (~/.gemini/antigravity) 的会话只能是 STANDALONE_APP 或 VSCODE/VSCODE_EXTENSION；
 * - 物理存储在 CLI (~/.gemini/antigravity-cli) 的会话只能是 CLI；
 * - 物理存储在 IDE (~/.gemini/antigravity-ide) 的会话只能是 IDE；
 * - 物理存储在 ACP (~/.gemini/antigravity-acp) 的会话是 ACP 宿主系列：INTELLIJ_IDEA, ANDROID_STUDIO, XCODE, ZED, JETBRAINS, ACP。
 */
@Suppress("DEPRECATION")
fun SessionSourceType.isCompatibleWith(physicalSourceType: SessionSourceType): Boolean {
    val mappedPhysical = when (this) {
        SessionSourceType.VSCODE,
        SessionSourceType.VSCODE_EXTENSION -> SessionSourceType.STANDALONE_APP
        SessionSourceType.INTELLIJ_IDEA,
        SessionSourceType.ANDROID_STUDIO,
        SessionSourceType.XCODE,
        SessionSourceType.JETBRAINS,
        SessionSourceType.ZED,
        SessionSourceType.ACP -> SessionSourceType.ACP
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
        "zed", "zed_editor",
        "acp" -> true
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
        SessionSourceType.ACP -> "ACP"
    }
}

/** 排序规则模式（最近更新 / 交互最多 / 按标题） */
enum class SessionSortOrder {
    RECENT,         // 最近更新
    INTERACTIONS,   // 交互最多 (步数倒序)
    TITLE           // 按标题字母序
}

/** 自定义筛选与清理规则 */
data class SessionCleanupRule(
    val inactiveDaysEnabled: Boolean = false,
    val inactiveDays: Int = 30,
    val lowInteractionEnabled: Boolean = false,
    val maxInteractions: Int = 3,
    val abnormalEnabled: Boolean = false
) {
    val isCustomActive: Boolean get() = inactiveDaysEnabled || lowInteractionEnabled || abnormalEnabled
}

/** 步骤类型代码及整型代码映射 */
enum class StepType(val rawCode: Int) {
    USER_INPUT(14),
    PLANNER_RESPONSE(1),
    RUN_COMMAND(2),
    CODE_ACTION(3),
    VIEW_FILE(4),
    CONVERSATION_HISTORY(5),
    KNOWLEDGE_ARTIFACTS(6),
    CHECKPOINT(7),
    EPHEMERAL_MESSAGE(8),
    ERROR_MESSAGE(9),
    GREP_SEARCH(10),
    LIST_DIRECTORY(11),
    UNKNOWN(-1);

    companion object {
        private val codeMap = entries.associateBy { it.rawCode }
        private val nameMap = entries.associateBy { it.name }

        fun fromRawCode(code: Int): StepType = codeMap[code] ?: UNKNOWN

        fun fromRaw(raw: String): StepType {
            val normalized = raw.removePrefix("CORTEX_STEP_TYPE_")
            return nameMap[normalized] ?: UNKNOWN
        }
    }
}

/** 会话元数据轻量模型（L1 常驻内存与列表呈现） */
@Immutable
@Serializable
data class SessionSummary(
    val id: String,
    val title: String,
    val sourceType: SessionSourceType,
    val workspacePath: String,
    val workspaceName: String,
    val stepCount: Int,
    val totalTokens: Long = 0L,
    val updatedAtEpochMillis: Long,
    val createdAtEpochMillis: Long,
    val sizeBytes: Long = 0L,
    val isAbnormal: Boolean = false,
    val isPinned: Boolean = false,
    val isSubagent: Boolean = false,
    val workspacePaths: List<String> = emptyList(),
    val brainPath: String = "",
    val hostDetail: String? = null,
    val isRelay: Boolean = false
)

/**
 * 依据会话 ID 与脑图绝对路径生成标准复制文案（严格对齐 Cockpit 插件规范：id (路径: brainPath)）
 */
fun buildConversationCopyText(id: String, brainPath: String? = null): String {
    return if (!brainPath.isNullOrBlank()) {
        "$id (路径: $brainPath)"
    } else {
        id
    }
}

val SessionSummary.copyText: String
    get() = buildConversationCopyText(id, brainPath)


/** 按路径分组的模型 */
@Immutable
data class SessionGroup(
    val groupKey: String,
    val label: String,
    val fullPath: String,
    val items: List<SessionSummary>,
    val totalSizeBytes: Long,
    val isExpanded: Boolean = true
)

/** 消息角色分类 */
enum class MessageRole {
    USER,
    ASSISTANT,
    SYSTEM,
    TOOL_EXECUTION
}

/** 单条会话交互消息或执行步骤明细 */
@Immutable
@Serializable
data class SessionMessage(
    val id: String,
    val stepIndex: Int,
    val stepType: StepType,
    val role: MessageRole,
    val label: String,
    val content: String,
    val secondaryOutput: String? = null,
    val modelName: String? = null,
    val inputTokens: Long = 0L,
    val outputTokens: Long = 0L,
    val timestampEpochMillis: Long = 0L,
    val isError: Boolean = false
)

/** 完整会话详情 */
@Immutable
data class SessionDetail(
    val summary: SessionSummary,
    val messages: List<SessionMessage>,
    val hasMoreSteps: Boolean = false,
    val loadedAtEpochMillis: Long = System.currentTimeMillis()
)

/** 列表筛选与多维条件（已移除仅插件生效的当前项目范围，支持独立项目过滤） */
@Immutable
data class SessionFilter(
    val query: String = "",
    val sourceType: SessionSourceType? = null,
    val selectedWorkspace: String? = null, // null 代表全部项目
    val groupByPath: Boolean = false,
    val sortOrder: SessionSortOrder = SessionSortOrder.RECENT,
    val cleanupRule: SessionCleanupRule = SessionCleanupRule()
)

/** 全文搜索匹配结果 */
@Immutable
data class SearchMatch(
    val sessionId: String,
    val sessionTitle: String,
    val matchedStepIndex: Int,
    val role: MessageRole,
    val snippetWithHighlight: String,
    val timestampEpochMillis: Long
)
