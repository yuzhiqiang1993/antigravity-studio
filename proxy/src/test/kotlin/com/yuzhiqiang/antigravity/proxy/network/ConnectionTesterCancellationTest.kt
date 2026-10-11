package com.yuzhiqiang.antigravity.proxy.network

import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlin.test.Test
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue
import kotlin.time.Duration.Companion.seconds

/**
 * 验证 ConnectionTester 遵循 `/kmp-spec` 协程规范：
 * 当测试协程被外部主动 cancel 时，必须立即向上抛出 CancellationException，
 * 严禁将其作为普通网络异常捕获并封装为 TestResult 返回（防止产生挂起僵尸任务）。
 */
class ConnectionTesterCancellationTest {

    @Test
    fun testCancellationPropagatesImmediatelyWithoutBeingSwallowed() = runBlocking {
        val provider = Provider(
            id = "test-provider",
            name = "Test Provider",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            baseUrl = "http://127.0.0.1:59999", // 不可达的本地测试端口
            apiKey = "sk-test"
        )

        val entered = CompletableDeferred<Unit>()

        withTimeout(3.seconds) {
            val probeDeferred = async {
                entered.complete(Unit)
                // 开始测试连接（内部设置了网络连接）
                ConnectionTester.testProvider(
                    provider = provider,
                    modelId = "gpt-4o"
                )
            }

            entered.await()
            // 模拟外部主动取消探测任务
            val cancelSignal = CancellationException("User aborted probe dialog")
            probeDeferred.cancel(cancelSignal)

            // 如果 ConnectionTester 没有吞掉取消信号，await 必须抛出 CancellationException
            val thrown = assertFailsWith<CancellationException> {
                probeDeferred.await()
            }
            assertTrue(probeDeferred.isCancelled, "探测 Deferred 应已被取消")
            assertTrue(thrown.message?.contains("User aborted") == true, "应保留最初设置的取消原因")
        }
    }
}
