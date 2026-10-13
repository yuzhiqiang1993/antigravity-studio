package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.domain.model.quota.isCredentialExpired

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

/**
 * 统计给定账号列表中凭据已失效（EXPIRED 状态或 401 报错）的账号数量。
 */
fun calculateExpiredAccountsCount(
    accounts: List<com.yuzhiqiang.antigravity.domain.model.account.AccountInfo>,
    quotas: Map<String, com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot>
): Int = accounts.count { it.isCredentialExpired(quotas[it.id]) }

/**
 * 判定账号是否具备 Claude 模型使用资格（用于顶栏模型切换 Claude 专享池筛选）：
 *
 * ## 判定准则（快照权威排他原则）
 * 1. 账号 Claude 状态明确为 RESTRICTED 时，直接判定为不具备资格；
 * 2. 若已拉取配额快照（snapshot != null），快照为运行时权威数据：
 *    - 会员渠道层级具有 Claude 权限（COMMERCIAL_PAID 或 PROMO_EXPIRING）；
 *    - 或配额分组 / 模型列表中实际包含 Claude 模型配额；
 *    - **严防击穿**：若快照表明无权限（如 PROMO_GEMINI_ONLY 或仅有 Gemini 配额），排他性拦截，决不回退到静态推测；
 * 3. 若尚未拉取配额快照（snapshot == null，如冷启动离线态）：
 *    - 采用静态推测：账号层级为 PRO 且未携带 "jio" 标签。
 */
fun isClaudeEligibleAccount(
    account: com.yuzhiqiang.antigravity.domain.model.account.AccountInfo,
    snapshot: com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot?
): Boolean {
    if (account.claudeStatus == com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.RESTRICTED) {
        return false
    }

    return if (snapshot != null) {
        val snapshotTier = snapshot.effectiveProChannelTier ?: snapshot.proChannelTier
        val hasQuota = snapshot.groups.any { it.family.equals("claude", ignoreCase = true) } ||
                snapshot.models.any { it.family?.equals("claude", ignoreCase = true) == true }
        snapshotTier?.hasClaudeAccess == true || hasQuota
    } else {
        account.profile.tier == com.yuzhiqiang.antigravity.domain.model.account.AccountTier.PRO &&
                !account.tags.any { it.equals("jio", ignoreCase = true) }
    }
}
