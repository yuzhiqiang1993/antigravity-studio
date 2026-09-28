package com.yuzhiqiang.antigravity.studio.integration.network

import com.yuzhiqiang.antigravity.network.*

import com.yuzhiqiang.antigravity.domain.model.OutboundProxyProtocol
import com.yuzhiqiang.antigravity.data.network.AccountHttpClientRegistry
import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.proxy.adapters.ProviderAdapter
import kotlinx.serialization.json.Json
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotSame
import kotlin.test.assertSame
import kotlin.test.assertTrue

@OptIn(kotlinx.serialization.ExperimentalSerializationApi::class)
class AccountProxyAndCpaTest {

    @org.junit.After
    fun closeClients() {
        AccountHttpClientRegistry.closeAll()
        StudioHttpClientFactory.closeAll()
    }

    private val json = Json { ignoreUnknownKeys = true; encodeDefaults = true }

    @Test
    fun testAccountProxyConfigValidity() {
        val valid = AccountProxyConfig(enabled = true, protocol = OutboundProxyProtocol.SOCKS5, host = "127.0.0.1", port = 1080)
        assertTrue(valid.isValid())

        val disabled = valid.copy(enabled = false)
        assertFalse(disabled.isValid())

        val blankHost = valid.copy(host = "  ")
        assertFalse(blankHost.isValid())

        val invalidPort = valid.copy(port = 70000)
        assertFalse(invalidPort.isValid())
    }

    @Test
    fun testAccountProxySerializationCompatibility() {
        val tokens = OAuthTokens(accessToken = "access", refreshToken = "refresh", expiryTimestamp = 1000L)
        val profile = AccountProfile(email = "test@example.com")
        val accountWithoutProxy = AccountInfo(id = "acc1", profile = profile, tokens = tokens)

        val serialized = json.encodeToString(AccountInfo.serializer(), accountWithoutProxy)
        val deserialized = json.decodeFromString(AccountInfo.serializer(), serialized)
        assertEquals(null, deserialized.proxyConfig)

        val accountWithProxy = accountWithoutProxy.copy(
            proxyConfig = AccountProxyConfig(enabled = true, protocol = OutboundProxyProtocol.SOCKS5, host = "192.168.1.100", port = 10808)
        )
        val serializedProxy = json.encodeToString(AccountInfo.serializer(), accountWithProxy)
        val deserializedProxy = json.decodeFromString(AccountInfo.serializer(), serializedProxy)
        assertEquals(true, deserializedProxy.proxyConfig?.enabled)
        assertEquals(10808, deserializedProxy.proxyConfig?.port)
        assertEquals("192.168.1.100", deserializedProxy.proxyConfig?.host)
    }

    @Test
    fun testAccountHttpClientRegistryDispatch() {
        val tokens = OAuthTokens(accessToken = "access", refreshToken = "refresh", expiryTimestamp = 1000L)
        val profile = AccountProfile(email = "test@example.com")

        // 1. 无专属代理，返回全局单例
        val accountNoProxy = AccountInfo(id = "acc1", profile = profile, tokens = tokens)
        val defaultClient = AccountHttpClientRegistry.getApiClient(accountNoProxy)
        assertSame(StudioHttpClientFactory.apiClient, defaultClient)

        // 2. 有专属代理，返回隔离客户端
        val accountWithProxyA = accountNoProxy.copy(
            id = "acc2",
            proxyConfig = AccountProxyConfig(enabled = true, protocol = OutboundProxyProtocol.SOCKS5, host = "127.0.0.1", port = 10808)
        )
        val clientA = AccountHttpClientRegistry.getApiClient(accountWithProxyA)
        assertNotSame(StudioHttpClientFactory.apiClient, clientA)

        // 3. 相同配置的另一账号复用连接池与客户端（含 API 与 Gateway 共享同一底层连接池与调度器）
        val accountWithProxyA2 = accountNoProxy.copy(
            id = "acc3",
            proxyConfig = AccountProxyConfig(enabled = true, protocol = OutboundProxyProtocol.SOCKS5, host = "127.0.0.1", port = 10808)
        )
        val clientA2 = AccountHttpClientRegistry.getApiClient(accountWithProxyA2)
        val gatewayA = AccountHttpClientRegistry.getGatewayClient(accountWithProxyA)
        val gatewayA2 = AccountHttpClientRegistry.getGatewayClient(accountWithProxyA2)
        assertSame(clientA, clientA2)
        assertSame(gatewayA, gatewayA2)
        assertEquals(1, AccountHttpClientRegistry.activeScopedPoolCount())
        assertEquals(1, AccountHttpClientRegistry.activeScopedDispatcherCount())

        // 4. 不同代理配置创建独立客户端与连接池
        val accountWithProxyB = accountNoProxy.copy(
            id = "acc4",
            proxyConfig = AccountProxyConfig(enabled = true, protocol = OutboundProxyProtocol.HTTP, host = "127.0.0.1", port = 8080)
        )
        val clientB = AccountHttpClientRegistry.getApiClient(accountWithProxyB)
        assertNotSame(clientA, clientB)
        assertEquals(2, AccountHttpClientRegistry.activeScopedPoolCount())
        assertEquals(2, AccountHttpClientRegistry.activeScopedDispatcherCount())
    }

    @Test
    fun testCpaDetectionOnAnyPortAndPreset() {
        // 1. 本地回环 8317
        assertTrue(ProviderAdapter.isCpaCatalogUrl("http://127.0.0.1:8317/v1/models"))
        assertTrue(ProviderAdapter.isCpaCatalogUrl("http://localhost:8317/v1/models"))

        // 2. 非 8317 端口，但属于 CPA 预设模板或名称为 CPA
        val cpaProvider = Provider(id = "cpa", name = "CLIProxyAPI", baseUrl = "http://remote-vps.com:9999/v1")
        assertTrue(ProviderAdapter.isCpaCatalogUrl("http://remote-vps.com:9999/v1/models", cpaProvider))

        val appendedUrl = ProviderAdapter.appendCpaCatalogVersion("http://remote-vps.com:9999/v1/models", cpaProvider)
        assertTrue(appendedUrl.contains("client_version=1"))

        // 3. 普通 OpenAI 厂商在非 8317 端口不误判
        val openAiProvider = Provider(id = "openai", name = "OpenAI Official", baseUrl = "https://api.openai.com/v1")
        assertFalse(ProviderAdapter.isCpaCatalogUrl("https://api.openai.com/v1/models", openAiProvider))
    }
}
