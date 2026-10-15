package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.FakeConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.FakeModelRegistry
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.ModelRouteVariant
import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.ProviderModelBinding
import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.job
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import java.net.BindException
import java.net.HttpURLConnection
import java.net.URI
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertNotSame
import kotlin.test.assertNull
import kotlin.test.assertSame
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
class LocalProxyServerTest {
    private fun assertCancellationPreserved(expected: CancellationException, actual: Throwable?) {
        val cancellation = assertIs<CancellationException>(actual)
        assertEquals(expected::class, cancellation::class)
        assertEquals(expected.message, cancellation.message)
        assertTrue(
            generateSequence(cancellation as Throwable) { it.cause }.any { it === expected },
            "Original cancellation must remain in the cause chain"
        )
    }

    private fun localServer(
        store: ConfigRepository = FakeConfigRepository(AppConfig(proxyPort = 9000)),
        allowPortFallback: Boolean = false
    ) =
        LocalProxyServer(
            configRepository = store,
            modelRegistryPort = FakeModelRegistry(),
            systemProxyPrewarm = {},
            gatewayPrewarm = {},
            allowPortFallback = allowPortFallback
        )

    private fun fakeServer(
        store: ConfigRepository = FakeConfigRepository(AppConfig(proxyPort = 9000)),
        allowPortFallback: Boolean = false
    ) =
        localServer(store, allowPortFallback).also {
            it.startEngine = {}
            it.stopEngine = {}
        }

    @Test
    fun unchangedActualPortKeepsEngineAfterBindFallback() = runTest {
        val store = FakeConfigRepository(AppConfig(proxyPort = 9000))
        val server = fakeServer(store, allowPortFallback = true)
        var starts = 0
        var stops = 0
        server.startEngine = { if (++starts == 1) throw BindException("Address already in use") }
        server.stopEngine = { stops++ }
        assertEquals(9001, server.start(9000).getOrThrow())
        val requests = server.requestLifecycle
        assertEquals(9000, store.currentConfig.proxyPort, "端口顺延为临时运行时降级，绝不可污染持久化配置")
        assertEquals(9001, server.actualPort.value, "实际运行端口正确反映顺延结果")
        assertEquals(9001, server.restart(9001).getOrThrow())
        assertSame(requests, server.requestLifecycle)
        assertEquals(2, starts)
        assertEquals(1, stops)
        server.stop()
    }

    @Test
    fun bindFallbackHandlesCancellationWrappedBindException() = runTest {
        val store = FakeConfigRepository(AppConfig(proxyPort = 9000))
        val server = fakeServer(store, allowPortFallback = true)
        var starts = 0
        server.startEngine = {
            if (++starts == 1) {
                val bindEx = BindException("Address already in use")
                val innerCancel = kotlinx.coroutines.CancellationException("CIO child failed", bindEx)
                throw kotlinx.coroutines.CancellationException("CIO engine is cancelling", innerCancel)
            }
        }
        assertEquals(9001, server.start(9000).getOrThrow())
        assertEquals(9000, store.currentConfig.proxyPort, "被动顺延不污染持久化配置")
        assertEquals(9001, server.actualPort.value)
        assertTrue(server.isRunning.value)
        server.stop()
    }

    @Test
    fun unchangedSavedPortStartsStoppedProxy() = runTest {
        val server = fakeServer()
        var starts = 0
        var stops = 0
        server.startEngine = { starts++ }
        server.stopEngine = { stops++ }
        assertEquals(9000, server.restart(9000).getOrThrow())
        assertTrue(server.isRunning.value)
        assertEquals(1, starts)
        assertEquals(0, stops)
        server.stop()
    }

    @Test
    fun changedPortStopsThenStartsWithFreshRequestLifecycle() = runTest {
        val server = fakeServer()
        val effects = mutableListOf<String>()
        server.startEngine = { effects += "start" }
        server.stopEngine = { effects += "stop" }
        server.start(9000).getOrThrow()
        val old = requireNotNull(server.requestLifecycle)
        assertEquals(9002, server.restart(9002).getOrThrow())
        assertEquals(listOf("start", "stop", "start"), effects)
        assertFalse(old.isAccepting)
        assertNotSame(old, server.requestLifecycle)
        assertTrue(requireNotNull(server.requestLifecycle).isAccepting)
        server.stop()
    }

    @Test
    fun restartKeepsOneMutexAcrossStopAndStart() = runTest {
        val server = fakeServer()
        val effects = mutableListOf<String>()
        val stopping = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        server.startEngine = { effects += "start" }
        server.start(9000).getOrThrow()
        server.stopEngine = {
            effects += "stop"
            stopping.complete(Unit)
            release.await()
        }
        val restart = async { server.restart(9001) }
        stopping.await()
        val competingStart = async { server.start(9002) }
        runCurrent()
        assertFalse(competingStart.isCompleted)
        assertEquals(listOf("start", "stop"), effects)
        release.complete(Unit)
        assertEquals(9001, restart.await().getOrThrow())
        assertEquals(9001, competingStart.await().getOrThrow())
        assertEquals(listOf("start", "stop", "start"), effects)
        server.stopEngine = {}
        server.stop()
    }

    @Test
    fun stopWaitsForHttpDrainBeforeStoppingEngine() = runTest {
        val server = fakeServer()
        server.start(9000).getOrThrow()
        val requests = requireNotNull(server.requestLifecycle)
        val release = CompletableDeferred<Unit>()
        val request = launch {
            requests.track(reject = { error("Unexpected rejection") }) { release.await() }
        }
        runCurrent()
        var engineStopped = false
        server.stopEngine = { engineStopped = true }
        val stop = async { server.stop() }
        runCurrent()
        assertFalse(requests.isAccepting)
        assertFalse(engineStopped)
        assertFalse(stop.isCompleted)
        var rejected = false
        requests.track(reject = { rejected = true }) { error("Must reject while draining") }
        assertTrue(rejected)
        release.complete(Unit)
        request.join()
        stop.await()
        assertTrue(engineStopped)
        assertFalse(server.isRunning.value)
        assertNull(server.requestLifecycle)
        assertEquals(0L, testScheduler.currentTime)
    }

    @Test
    fun drainTimeoutCancelsRequestsBeforeEngineCleanup() = runTest {
        val server = fakeServer()
        server.start(9000).getOrThrow()
        val requests = requireNotNull(server.requestLifecycle)
        var cancellation: CancellationException? = null
        lateinit var requestScope: Job
        val request = launch {
            try {
                requests.track(reject = { error("Unexpected rejection") }) {
                    requestScope = currentCoroutineContext().job
                    awaitCancellation()
                }
            } catch (error: CancellationException) {
                cancellation = error
                throw error
            }
        }
        runCurrent()
        var engineStopped = false
        server.stopEngine = {
            assertTrue(requestScope.isCancelled)
            assertFalse(requests.isAccepting)
            engineStopped = true
        }
        val stop = async { server.stop() }
        runCurrent()
        advanceTimeBy(1_999.milliseconds)
        runCurrent()
        assertFalse(engineStopped)
        advanceTimeBy(1.milliseconds)
        runCurrent()
        stop.await()
        request.join()
        assertTrue(request.isCancelled)
        assertIs<ProxyStoppingCancellationException>(cancellation)
        assertTrue(engineStopped)
        assertFalse(server.isRunning.value)
        assertNull(server.requestLifecycle)
        assertEquals(2_000L, testScheduler.currentTime)
    }

    @Test
    fun cancelledRestartCleansUpButDoesNotStartReplacement() = runTest {
        val server = fakeServer()
        var starts = 0
        server.startEngine = { starts++ }
        server.start(9000).getOrThrow()
        val requests = requireNotNull(server.requestLifecycle)
        val request = launch {
            requests.track(reject = { error("Unexpected rejection") }) { awaitCancellation() }
        }
        runCurrent()
        var cleaned = false
        server.stopEngine = {
            assertTrue(currentCoroutineContext().isActive)
            delay(1.milliseconds)
            cleaned = true
        }
        val restart = async { server.restart(9001) }
        runCurrent()
        val cancellation = CancellationException("cancel restart")
        restart.cancel(cancellation)
        assertFailsWith<CancellationException> { restart.await() }
        restart.join()
        request.join()
        assertTrue(cleaned)
        assertEquals(1, starts)
        assertFalse(server.isRunning.value)
        assertNull(server.requestLifecycle)
    }

    @Test
    fun cancelledStartupCleansTemporaryEngineAndRethrowsOriginalCancellation() = runTest {
        val server = fakeServer()
        val entered = CompletableDeferred<Unit>()
        var cleanups = 0
        server.startEngine = { entered.complete(Unit); awaitCancellation() }
        server.stopEngine = {
            assertTrue(currentCoroutineContext().isActive)
            delay(1.milliseconds)
            cleanups++
        }
        val start = async { server.start(9000) }
        entered.await()
        val cancellation = CancellationException("cancel start")
        start.cancel(cancellation)
        assertCancellationPreserved(cancellation, assertFailsWith<CancellationException> { start.await() })
        start.join()
        assertEquals(1, cleanups)
        assertFalse(server.isRunning.value)
        assertNull(server.requestLifecycle)
        server.startEngine = {}
        server.start(9000).getOrThrow()
        server.stop()
    }

    @Test
    fun cancellationDuringStartupCleanupDoesNotReturnFailureResult() = runTest {
        val server = fakeServer()
        val entered = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        var returnedResult = false
        var cleaned = false
        server.startEngine = { throw IllegalStateException("start failed") }
        server.stopEngine = {
            entered.complete(Unit)
            release.await()
            cleaned = true
        }
        val start = async {
            server.start(9000)
            returnedResult = true
        }
        entered.await()
        start.cancel(CancellationException("cancel during cleanup"))
        release.complete(Unit)
        assertFailsWith<CancellationException> { start.await() }
        start.join()
        assertTrue(cleaned)
        assertFalse(returnedResult)
        assertNull(server.requestLifecycle)
        assertFalse(server.isRunning.value)
    }

    @Test
    fun nonBindStartupFailureCleansTemporaryEngineWithoutRetry() = runTest {
        val server = fakeServer()
        val failure = IllegalStateException("start failed")
        var starts = 0
        var cleanups = 0
        server.startEngine = { starts++; throw failure }
        server.stopEngine = { cleanups++ }
        assertSame(failure, server.start(9000).exceptionOrNull())
        assertEquals(1, starts)
        assertEquals(1, cleanups)
        assertFalse(server.isRunning.value)
        assertNull(server.requestLifecycle)
    }

    @Test
    fun portFallbackDoesNotTriggerConfigPersistence() = runTest {
        var updateConfigCalled = false
        val store = object : FakeConfigRepository(AppConfig(proxyPort = 9000)) {
            override fun updateConfig(transform: (AppConfig) -> AppConfig) {
                updateConfigCalled = true
                super.updateConfig(transform)
            }
        }
        val server = fakeServer(store, allowPortFallback = true)
        var starts = 0
        server.startEngine = { if (++starts == 1) throw BindException("Address already in use") }
        assertEquals(9001, server.start(9000).getOrThrow())
        assertFalse(updateConfigCalled, "端口顺延降级绝不能调用 updateConfig 污染持久化配置")
        assertEquals(9000, store.currentConfig.proxyPort)
        assertEquals(9001, server.actualPort.value)
        assertTrue(server.isRunning.value)
        server.stop()
    }

    @Test
    fun attachesOnlyWhenAnotherStudioProxyIsActuallyServing() = runTest {
        var updateConfigCalled = false
        val store = object : FakeConfigRepository(AppConfig(proxyPort = 8321)) {
            override fun updateConfig(transform: (AppConfig) -> AppConfig) {
                updateConfigCalled = true
                super.updateConfig(transform)
            }
        }
        // 默认 allowPortFallback = false（开发调试态/热重载默认行为）
        val server = fakeServer(store)
        server.isStudioProxyServingProbe = { true }
        var starts = 0
        server.startEngine = { starts++; throw BindException("Address already in use") }

        // 端口上确实有同产品代理在服务时，保持 8321 一致附着，不顺延
        val startedPort = server.start(8321).getOrThrow()
        assertEquals(8321, startedPort, "端口必须保持 8321 严格一致，不顺延")
        assertEquals(8321, server.actualPort.value, "实际对外端口必须为 8321")
        assertEquals(8321, store.currentConfig.proxyPort, "持久化配置绝不改变")
        assertFalse(updateConfigCalled, "绝不写盘更新配置")
        assertTrue(server.isRunning.value, "附着到既有代理后状态标记为已运行")
        assertNull(server.requestLifecycle, "后启动实例不启动独立的 serverEngine，不破坏前序实例代理")

        // 退出时不影响外部 socket
        server.stop()
        assertFalse(server.isRunning.value)
    }

    @Test
    fun unrelatedPortOccupantIsReportedAsFailureNotAttached() = runTest {
        val store = FakeConfigRepository(AppConfig(proxyPort = 8321))
        val server = fakeServer(store)
        // 端口被无关程序占用：探测不到同产品代理，绝不能假装附着成功
        server.isStudioProxyServingProbe = { false }
        server.startEngine = { throw BindException("Address already in use") }

        val result = server.start(8321)

        assertTrue(result.isFailure, "端口被无关程序占用必须如实报失败")
        assertFalse(server.isRunning.value, "未提供服务时不得标记为运行中")
        assertNull(server.requestLifecycle)
    }

    @Test
    fun failedStartupCleanupRetainsEngineForRetryAndDoesNotHideCancellation() = runTest {
        val server = fakeServer()
        val cancellation = CancellationException("cancel start")
        val cleanupFailure = IllegalStateException("stop failed")
        server.startEngine = { throw cancellation }
        server.stopEngine = { throw cleanupFailure }
        assertCancellationPreserved(cancellation, assertFailsWith<CancellationException> { server.start(9000) })
        assertEquals(cleanupFailure.message, cancellation.suppressed.single().message)
        val requests = requireNotNull(server.requestLifecycle)
        assertFalse(requests.isAccepting)
        assertTrue(server.start(9000).isFailure)
        var retried = false
        server.stopEngine = { retried = true }
        server.stop()
        assertTrue(retried)
        assertNull(server.requestLifecycle)
    }

    @Test
    fun engineCleanupIsBoundedAndFailureDoesNotPublishStopped() = runTest {
        val server = fakeServer()
        server.start(9000).getOrThrow()
        val requests = server.requestLifecycle
        server.stopEngine = { awaitCancellation() }
        val stop = async { runCatching { server.stop() } }
        runCurrent()
        advanceTimeBy(3.seconds)
        runCurrent()
        val failure = assertIs<IllegalStateException>(stop.await().exceptionOrNull())
        assertEquals("代理停止超时，请稍后重试停止或重启", failure.message)
        assertTrue(server.isRunning.value)
        assertSame(requests, server.requestLifecycle)
        assertFalse(requireNotNull(requests).isAccepting)
        server.stopEngine = {}
        server.restart(9000).getOrThrow()
        assertNotSame(requests, server.requestLifecycle)
        assertTrue(server.isRunning.value)
        server.stop()
    }

    @Test
    fun invalidRestartPortDoesNotStopRunningEngine() = runTest {
        val server = fakeServer()
        server.start(9000).getOrThrow()
        val requests = server.requestLifecycle
        server.stopEngine = { error("Must not stop for an invalid port") }
        assertIs<IllegalArgumentException>(server.restart(80).exceptionOrNull())
        assertTrue(server.isRunning.value)
        assertSame(requests, server.requestLifecycle)
        server.stopEngine = {}
        server.stop()
    }

    @Test
    fun stoppingAndRestartingProxyReleasesWatchesAndRejectsOldCallbacks() = runBlocking {
        val recorder = com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
        val oldProbe = recorder.sessionActivityProbe
        var callback: ((com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus) -> Unit)? = null
        var closed = 0
        recorder.resetActiveTracking()
        recorder.sessionActivityProbe = object : com.yuzhiqiang.antigravity.contracts.port.SessionActivityProbe {
            override fun probeSessionStatus(sessionId: String) =
                com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus.UNKNOWN

            override fun watchSession(
                sessionId: String,
                startedAtMillis: Long,
                onStatus: (com.yuzhiqiang.antigravity.domain.model.session.SessionTurnStatus) -> Unit
            ): AutoCloseable {
                callback = onStatus
                return AutoCloseable { closed++ }
            }
        }
        val server = fakeServer()
        try {
            server.start(9000).getOrThrow()
            val old = recorder.startActivity(
                "POST",
                "/generate",
                providerName = "sample",
                isOfficialPassthrough = true,
                sessionId = "s",
                routedAccountId = "a"
            )
            recorder.updateToolCallName(old, "run_command")
            recorder.finishActivity(old, 200, 1)
            val lateCallback = requireNotNull(callback)
            val stopFailure = IllegalStateException("stop failed")
            server.stopEngine = { throw stopFailure }
            assertEquals(stopFailure.message, assertFailsWith<IllegalStateException> { server.stop() }.message)
            assertTrue(server.isRunning.value)
            assertEquals(setOf("a"), recorder.activeServingAccountIds.value)
            assertEquals(0, closed)
            server.stopEngine = {}
            server.stop()
            assertTrue(recorder.activeServingAccountIds.value.isEmpty())
            assertEquals(1, closed)
            server.start(9001).getOrThrow()
            val fresh = recorder.startActivity(
                "POST",
                "/generate",
                providerName = "sample",
                isOfficialPassthrough = true,
                sessionId = "s",
                routedAccountId = "b"
            )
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
        val server = localServer(store)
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
        val nestedParamJson =
            """{"contents": [{"parts": [{"functionCall": {"name": "query", "args": {"model": "nested-gemini"}}}]}], "model": "custom-byok-model"}"""
        assertEquals("custom-byok-model", LocalProxyServer.fastSniffModelId(nestedParamJson))
        assertEquals("custom-byok-model", LocalProxyServer.fastSniffModelId(nestedParamJson.encodeToByteArray()))

        // 5. 纯嵌套参数无根模型时，快速嗅探安全降级返回 null
        val pureNestedParamJson =
            """{"contents": [{"parts": [{"functionCall": {"name": "query", "args": {"model": "nested-gemini"}}}]}]}"""
        assertEquals(null, LocalProxyServer.fastSniffModelId(pureNestedParamJson))
        assertEquals(null, LocalProxyServer.fastSniffModelId(pureNestedParamJson.encodeToByteArray()))

        // 6. 大报文中间深水区命中（SystemPrompt/Tools 超过 64KB，model 位于 80KB 处，后跟 100KB 对话内容）
        val deepHeadPadding = "s".repeat(80 * 1024)
        val deepTailPadding = "c".repeat(100 * 1024)
        val deepMiddleJson =
            """{"systemInstruction": {"parts": [{"text": "$deepHeadPadding"}]}, "model": "models/claude-sonnet-4-5", "contents": [{"parts": [{"text": "$deepTailPadding"}]}]}"""
        assertEquals("claude-sonnet-4-5", LocalProxyServer.fastSniffModelId(deepMiddleJson.encodeToByteArray()))
        assertEquals("claude-sonnet-4-5", LocalProxyServer.fastSniffModelId(deepMiddleJson))

        // 7. Cloud Code /v1internal request 顶层信封结构支持
        val envelopeJson =
            """{"project": "proj-1", "request": {"systemInstruction": {"parts": [{"text": "$largePadding"}]}, "model": "models/gemini-2.5-pro", "contents": []}}"""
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

        // 4. 超过 32 MiB 自适应溢出至临时文件，不再抛出 PayloadTooLargeException，确保报文完整读取
        val largePayload = ByteArray(33 * 1024 * 1024) { (it % 211).toByte() }
        val largeRead = ProxyRouteRegistry.readChannelToBytes(
            io.ktor.utils.io.ByteReadChannel(largePayload),
            largePayload.size.toLong()
        )
        assertEquals(largePayload.size, largeRead.size)
        assertTrue(largePayload.contentEquals(largeRead))
    }

    @Test
    fun generationPathReturnsMethodNotAllowedOnGet() {
        val store = FakeConfigRepository()
        val server = localServer(store)
        val port = runBlocking { server.start(24_322).getOrThrow() }
        try {
            val connection =
                URI("http://127.0.0.1:$port/v1/chat/completions").toURL().openConnection() as HttpURLConnection
            connection.requestMethod = "GET"
            assertEquals(405, connection.responseCode)
        } finally {
            runBlocking { server.stop() }
        }
    }
}
