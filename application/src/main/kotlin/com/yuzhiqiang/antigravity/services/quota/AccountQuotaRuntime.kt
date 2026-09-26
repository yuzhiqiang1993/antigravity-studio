package com.yuzhiqiang.antigravity.services.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.proxy.pool.AccountRelayEvent
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.launch

/** Engine-owned quota polling and relay subscriptions; construction has no side effects. */
class AccountQuotaRuntime(
    private val relayEvents: Flow<AccountRelayEvent>,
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

internal fun selectActiveQuotaAccounts(
    hosts: List<AccountInfo>,
    accounts: List<AccountInfo>,
    servingIds: Set<String>,
    backups: List<AccountInfo>
): List<AccountInfo> = (hosts + accounts.filter { it.id in servingIds } + backups).distinctBy { it.id }
