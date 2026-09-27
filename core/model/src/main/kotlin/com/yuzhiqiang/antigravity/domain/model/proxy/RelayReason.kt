package com.yuzhiqiang.antigravity.domain.model.proxy

/**
 * 纯领域接力与换号原因密封类型（解耦 UI 与 i18n 多语言层）。
 */
sealed interface RelayReason {
    /** 遭遇 429 频控限流或处于冷却期 */
    data object RateLimited : RelayReason

    /** 配额彻底耗尽 (0%) */
    data object Exhausted : RelayReason

    /** 配额达到或低于预警接力阈值 (例如 ≤10%) */
    data class BelowThreshold(val thresholdPercent: Int) : RelayReason

    /** 认证凭据失效 (401) */
    data object AuthFailed : RelayReason

    /** 权限拒绝或受限 (403) */
    data object Forbidden : RelayReason

    /** Claude 会话避障调度 (账号受限) */
    data object ClaudeRestricted : RelayReason

    /** 自定义或兜底原因描述 */
    data class Custom(val description: String) : RelayReason
}
