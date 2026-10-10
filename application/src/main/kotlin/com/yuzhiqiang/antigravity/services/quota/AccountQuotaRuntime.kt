package com.yuzhiqiang.antigravity.services.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.launch

/**
 * 账号配额轮询与中继事件响应运行时。
 *
 * 负责绑定账号配额流、中继变更事件及活跃账号提供者。
 * 遵循无副作用构造原则，仅在显式调用 [start] 时启动后台监听与轮询，并在 [closeAndJoin] 时优雅等待所有协程退出。
 *
 * 线程安全与生命周期：
 * - 采用 `@Synchronized` 保证启动与关闭操作状态单调递进，杜绝重复启动或死锁。
 * - 内部生命周期由独立 [SupervisorJob] 管理，在 [closeAndJoin] 中同步取消并等待完成。
 *
 * @param relayEvents 代理中继事件流
 * @param quotaSnapshots 配额快照流
 * @param startPolling 启动轮询器回调
 * @param stopPolling 停止轮询器回调
 * @param refreshActiveAccounts 活跃账号刷新回调
 * @param restoreHostRelay 宿主中继恢复回调
 * @param activeAccountsProvider 活跃账号列表提供函数
 * @param dispatcher 内部调度器，默认为 [Dispatchers.IO]
 */
class AccountQuotaRuntime(
    private val relayEvents: Flow<*>,
    private val quotaSnapshots: Flow<Map<String, AccountQuotaSnapshot>>,
    private val startPolling: () -> Unit,
    private val stopPolling: () -> Unit,
    private val refreshActiveAccounts: () -> Unit,
    private val restoreHostRelay: () -> Unit,
    private val activeAccountsProvider: () -> List<AccountInfo>,
    dispatcher: CoroutineDispatcher = Dispatchers.IO
) {
    private val job = SupervisorJob()
    private val scope = CoroutineScope(dispatcher + job)
    private var started = false
    private var closed = false

    fun currentActiveAccounts(): List<AccountInfo> = activeAccountsProvider()

    @Synchronized
    fun start() {
        if (started || closed) return
        val relayJob = scope.launch(start = CoroutineStart.UNDISPATCHED) {
            relayEvents.collect { refreshActiveAccounts() }
        }
        val quotaJob = scope.launch {
            quotaSnapshots.collect { restoreHostRelay() }
        }
        try {
            startPolling()
            started = true
        } catch (error: Exception) {
            relayJob.cancel()
            quotaJob.cancel()
            throw error
        }
    }

    suspend fun closeAndJoin() {
        synchronized(this) {
            if (!closed) {
                closed = true
                if (started) stopPolling()
                job.cancel()
            }
        }
        job.cancelAndJoin()
    }
}

fun selectActiveQuotaAccounts(
    hosts: List<AccountInfo>,
    accounts: List<AccountInfo>,
    servingIds: Set<String>,
    backups: List<AccountInfo>
): List<AccountInfo> = (hosts + accounts.filter { it.id in servingIds } + backups).distinctBy { it.id }
