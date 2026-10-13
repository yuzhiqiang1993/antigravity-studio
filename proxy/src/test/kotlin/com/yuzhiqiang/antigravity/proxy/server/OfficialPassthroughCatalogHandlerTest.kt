package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.contracts.port.FakeConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.FakeModelRegistry
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.ModelRouteVariant
import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.ProviderModelBinding
import com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe
import io.ktor.client.HttpClient
import io.ktor.client.engine.cio.CIO as ClientCIO
import io.ktor.client.request.prepareGet
import io.ktor.client.statement.bodyAsText
import io.ktor.http.HttpStatusCode
import io.ktor.server.cio.CIO as ServerCIO
import io.ktor.server.engine.embeddedServer
import io.ktor.server.routing.get
import io.ktor.server.routing.routing
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue
import kotlin.time.Duration.Companion.seconds

class OfficialPassthroughCatalogHandlerTest {

    @BeforeTest
    fun setUp() {
        OfficialCatalogProbe.clearRawOfficialCatalog()
    }

    @AfterTest
    fun tearDown() {
        OfficialCatalogProbe.clearRawOfficialCatalog()
    }

    @Test
    fun respondCatalogFallbackReturns200WithCustomModelsWhenPresent() = runBlocking {
        val config = AppConfig(
            providers = listOf(Provider(id = "p1", name = "Test Provider")),
            providerModelBindings = listOf(
                ProviderModelBinding(
                    bindingId = "b1",
                    providerConfigId = "p1",
                    providerModelId = "gpt-4o",
                    displayName = "Custom GPT-4o"
                )
            ),
            modelRouteVariants = listOf(
                ModelRouteVariant(
                    variantId = "v1",
                    bindingId = "b1",
                    catalogModelId = "gpt-4o",
                    runtimeModelId = "MODEL_PLACEHOLDER_M400",
                    displayName = "Custom GPT-4o"
                )
            )
        )
        val handler = OfficialPassthroughCatalogHandler(
            configRepository = FakeConfigRepository(config),
            actualPortProvider = { 8333 },
            modelRegistryPort = FakeModelRegistry()
        )

        val client = HttpClient(ClientCIO)
        var responseStatus: HttpStatusCode? = null
        var responseBody: String? = null

        val server = embeddedServer(ServerCIO, host = "127.0.0.1", port = 0) {
            routing {
                get("/catalog") {
                    handler.respondCatalogFallback(
                        call = call,
                        path = "/v1internal:fetchAvailableModels",
                        timing = RequestTiming(),
                        reason = "Upstream 400 Location not supported"
                    )
                }
            }
        }

        try {
            server.start(wait = false)
            val port = server.engine.resolvedConnectors().single().port
            withTimeout(10.seconds) {
                client.prepareGet("http://127.0.0.1:$port/catalog").execute { response ->
                    responseStatus = response.status
                    responseBody = response.bodyAsText()
                }
            }
            assertEquals(HttpStatusCode.OK, responseStatus)
            val json = Json.parseToJsonElement(responseBody ?: "").jsonObject
            val models = json["response"]?.jsonObject?.get("models")?.jsonObject
                ?: json["models"]?.jsonObject
            assertTrue(models != null && models.containsKey("gpt-4o"), "降级响应必须包含注入的自定义模型")
        } finally {
            server.stop(100, 500)
            client.close()
        }
    }

    @Test
    fun respondCatalogFallbackPreservesCachedOfficialModels() = runBlocking {
        OfficialCatalogProbe.setRawOfficialCatalog(
            """{"response":{"models":{"gemini-2.5-pro":{"model":"gemini-2.5-pro","displayName":"Gemini 2.5 Pro"}}}}"""
        )

        val config = AppConfig(
            providers = listOf(Provider(id = "p1", name = "Test Provider")),
            providerModelBindings = listOf(
                ProviderModelBinding(
                    bindingId = "b1",
                    providerConfigId = "p1",
                    providerModelId = "claude-3-7-sonnet",
                    displayName = "Claude 3.7 Sonnet"
                )
            ),
            modelRouteVariants = listOf(
                ModelRouteVariant(
                    variantId = "v1",
                    bindingId = "b1",
                    catalogModelId = "claude-3-7-sonnet",
                    runtimeModelId = "MODEL_PLACEHOLDER_M400",
                    displayName = "Claude 3.7 Sonnet"
                )
            )
        )
        val handler = OfficialPassthroughCatalogHandler(
            configRepository = FakeConfigRepository(config),
            actualPortProvider = { 8333 },
            modelRegistryPort = FakeModelRegistry()
        )

        val client = HttpClient(ClientCIO)
        var responseStatus: HttpStatusCode? = null
        var responseBody: String? = null

        val server = embeddedServer(ServerCIO, host = "127.0.0.1", port = 0) {
            routing {
                get("/catalog") {
                    handler.respondCatalogFallback(
                        call = call,
                        path = "/v1internal:fetchAvailableModels",
                        timing = RequestTiming(),
                        reason = "Upstream 429 Quota exhausted"
                    )
                }
            }
        }

        try {
            server.start(wait = false)
            val port = server.engine.resolvedConnectors().single().port
            withTimeout(10.seconds) {
                client.prepareGet("http://127.0.0.1:$port/catalog").execute { response ->
                    responseStatus = response.status
                    responseBody = response.bodyAsText()
                }
            }
            assertEquals(HttpStatusCode.OK, responseStatus)
            val json = Json.parseToJsonElement(responseBody ?: "").jsonObject
            val models = json["response"]?.jsonObject?.get("models")?.jsonObject
                ?: json["models"]?.jsonObject
            assertTrue(models != null && models.containsKey("claude-3-7-sonnet"), "必须包含注入的自定义模型")
            assertTrue(models != null && models.containsKey("gemini-2.5-pro"), "必须保留之前缓存的官方模型")
        } finally {
            server.stop(100, 500)
            client.close()
        }
    }
}
