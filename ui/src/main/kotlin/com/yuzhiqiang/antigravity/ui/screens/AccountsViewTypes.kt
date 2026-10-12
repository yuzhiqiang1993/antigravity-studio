package com.yuzhiqiang.antigravity.ui.screens

/**
 * 账号列表视图模式：网格卡片 (GRID) 或紧凑列表 (LIST)。
 */
/**
 * 账号列表模型族视图 Tab 枚举：Gemini 算力池或 Claude 专享池。
 */
enum class AccountModelTab {
    GEMINI,
    CLAUDE;

    val familyKey: String get() = if (this == GEMINI) "gemini" else "claude"
}

enum class AccountsViewMode {
    GRID,
    LIST
}

/**
 * 账号列表排序维度枚举。
 */
enum class AccountsSortMode {
    DEFAULT,
    CLAUDE_PRIORITY,
    GEMINI_FIVE_HOUR_QUOTA_DESC,
    GEMINI_WEEKLY_QUOTA_DESC,
    GEMINI_FIVE_HOUR_RESET_ASC,
    GEMINI_WEEKLY_RESET_ASC,
    CLAUDE_AVAILABILITY,
    EMAIL_ASC;

    val defaultDirection: AccountsSortDirection
        get() = when (this) {
            DEFAULT, CLAUDE_PRIORITY,
            GEMINI_FIVE_HOUR_QUOTA_DESC, GEMINI_WEEKLY_QUOTA_DESC -> AccountsSortDirection.DESC
            else -> AccountsSortDirection.ASC
        }
}

/**
 * 账号列表排序方向枚举。
 */
enum class AccountsSortDirection {
    ASC,
    DESC;

    val opposite: AccountsSortDirection
        get() = if (this == ASC) DESC else ASC
}

/**
 * 计算账号视图角标文案（若存在搜索查询或标签过滤则显示 "匹配数/总数"，否则显示 "总数"）。
 */
fun calculateAccountsBadge(
    totalCount: Int,
    displayCount: Int,
    searchQuery: String,
    selectedTag: String? = null
): String = if (searchQuery.isNotBlank() || selectedTag != null) "$displayCount/$totalCount" else "$totalCount"
