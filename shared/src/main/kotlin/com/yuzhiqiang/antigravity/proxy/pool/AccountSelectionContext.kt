package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountPoolRelayConfig
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot

/**
 * 账号选取只读上下文输入。
 * 封装单次请求调度所需的全部状态快照，确保选择器遵循纯函数与无副作用设计。
 */
data class AccountSelectionContext(
    val allAccounts: List<AccountInfo>,
    val effectiveHost: AccountInfo?,
    val config: AccountPoolRelayConfig,
    val quotas: Map<String, AccountQuotaSnapshot>,
    val effectiveCooldownMs: Long,
    val modelId: String?,
    val sessionId: String?,
    val parentSessionId: String? = null,
    val isAuxiliaryTask: Boolean = false,
    val isRelayEnabled: Boolean = true,
    val activeHostIds: Set<String> = emptySet(),
    val clientSource: String? = null
)
