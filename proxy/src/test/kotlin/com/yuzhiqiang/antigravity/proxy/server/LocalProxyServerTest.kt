package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.contracts.port.FakeConfigRepository
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.ModelRouteVariant
import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.ProviderModelBinding
import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import kotlinx.coroutines.runBlocking
import java.net.HttpURLConnection
import java.net.URI
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class LocalProxyServerTest {

    @Test
    fun stoppingAndRestartingProxyReleasesWatchesAndRejectsOldCallbacks() = runBlocking {
        val recorder = com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
        val oldProbe = recorder.sessionActivityProbe
        var callback: ((com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus) -> Unit)? = null
        var closed = 0
        recorder.resetActiveTracking()
        recorder.sessionActivityProbe = object : com.yuzhiqiang.antigravity.contracts.port.SessionActivityProbe {
            override fun probeSessionStatus(sessionId: String) = com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus.UNKNOWN
            override fun watchSession(sessionId: String, startedAtMillis: Long, onStatus: (com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus) -> Unit): AutoCloseable {
                callback = onStatus
                return AutoCloseable { closed++ }
            }
        }
        val server = LocalProxyServer(FakeConfigRepository(AppConfig()), modelRegistryPort = com.yuzhiqiang.antigravity.contracts.port.FakeModelRegistry())
        try {
            server.start(java.net.ServerSocket(0).use { it.localPort }).getOrThrow()
            val old = recorder.startActivity("POST", "/generate", providerName = "sample", isOfficialPassthrough = true, sessionId = "s", routedAccountId = "a")
            recorder.updateToolCallName(old, "run_command")
            recorder.finishActivity(old, 200, 1)
            val lateCallback = requireNotNull(callback)
            server.stop()
            assertTrue(recorder.activeServingAccountIds.value.isEmpty())
            assertEquals(1, closed)
            server.start(java.net.ServerSocket(0).use { it.localPort }).getOrThrow()
            val fresh = recorder.startActivity("POST", "/generate", providerName = "sample", isOfficialPassthrough = true, sessionId = "s", routedAccountId = "b")
            lateCallback(com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus.COMPLETED)
            recorder.completeObservation(old, lost = true)
            assertEquals(setOf("b"), recorder.activeServingAccountIds.value)
            recorder.finishActivity(fresh, 200, 1)
        } finally {
            server.stop()
            recorder.resetActiveTracking()
            recorder.clear()
            recorder.sessionActivityProbe = oldProbe
        }
    }

    @Test
    fun localProxyExposesHealthAndCustomCatalog() {
        val store = FakeConfigRepository(
            AppConfig(
                providers = listOf(
                    Provider(
                        id = "provider",
                        name = "Provider",
                        protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
                        baseUrl = "https://example.com/v1",
                        modelsEndpoint = "https://example.com/v1/models",
                        generateEndpoint = "https://example.com/v1/chat/completions"
                    )
                ),
                providerModelBindings = listOf(
                    ProviderModelBinding(
                        bindingId = "upstream",
                        providerConfigId = "provider",
                        providerModelId = "gpt-test",
                        displayName = "gpt-test"
                    )
                ),
                modelRouteVariants = listOf(
                    ModelRouteVariant(
                        variantId = "custom-gpt-test",
                        bindingId = "upstream",
                        catalogModelId = "custom-gpt-test",
                        runtimeModelId = "MODEL_PLACEHOLDER_M400",
                        displayName = "custom-gpt-test"
                    )
                )
            )
        )
        val server = LocalProxyServer(store, modelRegistryPort = com.yuzhiqiang.antigravity.contracts.port.FakeModelRegistry())
        val port = runBlocking { server.start(24_321).getOrThrow() }
            try {
                fun get(path: String, tokenHeader: String? = null): Pair<Int, String> {
                    val connection =
                        URI("http://127.0.0.1:$port$path").toURL().openConnection() as HttpURLConnection
                    connection.requestMethod = "GET"
                    if (tokenHeader != null) {
                        connection.setRequestProperty("X-Antigravity-Studio-Token", tokenHeader)
                    }
                    val code = connection.responseCode
                    val stream = if (code in 200..299) connection.inputStream else connection.errorStream
                    return code to (stream?.bufferedReader()?.use { it.readText() } ?: "")
                }
                val (rootStatus, rootBody) = get("/")
                val (healthStatus, health) = get("/health")
                val (catalogStatus, catalog) = get("/v1/models")
                assertEquals(200, rootStatus)
                assertTrue(rootBody.contains("\"status\":\"ok\""))
                assertEquals(200, healthStatus)
                assertTrue(health.contains("\"status\":\"ok\""))
                assertEquals(200, catalogStatus)
                assertTrue(catalog.contains("custom-gpt-test"))

                val headConnection = URI("http://127.0.0.1:$port/").toURL().openConnection() as HttpURLConnection
                headConnection.requestMethod = "HEAD"
                assertEquals(200, headConnection.responseCode)
            } finally {
                runBlocking { server.stop() }
            }
    }

    @Test
    fun fastSniffModelIdExtractsModelFromHeadAndTail() {
        // 1. 头部命中
        val headJson = """{"model": "models/gemini-2.5-pro", "contents": [{"parts": [{"text": "hello"}]}]}"""
        assertEquals("gemini-2.5-pro", LocalProxyServer.fastSniffModelId(headJson))

        // 2. 长报文尾部命中（当 contents 和超长上下文排在前面，model 被推到尾部）
        val largePadding = "x".repeat(8192)
        val tailJson = """{"contents": [{"parts": [{"text": "$largePadding"}]}], "model": "gemini-2.5-flash"}"""
        // 验证快速嗅探尾部探测能力
        assertEquals("gemini-2.5-flash", LocalProxyServer.fastSniffModelId(tailJson))

        // 3. alternative key 字段支持
        val planModelJson = """{"planModel": "models/gemini-3.7-thinking", "padding": "$largePadding"}"""
        assertEquals("gemini-3.7-thinking", LocalProxyServer.fastSniffModelId(planModelJson))

        // 4. 嵌套工具参数中的 model 字段不应误判为根模型
        val nestedParamJson = """{"contents": [{"parts": [{"functionCall": {"name": "query", "args": {"model": "nested-gemini"}}}]}], "model": "custom-byok-model"}"""
        assertEquals("custom-byok-model", LocalProxyServer.fastSniffModelId(nestedParamJson))
        assertEquals("custom-byok-model", LocalProxyServer.fastSniffModelId(nestedParamJson.encodeToByteArray()))

        // 5. 纯嵌套参数无根模型时，快速嗅探安全降级返回 null
        val pureNestedParamJson = """{"contents": [{"parts": [{"functionCall": {"name": "query", "args": {"model": "nested-gemini"}}}]}]}"""
        assertEquals(null, LocalProxyServer.fastSniffModelId(pureNestedParamJson))
        assertEquals(null, LocalProxyServer.fastSniffModelId(pureNestedParamJson.encodeToByteArray()))

        // 6. 大报文中间深水区命中（SystemPrompt/Tools 超过 64KB，model 位于 80KB 处，后跟 100KB 对话内容）
        val deepHeadPadding = "s".repeat(80 * 1024)
        val deepTailPadding = "c".repeat(100 * 1024)
        val deepMiddleJson = """{"systemInstruction": {"parts": [{"text": "$deepHeadPadding"}]}, "model": "models/claude-sonnet-4-5", "contents": [{"parts": [{"text": "$deepTailPadding"}]}]}"""
        assertEquals("claude-sonnet-4-5", LocalProxyServer.fastSniffModelId(deepMiddleJson.encodeToByteArray()))
        assertEquals("claude-sonnet-4-5", LocalProxyServer.fastSniffModelId(deepMiddleJson))

        // 7. Cloud Code /v1internal request 顶层信封结构支持
        val envelopeJson = """{"project": "proj-1", "request": {"systemInstruction": {"parts": [{"text": "$largePadding"}]}, "model": "models/gemini-2.5-pro", "contents": []}}"""
        assertEquals("gemini-2.5-pro", LocalProxyServer.fastSniffModelId(envelopeJson.encodeToByteArray()))
        assertEquals("gemini-2.5-pro", LocalProxyServer.fastSniffModelId(envelopeJson))

        // 8. 复合/多模型字段冲突时安全返回 null，交由完整解析器按优先级判定
        val compoundJson = """{"model": "models/gemini-2.5-pro", "requestedModel": "custom-byok-model"}"""
        assertEquals(null, LocalProxyServer.fastSniffModelId(compoundJson))
        assertEquals(null, LocalProxyServer.fastSniffModelId(compoundJson.encodeToByteArray()))

        val envelopeConflictJson = """{"model": "custom-byok-model", "request": {"model": "models/gemini-2.5-pro"}}"""
        assertEquals(null, LocalProxyServer.fastSniffModelId(envelopeConflictJson))
        assertEquals(null, LocalProxyServer.fastSniffModelId(envelopeConflictJson.encodeToByteArray()))
    }

    @Test
    fun readChannelToBytesPreallocatesLargePayloadAndEnforcesLimits() = runBlocking {
        // 1. 2 MiB 大报文带合法 Content-Length 精确读取
        val twoMbPayload = ByteArray(2 * 1024 * 1024) { (it % 251).toByte() }
        val exactRead = ProxyRouteRegistry.readChannelToBytes(
            io.ktor.utils.io.ByteReadChannel(twoMbPayload),
            twoMbPayload.size.toLong()
        )
        assertEquals(twoMbPayload.size, exactRead.size)
        assertTrue(twoMbPayload.contentEquals(exactRead))

        // 2. Chunked 模式（contentLength = null）读取多块报文
        val chunkedRead = ProxyRouteRegistry.readChannelToBytes(
            io.ktor.utils.io.ByteReadChannel(twoMbPayload),
            null
        )
        assertTrue(twoMbPayload.contentEquals(chunkedRead))

        // 3. Content-Length = 0 快速返回空数组
        val emptyRead = ProxyRouteRegistry.readChannelToBytes(
            io.ktor.utils.io.ByteReadChannel(ByteArray(0)),
            0L
        )
        assertEquals(0, emptyRead.size)

        // 4. 超过 32 MiB 立即抛出 PayloadTooLargeException
        var tooLargeThrown = false
        try {
            ProxyRouteRegistry.readChannelToBytes(
                io.ktor.utils.io.ByteReadChannel(ByteArray(0)),
                LocalProxyServer.MAX_REQUEST_BODY_BYTES + 1L
            )
        } catch (_: PayloadTooLargeException) {
            tooLargeThrown = true
        }
        assertTrue(tooLargeThrown)
    }

    @Test
    fun generationPathReturnsMethodNotAllowedOnGet() {
        val store = FakeConfigRepository()
        val server = LocalProxyServer(store, modelRegistryPort = com.yuzhiqiang.antigravity.contracts.port.FakeModelRegistry())
        val port = runBlocking { server.start(24_322).getOrThrow() }
        try {
            val connection = URI("http://127.0.0.1:$port/v1/chat/completions").toURL().openConnection() as HttpURLConnection
            connection.requestMethod = "GET"
            assertEquals(405, connection.responseCode)
        } finally {
            runBlocking { server.stop() }
        }
    }
}
