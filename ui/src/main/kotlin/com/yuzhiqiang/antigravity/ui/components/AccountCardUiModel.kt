package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.runtime.Immutable
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier
import com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus

/**
 * 表现层账号卡片 UI 模型：
 * 物理隔离底层 OAuthTokens 敏感凭据（明文 accessToken 与 refreshToken），
 * 仅暴露 UI 呈现所需的脱敏字段。
 */
@Immutable
data class AccountCardUiModel(
    val id: String,
    val email: String,
    val name: String,
    val avatarUrl: String?,
    val tier: AccountTier,
    val claudeStatus: ClaudeStatus,
    val tags: List<String>,
    val lastUpdated: Long,
    val weight: Int,
    val customNote: String? = null,
    val proxyConfig: AccountProxyConfig? = null,
    val geminiStatus: ModelAvailabilityStatus = ModelAvailabilityStatus.UNTESTED,
    val status: AccountStatus = AccountStatus.STANDBY,
    val lastErrorMessage: String? = null,
    val proChannelTier: AccountProChannelTier = AccountProChannelTier.FREE
) {
    fun maskedEmail(): String {
        val parts = email.split('@')
        if (parts.size != 2) return email
        val local = parts[0]
        val domain = parts[1]
        val visibleLength = (local.length / 2).coerceIn(2, 4)
        return local.take(visibleLength) + "****@" + domain
    }
}

/**
 * 将核心领域 [AccountInfo] 映射为表现层物理脱敏的 [AccountCardUiModel]。
 */
fun AccountInfo.toUiModel(): AccountCardUiModel = AccountCardUiModel(
    id = id,
    email = email,
    name = profile.name?.takeIf { it.isNotBlank() } ?: displayName,
    avatarUrl = profile.avatarUrl,
    tier = profile.tier,
    claudeStatus = claudeStatus,
    tags = tags,
    lastUpdated = lastRefreshedAt,
    weight = sortOrder,
    customNote = customNote,
    proxyConfig = proxyConfig,
    geminiStatus = geminiStatus,
    status = status,
    lastErrorMessage = lastErrorMessage,
    proChannelTier = when {
        status == AccountStatus.EXPIRED ->
            AccountProChannelTier.FREE
        profile.tier == AccountTier.PRO && (claudeStatus == ModelAvailabilityStatus.RESTRICTED || tags.any { it.equals("jio", ignoreCase = true) }) ->
            AccountProChannelTier.PROMO_GEMINI_ONLY
        profile.tier == AccountTier.PRO ->
            AccountProChannelTier.COMMERCIAL_PAID
        else ->
            AccountProChannelTier.FREE
    }
)
