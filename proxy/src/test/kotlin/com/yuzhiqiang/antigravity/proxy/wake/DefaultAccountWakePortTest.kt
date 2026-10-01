package com.yuzhiqiang.antigravity.proxy.wake

import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountWakeTarget
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe
import io.ktor.client.HttpClient
import io.ktor.client.engine.cio.CIO as ClientCIO
import io.ktor.http.ContentType
import io.ktor.http.HttpStatusCode
import io.ktor.server.application.call
import io.ktor.server.cio.CIO as ServerCIO
import io.ktor.server.engine.embeddedServer
import io.ktor.server.request.receiveText
import io.ktor.server.response.respondText
import io.ktor.server.routing.Route
import io.ktor.server.routing.post
import io.ktor.server.routing.routing
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.After
import org.junit.Test
import java.util.concurrent.CopyOnWriteArrayList
import kotlin.test.*

class DefaultAccountWakePortTest {

    @After
    fun tearDown() {
        OfficialCatalogProbe.clearRawOfficialCatalog()
    }

    private fun createTestAccount(): AccountInfo =
        AccountInfo(
            id = "test-acc-1",
            profile = AccountProfile(email = "test@example.com"),
            tokens = OAuthTokens(
                accessToken = "valid-token",
                refreshToken = "refresh-token",
                expiryTimestamp = System.currentTimeMillis() / 1000L + 3600L
            )
        )

    private fun withTestServer(
        routes: Route.() -> Unit,
        block: suspend (port: Int, client: HttpClient) -> Unit
    ) = runBlocking {
        val server = embeddedServer(ServerCIO, host = "127.0.0.1", port = 0) {
            routing(routes)
        }.start(wait = false)
        val client = HttpClient(ClientCIO)
        try {
            val port = server.engine.resolvedConnectors().first().port
            block(port, client)
        } finally {
            server.stop(100, 100)
            client.close()
        }
    }

    @Test
    fun testGetEndpointsIncludesDefaultUrls() {
        val endpoints = DefaultAccountWakePort.getEndpoints()
        assertTrue(endpoints.isNotEmpty())
        assertTrue(endpoints.any { it.contains("daily-cloudcode-pa.googleapis.com") })
        assertTrue(endpoints.any { it.contains("cloudcode-pa.googleapis.com") })
    }

    @Test
    fun testWakeAccountFallbackWhenFirstCandidateHits429() {
        val requestedModels = CopyOnWriteArrayList<String>()

        withTestServer(
            routes = {
                post("/v1internal:streamGenerateContent") {
                    val body = call.receiveText()
                    val root = Json.parseToJsonElement(body).jsonObject
                    val model = root["model"]?.jsonPrimitive?.content ?: "unknown"
                    requestedModels.add(model)

                    if (model == "gemini-3.8-flash-high") {
                        call.respondText(
                            """{"error": {"code": 429, "message": "Resource exhausted"}}""",
                            contentType = ContentType.Application.Json,
                            status = HttpStatusCode.TooManyRequests
                        )
                    } else {
                        call.respondText(
                            """data: {"response":{"candidates":[{"content":{"parts":[{"text":"Hello from $model"}]}}]}}""" + "\n\n",
                            contentType = ContentType.Text.EventStream,
                            status = HttpStatusCode.OK
                        )
                    }
                }
            }
        ) { port, client ->
            val origEnv = System.getProperty("ANTIGRAVITY_CLOUD_CODE_URL")
            try {
                System.setProperty("ANTIGRAVITY_CLOUD_CODE_URL", "http://127.0.0.1:$port")
                val wakePort = DefaultAccountWakePort(clientProvider = { client })
                val account = createTestAccount()

                val result = wakePort.wakeAccount(
                    account = account,
                    target = AccountWakeTarget.GEMINI,
                    model = "gemini-3.8-flash-high",
                    token = "token",
                    projectId = "cloudaicompanion-enterprise",
                    prompt = "hi"
                )

                assertTrue(result.isSuccess, "首选模型 429 时应自动尝试后续候选模型激活成功")
                val callResult = result.getOrNull()
                assertNotNull(callResult)
                assertTrue(callResult.responseText?.contains("Hello from") == true)
                assertTrue(requestedModels.size >= 2, "应尝试过至少两个模型（首选 429，次选成功）")
                assertEquals("gemini-3.8-flash-high", requestedModels[0])
            } finally {
                if (origEnv != null) System.setProperty("ANTIGRAVITY_CLOUD_CODE_URL", origEnv)
                else System.clearProperty("ANTIGRAVITY_CLOUD_CODE_URL")
            }
        }
    }

    @Test
    fun testCandidateModelAliasResolutionFromOfficialCatalog() {
        val requestedModels = CopyOnWriteArrayList<String>()

        withTestServer(
            routes = {
                post("/v1internal:streamGenerateContent") {
                    val body = call.receiveText()
                    val root = Json.parseToJsonElement(body).jsonObject
                    val model = root["model"]?.jsonPrimitive?.content ?: "unknown"
                    requestedModels.add(model)

                    if (model == "catalog-opus-custom") {
                        // 目录名未在端点注册，返回 404
                        call.respondText("Not Found", status = HttpStatusCode.NotFound)
                    } else if (model == "claude-opus-4-6") {
                        // 真实规范名调用成功
                        call.respondText(
                            """data: {"response":{"candidates":[{"content":{"parts":[{"text":"Claude Opus ready"}]}}]}}""" + "\n\n",
                            contentType = ContentType.Text.EventStream,
                            status = HttpStatusCode.OK
                        )
                    } else {
                        call.respondText("Not Found", status = HttpStatusCode.NotFound)
                    }
                }
            }
        ) { port, client ->
            // 模拟已注入官方模型目录别名
            OfficialCatalogProbe.setRawOfficialCatalog(
                """
                {
                  "response": {
                    "models": {
                      "catalog-opus-custom": {
                        "vertexModelId": "claude-opus-4-6@20260201",
                        "canonicalModelId": "claude-opus-4-6",
                        "modelProvider": "MODEL_PROVIDER_ANTHROPIC"
                      }
                    }
                  }
                }
                """.trimIndent()
            )

            val origEnv = System.getProperty("ANTIGRAVITY_CLOUD_CODE_URL")
            try {
                System.setProperty("ANTIGRAVITY_CLOUD_CODE_URL", "http://127.0.0.1:$port")
                val wakePort = DefaultAccountWakePort(clientProvider = { client })
                val account = createTestAccount()

                val result = wakePort.wakeAccount(
                    account = account,
                    target = AccountWakeTarget.CLAUDE,
                    model = "catalog-opus-custom",
                    token = "token",
                    projectId = "cloudaicompanion-enterprise",
                    prompt = "hi"
                )

                assertTrue(result.isSuccess, "别名解析应允许通过 canonicalModelId 成功唤醒: ${result.exceptionOrNull()?.message}")
                val callResult = result.getOrNull()
                assertNotNull(callResult)
                assertEquals("claude-opus-4-6", callResult.model)
                assertEquals("Claude Opus ready", callResult.responseText)
                assertTrue("catalog-opus-custom" in requestedModels)
                assertTrue("claude-opus-4-6" in requestedModels)
            } finally {
                if (origEnv != null) System.setProperty("ANTIGRAVITY_CLOUD_CODE_URL", origEnv)
                else System.clearProperty("ANTIGRAVITY_CLOUD_CODE_URL")
            }
        }
    }

    @Test
    fun testThinkingModelResponseExtractsThoughtAndFinishReason() {
        withTestServer(
            routes = {
                post("/v1internal:streamGenerateContent") {
                    call.respondText(
                        """data: {"response":{"candidates":[{"content":{"parts":[{"thought":"Thinking process..."}]},"finishReason":"STOP"}]}}""" + "\n\n",
                        contentType = ContentType.Text.EventStream,
                        status = HttpStatusCode.OK
                    )
                }
            }
        ) { port, client ->
            val origEnv = System.getProperty("ANTIGRAVITY_CLOUD_CODE_URL")
            try {
                System.setProperty("ANTIGRAVITY_CLOUD_CODE_URL", "http://127.0.0.1:$port")
                val wakePort = DefaultAccountWakePort(clientProvider = { client })
                val account = createTestAccount()

                val result = wakePort.wakeAccount(
                    account = account,
                    target = AccountWakeTarget.GEMINI,
                    model = "gemini-3.8-flash-high",
                    token = "token",
                    projectId = "cloudaicompanion-enterprise",
                    prompt = "hi"
                )

                assertTrue(result.isSuccess)
                val callResult = result.getOrNull()
                assertNotNull(callResult)
                assertEquals("Thinking process...", callResult.responseText)
            } finally {
                if (origEnv != null) System.setProperty("ANTIGRAVITY_CLOUD_CODE_URL", origEnv)
                else System.clearProperty("ANTIGRAVITY_CLOUD_CODE_URL")
            }
        }
    }

    @Test
    fun testThinkingModelWithThoughtSignatureAndRegularText() {
        withTestServer(
            routes = {
                post("/v1internal:streamGenerateContent") {
                    val responseJson = """
                    [
                      {
                        "response": {
                          "candidates": [
                            {
                              "content": {
                                "role": "model",
                                "parts": [
                                  { "thoughtSignature": "Ev4CCvsCAWkUfRPstqhg" }
                                ]
                              }
                            }
                          ]
                        }
                      },
                      {
                        "response": {
                          "candidates": [
                            {
                              "content": {
                                "role": "model",
                                "parts": [
                                  { "text": "Thinking deeply...", "thought": true }
                                ]
                              }
                            }
                          ]
                        }
                      },
                      {
                        "response": {
                          "candidates": [
                            {
                              "content": {
                                "role": "model",
                                "parts": [
                                  { "text": "Hi! I am Gemini." }
                                ]
                              }
                            }
                          ]
                        }
                      }
                    ]
                    """.trimIndent()
                    call.respondText(
                        responseJson,
                        contentType = ContentType.Application.Json,
                        status = HttpStatusCode.OK
                    )
                }
            }
        ) { port, client ->
            val origEnv = System.getProperty("ANTIGRAVITY_CLOUD_CODE_URL")
            try {
                System.setProperty("ANTIGRAVITY_CLOUD_CODE_URL", "http://127.0.0.1:$port")
                val wakePort = DefaultAccountWakePort(clientProvider = { client })
                val account = createTestAccount()

                val result = wakePort.wakeAccount(
                    account = account,
                    target = AccountWakeTarget.GEMINI,
                    model = "gemini-3.8-flash-high",
                    token = "token",
                    projectId = "cloudaicompanion-enterprise",
                    prompt = "hi"
                )

                assertTrue(result.isSuccess)
                val callResult = result.getOrNull()
                assertNotNull(callResult)
                assertEquals("Hi! I am Gemini.", callResult.responseText)
            } finally {
                if (origEnv != null) System.setProperty("ANTIGRAVITY_CLOUD_CODE_URL", origEnv)
                else System.clearProperty("ANTIGRAVITY_CLOUD_CODE_URL")
            }
        }
    }

    @Test
    fun testResolveProjectIdUsesLoadCodeAssist() {
        withTestServer(
            routes = {
                post("/v1internal:loadCodeAssist") {
                    call.respondText(
                        """{"cloudaicompanionProject":"custom-resolved-project"}""",
                        contentType = ContentType.Application.Json,
                        status = HttpStatusCode.OK
                    )
                }
            }
        ) { port, client ->
            val origEnv = System.getProperty("ANTIGRAVITY_CLOUD_CODE_URL")
            try {
                System.setProperty("ANTIGRAVITY_CLOUD_CODE_URL", "http://127.0.0.1:$port")
                val wakePort = DefaultAccountWakePort(clientProvider = { client })
                val account = createTestAccount()

                val pId = wakePort.resolveProjectId(account, "token")
                assertEquals("custom-resolved-project", pId)
            } finally {
                if (origEnv != null) System.setProperty("ANTIGRAVITY_CLOUD_CODE_URL", origEnv)
                else System.clearProperty("ANTIGRAVITY_CLOUD_CODE_URL")
            }
        }
    }
}
