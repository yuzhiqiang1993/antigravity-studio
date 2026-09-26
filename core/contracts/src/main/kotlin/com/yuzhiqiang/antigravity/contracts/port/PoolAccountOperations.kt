package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlinx.coroutines.flow.StateFlow

/**
 * 账号池代理调度层专用的跨域操作端口。
 * 封装账号读取、Token 续签、凭据持久化及宿主活跃状态观测，解耦对底层存储与具体认证服务的直接依赖。
 */
interface PoolAccountOperations {
    fun currentAccounts(): List<AccountInfo>
    fun currentActiveAccount(): AccountInfo?
    val ideActiveEmail: StateFlow<String?>
    val appCliActiveEmail: StateFlow<String?>
    fun resolveActiveHostAccounts(): List<AccountInfo>
    suspend fun refreshAccessToken(refreshToken: String, accountId: String? = null): Result<OAuthTokens>
    suspend fun updateTokens(
        email: String,
        tokens: OAuthTokens,
        name: String? = null,
        avatarUrl: String? = null
    ): Result<Unit>
    suspend fun updateClaudeStatus(accountId: String, status: ClaudeStatus): Result<Unit>
}
