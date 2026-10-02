package com.yuzhiqiang.antigravity.studio.presentation

import com.yuzhiqiang.antigravity.ui.presentation.*

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.CompressionPolicyTargetType
import com.yuzhiqiang.antigravity.domain.model.ModelCompressionPolicy
import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.ProviderModelBinding
import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.cancel
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import java.nio.file.Files
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import kotlin.concurrent.thread
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ProviderModelDelegatePersistenceTest {
    private val root = Files.createTempDirectory("provider-write-test-").toFile()
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
    private lateinit var store: ConfigStore
    private lateinit var delegate: ProviderModelDelegate

    @BeforeTest
    fun setUp() {
        store = ConfigStore(root)
        delegate = newDelegate()
    }

    private fun newDelegate() = ProviderModelDelegate(
        scope, isolatedModelService(store, AccountStore(root))
    )

    private fun provider(id: String) = Provider(
        id = id,
        name = id,
        protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
        baseUrl = "https://example.com/v1"
    )

    private fun binding(id: String) = ProviderModelBinding(
        bindingId = "binding-$id",
        providerConfigId = id,
        providerModelId = "model-$id",
        displayName = "Model $id"
    )

    @AfterTest
    fun tearDown() {
        scope.cancel()
        root.deleteRecursively()
    }

    @Test
    fun saveSuspendsCallerUntilDiskWriteCompletes() = runBlocking {
        val locked = CountDownLatch(1)
        val release = CountDownLatch(1)
        val holder = thread {
            synchronized(store) {
                locked.countDown()
                check(release.await(5, TimeUnit.SECONDS))
            }
        }
        try {
            assertTrue(locked.await(5, TimeUnit.SECONDS))
            val save = async(start = CoroutineStart.UNDISPATCHED) {
                delegate.saveProvider(provider("one"), listOf(binding("one")))
            }
            // 存储锁被占用时调用方仍可继续执行，成功结果必须等待 IO 完成。
            assertFalse(save.isCompleted)
            release.countDown()
            assertTrue(withTimeout(5.seconds) { save.await() })
            assertTrue(ConfigStore(root).currentConfig.providers.any { it.id == "one" })
        } finally {
            release.countDown()
            holder.join(5_000)
        }
    }

    @Test
    fun concurrentProviderSavesAndTogglesPreserveUnrelatedUpdates() = runBlocking {
        val otherDelegate = newDelegate()
        val saves = (1..8).map { index ->
            async(Dispatchers.Default) {
                val target = if (index % 2 == 0) delegate else otherDelegate
                assertTrue(target.saveProvider(provider("p-$index"), listOf(binding("p-$index"))))
            }
        }
        val toggles = (1..8).map { delegate.toggleOfficialModel("official-$it") }
        saves.awaitAll()
        toggles.forEach { it.join() }
        val config = ConfigStore(root).currentConfig
        assertEquals((1..8).map { "p-$it" }.toSet(), config.providers.map { it.id }.toSet())
        assertEquals((1..8).map { "binding-p-$it" }.toSet(), config.providerModelBindings.map { it.bindingId }.toSet())
        assertEquals((1..8).map { "official-$it" }.toSet(), config.disabledOfficialCatalogModelIds.toSet())
    }

    @Test
    fun rapidGroupChangesKeepTheLastRequestedState() = runBlocking {
        val ids = setOf("official-one", "official-two")
        val changes = (1..12).map { index ->
            delegate.toggleOfficialModelGroup(ids, enable = index % 2 == 0)
        }
        changes.forEach { it.join() }
        assertTrue(store.currentConfig.disabledOfficialCatalogModelIds.none { it in ids })
    }

    @Test
    fun deletingModelsAndProvidersAlsoRemovesTheirRoutesAndPolicies() = runBlocking {
        assertTrue(delegate.saveProvider(provider("one"), listOf(binding("one"))))
        assertTrue(delegate.saveProvider(provider("two"), listOf(binding("two"))))
        delegate.deleteSingleModel("binding-one").join()
        assertTrue(store.currentConfig.providers.any { it.id == "one" })
        assertTrue(store.currentConfig.providerModelBindings.none { it.bindingId == "binding-one" })
        assertTrue(store.currentConfig.modelRouteVariants.none { it.bindingId == "binding-one" })
        assertTrue(store.currentConfig.compressionPolicyAssignments.none { it.targetId == "binding-one" })
        delegate.deleteProvider("two").join()
        assertEquals(listOf("one"), store.currentConfig.providers.map { it.id })
        assertTrue(store.currentConfig.providerModelBindings.isEmpty())
        assertTrue(store.currentConfig.modelRouteVariants.isEmpty())
        assertTrue(store.currentConfig.compressionPolicyAssignments.isEmpty())
    }

    @Test
    fun writeFailureReturnsFalseAndPreservesPublishedConfig() = runBlocking {
        assertTrue(delegate.saveProvider(provider("one"), listOf(binding("one"))))
        val before = store.currentConfig
        assertTrue(store.configFile.delete())
        assertTrue(store.configFile.mkdir())
        assertFalse(delegate.saveProvider(provider("two"), listOf(binding("two"))))
        assertFalse(delegate.updateSingleModel(binding("one").copy(displayName = "changed")))
        assertFalse(delegate.saveCompressionPolicy(
            CompressionPolicyTargetType.PROVIDER_MODEL_BINDING,
            "binding-one",
            ModelCompressionPolicy.defaultForCustomModel()
        ))
        assertEquals(before, store.currentConfig)
    }

    @Test
    fun cancelledSavePropagatesCancellationWithoutPublishingChanges() = runBlocking {
        var cancellationPropagated = false
        val job = launch(start = CoroutineStart.UNDISPATCHED) {
            currentCoroutineContext().cancel()
            try {
                delegate.saveProvider(provider("one"), listOf(binding("one")))
            } catch (error: CancellationException) {
                cancellationPropagated = true
                throw error
            }
        }
        job.join()
        assertTrue(job.isCancelled)
        assertTrue(cancellationPropagated)
        assertTrue(store.currentConfig.providers.isEmpty())
    }
}
