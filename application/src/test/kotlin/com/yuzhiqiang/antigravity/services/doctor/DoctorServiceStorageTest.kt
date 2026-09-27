package com.yuzhiqiang.antigravity.services.doctor

import com.yuzhiqiang.antigravity.contracts.app.doctor.DoctorService
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.FakeConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.FakeDoctorNetworkPort
import com.yuzhiqiang.antigravity.contracts.port.FakeDoctorProxyPort
import com.yuzhiqiang.antigravity.contracts.port.FakeHostOperations
import com.yuzhiqiang.antigravity.services.doctor.DoctorEngine
import com.yuzhiqiang.antigravity.domain.model.doctor.DoctorFixAction
import com.yuzhiqiang.antigravity.domain.model.*
import kotlinx.coroutines.*
import kotlin.test.*

class DoctorServiceStorageTest {
    private suspend fun withService(test: suspend (ConfigRepository, DoctorService) -> Unit) {
        val store = FakeConfigRepository()
        val service: DoctorService = DoctorEngine(store, FakeHostOperations(), FakeDoctorProxyPort(), FakeDoctorNetworkPort())
        test(store, service)
    }

    private fun seed(store: ConfigRepository) {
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
        }
    }

    @Test
    fun failedRepairDoesNotPublishConfigurationChanges() = runBlocking<Unit> {
        val store = object : FakeConfigRepository() {
            var fail = false
            override fun updateConfig(transform: (AppConfig) -> AppConfig) {
                if (fail) throw IllegalStateException("Simulated write failure")
                super.updateConfig(transform)
            }
        }
        seed(store)
        val service: DoctorService = DoctorEngine(store, FakeHostOperations(), FakeDoctorProxyPort(), FakeDoctorNetworkPort())
        val before = store.currentConfig
        store.fail = true
        assertFalse(service.autoFix(DoctorFixAction.PruneInvalidModels("target", listOf("gone"))))
        assertEquals(before, store.currentConfig)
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
