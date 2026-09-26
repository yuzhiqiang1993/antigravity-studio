package com.yuzhiqiang.antigravity.doctor

import com.yuzhiqiang.antigravity.contracts.app.doctor.DoctorService
import com.yuzhiqiang.antigravity.contracts.port.FakeDoctorNetworkPort
import com.yuzhiqiang.antigravity.contracts.port.FakeDoctorProxyPort
import com.yuzhiqiang.antigravity.contracts.port.FakeHostOperations
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.doctor.engine.DoctorEngine
import com.yuzhiqiang.antigravity.doctor.model.DoctorFixAction
import com.yuzhiqiang.antigravity.domain.model.*
import kotlinx.coroutines.*
import java.nio.file.Files
import kotlin.test.*

class DoctorServiceStorageTest {
    private suspend fun withService(test: suspend (ConfigStore, DoctorService) -> Unit) {
        val root = Files.createTempDirectory("doctor-storage-").toFile()
        val store = ConfigStore(root)
        // Only PruneInvalidModels is exercised. Never diagnose or start the proxy.
        val service: DoctorService = DoctorEngine(store, FakeHostOperations(), FakeDoctorProxyPort(), FakeDoctorNetworkPort())
        try {
            test(store, service)
        } finally {
            root.deleteRecursively()
        }
    }

    private fun seed(store: ConfigStore) {
        val bindings = listOf(
            ProviderModelBinding("removed", "target", "models/gone", displayName = "Gone"),
            ProviderModelBinding("kept", "other", "gone", displayName = "Other")
        )
        val routes = bindings.mapIndexed { index, binding ->
            ModelRouteVariant(
                "route-" + binding.bindingId, binding.bindingId, "catalog-" + binding.bindingId,
                "MODEL_PLACEHOLDER_M${400 + index}", binding.displayName
            )
        }
        val policies = bindings.map {
            ModelCompressionPolicyAssignment(CompressionPolicyTargetType.PROVIDER_MODEL_BINDING, it.bindingId, ModelCompressionPolicy())
        } + routes.map {
            ModelCompressionPolicyAssignment(CompressionPolicyTargetType.MODEL_ROUTE_VARIANT, it.variantId, ModelCompressionPolicy())
        } + ModelCompressionPolicyAssignment(CompressionPolicyTargetType.OFFICIAL_CATALOG_MODEL, "official", ModelCompressionPolicy())
        store.updateConfig { it.copy(
            providers = listOf(Provider("target", "Target", baseUrl = "https://example.invalid"), Provider("other", "Other", baseUrl = "https://example.invalid")),
            providerModelBindings = bindings, modelRouteVariants = routes, compressionPolicyAssignments = policies
        ) }
    }

    @Test
    fun contractRepairPrunesOnlyMatchingProviderBindingsAndTheirDependents() = runBlocking<Unit> {
        withService { store, service ->
            seed(store)
            assertTrue(service.autoFix(DoctorFixAction.PruneInvalidModels("target", listOf(" gone "))))
            val current = store.currentConfig
            assertEquals(listOf("kept"), current.providerModelBindings.map { it.bindingId })
            assertEquals(listOf("route-kept"), current.modelRouteVariants.map { it.variantId })
            assertEquals(setOf("kept", "route-kept", "official"), current.compressionPolicyAssignments.map { it.targetId }.toSet())
            assertEquals(current, ConfigStore(store.configFile.parentFile).currentConfig)
        }
    }

    @Test
    fun failedRepairDoesNotPublishConfigurationChanges() = runBlocking<Unit> {
        withService { store, service ->
            seed(store)
            val before = store.currentConfig
            assertTrue(store.configFile.delete())
            assertTrue(store.configFile.mkdir())
            assertFalse(service.autoFix(DoctorFixAction.PruneInvalidModels("target", listOf("gone"))))
            assertEquals(before, store.currentConfig)
        }
    }

    @Test
    fun cancelledCallerCannotEnterRepair() = runBlocking<Unit> {
        withService { store, service ->
            seed(store)
            val before = store.currentConfig
            val task = launch(start = CoroutineStart.UNDISPATCHED) {
                currentCoroutineContext().cancel()
                assertFailsWith<CancellationException> {
                    service.autoFix(DoctorFixAction.PruneInvalidModels("target", listOf("gone")))
                }
            }
            task.join()
            assertTrue(task.isCancelled)
            assertEquals(before, store.currentConfig)
        }
    }
}
