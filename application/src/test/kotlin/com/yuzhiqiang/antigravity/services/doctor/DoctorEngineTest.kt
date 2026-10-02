package com.yuzhiqiang.antigravity.services.doctor

import com.yuzhiqiang.antigravity.contracts.port.FakeConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.FakeDoctorNetworkPort
import com.yuzhiqiang.antigravity.contracts.port.FakeDoctorProxyPort
import com.yuzhiqiang.antigravity.contracts.port.FakeHostOperations
import com.yuzhiqiang.antigravity.contracts.port.DoctorNetworkPort
import com.yuzhiqiang.antigravity.contracts.port.DoctorProxyPort
import com.yuzhiqiang.antigravity.services.doctor.DoctorEngine
import com.yuzhiqiang.antigravity.domain.model.doctor.DoctorCheckCategory
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.ProviderModelBinding
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyConfig
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyInspection
import com.yuzhiqiang.antigravity.domain.model.doctor.DoctorCheckStatus
import com.yuzhiqiang.antigravity.domain.model.host.HostDetailedStatus
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.runBlocking
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue
import kotlin.test.assertFailsWith

class DoctorEngineTest {

    @Test
    fun unexpectedInspectionFailuresRemainVisibleAlongsideSuccessfulChecks(): Unit = runBlocking {
        for (category in listOf(DoctorCheckCategory.PROXY, DoctorCheckCategory.NETWORK, DoctorCheckCategory.PROVIDER, DoctorCheckCategory.HOST)) {
            val proxy = object : DoctorProxyPort by FakeDoctorProxyPort() {
                override fun isTcpConnectable(port: Int): Boolean {
                    if (category == DoctorCheckCategory.PROXY) error("inspection failed")
                    return true
                }
            }
            val network = object : DoctorNetworkPort by FakeDoctorNetworkPort() {
                override fun inspectOutboundProxy(config: OutboundProxyConfig): OutboundProxyInspection {
                    if (category == DoctorCheckCategory.NETWORK) error("inspection failed")
                    return FakeDoctorNetworkPort().inspection
                }
                override suspend fun fetchProviderModels(provider: Provider): List<String> {
                    if (category == DoctorCheckCategory.PROVIDER) error("inspection failed")
                    return listOf("test-model")
                }
            }
            val hosts = object : FakeHostOperations() {
                override fun inspect(hostKey: String, port: Int, proxyRunning: Boolean, paths: Map<String, String?>): HostDetailedStatus {
                    if (category == DoctorCheckCategory.HOST) error("inspection failed")
                    return super.inspect(hostKey, port, proxyRunning, paths)
                }
            }
            val config = FakeConfigRepository(AppConfig(
                providers = listOf(Provider(id = "test-provider", name = "Test", baseUrl = "http://127.0.0.1:9999")),
                providerModelBindings = listOf(ProviderModelBinding(
                    bindingId = "test-binding", providerConfigId = "test-provider",
                    providerModelId = "test-model", displayName = "Test model"
                ))
            ))
            val report = DoctorEngine(config, hosts, proxy, network).diagnose()
            val failure = report.items.single { it.category == category && it.status == DoctorCheckStatus.FAILED }
            assertEquals("inspection failed", failure.message)
            assertEquals(DoctorCheckStatus.FAILED, report.overallStatus)
            assertTrue(report.items.any { it.status == DoctorCheckStatus.PASSED })
        }
    }

    @Test
    fun cancellationIsNotConvertedIntoDiagnosticFailure(): Unit = runBlocking {
        val network = object : DoctorNetworkPort by FakeDoctorNetworkPort() {
            override fun inspectOutboundProxy(config: OutboundProxyConfig): OutboundProxyInspection =
                throw CancellationException("cancelled")
        }
        assertFailsWith<CancellationException> {
            DoctorEngine(FakeConfigRepository(), FakeHostOperations(), FakeDoctorProxyPort(), network).diagnose()
        }
    }

    @Test
    fun testDiagnoseParallelExecutionAndResultCompleteness() = runBlocking {
        val configStore = FakeConfigRepository(
            AppConfig(
                customHostPaths = mapOf(
                    "ide" to "/empty-ide",
                    "app" to "/empty-app",
                    "cli" to "/dummy/cli"
                )
            )
        )
        val doctorEngine = DoctorEngine(configStore, FakeHostOperations(), FakeDoctorProxyPort(), FakeDoctorNetworkPort())

        val report = doctorEngine.diagnose()
        assertNotNull(report)
        assertTrue(report.items.isNotEmpty(), "Diagnose report should contain check items")

        val categories = report.items.map { it.category }.toSet()
        assertTrue(categories.contains(DoctorCheckCategory.PROXY), "Should contain PROXY check")
        assertTrue(categories.contains(DoctorCheckCategory.CONFIG), "Should contain CONFIG check")
    }

    @Test
    fun testDiagnoseEmptyModelsItemHasFixAction() = runBlocking {
        val configStore = FakeConfigRepository(
            AppConfig(
                providers = listOf(
                    Provider(
                        id = "custom_openai",
                        name = "Custom OpenAI",
                        baseUrl = "http://127.0.0.1:9999"
                    )
                ),
                providerModelBindings = emptyList()
            )
        )
        val doctorEngine = DoctorEngine(configStore, FakeHostOperations(), FakeDoctorProxyPort(), FakeDoctorNetworkPort())

        val report = doctorEngine.diagnose()
        val noModelsItem = report.items.find { it.id == "provider.custom_openai.no_models" }
        assertNotNull(noModelsItem, "Report should contain empty models item for provider")
        assertEquals(DoctorCheckCategory.PROVIDER, noModelsItem.category)
        assertEquals(com.yuzhiqiang.antigravity.domain.model.doctor.DoctorCheckStatus.WARNING, noModelsItem.status)
        assertTrue(noModelsItem.autoFixable, "Empty models check should be autoFixable")
        assertEquals(com.yuzhiqiang.antigravity.domain.model.doctor.DoctorFixAction.OpenAddProvider, noModelsItem.fixAction, "fixAction should be OpenAddProvider")
    }
}
