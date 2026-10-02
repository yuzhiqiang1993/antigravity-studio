package com.yuzhiqiang.antigravity.data.session.title

import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.MockEngineConfig
import io.ktor.client.engine.mock.MockRequestHandler
import io.ktor.client.engine.mock.respond
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.content.TextContent
import io.ktor.utils.io.ByteChannel
import io.ktor.utils.io.writeStringUtf8
import io.ktor.http.headersOf
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.*
import java.util.UUID
import kotlin.test.*

@OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)
class CloudCodeAiTitleClientTest {
    private val title = "修复代理连接池泄漏"

    @Test
    fun aDetailedCloudTitleIsAcceptedWithoutFallingBackToAGenericTitle() = runTest {
        val detailedTitle = "优化标题提示词并修复重试取消问题"
        fixture { respond(titleResponse(detailedTitle)) }.use { fixture ->
            val service = SessionAiTitleService(cloudClient = fixture.cloud)
            assertEquals(detailedTitle, service.suggestTitle("session", "优化标题", null, null, null, null, workspaceName = "会话模块"))
            assertEquals(1, fixture.generationRequests.size)
        }
    }

    @Test
    fun unchangedTitleIsAcceptedWithoutTryingOtherModels() = runTest {
        fixture { respond(titleResponse(title)) }.use { fixture ->
            assertEquals(title, fixture.cloud.tryGenerateWithLlm("修复代理连接池", title, true))
            assertEquals(1, fixture.generationRequests.size)
        }
    }

    @Test
    fun englishTitlesUseThirtyWordsInBothTheRequestAndResponse() = runTest {
        val englishTitle = (List(29) { "compatibility" } + "HTTP/2").joinToString(" ")
        fixture { respond(titleResponse(englishTitle)) }.use { fixture ->
            assertEquals(englishTitle, fixture.cloud.tryGenerateWithLlm("Improve connection reuse", "$englishTitle extra", false))
            val request = fixture.generationRequests.single().payload()["request"]!!.jsonObject
            val inputText = request["contents"]!!.jsonArray.single().jsonObject["parts"]!!.jsonArray.single().jsonObject["text"]!!.jsonPrimitive.content
            val input = Json.parseToJsonElement(inputText).jsonObject
            assertEquals(englishTitle, input["currentTitle"]!!.jsonPrimitive.content)
        }
    }

    @Test
    fun instructionsAndConversationDataAreSeparatedAndBounded() = runTest {
        fixture { respond(titleResponse(title)) }.use { fixture ->
            fixture.cloud.tryGenerateWithLlm("初始目标" + "上下文".repeat(5000) + "最新成果", "legacy-title-marker", true)
            val payload = fixture.generationRequests.single().payload()
            val request = payload["request"]!!.jsonObject
            val instructions = request["systemInstruction"]!!.jsonObject["parts"]!!.jsonArray.single().jsonObject["text"]!!.jsonPrimitive.content
            val inputText = request["contents"]!!.jsonArray.single().jsonObject["parts"]!!.jsonArray.single().jsonObject["text"]!!.jsonPrimitive.content
            val input = Json.parseToJsonElement(inputText).jsonObject
            val template = requireNotNull(javaClass.getResourceAsStream("/prompts/session-title.txt"))
                .bufferedReader(Charsets.UTF_8).use { it.readText().trim() }
            assertEquals(template.replace("{{TITLE_LANGUAGE}}", "中文").replace("{{MAX_TITLE_LENGTH}}", "20个字"), instructions)
            assertFalse(instructions.contains("legacy-title-marker"))
            assertEquals("legacy-title-marker", input["currentTitle"]!!.jsonPrimitive.content)
            val context = input["conversation"]!!.jsonPrimitive.content
            assertTrue(context.length <= 4000)
            assertTrue(context.startsWith("初始目标"))
            assertTrue(context.endsWith("最新成果"))
        }
    }

    @Test
    fun configuredModelIsTriedFirstAndFallsBackWhenUnavailable() = runTest {
        fixture(preferredModel = "user-selected-model") { request ->
            if (request.payload()["model"]!!.jsonPrimitive.content == "user-selected-model") {
                respond("missing", HttpStatusCode.NotFound)
            } else respond(titleResponse(title))
        }.use { fixture ->
            assertEquals(title, fixture.cloud.tryGenerateWithLlm("修复代理连接池", null, true))
            assertEquals("user-selected-model", fixture.generationRequests.first().payload()["model"]!!.jsonPrimitive.content)
            assertEquals(CloudCodeAiTitleClient.CANDIDATE_MODELS.first(), fixture.generationRequests.last().payload()["model"]!!.jsonPrimitive.content)
        }
    }

    @Test
    fun slowProjectLookupStillTriesTheFallbackEndpoint() = runTest {
        fixture(loadHandler = { request ->
            if (!request.url.host.startsWith("daily-")) delay(10.seconds)
            respond("""{"cloudaicompanionProject":"fallback-project"}""")
        }) { request ->
            if (request.payload()["project"]!!.jsonPrimitive.content == "fallback-project") respond(titleResponse(title))
            else respond("invalid project", HttpStatusCode.BadRequest)
        }.use { fixture ->
            assertEquals(title, fixture.cloud.tryGenerateWithLlm("修复代理连接池", null, true))
            assertTrue(testScheduler.currentTime <= 2500)
        }
    }

    @Test
    fun endpointFailureTriesTheSameModelOnTheFallbackEndpointFirst() = runTest {
        fixture { request ->
            if (request.url.host.startsWith("daily-")) respond(titleResponse(title))
            else respond("unavailable", HttpStatusCode.ServiceUnavailable)
        }.use { fixture ->
            assertEquals(title, fixture.cloud.tryGenerateWithLlm("修复代理连接池", null, true))
            val requests = fixture.generationRequests
            assertEquals(2, requests.size)
            assertEquals(requests[0].payload()["model"], requests[1].payload()["model"])
            assertTrue(requests[1].url.host.startsWith("daily-"))
        }
    }

    @Test
    fun slowEndpointIsCancelledAndFallbackStillHasTimeToRespond() = runTest {
        var cancelled = false
        fixture { request ->
            if (!request.url.host.startsWith("daily-")) {
                try {
                    delay(10.seconds)
                } catch (error: CancellationException) {
                    cancelled = true
                    throw error
                }
            }
            respond(titleResponse(title))
        }.use { fixture ->
            assertEquals(title, fixture.cloud.tryGenerateWithLlm("修复代理连接池", null, true))
            assertTrue(cancelled)
            assertTrue(testScheduler.currentTime < 10_000)
        }
    }

    @Test
    fun completeSseTitleReturnsBeforeTheServerClosesTheStream() = runTest {
        val channel = ByteChannel(autoFlush = true)
        channel.writeStringUtf8("data: ${titleResponse(title)}\n\n")
        fixture { respond(channel, headers = headersOf(HttpHeaders.ContentType, "text/event-stream")) }.use { fixture ->
            try {
                assertEquals(title, fixture.cloud.tryGenerateWithLlm("修复代理连接池", null, true))
                assertEquals(0, testScheduler.currentTime)
                assertEquals(1, fixture.generationRequests.size)
            } finally {
                channel.cancel(null)
            }
        }
    }

    @Test
    fun totalBudgetAppliesEvenWhenTheClientIsCalledDirectly() = runTest {
        fixture {
            delay(1.seconds)
            respond("unavailable", HttpStatusCode.ServiceUnavailable)
        }.use { fixture ->
            val result = withTimeout(16.seconds) { fixture.cloud.tryGenerateWithLlm("修复代理连接池", null, true) }
            assertNull(result)
            assertTrue(testScheduler.currentTime <= 15_000)
        }
    }

    @Test
    fun unauthorizedResponseRefreshesOnceAndRetriesTheSameRequest() = runTest {
        var refreshes = 0
        fixture(tokenRefresher = {
            refreshes++
            Result.success(OAuthTokens("new-access", "refresh", Long.MAX_VALUE))
        }) { request ->
            if (request.headers[HttpHeaders.Authorization] == "Bearer new-access") respond(titleResponse(title))
            else respond("expired", HttpStatusCode.Unauthorized)
        }.use { fixture ->
            assertEquals(title, fixture.cloud.tryGenerateWithLlm("修复代理连接池", null, true))
            assertEquals(1, refreshes)
            assertEquals(2, fixture.generationRequests.size)
            assertEquals(fixture.generationRequests[0].url, fixture.generationRequests[1].url)
            assertEquals(fixture.generationRequests[0].payload(), fixture.generationRequests[1].payload())
        }
    }

    @Test
    fun repeatedUnauthorizedAndForbiddenResponsesStopWithoutModelFanout() = runTest {
        for (status in listOf(HttpStatusCode.Unauthorized, HttpStatusCode.Forbidden)) {
            var refreshes = 0
            fixture(tokenRefresher = {
                refreshes++
                Result.success(OAuthTokens("new-access", "refresh", Long.MAX_VALUE))
            }) { respond("denied", status) }.use { fixture ->
                assertNull(fixture.cloud.tryGenerateWithLlm("修复代理连接池", null, true))
                assertEquals(if (status == HttpStatusCode.Unauthorized) 1 else 0, refreshes)
                assertEquals(if (status == HttpStatusCode.Unauthorized) 2 else 1, fixture.generationRequests.size)
            }
        }
    }

    @Test
    fun quotaFailureMovesToTheNextModelWithoutRetryingItsOtherEndpoint() = runTest {
        fixture { request ->
            if (request.payload()["model"]!!.jsonPrimitive.content == CloudCodeAiTitleClient.CANDIDATE_MODELS.first()) {
                respond("quota", HttpStatusCode.TooManyRequests)
            } else respond(titleResponse(title))
        }.use { fixture ->
            assertEquals(title, fixture.cloud.tryGenerateWithLlm("修复代理连接池", null, true))
            assertEquals(2, fixture.generationRequests.size)
            assertEquals(CloudCodeAiTitleClient.CANDIDATE_MODELS[1], fixture.generationRequests[1].payload()["model"]!!.jsonPrimitive.content)
        }
    }

    @Test
    fun serviceKeepsAnUnchangedValidCloudTitleInsteadOfLocallyRewritingIt() = runTest {
        fixture { respond(titleResponse(title)) }.use { fixture ->
            val service = SessionAiTitleService(cloudClient = fixture.cloud)
            assertEquals(title, service.suggestTitle("session", title, null, null, null, null, workspaceName = "代理模块"))
            assertEquals(1, fixture.generationRequests.size)
        }
    }

    @Test
    fun simultaneousWaitersShareOneRequestAndCompletedRequestsAreReleased() = runTest {
        var generations = 0
        val release = CompletableDeferred<Unit>()
        fixture {
            generations++
            release.await()
            respond(titleResponse(title))
        }.use { fixture ->
            val service = SessionAiTitleService(cloudClient = fixture.cloud)
            val requests = List(3) {
                async { service.suggestTitle("session", null, null, null, null, null, workspaceName = "proxy") }
            }
            runCurrent()
            assertEquals(1, generations)
            release.complete(Unit)
            assertEquals(List(3) { title }, requests.awaitAll())
            assertEquals(title, service.suggestTitle("session", null, null, null, null, null, workspaceName = "proxy"))
            assertEquals(2, generations)
        }
    }

    @Test
    fun cancellingOneWaiterDoesNotCancelAnotherWaiterForTheSameTitle() = runTest {
        val entered = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        fixture {
            entered.complete(Unit)
            release.await()
            respond(titleResponse(title))
        }.use { fixture ->
            val service = SessionAiTitleService(cloudClient = fixture.cloud)
            val first = async { service.suggestTitle("session", null, null, null, null, null, workspaceName = "代理模块") }
            entered.await()
            val second = async { service.suggestTitle("session", null, null, null, null, null, workspaceName = "代理模块") }
            runCurrent()
            first.cancelAndJoin()
            release.complete(Unit)
            assertEquals(title, second.await())
            assertEquals(1, fixture.generationRequests.size)
        }
    }

    @Test
    fun differentLanguagesDoNotShareInflightResults() = runTest {
        val release = CompletableDeferred<Unit>()
        var generations = 0
        fixture { request ->
            generations++
            release.await()
            val instructions = request.payload()["request"]!!.jsonObject["systemInstruction"]!!.jsonObject["parts"]!!
                .jsonArray.single().jsonObject["text"]!!.jsonPrimitive.content
            val template = requireNotNull(javaClass.getResourceAsStream("/prompts/session-title.txt"))
                .bufferedReader(Charsets.UTF_8).use { it.readText().trim() }
            val chinesePrompt = template.replace("{{TITLE_LANGUAGE}}", "中文").replace("{{MAX_TITLE_LENGTH}}", "20个字")
            val englishPrompt = template.replace("{{TITLE_LANGUAGE}}", "英文").replace("{{MAX_TITLE_LENGTH}}", "30个单词")
            assertTrue(instructions == chinesePrompt || instructions == englishPrompt)
            val isZh = instructions == chinesePrompt
            respond(titleResponse(if (isZh) title else "Fix Proxy Connection Pool"))
        }.use { fixture ->
            val service = SessionAiTitleService(cloudClient = fixture.cloud)
            val chinese = async { service.suggestTitle("session", null, null, null, null, null, workspaceName = "proxy", isZh = true) }
            val english = async { service.suggestTitle("session", null, null, null, null, null, workspaceName = "proxy", isZh = false) }
            runCurrent()
            release.complete(Unit)
            assertEquals(title, chinese.await())
            assertEquals("Fix Proxy Connection Pool", english.await())
            assertEquals(2, generations)
        }
    }

    @Test
    fun cancellingAllWaitersCancelsNetworkWorkAndAllowsANewRequest() = runTest {
        var cancelled = false
        var generations = 0
        val entered = CompletableDeferred<Unit>()
        fixture {
            generations++
            if (generations == 1) {
                entered.complete(Unit)
                try {
                    delay(30.seconds)
                } catch (error: CancellationException) {
                    cancelled = true
                    throw error
                }
            }
            respond(titleResponse(title))
        }.use { fixture ->
            val service = SessionAiTitleService(cloudClient = fixture.cloud)
            val first = async { service.suggestTitle("session", null, null, null, null, null, workspaceName = "proxy") }
            entered.await()
            first.cancelAndJoin()
            runCurrent()
            assertTrue(cancelled)
            assertEquals(title, service.suggestTitle("session", null, null, null, null, null, workspaceName = "proxy"))
            assertEquals(2, generations)
        }
    }

    private fun titleResponse(value: String): String = buildJsonObject {
        putJsonArray("candidates") {
            addJsonObject {
                put("finishReason", "STOP")
                putJsonObject("content") {
                    putJsonArray("parts") { addJsonObject { put("text", value) } }
                }
            }
        }
    }.toString()

    private fun TestScope.fixture(
        tokenRefresher: (suspend (String) -> Result<OAuthTokens>)? = null,
        preferredModel: String? = null,
        loadHandler: MockRequestHandler? = null,
        handler: MockRequestHandler
    ): Fixture {
        val engine = MockEngine(MockEngineConfig().apply {
            dispatcher = StandardTestDispatcher(testScheduler)
            addHandler { request ->
                if (request.url.encodedPath.endsWith(":loadCodeAssist")) {
                    loadHandler?.invoke(this, request) ?: respond("""{"cloudaicompanionProject":"test-project"}""")
                } else handler(request)
            }
        })
        val http = HttpClient(engine)
        val account = AccountInfo(UUID.randomUUID().toString(), AccountProfile("${UUID.randomUUID()}@example.com"), OAuthTokens("access", "refresh", Long.MAX_VALUE))
        val config = preferredModel?.let { model ->
            object : ConfigRepository {
                override val configState = MutableStateFlow(AppConfig(aiTitleModel = model))
                override val currentConfig get() = configState.value
                override fun updateConfig(transform: (AppConfig) -> AppConfig) { configState.value = transform(currentConfig) }
            }
        }
        return Fixture(engine, http, CloudCodeAiTitleClient(httpClient = http, readExternalAccount = { account }, tokenRefresher = tokenRefresher, configStore = config))
    }

    private class Fixture(val engine: MockEngine, val http: HttpClient, val cloud: CloudCodeAiTitleClient) : AutoCloseable {
        val generationRequests get() = engine.requestHistory.filter { it.url.encodedPath.endsWith(":streamGenerateContent") }
        override fun close() {
            http.close()
            engine.close()
        }
    }

    private fun io.ktor.client.request.HttpRequestData.payload(): JsonObject =
        Json.parseToJsonElement((body as TextContent).text).jsonObject
}
