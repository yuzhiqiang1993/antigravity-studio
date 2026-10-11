package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.fixtures.*

import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlin.time.Duration.Companion.seconds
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
    fun pageBorrowsApplicationStateAndObservesCatalogUpdates() = runBlocking {
        withPage { service, page, _ ->
            assertSame(service.config, page.config)
            assertSame(service.accounts, page.accounts)
            assertSame(service, page.modelService)
            val models = listOf(OfficialCatalogModel("official", displayName = "Official"))
            service.catalogUpdates.value = models
            assertEquals(models, page.officialModels.value)
            service.catalogUpdates.value = emptyList()
            assertEquals(models, page.officialModels.value)
        }
    }

    @Test
    fun saveWaitsForPersistenceBeforePublishingSuccess() = runBlocking {
        withPage { service, page, _ ->
            val entered = CompletableDeferred<Unit>()
            val release = CompletableDeferred<Unit>()
            service.save = { entered.complete(Unit); release.await() }
            val save = async { page.saveProvider(provider, listOf(binding)) }
            withTimeout(3.seconds) { entered.await() }
            assertFalse(save.isCompleted)
            assertNull(service.savedProvider)
            assertNull(UiEventBus.notice.value)
            release.complete(Unit)
            assertTrue(withTimeout(3.seconds) { save.await() })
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
    fun cancelledSavePropagatesWithoutNotice() = runBlocking {
        withPage { service, page, _ ->
            service.save = { throw CancellationException() }
            assertFailsWith<CancellationException> { page.saveProvider(provider, listOf(binding)) }
            assertNull(service.savedProvider)
            assertNull(UiEventBus.notice.value)
        }
    }

    @Test
    fun catalogFailureAndCancellationClearBusyStateWithoutLosingExistingModels() = runBlocking {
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
    fun olderProbeCannotOverwriteNewerProbeForTheSameBinding() = runBlocking {
        withPage { service, page, _ ->
            val entered = CompletableDeferred<Unit>()
            val release = CompletableDeferred<Unit>()
            service.probe = { p, _, _ ->
                if (p.name == "Old") {
                    entered.complete(Unit)
                    release.await()
                    ModelConnectionResult(false, error = "old failure")
                } else ModelConnectionResult(true, 12)
            }
            val old = page.testSingleModel(binding, provider.copy(name = "Old"))
            withTimeout(3.seconds) { entered.await() }
            val newer = page.testSingleModel(binding, provider.copy(name = "New"))
            withTimeout(3.seconds) { newer.join() }
            assertEquals(ModelTestStatusKind.SUCCESS, page.modelTestStatuses.value["b"]?.status)
            val notice = UiEventBus.notice.value
            release.complete(Unit)
            withTimeout(3.seconds) { old.join() }
            assertEquals(12L, page.modelTestStatuses.value["b"]?.latencyMs)
            assertSame(notice, UiEventBus.notice.value)
        }
    }

    @Test
    fun thrownProbeFailureBecomesErrorAndBatchStillCompletes() = runBlocking {
        withPage { service, page, _ ->
            service.probe = { _, _, _ -> error("probe failed") }
            page.testSingleModel(binding, provider).join()
            assertEquals(ModelTestStatusKind.ERROR, page.modelTestStatuses.value["b"]?.status)
            assertEquals("probe failed", page.modelTestStatuses.value["b"]?.error)
            service.config.value = service.config.value.copy(
                providers = listOf(provider),
                providerModelBindings = listOf(binding.copy(bindingId = "batch"))
            )
            val entered = CompletableDeferred<Unit>()
            service.probe = { _, _, _ -> entered.complete(Unit); error("batch failed") }
            page.testProviderModels(provider.id)
            withTimeout(3.seconds) { entered.await() }
            withTimeout(3.seconds) { page.providerTestingIds.first { it.isEmpty() } }
            assertEquals(ModelTestStatusKind.ERROR, page.modelTestStatuses.value["batch"]?.status)
            assertEquals("batch failed", page.modelTestStatuses.value["batch"]?.error)
        }
    }

    @Test
    fun batchLimitsConcurrencyAndRejectsDuplicateProviderRequests() = runBlocking {
        withPage { service, page, _ ->
            val bindings = (1..5).map { binding.copy(bindingId = "b-$it", providerModelId = "upstream-$it") }
            service.config.value = service.config.value.copy(providers = listOf(provider), providerModelBindings = bindings)
            val entered = kotlinx.coroutines.channels.Channel<Unit>(kotlinx.coroutines.channels.Channel.UNLIMITED)
            val release = CompletableDeferred<Unit>()
            val active = java.util.concurrent.atomic.AtomicInteger()
            val maximum = java.util.concurrent.atomic.AtomicInteger()
            val calls = java.util.concurrent.atomic.AtomicInteger()
            service.probe = { _, _, _ ->
                calls.incrementAndGet()
                val count = active.incrementAndGet()
                maximum.updateAndGet { maxOf(it, count) }
                try {
                    entered.send(Unit)
                    release.await()
                    ModelConnectionResult(true)
                } finally {
                    active.decrementAndGet()
                }
            }
            val batch = page.testProviderModels(provider.id)!!
            repeat(3) { withTimeout(3.seconds) { entered.receive() } }
            assertTrue(entered.tryReceive().isFailure)
            page.testProviderModels(provider.id)!!.join()
            assertEquals(3, calls.get())
            release.complete(Unit)
            withTimeout(3.seconds) { batch.join() }
            assertEquals(5, calls.get())
            assertEquals(3, maximum.get())
            assertTrue(page.providerTestingIds.value.isEmpty())
            assertTrue(page.modelTestStatuses.value.values.all { it.status == ModelTestStatusKind.SUCCESS })
        }
    }

    @Test
    fun cancelledBatchChildPropagatesWithoutFailureNotice() = runBlocking {
        withPage { service, page, _ ->
            service.config.value = service.config.value.copy(providers = listOf(provider), providerModelBindings = listOf(binding))
            service.probe = { _, _, _ -> throw CancellationException() }
            val batch = page.testProviderModels(provider.id)!!
            withTimeout(3.seconds) { batch.join() }
            assertTrue(batch.isCancelled)
            assertTrue(page.providerTestingIds.value.isEmpty())
            assertTrue(page.modelTestStatuses.value.isEmpty())
            assertNull(UiEventBus.notice.value)
        }
    }

    @Test
    fun cancelledProbeClearsPendingWithoutPublishingAnError() = runBlocking {
        withPage { service, page, scope ->
            val entered = CompletableDeferred<Unit>()
            service.probe = { _, _, _ -> entered.complete(Unit); awaitCancellation() }
            page.testSingleModel(binding, provider)
            withTimeout(3.seconds) { entered.await() }
            scope.coroutineContext[Job]!!.cancelAndJoin()
            assertTrue(page.modelTestStatuses.value.isEmpty())
            assertNull(UiEventBus.notice.value)
        }
    }

    @Test
    fun cancelledBatchClearsProviderBusyAndPendingModels() = runBlocking {
        withPage { service, page, scope ->
            service.config.value = service.config.value.copy(providers = listOf(provider), providerModelBindings = listOf(binding))
            val entered = CompletableDeferred<Unit>()
            service.probe = { _, _, _ -> entered.complete(Unit); awaitCancellation() }
            page.testProviderModels(provider.id)
            withTimeout(3.seconds) { entered.await() }
            assertEquals(setOf(provider.id), page.providerTestingIds.value)
            scope.coroutineContext[Job]!!.cancelAndJoin()
            assertTrue(page.providerTestingIds.value.isEmpty())
            assertTrue(page.modelTestStatuses.value.isEmpty())
            assertNull(UiEventBus.notice.value)
        }
    }

    @Test
    fun singleModelProbeUsesUpstreamIdAndImageCapability() = runBlocking {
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
            assertEquals(Triple(provider, "upstream", true), withTimeout(3.seconds) { request.await() })
            assertEquals(ModelTestStatusKind.PENDING, page.modelTestStatuses.value["b"]?.status)
            release.complete(Unit)
            val statuses = withTimeout(3.seconds) { page.modelTestStatuses.first { it["b"]?.status == ModelTestStatusKind.SUCCESS } }
            assertEquals(42L, statuses["b"]?.latencyMs)
        }
    }

    @Test
    fun saveProviderDetailedReturnsHumanizedErrorOnFailure() = runBlocking {
        withPage { service, page, _ ->
            service.save = {
                error("Binding ${binding.bindingId} 必须支持 text 输入")
            }
            val error = page.saveProviderDetailed(provider, listOf(binding))
            assertNotNull(error)
            assertTrue(error.contains("模型「${binding.effectiveName}」"))
            assertTrue(error.contains("必须支持文本输入"))
            assertFalse(error.contains(binding.bindingId))
            assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)

            service.save = {}
            val success = page.saveProviderDetailed(provider, listOf(binding))
            assertNull(success)
            assertEquals(NoticeKind.SUCCESS, UiEventBus.notice.value?.kind)
        }
    }

    @Test
    fun updateSingleModelDetailedReturnsHumanizedErrorOnFailure() = runBlocking {
        withPage { service, page, _ ->
            service.save = {
                error("Binding ${binding.bindingId} 必须支持 text 输入")
            }
            val error = page.updateSingleModelDetailed(binding)
            assertNotNull(error)
            assertTrue(error.contains("模型「${binding.effectiveName}」"))
            assertTrue(error.contains("必须支持文本输入"))
            assertEquals(NoticeKind.ERROR, UiEventBus.notice.value?.kind)

            service.save = {}
            val success = page.updateSingleModelDetailed(binding)
            assertNull(success)
            assertEquals(NoticeKind.SUCCESS, UiEventBus.notice.value?.kind)
        }
    }
}

