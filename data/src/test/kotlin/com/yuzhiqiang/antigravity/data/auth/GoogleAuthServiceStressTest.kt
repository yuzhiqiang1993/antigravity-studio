package com.yuzhiqiang.antigravity.data.auth

import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.http.HttpStatusCode
import kotlinx.coroutines.*
import org.junit.Test
import java.net.ServerSocket
import java.net.Socket
import java.net.URI
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class GoogleAuthServiceStressTest {

    private fun createService(): GoogleAuthService {
        val mockEngine = MockEngine {
            respond("{}", HttpStatusCode.OK)
        }
        val client = HttpClient(mockEngine)
        return GoogleAuthService(httpClient = client, openBrowser = {})
    }

    @Test
    fun testCancelBeforeStartIsSafeAndIdempotent() = runBlocking {
        val service = createService()
        // 单线程多次连续调用
        repeat(5) {
            service.cancelOAuthFlow()
        }
        // 多协程高并发调用
        coroutineScope {
            (1..20).map {
                async(Dispatchers.Default) {
                    service.cancelOAuthFlow()
                }
            }.awaitAll()
        }
        service.close()
    }

    @Test
    fun testStartOAuthFlowAndCancelReleasesPort() = runBlocking {
        val service = createService()
        val urlLatch = CountDownLatch(1)
        var callbackPort = -1

        val job = launch(Dispatchers.IO) {
            try {
                service.startOAuthFlow(
                    openBrowserDirectly = false,
                    onAuthUrlReady = { authUrl ->
                        val uri = URI(authUrl)
                        val redirectUri = uri.rawQuery.split("&")
                            .first { it.startsWith("redirect_uri=") }
                            .removePrefix("redirect_uri=")
                        val decoded = java.net.URLDecoder.decode(redirectUri, "UTF-8")
                        callbackPort = URI(decoded).port
                        urlLatch.countDown()
                    }
                )
            } catch (e: Exception) {
                // Expected cancellation
            }
        }

        assertTrue(urlLatch.await(5, TimeUnit.SECONDS), "OAuth 服务器未能正常启动并生成授权 URL")
        assertTrue(callbackPort in 41321..41350, "端口不在指定范围: $callbackPort")

        // 验证端口处于监听状态（能成功建立 TCP 连接）
        Socket("127.0.0.1", callbackPort).use { socket ->
            assertTrue(socket.isConnected)
        }

        // 调用取消
        service.cancelOAuthFlow()
        job.join()

        // 验证端口已被彻底释放，可由新的 ServerSocket 重新绑定
        var rebound = false
        for (i in 1..20) {
            try {
                ServerSocket(callbackPort, 1, java.net.InetAddress.getByName("127.0.0.1")).use { serverSocket ->
                    rebound = true
                    assertEquals(callbackPort, serverSocket.localPort)
                }
                break
            } catch (e: Exception) {
                delay(50)
            }
        }
        assertTrue(rebound, "OAuth 服务器关闭后本地端口 $callbackPort 未能及时释放")
        service.close()
    }

    @Test
    fun testExternalCoroutineCancellationReleasesPort() = runBlocking {
        val service = createService()
        val urlLatch = CountDownLatch(1)
        var callbackPort = -1

        val job = launch(Dispatchers.IO) {
            service.startOAuthFlow(
                openBrowserDirectly = false,
                onAuthUrlReady = { authUrl ->
                    val uri = URI(authUrl)
                    val redirectUri = uri.rawQuery.split("&")
                        .first { it.startsWith("redirect_uri=") }
                        .removePrefix("redirect_uri=")
                    val decoded = java.net.URLDecoder.decode(redirectUri, "UTF-8")
                    callbackPort = URI(decoded).port
                    urlLatch.countDown()
                }
            )
        }

        assertTrue(urlLatch.await(5, TimeUnit.SECONDS))
        job.cancelAndJoin()

        // 验证端口被释放
        var rebound = false
        for (i in 1..20) {
            try {
                ServerSocket(callbackPort, 1, java.net.InetAddress.getByName("127.0.0.1")).use { serverSocket ->
                    rebound = true
                    assertEquals(callbackPort, serverSocket.localPort)
                }
                break
            } catch (e: Exception) {
                delay(50)
            }
        }
        assertTrue(rebound, "协程取消后本地端口 $callbackPort 未能释放")
        service.close()
    }

    @Test
    fun testConcurrentMultipleCancelCallsWhileStarting() = runBlocking {
        val service = createService()
        val urlLatch = CountDownLatch(1)
        var callbackPort = -1

        val job = launch(Dispatchers.IO) {
            try {
                service.startOAuthFlow(
                    openBrowserDirectly = false,
                    onAuthUrlReady = { authUrl ->
                        val uri = URI(authUrl)
                        val redirectUri = uri.rawQuery.split("&")
                            .first { it.startsWith("redirect_uri=") }
                            .removePrefix("redirect_uri=")
                        val decoded = java.net.URLDecoder.decode(redirectUri, "UTF-8")
                        callbackPort = URI(decoded).port
                        urlLatch.countDown()
                    }
                )
            } catch (_: Exception) {}
        }

        assertTrue(urlLatch.await(5, TimeUnit.SECONDS))

        // 30 个并发 cancelOAuthFlow 调用同时发起
        coroutineScope {
            (1..30).map {
                async(Dispatchers.Default) {
                    service.cancelOAuthFlow()
                }
            }.awaitAll()
        }

        job.join()

        // 验证端口释放
        var rebound = false
        for (i in 1..20) {
            try {
                ServerSocket(callbackPort, 1, java.net.InetAddress.getByName("127.0.0.1")).use { serverSocket ->
                    rebound = true
                }
                break
            } catch (e: Exception) {
                delay(50)
            }
        }
        assertTrue(rebound, "并发取消后端口未能释放")
        service.close()
    }

    @Test
    fun testRepeatedOAuthFlowCyclesDoNotExhaustPorts() = runBlocking {
        val service = createService()
        // 循环执行 5 次启停，验证端口没有被永久占死导致 41321..41350 耗尽
        repeat(5) { cycle ->
            val urlLatch = CountDownLatch(1)
            var port = -1
            val job = launch(Dispatchers.IO) {
                try {
                    service.startOAuthFlow(
                        openBrowserDirectly = false,
                        onAuthUrlReady = { authUrl ->
                            val uri = URI(authUrl)
                            val redirectUri = uri.rawQuery.split("&")
                                .first { it.startsWith("redirect_uri=") }
                                .removePrefix("redirect_uri=")
                            val decoded = java.net.URLDecoder.decode(redirectUri, "UTF-8")
                            port = URI(decoded).port
                            urlLatch.countDown()
                        }
                    )
                } catch (_: Exception) {}
            }
            assertTrue(urlLatch.await(5, TimeUnit.SECONDS), "第 $cycle 次循环未能启动 OAuth 服务器")
            service.cancelOAuthFlow()
            job.join()
        }
        service.close()
    }
}
