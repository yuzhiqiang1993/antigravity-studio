package com.yuzhiqiang.antigravity.services.doctor

import com.yuzhiqiang.antigravity.contracts.port.FakeConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.FakeDoctorNetworkPort
import com.yuzhiqiang.antigravity.contracts.port.FakeDoctorProxyPort
import com.yuzhiqiang.antigravity.contracts.port.FakeHostOperations
import com.yuzhiqiang.antigravity.services.doctor.DoctorEngine
import com.yuzhiqiang.antigravity.domain.model.doctor.DoctorCheckCategory
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.Provider
import kotlinx.coroutines.runBlocking
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class DoctorEngineTest {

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
