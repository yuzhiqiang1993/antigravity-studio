package com.yuzhiqiang.antigravity.domain.model.account

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * Google AI 会员渠道细分层级：
 * - COMMERCIAL_PAID: 商业直接付费 Pro（全功能，双模型族完整访问，紫色高光）
 * - PROMO_EXPIRING: 促销赠送过渡期 Pro（带退场告警，2026-11-02 前可用 Claude，警示琥珀橙）
 * - PROMO_GEMINI_ONLY: 渠道受限 Pro（Jio/赠送无 3P 权限，仅享有 Gemini 系列模型，清爽青蓝）
 * - FREE: 普通免费账号（基础额度，中性灰）
 */
@Serializable
enum class AccountProChannelTier {
    @SerialName("COMMERCIAL_PAID")
    COMMERCIAL_PAID,

    @SerialName("PROMO_EXPIRING")
    PROMO_EXPIRING,

    @SerialName("PROMO_GEMINI_ONLY")
    PROMO_GEMINI_ONLY,

    @SerialName("FREE")
    FREE;

    val isPaidPro: Boolean get() = this == COMMERCIAL_PAID
    val isExpiring: Boolean get() = this == PROMO_EXPIRING
    val isGeminiOnly: Boolean get() = this == PROMO_GEMINI_ONLY
    val isFree: Boolean get() = this == FREE
    val hasClaudeAccess: Boolean get() = this == COMMERCIAL_PAID || this == PROMO_EXPIRING
}
