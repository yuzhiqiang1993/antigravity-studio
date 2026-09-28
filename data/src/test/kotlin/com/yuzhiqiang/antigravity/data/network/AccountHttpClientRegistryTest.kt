package com.yuzhiqiang.antigravity.data.network

import com.yuzhiqiang.antigravity.domain.model.OutboundProxyProtocol
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotSame

class AccountHttpClientRegistryTest {

    @BeforeTest
    fun setUp() {
        AccountHttpClientRegistry.closeAll()
    }

    @AfterTest
    fun tearDown() {
        AccountHttpClientRegistry.closeAll()
    }

    private fun createAccount(id: String, proxy: AccountProxyConfig?): AccountInfo {
        return AccountInfo(
            id = id,
            profile = AccountProfile("$id@example.com"),
            tokens = OAuthTokens("access_$id", "refresh_$id", 999999999L),
            proxyConfig = proxy
        )
    }

    @Test
    fun scopedClientIsCreatedForConfiguredProxyAndReused() {
        val proxy1 = AccountProxyConfig(enabled = true, protocol = OutboundProxyProtocol.HTTP, host = "127.0.0.1", port = 7890)
        val acc1 = createAccount("acc1", proxy1)
        val acc2 = createAccount("acc2", proxy1)

        val client1 = AccountHttpClientRegistry.getApiClient(acc1)
        val client2 = AccountHttpClientRegistry.getApiClient(acc2)

        assertEquals(client1, client2, "相同代理配置的账号应复用同一个 scoped HttpClient")
        assertEquals(1, AccountHttpClientRegistry.activeScopedPoolCount())

        val proxy2 = AccountProxyConfig(enabled = true, protocol = OutboundProxyProtocol.SOCKS5, host = "127.0.0.1", port = 1080)
        val acc3 = createAccount("acc3", proxy2)
        val client3 = AccountHttpClientRegistry.getApiClient(acc3)

        assertNotSame(client1, client3, "不同代理配置应创建独立的 scoped HttpClient")
        assertEquals(2, AccountHttpClientRegistry.activeScopedPoolCount())
    }

    @Test
    fun unregisterProxyClientCleansUpScopedResources() {
        val proxy = AccountProxyConfig(enabled = true, protocol = OutboundProxyProtocol.HTTP, host = "127.0.0.1", port = 8888)
        val acc = createAccount("acc", proxy)

        AccountHttpClientRegistry.getApiClient(acc)
        AccountHttpClientRegistry.getGatewayClient(acc)
        assertEquals(1, AccountHttpClientRegistry.activeScopedPoolCount())
        assertEquals(1, AccountHttpClientRegistry.activeScopedDispatcherCount())

        AccountHttpClientRegistry.unregisterProxyClient(proxy)
        assertEquals(0, AccountHttpClientRegistry.activeScopedPoolCount())
        assertEquals(0, AccountHttpClientRegistry.activeScopedDispatcherCount())
    }

    @Test
    fun evictUnusedClientsCleansUpOrphanedProxies() {
        val proxy1 = AccountProxyConfig(enabled = true, protocol = OutboundProxyProtocol.HTTP, host = "127.0.0.1", port = 7890)
        val proxy2 = AccountProxyConfig(enabled = true, protocol = OutboundProxyProtocol.HTTP, host = "127.0.0.1", port = 7891)

        AccountHttpClientRegistry.getApiClient(createAccount("acc1", proxy1))
        AccountHttpClientRegistry.getApiClient(createAccount("acc2", proxy2))
        assertEquals(2, AccountHttpClientRegistry.activeScopedPoolCount())

        // 仅保留 proxy1，淘汰 proxy2
        AccountHttpClientRegistry.evictUnusedClients(listOf(proxy1))
        assertEquals(1, AccountHttpClientRegistry.activeScopedPoolCount())

        // 清空所有
        AccountHttpClientRegistry.evictUnusedClients(emptyList())
        assertEquals(0, AccountHttpClientRegistry.activeScopedPoolCount())
    }
}
