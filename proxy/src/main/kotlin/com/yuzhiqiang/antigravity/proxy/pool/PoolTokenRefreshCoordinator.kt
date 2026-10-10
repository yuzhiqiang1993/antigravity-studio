package com.yuzhiqiang.antigravity.proxy.pool

import com.yuzhiqiang.antigravity.contracts.port.PoolAccountOperations
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import java.util.concurrent.ConcurrentHashMap

/**
 * 账号池令牌刷新协调器。
 *
 * 负责针对账号并发 401 或预刷新的互斥同步、上游令牌交换以及写回持久化。
 * 针对相同账号使用细粒度 [Mutex] 保证同一时刻仅发起一次上游刷新，避免并发击穿。
 */
class PoolTokenRefreshCoordinator(
    private val accountOperations: PoolAccountOperations
) {
    private val logTag = "Proxy/TokenRefresh"
    private val refreshLocks = ConcurrentHashMap<String, Mutex>()

    /**
     * 针对指定账号执行互斥令牌刷新与持久化写回。
     *
     * @param accountId 待刷新账号的唯一标识
     * @return 刷新成功返回合并新 Token 后的 [AccountInfo]，失败返回包含原因的 [Result.failure]
     */
    suspend fun refreshAccountToken(accountId: String): Result<AccountInfo> {
        val mutex = refreshLocks.computeIfAbsent(accountId) { Mutex() }
        return mutex.withLock {
            val account = accountOperations.currentAccounts().firstOrNull { it.id == accountId }
                ?: return Result.failure(IllegalArgumentException("账号不存在: $accountId"))

            if (account.tokens.refreshToken.isBlank()) {
                return Result.failure(IllegalStateException("账号缺失 RefreshToken"))
            }

            AppLog.i(logTag) { "正在为账号 ${account.email} 刷新 Access Token..." }
            val refreshResult = accountOperations.refreshAccessToken(account.tokens.refreshToken, account.id)
            if (refreshResult.isFailure) {
                val err = refreshResult.exceptionOrNull() ?: IllegalStateException("Token 刷新失败")
                AppLog.e(logTag, err) { "账号 ${account.email} Token 刷新失败" }
                return Result.failure(err)
            }

            val newTokens = refreshResult.getOrThrow()
            val mergedAccount = account.copy(tokens = account.tokens.mergeRefreshResult(newTokens))
            val updateResult = accountOperations.updateTokens(
                email = mergedAccount.email,
                tokens = mergedAccount.tokens,
                name = mergedAccount.profile.name,
                avatarUrl = mergedAccount.profile.avatarUrl
            )
            if (updateResult.isFailure) {
                return Result.failure(updateResult.exceptionOrNull() ?: IllegalStateException("Token 持久化失败"))
            }
            AppLog.i(logTag) { "账号 ${account.email} Token 刷新成功并已持久化" }
            Result.success(mergedAccount)
        }
    }
}
