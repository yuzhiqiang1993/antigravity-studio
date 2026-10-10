package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.contracts.port.AccountPersistence
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.contracts.app.account.TokenRenewalService
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.*
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * 账号 Token 自动续签与生命周期巡检管理器。
 *
 * 周期性扫描所有托管账号，在 Access Token 到期前 5 分钟自动静默刷新；
 * 支持外部 IDE 凭据自愈恢复、账号级并发互斥加锁防重复刷新。
 *
 * 线程安全与并发设计：
 * - 采用 [ConcurrentHashMap] 维护单账号细粒度 [Mutex]，避免全局锁阻塞，确保不同账号刷新完全并行，同一账号刷新互斥。
 * - 周期循环协程绑定独立的 [SupervisorJob]，异常隔离，不影响外部组件生命周期。
 *
 * @param accountStore 账号持久化仓储
 * @param refreshTokens 底层 OAuth 刷新令牌调用函数
 * @param readExternalAccount 外部宿主凭据解析函数（用于自愈）
 * @param dispatcher 内部协程调度器，默认为 [Dispatchers.IO]
 * @param waitForNext 定时等待函数（便于单测精准时间模拟）
 */
class TokenRenewalManager(
    private val accountStore: AccountPersistence,
    private val refreshTokens: suspend (String) -> Result<OAuthTokens>,
    private val readExternalAccount: () -> AccountInfo?,
    dispatcher: CoroutineDispatcher = Dispatchers.IO,
    private val waitForNext: suspend (Long) -> Unit = { delay(it.milliseconds) }
) : TokenRenewalService {
    private val runtimeJob = SupervisorJob()
    private val coroutineScope = CoroutineScope(runtimeJob + dispatcher)
    private val accountLocks = java.util.concurrent.ConcurrentHashMap<String, Mutex>()
    private var renewalJob: Job? = null

    private fun getAccountLock(email: String): Mutex =
        accountLocks.computeIfAbsent(email.lowercase()) { Mutex() }

    companion object {
        private const val TAG = "TokenRenewalManager"
        const val CHECK_INTERVAL_MS = 60_000L // 1 分钟巡检一次
        const val EXPIRY_BUFFER_SECONDS = 300L // 提前 5 分钟刷新
    }

    private suspend fun tryRecoverFromExternalCredentials(email: String, currentRefreshToken: String): Boolean {
        currentCoroutineContext().ensureActive()
        val externalAccount = runCatching { readExternalAccount() }
            .onFailure { if (it is CancellationException) throw it }
            .onFailure { AppLog.d(TAG) { "尝试从外部凭证恢复失败: ${it.message}" } }
            .getOrNull() ?: return false
        if (externalAccount.email.equals(email, ignoreCase = true) &&
            externalAccount.tokens.refreshToken.isNotBlank() &&
            externalAccount.tokens.refreshToken != currentRefreshToken
        ) {
            currentCoroutineContext().ensureActive()
            return accountStore.updateTokens(email, externalAccount.tokens).isSuccess
        }
        return false
    }

    @Synchronized
    override fun start() {
        if (!runtimeJob.isActive || renewalJob?.isActive == true) return
        renewalJob = coroutineScope.launch {
            while (isActive) {
                try {
                    checkAndRenewTokens()
                } catch (e: CancellationException) {
                    throw e
                } catch (e: Exception) {
                    AppLog.w(TAG, e) { "Token 自动巡检异常: ${e.message}" }
                }
                waitForNext(CHECK_INTERVAL_MS)
            }
        }
    }

    suspend fun closeAndJoin() {
        synchronized(this) { runtimeJob.cancel() }
        runtimeJob.join()
    }

    private suspend fun <T> serializedRefresh(email: String, block: suspend () -> T): T {
        currentCoroutineContext().ensureActive()
        val lock = getAccountLock(email)
        val task = coroutineScope.async { lock.withLock { block() } }
        try {
            return task.await()
        } finally {
            task.cancel()
        }
    }

    private suspend fun requestTokens(refreshToken: String): Result<OAuthTokens> {
        val result = refreshTokens(refreshToken)
        currentCoroutineContext().ensureActive()
        (result.exceptionOrNull() as? CancellationException)?.let { throw it }
        return result
    }

    /**
     * 手动触发对指定或所有账号的 Token 检查与续期
     */
    override suspend fun refreshAllNow(): Result<Int> {
        var refreshedCount = 0
        val accounts = accountStore.currentAccounts()
        for (account in accounts) {
            if (account.tokens.refreshToken.isBlank()) continue
            val count = serializedRefresh(account.email) {
                try {
                    val newTokensResult = requestTokens(account.tokens.refreshToken)
                    if (newTokensResult.isSuccess) {
                        val newTokens = newTokensResult.getOrThrow()
                        val saveResult = accountStore.updateTokens(account.email, newTokens)
                        if (saveResult.isSuccess) {
                            1
                        } else {
                            val errorMsg = saveResult.exceptionOrNull()?.message ?: "Token 保存写盘失败"
                            accountStore.markAccountError(account.email, errorMsg)
                            0
                        }
                    } else {
                        if (tryRecoverFromExternalCredentials(account.email, account.tokens.refreshToken)) {
                            1
                        } else {
                            val errorMsg = newTokensResult.exceptionOrNull()?.message ?: "刷新 Token 失败"
                            accountStore.markAccountError(account.email, errorMsg)
                            0
                        }
                    }
                } catch (e: Exception) {
                    if (e is CancellationException) throw e
                    if (tryRecoverFromExternalCredentials(account.email, account.tokens.refreshToken)) {
                        1
                    } else {
                        accountStore.markAccountError(account.email, e.message ?: "刷新 Token 发生异常")
                        0
                    }
                }
            }
            refreshedCount += count
        }
        return Result.success(refreshedCount)
    }

    /**
     * 刷新单个指定账号
     */
    override suspend fun refreshAccount(email: String): Result<Unit> = serializedRefresh(email) {
        val account = accountStore.currentAccounts().firstOrNull { it.email.equals(email, ignoreCase = true) }
            ?: return@serializedRefresh Result.failure(IllegalArgumentException("未找到账号: $email"))

        if (account.tokens.refreshToken.isBlank()) {
            return@serializedRefresh Result.failure(IllegalArgumentException("账号暂无可用 Refresh Token: $email"))
        }

        try {
            val newTokensResult = requestTokens(account.tokens.refreshToken)
            if (newTokensResult.isSuccess) {
                val newTokens = newTokensResult.getOrThrow()
                val saveResult = accountStore.updateTokens(account.email, newTokens)
                if (saveResult.isSuccess) {
                    Result.success(Unit)
                } else {
                    val error = saveResult.exceptionOrNull() ?: IllegalStateException("Token 保存写盘失败")
                    accountStore.markAccountError(account.email, error.message ?: "Token 保存写盘失败")
                    Result.failure(error)
                }
            } else {
                if (tryRecoverFromExternalCredentials(account.email, account.tokens.refreshToken)) {
                    Result.success(Unit)
                } else {
                    val error = newTokensResult.exceptionOrNull() ?: IllegalStateException("刷新失败")
                    accountStore.markAccountError(account.email, error.message ?: "刷新失败")
                    Result.failure(error)
                }
            }
        } catch (e: Exception) {
            if (e is CancellationException) throw e
            if (tryRecoverFromExternalCredentials(account.email, account.tokens.refreshToken)) {
                Result.success(Unit)
            } else {
                accountStore.markAccountError(account.email, e.message ?: "刷新异常")
                Result.failure(e)
            }
        }
    }

    private suspend fun checkAndRenewTokens() {
        val accounts = accountStore.currentAccounts()
        for (account in accounts) {
            if (account.tokens.refreshToken.isNotBlank() && account.tokens.isExpiringSoon(EXPIRY_BUFFER_SECONDS)) {
                val lock = getAccountLock(account.email)
                lock.withLock {
                    try {
                        val newTokensResult = requestTokens(account.tokens.refreshToken)
                        if (newTokensResult.isSuccess) {
                            val saveResult = accountStore.updateTokens(account.email, newTokensResult.getOrThrow())
                            if (saveResult.isFailure) {
                                accountStore.markAccountError(account.email, saveResult.exceptionOrNull()?.message ?: "自动续期写盘失败")
                            }
                        } else if (!tryRecoverFromExternalCredentials(account.email, account.tokens.refreshToken)) {
                            accountStore.markAccountError(account.email, newTokensResult.exceptionOrNull()?.message ?: "自动续期失败")
                        }
                    } catch (e: Exception) {
                        if (e is CancellationException) throw e
                        if (!tryRecoverFromExternalCredentials(account.email, account.tokens.refreshToken)) {
                            accountStore.markAccountError(account.email, e.message ?: "自动续期异常")
                        }
                    }
                }
            }
        }
    }
}
