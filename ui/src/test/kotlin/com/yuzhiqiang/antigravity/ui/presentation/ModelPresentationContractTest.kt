package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.first
import kotlin.test.*

class ModelPresentationContractTest {
    private val provider = Provider("p", "Provider", baseUrl = "https://example.invalid")
    private val binding = ProviderModelBinding("b", "p", "upstream", displayName = "Model")

    private suspend fun withPage(test: suspend (FakeModelService, ModelViewModel, CoroutineScope) -> Unit) {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        val service = FakeModelService()
        UiEventBus.dismissNotice()
        try {
            test(service, ModelViewModel(ProviderModelDelegate(scope, service)), scope)
        } finally {
            scope.coroutineContext[Job]!!.cancelAndJoin()
            UiEventBus.dismissNotice()
        }
    }

    @Test
    fun pageBorrowsApplicationStateAndObservesCatalogUpdates() = runBlocking<Unit> {
        withPage { service, page, _ ->
            assertSame(service.config, page.config)
            assertSame(service.accounts, page.accounts)
            assertSame(service, page.modelService)
            val models = listOf(OfficialCatalogModel("official", displayName = "Official"))
            service.catalogUpdates.value = models
            assertEquals(models, page.officialModels.value)
            service.catalogUpdates.value = emptyList()
            assertEquals(models, page.officialModels.value)
            page.requestOpenProviderEditor()
            assertTrue(page.openProviderEditorRequest.value)
            page.consumeOpenProviderEditorRequest()
            assertFalse(page.openProviderEditorRequest.value)
        }
    }

    @Test
    fun saveWaitsForPersistenceBeforePublishingSuccess() = runBlocking<Unit> {
        withPage { service, page, _ ->
            val entered = CompletableDeferred<Unit>()
            val release = CompletableDeferred<Unit>()
            service.save = { entered.complete(Unit); release.await() }
            val save = async { page.saveProvider(provider, listOf(binding)) }
            withTimeout(3000) { entered.await() }
            assertFalse(save.isCompleted)
            assertNull(service.savedProvider)
            assertNull(UiEventBus.notice.value)
            release.complete(Unit)
            assertTrue(withTimeout(3000) { save.await() })
            assertEquals(provider, service.savedProvider)
            assertEquals(listOf(binding), service.savedBindings)
            assertEquals(NoticeKind.SUCCESS, UiEventBus.notice.value?.kind)
            service.save = { error("write failed") }
            assertFalse(page.saveProvider(provider.copy(name = "Rejected"), emptyList()))
            assertEquals(provider, service.savedProvider)
            assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)
        }
    }

    @Test
    fun cancelledSavePropagatesWithoutNotice() = runBlocking<Unit> {
        withPage { service, page, _ ->
            service.save = { throw CancellationException() }
            assertFailsWith<CancellationException> { page.saveProvider(provider, listOf(binding)) }
            assertNull(service.savedProvider)
            assertNull(UiEventBus.notice.value)
        }
    }

    @Test
    fun catalogFailureAndCancellationClearBusyStateWithoutLosingExistingModels() = runBlocking<Unit> {
        withPage { service, page, _ ->
            val models = listOf(OfficialCatalogModel("official", displayName = "Official"))
            service.catalogUpdates.value = models
            service.fetch = { Result.failure(IllegalStateException("catalog failed")) }
            page.fetchOfficialModels().join()
            assertEquals("catalog failed", page.officialModelsError.value)
            assertFalse(page.isFetchingOfficialModels.value)
            assertEquals(models, page.officialModels.value)
            service.fetch = { Result.failure(CancellationException()) }
            val cancelled = page.fetchOfficialModels()
            cancelled.join()
            assertTrue(cancelled.isCancelled)
            assertNull(page.officialModelsError.value)
            assertFalse(page.isFetchingOfficialModels.value)
            assertEquals(models, page.officialModels.value)
        }
    }

    @Test
    fun singleModelProbeUsesUpstreamIdAndImageCapability() = runBlocking<Unit> {
        withPage { service, page, _ ->
            val request = CompletableDeferred<Triple<Provider, String, Boolean>>()
            val release = CompletableDeferred<Unit>()
            service.probe = { p, id, image ->
                request.complete(Triple(p, id, image))
                release.await()
                ModelConnectionResult(true, latencyMs = 42)
            }
            val imageBinding = binding.copy(capabilities = binding.capabilities.copy(roles = listOf(ModelRole.IMAGE_GENERATION)))
            page.testSingleModel(imageBinding, provider)
            assertEquals(Triple(provider, "upstream", true), withTimeout(3000) { request.await() })
            assertEquals(ModelTestStatusKind.PENDING, page.modelTestStatuses.value["b"]?.status)
            release.complete(Unit)
            val statuses = withTimeout(3000) { page.modelTestStatuses.first { it["b"]?.status == ModelTestStatusKind.SUCCESS } }
            assertEquals(42L, statuses["b"]?.latencyMs)
        }
    }
}
