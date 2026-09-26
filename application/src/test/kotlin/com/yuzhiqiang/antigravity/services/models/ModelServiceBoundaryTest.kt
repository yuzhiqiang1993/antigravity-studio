package com.yuzhiqiang.antigravity.services.models

import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.domain.model.account.*
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import java.nio.file.Files
import kotlin.test.*

class ModelServiceBoundaryTest {
    @Test
    fun catalogUsesCurrentAccountAndBindingExclusionsWithoutMutatingConfiguration() = runBlocking<Unit> {
        val root = Files.createTempDirectory("model-service-").toFile()
        val store = ConfigStore(root)
        val first = AccountInfo("first", AccountProfile("first@example.invalid"), OAuthTokens("", "", 0))
        val second = first.copy(id = "second")
        val accounts = MutableStateFlow(listOf(first, second))
        val updates = MutableStateFlow<List<OfficialCatalogModel>>(emptyList())
        var active: AccountInfo? = second
        val requests = mutableListOf<Pair<AccountInfo?, Set<String>>>()
        val service = DefaultModelService(
            store, accounts, updates, { active },
            rawCatalog = { "{}" }, modifiedCatalog = { _, _ -> "{}" }, fetchCatalog = { account, excluded -> requests += account to excluded; Result.success(updates.value) },
            discoverModels = { error("Unexpected discovery") },
            probeModel = { _, _, _ -> error("Unexpected probe") }
        )
        try {
            val provider = Provider("p", "Provider", ProviderProtocol.OPENAI_CHAT_COMPLETIONS, "https://example.invalid")
            service.saveProvider(provider, listOf(ProviderModelBinding("binding", "p", "upstream", displayName = "Model")))
            val saved = store.currentConfig
            assertSame(store.configState, service.config)
            assertSame(accounts, service.accounts)
            assertSame(updates, service.catalogUpdates)
            service.fetchOfficialModels().getOrThrow()
            active = null
            service.fetchOfficialModels().getOrThrow()
            accounts.value = emptyList()
            service.fetchOfficialModels().getOrThrow()
            assertEquals(listOf(second, first, null), requests.map { it.first })
            assertTrue(requests.all { it.second == setOf("binding") })
            assertEquals(saved, store.currentConfig)
        } finally {
            root.deleteRecursively()
        }
    }

    @Test
    fun discoveryAndProbePreserveDraftParametersResultsAndCancellation() = runBlocking<Unit> {
        val root = Files.createTempDirectory("model-ports-").toFile()
        val store = ConfigStore(root)
        val provider = Provider("draft", "Draft", ProviderProtocol.OPENAI_CHAT_COMPLETIONS, "https://example.invalid")
        val catalog = ProviderCatalogResult(listOf(DiscoveredModelInfo("image", isImageGeneration = true)), "raw catalog")
        val result = ModelConnectionResult(false, 17, 429, "limited")
        var cancel = false
        val service = DefaultModelService(
            store, MutableStateFlow(emptyList()), MutableStateFlow(emptyList()), { null },
            rawCatalog = { "{}" }, modifiedCatalog = { _, _ -> "{}" }, fetchCatalog = { _, _ -> Result.failure(CancellationException()) },
            discoverModels = { assertSame(provider, it); catalog },
            probeModel = { p, id, imageOnly ->
                assertSame(provider, p)
                assertEquals("image", id)
                assertTrue(imageOnly)
                if (cancel) throw CancellationException()
                result
            }
        )
        try {
            assertSame(catalog, service.fetchProviderCatalog(provider))
            assertSame(result, service.testModel(provider, "image", true))
            cancel = true
            assertFailsWith<CancellationException> { service.testModel(provider, "image", true) }
            assertIs<CancellationException>(service.fetchOfficialModels().exceptionOrNull())
            assertTrue(store.currentConfig.providers.isEmpty())
        } finally {
            root.deleteRecursively()
        }
    }
}
