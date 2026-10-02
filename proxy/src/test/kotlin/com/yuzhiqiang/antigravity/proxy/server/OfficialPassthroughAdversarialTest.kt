package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.core.buffer.ByteArrayPool
import com.yuzhiqiang.antigravity.core.buffer.PooledChunk
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import com.yuzhiqiang.antigravity.proxy.activity.ActivityStatisticsWorker
import io.ktor.client.HttpClient
import io.ktor.client.call.body
import io.ktor.client.engine.cio.CIO as ClientCIO
import io.ktor.client.request.prepareGet
import io.ktor.http.ContentType
import io.ktor.http.HttpStatusCode
import io.ktor.server.cio.CIO as ServerCIO
import io.ktor.server.engine.embeddedServer
import io.ktor.server.response.respondTextWriter
import io.ktor.server.routing.get
import io.ktor.server.routing.routing
import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.readUTF8Line
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class OfficialPassthroughAdversarialTest {

    @BeforeTest
    @AfterTest
    fun cleanup() {
        ByteArrayPool.clear()
        runBlocking {
            ActivityStatisticsWorker.flush()
        }
    }

    /**
     * 挑战 1：验证 SseByteObserver 在脏缓冲环境下的边界与切片安全性（Dirty Buffer Isolation）
     * 从 ByteArrayPool 复用的数组往往残留上一次请求的陈旧数据。
     * 验证 accept(bytes, offset, length) 在切片前后充满噪音干扰数据时，
     * 绝不越界解析任何 offset 之前或 length 之后的陈旧内容。
     */
    @Test
    fun testSseByteObserverIgnoresDirtyBufferPadding() {
        val observer = OfficialSseByteObserver()
        val rawBuffer = ByteArrayPool.acquire(ByteArrayPool.BUCKET_8K)
        // 刻意在整个缓冲区填满干扰 SSE 帧和脏数据
        rawBuffer.fill('X'.code.toByte())
        val fakeGarbage = "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"GARBAGE\"}]}}]}\n\n".toByteArray()
        System.arraycopy(fakeGarbage, 0, rawBuffer, 0, fakeGarbage.size)
        System.arraycopy(fakeGarbage, 0, rawBuffer, 2000, fakeGarbage.size)

        // 在偏移 100 处写入真实的有效 SSE 帧
        val validPayload = "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"CLEAN_TOKEN\"}]}}]}\n\n".toByteArray()
        val offset = 100
        val length = validPayload.size
        System.arraycopy(validPayload, 0, rawBuffer, offset, length)

        val observations = mutableListOf<String>()
        // 传入包含 offset 和 length 的 PooledChunk
        val chunk = PooledChunk(rawBuffer, length, deliveredAt = 100L, deliveryId = 1L)
        // 模拟观察者消费切片（内部为 offset = 0，但此处针对底层切片 API 验证）
        observer.accept(rawBuffer, offset, length, deliveredAt = 100L, deliveryId = 1L) { observation, _, _ ->
            if (observation.hasMeaningfulContent) {
                observations.addAll(observation.textParts)
            }
        }
        chunk.close()

        assertEquals(listOf("CLEAN_TOKEN"), observations, "观察者解析了切片之外的脏数据！")
        assertEquals(1, ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K))
    }

    /**
     * 挑战 2：实证复现流式旁路观测协程取消导致的 PooledChunk 内存泄漏
     * 场景：客户端正常接收流式响应，但在转发过程中，旁路 observationJob 被意外取消
     * （例如全局作用域取消、超时治理或工作线程重启）。
     * 
     * 缺陷机理：
     * 1. OfficialPassthroughResponseHandler.kt:331 中存在 `if (t is CancellationException) throw t`，
     *    使得 observationJob 在捕获到取消异常时直接向外重新抛出，跳过了 `observationLost.set(true)` 和 `observationChannel.cancel()`；
     * 2. 管道主发送线程在循环中继续向未取消的 observationChannel 发送 PooledChunk；
     * 3. 流结束时，finally 仅调用 `observationChannel.close()` 而非 `cancel()`；
     * 4. 由于 Kotlin 协程通道的语义，close() 仅关闭发送端，不会对通道内未消费的缓冲元素触发 onUndeliveredElement；
     * 5. 这导致积压在通道中的所有 PooledChunk 永远无法被 close()，借出的 8KB 数组永久脱离 ByteArrayPool，造成内存泄漏与池耗尽。
     */
    @Test
    fun testObservationCancellationLeakEmpiricalReproduction() = runBlocking {
        val totalChunks = 20
        ByteArrayPool.clear()
        repeat(totalChunks) { ByteArrayPool.release(ByteArray(ByteArrayPool.BUCKET_8K)) }
        ActivityStatisticsWorker.flush()

        val logId = ActivityRecorder.startActivity(
            "POST",
            "/leak-adversarial-test",
            providerName = "test",
            isOfficialPassthrough = true
        )

        val upstreamFinished = CompletableDeferred<Unit>()
        val forwardingFinished = CompletableDeferred<Unit>()
        val client = HttpClient(ClientCIO)

        val upstream = embeddedServer(ServerCIO, host = "127.0.0.1", port = 0) {
            routing {
                get("/upstream-leak") {
                    call.respondTextWriter(ContentType.Text.EventStream) {
                        for (i in 0 until totalChunks) {
                            write("data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"chunk-$i\"}]}}]}\n\n")
                            flush()
                            delay(15.milliseconds)
                        }
                        write("data: [DONE]\n\n")
                        flush()
                    }
                    upstreamFinished.complete(Unit)
                }
            }
        }

        try {
            upstream.start(wait = false)
            val upstreamPort = upstream.engine.resolvedConnectors().single().port

            val studio = embeddedServer(ServerCIO, host = "127.0.0.1", port = 0) {
                routing {
                    get("/studio-leak") {
                        try {
                            client.prepareGet("http://127.0.0.1:$upstreamPort/upstream-leak").execute { response ->
                                val result = OfficialPassthroughResponseHandler { 0 }.handle(
                                    call = call,
                                    path = "/v1/models/local:streamGenerateContent",
                                    modelId = "local",
                                    timing = RequestTiming(),
                                    logId = logId,
                                    isDebug = false,
                                    isStreaming = true,
                                    attempt = 1,
                                    canRetryStatus = false,
                                    onResponseStarted = {},
                                    response = response
                                )
                                assertEquals(200, result.status)
                            }
                            forwardingFinished.complete(Unit)
                        } catch (error: Throwable) {
                            forwardingFinished.completeExceptionally(error)
                            throw error
                        }
                    }
                }
            }

            try {
                studio.start(wait = false)
                val studioPort = studio.engine.resolvedConnectors().single().port

                withTimeout(15.seconds) {
                    client.prepareGet("http://127.0.0.1:$studioPort/studio-leak").execute { response ->
                        assertEquals(HttpStatusCode.OK, response.status)
                        val source: ByteReadChannel = response.body()

                        // 读前 2 个 chunk
                        var readCount = 0
                        while (readCount < 2) {
                            val line = source.readUTF8Line() ?: break
                            if (line.startsWith("data: ") && !line.contains("[DONE]")) {
                                readCount++
                            }
                        }

                        // 模拟旁路统计协程意外被取消
                        val observationJobs = ActivityStatisticsWorker.observationScope.coroutineContext[Job]?.children?.toList()
                        observationJobs?.forEach { it.cancel() }

                        // 继续完整读完剩余流
                        while (true) {
                            val line = source.readUTF8Line() ?: break
                            if (line.contains("[DONE]")) break
                        }
                    }
                }

                withTimeout(5.seconds) {
                    upstreamFinished.await()
                    forwardingFinished.await()
                }

                try {
                    withTimeout(2.seconds) { ActivityStatisticsWorker.flush() }
                } catch (_: Throwable) {}

                // 核心实证断言：
                // 总共发送了 totalChunks (20) 个 chunk + 1 个 firstBuffer + 1 个 while buffer。
                // 若无泄漏，请求结束后所有借出的 8KB 缓冲区均应被归还（至少应当绝大部分归还至池中）。
                // 但由于漏洞，第 3 到第 20 个 chunk（共 18 个 PooledChunk）积压在未取消的通道中无法释放，
                // 池中可用缓冲区数量将仅剩 1~2 个（而非期望的归还量）！
                val availableBuffers = ByteArrayPool.availableBuffers(ByteArrayPool.BUCKET_8K)
                
                // 此处断言：可用缓冲区必须 >= 15（证明所有或绝大部分 chunk 均被正常回收）
                // 在存在漏洞时，此断言将精确失败，实证复现泄漏！
                assertTrue(
                    availableBuffers >= 15,
                    "检测到 PooledChunk 泄漏！发送 20 个 chunk 后池中仅有 $availableBuffers 个缓冲可用，剩余 chunk 未被释放回 ByteArrayPool！"
                )
            } finally {
                studio.stop(100, 500)
            }
        } finally {
            upstream.stop(100, 500)
            client.close()
        }
    }
}
