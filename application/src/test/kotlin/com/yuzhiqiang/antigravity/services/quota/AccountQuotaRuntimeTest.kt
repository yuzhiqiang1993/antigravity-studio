package com.yuzhiqiang.antigravity.services.quota

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.proxy.pool.AccountRelayEvent
import com.yuzhiqiang.antigravity.proxy.model.RelayReason
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

class AccountQuotaRuntimeTest {
    private fun account(id: String) = AccountInfo(
        id = id, profile = AccountProfile(email = "$id@example.com"),
        tokens = OAuthTokens("test", "test", 2000000000L)
    )

    @Test
    fun engineSubscriptionsStartOnceAndStopWithoutUi() = runBlocking {
        val events = MutableSharedFlow<AccountRelayEvent>()
        val quotas = MutableStateFlow<Map<String, AccountQuotaSnapshot>>(emptyMap())
        var starts = 0
        var stops = 0
        var refreshes = 0
        var restores = 0
        val host = account("host")
        val backup = account("backup")
        val runtime = AccountQuotaRuntime(
            events, quotas, { starts++ }, { stops++ }, { refreshes++ }, { restores++ },
            { listOf(host, backup) }, Dispatchers.Unconfined
        )
        try {
            assertEquals(0, starts)
            runtime.start()
            runtime.start()
            assertEquals(1, starts)
            assertEquals(1, events.subscriptionCount.value)
            assertEquals(1, restores)
            events.emit(AccountRelayEvent(host, backup, RelayReason.RateLimited))
            assertEquals(1, refreshes)
            quotas.value = mapOf(host.id to AccountQuotaSnapshot(host.id, host.email))
            assertEquals(2, restores)
            assertEquals(listOf(host, backup), runtime.currentActiveAccounts())
            runtime.closeAndJoin()
            runtime.closeAndJoin()
            runtime.start()
            events.emit(AccountRelayEvent(backup, host, RelayReason.RateLimited))
            quotas.value = emptyMap()
            assertEquals(1, starts)
            assertEquals(1, stops)
            assertEquals(1, refreshes)
            assertEquals(2, restores)
            assertEquals(0, events.subscriptionCount.value)
            assertEquals(0, quotas.subscriptionCount.value)
        } finally {
            runtime.closeAndJoin()
        }
    }

    @Test
    fun relaySubscriptionExistsBeforePollingStarts() = runBlocking {
        val events = MutableSharedFlow<AccountRelayEvent>(extraBufferCapacity = 1)
        val quotas = MutableStateFlow<Map<String, AccountQuotaSnapshot>>(emptyMap())
        var refreshes = 0
        val event = AccountRelayEvent(account("host"), account("backup"), RelayReason.RateLimited)
        val runtime = AccountQuotaRuntime(
            events, quotas, { check(events.tryEmit(event)) }, {}, { refreshes++ }, {},
            { emptyList() }, Dispatchers.Unconfined
        )
        try {
            runtime.start()
            assertEquals(1, refreshes)
        } finally {
            runtime.closeAndJoin()
        }
    }

    @Test
    fun failedStartCanRetryWithoutDuplicateSubscriptions() = runBlocking {
        val events = MutableSharedFlow<AccountRelayEvent>()
        val quotas = MutableStateFlow<Map<String, AccountQuotaSnapshot>>(emptyMap())
        var attempts = 0
        val runtime = AccountQuotaRuntime(
            events, quotas, { if (++attempts == 1) error("start failed") }, {}, {}, {},
            { emptyList() }, Dispatchers.Unconfined
        )
        try {
            assertFailsWith<IllegalStateException> { runtime.start() }
            assertEquals(0, events.subscriptionCount.value)
            runtime.start()
            assertEquals(2, attempts)
            assertEquals(1, events.subscriptionCount.value)
        } finally {
            runtime.closeAndJoin()
        }
    }

    @Test
    fun hostsServingAndBackupAccountsAreDeduplicatedInPriorityOrder() {
        val host = account("host")
        val serving = account("serving")
        val backup = account("backup")
        val idle = account("idle")
        val accounts = listOf(host, serving, backup, idle)
        assertEquals(listOf(host, serving, backup), selectActiveQuotaAccounts(
            listOf(host), accounts, setOf(host.id, serving.id, "missing"), listOf(backup, serving)
        ))
        assertEquals(listOf(host, idle, backup), selectActiveQuotaAccounts(
            listOf(host), accounts, setOf(idle.id), listOf(backup)
        ))
        assertEquals(emptyList(), selectActiveQuotaAccounts(emptyList(), accounts, emptySet(), emptyList()))
    }
}
