package com.yuzhiqiang.antigravity.network

import com.yuzhiqiang.antigravity.domain.model.OutboundProxyProtocol
import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.TokenLimitSource
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountProxyConfig
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.proxy.adapters.ProviderAdapter
import com.yuzhiqiang.antigravity.ui.dialogs.provider.CatalogModelConfig
import kotlinx.serialization.json.Json
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotSame
import kotlin.test.assertSame
import kotlin.test.assertTrue

class AccountProxyAndCpaTest {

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

        // 3. 相同配置的另一账号复用连接池与客户端
        val accountWithProxyA2 = accountNoProxy.copy(
            id = "acc3",
            proxyConfig = AccountProxyConfig(enabled = true, protocol = OutboundProxyProtocol.SOCKS5, host = "127.0.0.1", port = 10808)
        )
        val clientA2 = AccountHttpClientRegistry.getApiClient(accountWithProxyA2)
        assertSame(clientA, clientA2)

        // 4. 不同代理配置创建独立客户端
        val accountWithProxyB = accountNoProxy.copy(
            id = "acc4",
            proxyConfig = AccountProxyConfig(enabled = true, protocol = OutboundProxyProtocol.HTTP, host = "127.0.0.1", port = 8080)
        )
        val clientB = AccountHttpClientRegistry.getApiClient(accountWithProxyB)
        assertNotSame(clientA, clientB)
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

    @Test
    fun testModelTokenLimitsMandatoryValidation() {
        fun makeModel(id: String, input: Long?, output: Long?): CatalogModelConfig {
            return CatalogModelConfig(
                id = id,
                name = id,
                vendor = "Test",
                inputTokenLimit = input,
                inputTokenLimitSource = if (input != null) TokenLimitSource.CONFIGURED else TokenLimitSource.UNKNOWN,
                outputTokenLimit = output,
                outputTokenLimitSource = if (output != null) TokenLimitSource.CONFIGURED else TokenLimitSource.UNKNOWN,
                isVision = false,
                inputModalities = emptySet(),
                outputModalities = emptySet(),
                inputMimeTypes = emptyList(),
                roles = emptySet(),
                isImageGeneration = false,
                compressionPolicy = null,
                reasoningMappings = emptyMap(),
                isReasoning = false,
                reasoningDraft = com.yuzhiqiang.antigravity.ui.dialogs.ReasoningConfigDraft(
                    enabled = false,
                    levels = emptySet(),
                    customValue = null,
                    thinkingBudget = null,
                    minThinkingBudget = null,
                    mappings = emptyMap()
                ),
                isTools = false,
                isUnavailable = false
            )
        }

        val models = listOf(
            makeModel("m1", input = 128_000L, output = 4_096L),
            makeModel("m2", input = null, output = 4_096L),
            makeModel("m3", input = 128_000L, output = null),
            makeModel("m4", input = 0L, output = 4_096L)
        )

        // 仅勾选 m1 时，校验应当通过 (incomplete = 0)
        val selectedIds1 = setOf("m1")
        val incomplete1 = models.count { it.id in selectedIds1 && (it.inputTokenLimit == null || it.inputTokenLimit <= 0L || it.outputTokenLimit == null || it.outputTokenLimit <= 0L) }
        assertEquals(0, incomplete1)

        // 勾选 m1, m2, m3 时，m2 和 m3 缺失，incomplete = 2
        val selectedIds2 = setOf("m1", "m2", "m3")
        val incomplete2 = models.count { it.id in selectedIds2 && (it.inputTokenLimit == null || it.inputTokenLimit <= 0L || it.outputTokenLimit == null || it.outputTokenLimit <= 0L) }
        assertEquals(2, incomplete2)

        // 模拟批量更新上下文与输出
        val batchFixed = models.map { model ->
            if (model.id in selectedIds2) {
                model.copy(
                    inputTokenLimit = 200_000L,
                    outputTokenLimit = 8_192L
                )
            } else model
        }
        val incompleteAfterBatch = batchFixed.count { it.id in selectedIds2 && (it.inputTokenLimit == null || it.inputTokenLimit <= 0L || it.outputTokenLimit == null || it.outputTokenLimit <= 0L) }
        assertEquals(0, incompleteAfterBatch)
    }
}
