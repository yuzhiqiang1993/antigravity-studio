package com.yuzhiqiang.antigravity.data.auth

import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.http.HttpStatusCode
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.cancel
import kotlinx.coroutines.runBlocking
import org.junit.Test
import kotlin.test.assertFailsWith

class GoogleAuthServiceCancellationTest {

    @Test
    fun exchangeCodeForTokensRethrowsCancellationException(): Unit = runBlocking {
        val mockEngine = MockEngine {
            throw CancellationException("exchange cancelled")
        }
        val client = HttpClient(mockEngine)
        val service = GoogleAuthService(httpClient = client, openBrowser = {})

        assertFailsWith<CancellationException> {
            service.exchangeCodeForTokens("code", "http://127.0.0.1", "verifier")
        }
    }

    @Test
    fun fetchUserInfoRethrowsCancellationException(): Unit = runBlocking {
        val mockEngine = MockEngine {
            throw CancellationException("fetch cancelled")
        }
        val client = HttpClient(mockEngine)
        val service = GoogleAuthService(httpClient = client, openBrowser = {})

        assertFailsWith<CancellationException> {
            service.fetchUserInfo("access-token")
        }
    }

    @Test
    fun refreshAccessTokenRethrowsCancellationException(): Unit = runBlocking {
        val mockEngine = MockEngine {
            throw CancellationException("refresh cancelled")
        }
        val client = HttpClient(mockEngine)
        val service = GoogleAuthService(httpClient = client, openBrowser = {})

        assertFailsWith<CancellationException> {
            service.refreshAccessToken("refresh-token", null)
        }
    }
}
