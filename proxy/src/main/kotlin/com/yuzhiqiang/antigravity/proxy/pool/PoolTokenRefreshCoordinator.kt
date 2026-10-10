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
 * ## 并发控制与防击穿架构
 * 1. **账号级细粒度互斥锁**：
 *    - 维护按账号 ID 隔离的 `ConcurrentHashMap<String, Mutex>`。针对同一账号并发涌入的多个 401 刷新请求，
 *      只有排在首位的协程会真正向上游 OAuth 服务器发起交换，后续请求安全排队等待，彻底杜绝并发刷新打垮上游或被风控拉黑。
 * 2. **轻量非阻塞挂起**：
 *    - 锁采用协程原生 [Mutex.withLock]，在等待时不阻塞底层工作线程，保证高性能代理的高并发吞吐。
 * 3. **事务性合并与原子回写**：
 *    - 刷新成功后，新旧 Token 走 `mergeRefreshResult` 安全增量合并，并经由 [PoolAccountOperations.updateTokens]
 *      原子写回持久化存储，随后将最新 [AccountInfo] 返回给调用者，保证全池视图即时刷新。
 */
class PoolTokenRefreshCoordinator(
    private val accountOperations: PoolAccountOperations
) {
    private val logTag = "Proxy/TokenRefresh"

    /**
     * 按账号唯一标识分片的协程互斥锁池，确保同一账号在任意时刻仅有一个并发刷新任务在飞。
     */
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
