package com.yuzhiqiang.antigravity.services.models

import com.yuzhiqiang.antigravity.contracts.port.FakeConfigRepository
import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.domain.model.account.*
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import kotlin.test.*

class ModelServiceBoundaryTest {
    @Test
    fun catalogUsesCurrentAccountAndBindingExclusionsWithoutMutatingConfiguration() = runBlocking {
        val store = FakeConfigRepository()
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
            val noAccountResult = service.fetchOfficialModels()
            assertTrue(noAccountResult.isFailure, "无账号时应当直接拒绝拉取并报错")
            assertEquals(listOf(second, first), requests.map { it.first })
            assertTrue(requests.all { it.second == setOf("binding") })
            assertEquals(saved, store.currentConfig)
    }

    @Test
    fun discoveryAndProbePreserveDraftParametersResultsAndCancellation() = runBlocking {
        val store = FakeConfigRepository()
        val provider = Provider("draft", "Draft", ProviderProtocol.OPENAI_CHAT_COMPLETIONS, "https://example.invalid")
        val catalog = ProviderCatalogResult(listOf(DiscoveredModelInfo("image", isImageGeneration = true)), "raw catalog")
        val result = ModelConnectionResult(false, 17, 429, "limited")
        var cancel = false
        val dummyAccount = AccountInfo("dummy", AccountProfile("dummy@example.invalid"), OAuthTokens("", "", 0))
        val service = DefaultModelService(
            store, MutableStateFlow(listOf(dummyAccount)), MutableStateFlow(emptyList()), { dummyAccount },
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
            assertSame(catalog, service.fetchProviderCatalog(provider))
            assertSame(result, service.testModel(provider, "image", true))
            cancel = true
            assertFailsWith<CancellationException> { service.testModel(provider, "image", true) }
            assertIs<CancellationException>(service.fetchOfficialModels().exceptionOrNull())
            assertTrue(store.currentConfig.providers.isEmpty())
    }
}
