package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.contracts.app.account.AccountAuthenticationService
import com.yuzhiqiang.antigravity.domain.model.account.AccountImportSummary
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * 账号登录与凭据导入认证服务默认实现。
 *
 * 负责 Google OAuth 浏览器重定向授权、本地回调监听、OAuth 授权取消以及 Token 字符串/批量账号的导入解析与入库。
 *
 * 线程安全设计：
 * - 内部维护 [runtimeJob] 配合 [SupervisorJob]，避免单一授权异常导致全局 Scope 损坏。
 * - 采用 `@Synchronized` 锁与状态检查保障单一时刻仅允许一个 OAuth 授权任务运行，杜绝并发授权竞态。
 *
 * @param authenticate 底层 OAuth 认证执行函数
 * @param importToken 单 Token 导入解析函数
 * @param importAccounts 批量账号导入解析函数
 * @param saveAccount 账号信息持久化保存函数
 * @param submitCallback 手动授权重定向 URL 提交回调
 * @param cancelAuthentication 取消正在进行的授权操作回调
 * @param dispatcher 内部协程调度器，默认为 [Dispatchers.IO]
 */
class DefaultAccountAuthenticationService(
    private val authenticate: suspend (Boolean, (String) -> Unit) -> Result<AccountInfo>,
    private val importToken: suspend (String) -> Result<AccountInfo>,
    private val importAccounts: suspend (String) -> List<Result<AccountInfo>>,
    private val saveAccount: suspend (AccountInfo) -> Result<Unit>,
    private val submitCallback: (String) -> Boolean,
    private val cancelAuthentication: () -> Unit,
    dispatcher: CoroutineDispatcher = Dispatchers.IO
) : AccountAuthenticationService {
    private val runtimeJob = SupervisorJob()
    private val scope = CoroutineScope(runtimeJob + dispatcher)
    private val authorizing = MutableStateFlow(false)
    private val url = MutableStateFlow<String?>(null)
    override val isAuthorizing = authorizing.asStateFlow()
    override val authUrl = url.asStateFlow()
    private var oauthTask: Deferred<Result<Unit>>? = null

    override suspend fun authorize(openBrowserDirectly: Boolean, onAuthUrlReady: ((String) -> Unit)?): Result<Unit> {
        currentCoroutineContext().ensureActive()
        val task = createAuthorization(openBrowserDirectly, onAuthUrlReady)
            ?: return Result.failure(IllegalStateException("授权正在进行中"))
        return awaitTask(task)
    }

    @Synchronized
    private fun createAuthorization(openBrowserDirectly: Boolean, onAuthUrlReady: ((String) -> Unit)?): Deferred<Result<Unit>>? {
        runtimeJob.ensureActive()
        if (oauthTask != null) return null
        authorizing.value = true
        url.value = null
        val task = scope.async(start = CoroutineStart.LAZY) {
            val job = currentCoroutineContext()[Job]
            persist(authenticate(openBrowserDirectly) { readyUrl ->
                synchronized(this@DefaultAccountAuthenticationService) {
                    if (oauthTask === job && job?.isActive == true) {
                        url.value = readyUrl
                        onAuthUrlReady?.invoke(readyUrl)
                    }
                }
            })
        }
        oauthTask = task
        task.invokeOnCompletion {
            synchronized(this) {
                if (oauthTask === task) {
                    oauthTask = null
                    authorizing.value = false
                    url.value = null
                }
            }
        }
        task.start()
        return task
    }

    private suspend fun <T> awaitTask(task: Deferred<T>): T {
        try { return task.await() } finally { task.cancel() }
    }

    private suspend fun persist(result: Result<AccountInfo>): Result<Unit> {
        currentCoroutineContext().ensureActive()
        (result.exceptionOrNull() as? CancellationException)?.let { throw it }
        val saved = result.fold(onSuccess = { saveAccount(it) }, onFailure = { Result.failure(it) })
        currentCoroutineContext().ensureActive()
        (saved.exceptionOrNull() as? CancellationException)?.let { throw it }
        return saved
    }

    override suspend fun importRefreshToken(token: String): Result<Unit> {
        currentCoroutineContext().ensureActive()
        return awaitTask(scope.async { persist(importToken(token)) })
    }

    override suspend fun importBatch(rawText: String): AccountImportSummary {
        currentCoroutineContext().ensureActive()
        return awaitTask(scope.async {
            val results = importAccounts(rawText)
            currentCoroutineContext().ensureActive()
            var succeeded = 0
            var failed = 0
            for (result in results) {
                if (persist(result).isSuccess) succeeded++ else failed++
            }
            AccountImportSummary(succeeded, failed)
        })
    }

    @Synchronized
    override fun submitManualCallback(callbackUrl: String): Boolean =
        oauthTask?.isActive == true && submitCallback(callbackUrl)

    @Synchronized
    override fun cancelAuthorization() {
        if (oauthTask == null) return
        oauthTask?.cancel()
        cancelAuthentication()
    }

    suspend fun closeAndJoin() {
        synchronized(this) {
            if (runtimeJob.isActive) {
                runtimeJob.cancel()
                cancelAuthentication()
            }
        }
        runtimeJob.join()
    }
}
