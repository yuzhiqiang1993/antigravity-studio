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
    fun partialBatchIsSupplementedAndAlreadyAcceptedTitlesAreExcluded() = runTest {
        var generations = 0
        fixture { request ->
            generations++
            if (generations == 1) respond(titleResponse(title, listOf(title)))
            else {
                val input = Json.parseToJsonElement(request.payload()["request"]!!.jsonObject["contents"]!!
                    .jsonArray.single().jsonObject["parts"]!!.jsonArray.single().jsonObject["text"]!!.jsonPrimitive.content).jsonObject
                assertEquals(3, input["requestedCount"]!!.jsonPrimitive.int)
                assertTrue(input["rejectedTitles"]!!.jsonArray.contains(JsonPrimitive(title)))
                respond(titleResponse(title))
            }
        }.use { fixture ->
            assertEquals(titleBatch(title), fixture.cloud.tryGenerateWithLlm("修复代理", null, true))
            assertEquals(2, generations)
        }
    }

    @Test
    fun supplementalTimeoutPreservesFirstBatch() = runTest {
        var generations = 0
        fixture {
            generations++
            if (generations > 1) delay(60.seconds)
            respond(titleResponse(title, listOf(title)))
        }.use { fixture ->
            assertEquals(listOf(title), fixture.cloud.tryGenerateWithLlm("修复代理", null, true))
            assertEquals(30_000L, testScheduler.currentTime)
        }
    }

    @Test
    fun invalidBatchRegeneratesOnceAndCarriesRejectedTitles() = runTest {
        var generations = 0
        fixture { request ->
            generations++
            val input = Json.parseToJsonElement(request.payload()["request"]!!.jsonObject["contents"]!!
                .jsonArray.single().jsonObject["parts"]!!.jsonArray.single().jsonObject["text"]!!.jsonPrimitive.content).jsonObject
            assertEquals(listOf(JsonPrimitive("已拒绝的标题")), input["rejectedTitles"]!!.jsonArray.toList())
            assertEquals(4, input["requestedCount"]!!.jsonPrimitive.int)
            if (generations == 1) respond(titleResponse("已拒绝的标题", listOf("已拒绝的标题")))
            else {
                assertNotNull(input["retryInstruction"])
                respond(titleResponse(title))
            }
        }.use { fixture ->
            assertEquals(titleBatch(title), fixture.cloud.tryGenerateWithLlm("修复代理", "原标题", true, listOf("已拒绝的标题")))
            assertEquals(2, generations)
        }
    }

    @Test
    fun fastNetworkFailuresStopAtFourAttemptsWithoutContentRetry() = runTest {
        var generations = 0
        fixture {
            generations++
            respond(googleError("UNAVAILABLE", "Backend unavailable $generations"), HttpStatusCode.ServiceUnavailable)
        }.use { fixture ->
            val error = assertFailsWith<IllegalStateException> { fixture.cloud.tryGenerateWithLlm("修复代理", null, true) }
            assertEquals("云端标题请求失败（HTTP 503）：UNAVAILABLE: Backend unavailable 4", error.message)
            assertEquals(4, fixture.generationRequests.size)
        }
    }

    @Test
    fun aDetailedCloudTitleIsAcceptedWithoutFallingBackToAGenericTitle() = runTest {
        val detailedTitle = "优化标题提示词并修复重试取消问题"
        fixture { respond(titleResponse(detailedTitle)) }.use { fixture ->
            val service = SessionAiTitleService(cloudClient = fixture.cloud)
            assertEquals(titleBatch(detailedTitle), service.suggestTitle("session", "优化标题", fixture.transcript, null, null, null, workspaceName = "会话模块"))
            assertEquals(1, fixture.generationRequests.size)
        }
    }

    @Test
    fun unchangedTitleIsRejectedWithOnlyOneContentRetry() = runTest {
        fixture { respond(titleResponse(title, listOf(title))) }.use { fixture ->
            assertFailsWith<IllegalStateException> { fixture.cloud.tryGenerateWithLlm("修复代理连接池", title, true) }
            assertEquals(2, fixture.generationRequests.size)
        }
    }

    @Test
    fun englishTitlesUseThirtyWordsInBothTheRequestAndResponse() = runTest {
        val englishTitle = (List(29) { "compatibility" } + "HTTP/2").joinToString(" ")
        fixture { respond(titleResponse(englishTitle)) }.use { fixture ->
            assertEquals(titleBatch(englishTitle), fixture.cloud.tryGenerateWithLlm("Improve connection reuse", "$englishTitle extra", false))
            val request = fixture.generationRequests.single().payload()["request"]!!.jsonObject
            val inputText = request["contents"]!!.jsonArray.single().jsonObject["parts"]!!.jsonArray.single().jsonObject["text"]!!.jsonPrimitive.content
            val input = Json.parseToJsonElement(inputText).jsonObject
            assertEquals("$englishTitle extra", input["currentTitle"]!!.jsonPrimitive.content)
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
            assertTrue(context.length <= 6000)
            assertEquals(6000, context.length)
            assertTrue(context.endsWith("最新成果"))
        }
    }

    @Test
    fun invalidParametersStopImmediatelyAndPreserveGoogleError() = runTest {
        fixture { respond(googleError("INVALID_ARGUMENT", "Unknown name systemInstruction"), HttpStatusCode.BadRequest) }.use { fixture ->
            val error = assertFailsWith<IllegalStateException> { fixture.cloud.tryGenerateWithLlm("修复代理", null, true) }
            assertEquals("云端标题请求失败（HTTP 400）：INVALID_ARGUMENT: Unknown name systemInstruction", error.message)
            assertEquals(1, fixture.generationRequests.size)
        }
    }

    @Test
    fun unavailableModelInBadRequestMovesToNextModel() = runTest {
        fixture(preferredModel = "missing-model") { request ->
            if (request.payload()["model"]!!.jsonPrimitive.content == "missing-model") {
                respond(googleError("INVALID_ARGUMENT", "Model missing-model is not supported"), HttpStatusCode.BadRequest)
            } else respond(titleResponse(title))
        }.use { fixture ->
            assertEquals(titleBatch(title), fixture.cloud.tryGenerateWithLlm("修复代理", null, true))
            assertEquals(2, fixture.generationRequests.size)
            assertEquals(CloudCodeAiTitleClient.CANDIDATE_MODELS.first(), fixture.generationRequests[1].payload()["model"]!!.jsonPrimitive.content)
        }
    }

    @Test
    fun arrayAndSseErrorResponsesPreserveGoogleDiagnostics() = runTest {
        val detail = googleError("INVALID_ARGUMENT", "Invalid generation parameter")
        for (body in listOf("[$detail]", "{\"response\":$detail}", "data: $detail\n\ndata: [DONE]\n\n")) {
            fixture { respond(body, HttpStatusCode.BadRequest) }.use { fixture ->
                val error = assertFailsWith<IllegalStateException> { fixture.cloud.tryGenerateWithLlm("修复代理", null, true) }
                assertEquals("云端标题请求失败（HTTP 400）：INVALID_ARGUMENT: Invalid generation parameter", error.message)
                assertEquals(1, fixture.generationRequests.size)
            }
        }
    }

    @Test
    fun errorDetailsAreBoundedAndDoNotExposeCredentialsOrConversation() = runTest {
        val context = "秘密会话内容"
        fixture { request ->
            val token = request.headers[HttpHeaders.Authorization].orEmpty().removePrefix("Bearer ")
            respond(googleError("INVALID_ARGUMENT", "$token refresh $context 原标题 已拒绝\n" + "x".repeat(1000)), HttpStatusCode.BadRequest)
        }.use { fixture ->
            val error = assertFailsWith<IllegalStateException> {
                fixture.cloud.tryGenerateWithLlm(context, "原标题", true, listOf("已拒绝"))
            }
            val message = error.message.orEmpty()
            assertTrue(message.contains("HTTP 400"))
            for (sensitive in listOf("access", "refresh", context, "原标题", "已拒绝")) assertFalse(message.contains(sensitive))
            assertFalse(message.contains('\n'))
            assertTrue(message.length <= 350)
        }
    }

    @Test
    fun nonJsonErrorBodyKeepsHttpStatusWithoutDumpingBody() = runTest {
        fixture { respond("<html>private debug information</html>", HttpStatusCode.BadRequest) }.use { fixture ->
            val error = assertFailsWith<IllegalStateException> { fixture.cloud.tryGenerateWithLlm("修复代理", null, true) }
            assertEquals("云端标题请求失败（HTTP 400）", error.message)
            assertEquals(1, fixture.generationRequests.size)
        }
    }

    @Test
    fun configuredModelIsTriedFirstAndFallsBackWhenUnavailable() = runTest {
        fixture(preferredModel = "user-selected-model") { request ->
            if (request.payload()["model"]!!.jsonPrimitive.content == "user-selected-model") {
                respond("missing", HttpStatusCode.NotFound)
            } else respond(titleResponse(title))
        }.use { fixture ->
            assertEquals(titleBatch(title), fixture.cloud.tryGenerateWithLlm("修复代理连接池", null, true))
            assertEquals("user-selected-model", fixture.generationRequests.first().payload()["model"]!!.jsonPrimitive.content)
            assertEquals(CloudCodeAiTitleClient.CANDIDATE_MODELS.first(), fixture.generationRequests.last().payload()["model"]!!.jsonPrimitive.content)
        }
    }

    @Test
    fun completeSseTitleReturnsBeforeTheServerClosesTheStream() = runTest {
        val channel = ByteChannel(autoFlush = true)
        channel.writeStringUtf8("data: ${titleResponse(title)}\n\n")
        fixture { respond(channel, headers = headersOf(HttpHeaders.ContentType, "text/event-stream")) }.use { fixture ->
            try {
                assertEquals(titleBatch(title), fixture.cloud.tryGenerateWithLlm("修复代理连接池", null, true))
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
            delay(20.seconds)
            respond("unavailable", HttpStatusCode.ServiceUnavailable)
        }.use { fixture ->
            assertFailsWith<IllegalStateException> {
                withTimeout(31.seconds) { fixture.cloud.tryGenerateWithLlm("修复代理连接池", null, true) }
            }
            assertEquals(30_000L, testScheduler.currentTime)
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
            assertEquals(titleBatch(title), fixture.cloud.tryGenerateWithLlm("修复代理连接池", null, true))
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
                assertFailsWith<IllegalStateException> { fixture.cloud.tryGenerateWithLlm("修复代理连接池", null, true) }
                assertEquals(if (status == HttpStatusCode.Unauthorized) 1 else 0, refreshes)
                assertEquals(if (status == HttpStatusCode.Unauthorized) 2 else 1, fixture.generationRequests.size)
            }
        }
    }

    @Test
    fun quotaFailureMovesToTheNextModelWithoutRetryingItsOtherEndpoint() = runTest {
        fixture { request ->
            if (request.payload()["model"]!!.jsonPrimitive.content == CloudCodeAiTitleClient.CANDIDATE_MODELS.first()) {
                respond("quota exceeded", HttpStatusCode.TooManyRequests)
            } else respond(titleResponse(title))
        }.use { fixture ->
            assertEquals(titleBatch(title), fixture.cloud.tryGenerateWithLlm("修复代理连接池", null, true))
            assertEquals(2, fixture.generationRequests.size)
        }
    }

    @Test
    fun servicePropagatesInvalidCloudResponseWithoutLocalFallback() = runTest {
        fixture { respond(titleResponse(title, listOf(title))) }.use { fixture ->
            val service = SessionAiTitleService(cloudClient = fixture.cloud)
            assertFailsWith<IllegalStateException> { service.suggestTitle("session", title, fixture.transcript, null, null, null, workspaceName = "代理模块") }
            assertEquals(2, fixture.generationRequests.size)
        }
    }

    @Test
    fun simultaneousRequestsRunIndependentlyAndCompletedRequestsAreReleased() = runTest {
        var generations = 0
        val release = CompletableDeferred<Unit>()
        fixture {
            generations++
            release.await()
            respond(titleResponse(title))
        }.use { fixture ->
            val service = SessionAiTitleService(cloudClient = fixture.cloud)
            val requests = List(3) {
                async { service.suggestTitle("session", null, fixture.transcript, null, null, null, workspaceName = "proxy") }
            }
            runCurrent()
            assertEquals(3, generations)
            release.complete(Unit)
            assertEquals(List(3) { titleBatch(title) }, requests.awaitAll())
            assertEquals(titleBatch(title), service.suggestTitle("session", null, fixture.transcript, null, null, null, workspaceName = "proxy"))
            assertEquals(4, generations)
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
            val first = async { service.suggestTitle("session", null, fixture.transcript, null, null, null, workspaceName = "代理模块") }
            entered.await()
            val second = async { service.suggestTitle("session", null, fixture.transcript, null, null, null, workspaceName = "代理模块") }
            runCurrent()
            first.cancelAndJoin()
            release.complete(Unit)
            assertEquals(titleBatch(title), second.await())
            assertTrue(fixture.generationRequests.isNotEmpty())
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
            val chinese = async { service.suggestTitle("session", null, fixture.transcript, null, null, null, workspaceName = "proxy", isZh = true) }
            val english = async { service.suggestTitle("session", null, fixture.transcript, null, null, null, workspaceName = "proxy", isZh = false) }
            runCurrent()
            release.complete(Unit)
            assertEquals(titleBatch(title), chinese.await())
            assertEquals(titleBatch("Fix Proxy Connection Pool"), english.await())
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
            val first = async { service.suggestTitle("session", null, fixture.transcript, null, null, null, workspaceName = "proxy") }
            entered.await()
            first.cancelAndJoin()
            runCurrent()
            assertTrue(cancelled)
            assertEquals(titleBatch(title), service.suggestTitle("session", null, fixture.transcript, null, null, null, workspaceName = "proxy"))
            assertEquals(2, generations)
        }
    }

    private fun titleBatch(value: String): List<String> = if (value.any { it.code in 0x4E00..0x9FFF }) {
        listOf(value, "完善网络请求处理", "修复网络请求异常", "改善请求连接管理")
    } else listOf(value, "Improve network handling", "Fix network errors", "Improve connection handling")

    private fun googleError(status: String, message: String): String = buildJsonObject {
        putJsonObject("error") {
            put("status", status)
            put("message", message)
        }
    }.toString()

    private fun titleResponse(value: String, batch: List<String> = titleBatch(value)): String = buildJsonObject {
        putJsonArray("candidates") {
            addJsonObject {
                put("finishReason", "STOP")
                putJsonObject("content") {
                    putJsonArray("parts") { addJsonObject { put("text", buildJsonObject { putJsonArray("titles") { batch.forEach { add(it) } } }.toString()) } }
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
        val transcript = java.nio.file.Files.createTempFile("title-cloud-test", ".jsonl").toFile().apply {
            writeText("""{"type":"USER_INPUT","content":"修复代理连接池泄漏"}""")
        }
        val generationRequests get() = engine.requestHistory.filter { it.url.encodedPath.endsWith(":streamGenerateContent") }
        override fun close() {
            transcript.delete()
            http.close()
            engine.close()
        }
    }

    private fun io.ktor.client.request.HttpRequestData.payload(): JsonObject =
        Json.parseToJsonElement((body as TextContent).text).jsonObject
}
