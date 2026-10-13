package com.yuzhiqiang.antigravity.data.storage

import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.ModelCapabilities
import com.yuzhiqiang.antigravity.domain.model.ModelRouteVariant
import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.ProviderModelBinding
import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import com.yuzhiqiang.antigravity.domain.model.ReasoningCapability
import java.nio.file.Files
import java.nio.file.Path
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.int
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

private val testJson = Json { encodeDefaults = true }

class ConfigStoreContractTest {

    private lateinit var tempDir: Path

    @BeforeTest
    fun setUp() {
        tempDir = Files.createTempDirectory("config-store-contract-test-")
    }

    @AfterTest
    fun tearDown() {
        tempDir.toFile().deleteRecursively()
    }

    @Test
    fun configurationCallbackReceivesInitialAndPersistedValuesOnly() {
        val changes = mutableListOf<AppConfig>()
        val store = ConfigStore(customRootDir = tempDir.toFile(), onConfigChanged = changes::add)
        assertEquals(listOf(store.currentConfig), changes)
        store.updateConfig { it.copy(hasCompletedOnboarding = true) }
        assertEquals(2, changes.size)
        assertEquals(store.currentConfig, changes.last())
        assertEquals(store.currentConfig, ConfigStore(customRootDir = tempDir.toFile()).currentConfig)
        assertTrue(store.configFile.delete())
        assertTrue(store.configFile.mkdir())
        store.configFile.resolve("occupied").writeText("block replacement")
        assertFailsWith<Exception> {
            store.updateConfig { it.copy(hasCompletedOnboarding = false) }
        }
        assertEquals(2, changes.size)
        assertEquals(store.currentConfig, changes.last())
    }

    @Test
    fun repositoryContractUpdatesLatestStateAndPersistsIt() {
        val store = ConfigStore(customRootDir = tempDir.toFile())
        val repository: ConfigRepository = store
        repository.updateConfig { it.copy(desktopNotificationsEnabled = false) }
        repository.updateConfig { it.copy(hasCompletedOnboarding = true) }
        assertEquals(repository.currentConfig, repository.configState.value)
        val reloaded = ConfigStore(customRootDir = tempDir.toFile())
        assertEquals(repository.currentConfig, reloaded.currentConfig)
        assertEquals(false, reloaded.currentConfig.desktopNotificationsEnabled)
        assertTrue(reloaded.currentConfig.hasCompletedOnboarding)
    }

    @Test
    fun repositoryContractPropagatesPersistenceFailureWithoutPublishing() {
        val store = ConfigStore(customRootDir = tempDir.toFile())
        val repository: ConfigRepository = store
        val original = repository.currentConfig
        assertTrue(store.configFile.delete())
        assertTrue(store.configFile.mkdir())
        store.configFile.resolve("occupied").writeText("block replacement")
        assertFailsWith<Exception> {
            repository.updateConfig { it.copy(hasCompletedOnboarding = true) }
        }
        assertEquals(original, repository.currentConfig)
        assertEquals(original, repository.configState.value)
        assertNotNull(store.loadError.value)
    }

    @Test
    fun configWithoutCurrentSchemaIsBackedUpAndReset() {
        val configFile = tempDir.resolve("config.v2.json").toFile()
        configFile.writeText("""{"proxy_port": 9000}""")

        val store = ConfigStore(customRootDir = tempDir.toFile())

        assertEquals(8321, store.currentConfig.proxyPort)
        assertNotNull(store.loadError.value)
        assertTrue(store.loadError.value.orEmpty().contains("已备份至"))
        assertEquals("""{"proxy_port": 9000}""", tempDir.resolve("config.v2.json.invalid").toFile().readText())
        assertEquals(AppConfig.CURRENT_SCHEMA_VERSION, readSchemaVersion(configFile.toPath()))
    }

    @Test
    fun configWithUnknownFieldsIsBackedUpAndReset() {
        val configFile = tempDir.resolve("config.v2.json").toFile()
        configFile.writeText(
            """{"schema_version": 2, "proxy_port": 9000, "obsolete_option": true}"""
        )

        val store = ConfigStore(customRootDir = tempDir.toFile())

        assertEquals(8321, store.currentConfig.proxyPort)
        assertTrue(store.loadError.value.orEmpty().contains("已备份至"))
        assertEquals(AppConfig.CURRENT_SCHEMA_VERSION, readSchemaVersion(configFile.toPath()))
    }

    @Test
    fun configWithLegacySmartSwitchConfigIsDecodedSmoothlyWithoutReset() {
        val configFile = tempDir.resolve("config.v2.json").toFile()
        configFile.writeText(
            """{"schema_version": 2, "proxy_port": 9000, "smart_switch_config": {"enabled": true}}"""
        )

        val store = ConfigStore(customRootDir = tempDir.toFile())

        assertEquals(9000, store.currentConfig.proxyPort)
        assertEquals(null, store.loadError.value)
    }

    @Test
    fun configWithLegacyObsoleteProviderFieldsIsDecodedSmoothlyWithoutReset() {
        val configFile = tempDir.resolve("config.v2.json").toFile()
        configFile.writeText(
            """
            {
              "schema_version": 2,
              "proxy_port": 8333,
              "providers": [
                {
                  "id": "p1",
                  "name": "Legacy Provider",
                  "protocol": "openai_chat_completions",
                  "base_url": "https://api.legacy.com/v1",
                  "default_parameters": {"temperature": 0.7},
                  "parameter_overrides": {"top_p": 0.9}
                }
              ],
              "provider_model_bindings": [
                {
                  "binding_id": "b1",
                  "provider_config_id": "p1",
                  "provider_model_id": "m1",
                  "display_name": "M1",
                  "capabilities": {
                    "roles": ["agent"],
                    "input_modalities": ["text"],
                    "output_modalities": ["text"]
                  },
                  "aliases": [{"alias": "legacy-alias"}],
                  "parameter_overrides": {"max_tokens": 2048}
                }
              ],
              "model_route_variants": [
                {
                  "variant_id": "v1",
                  "binding_id": "b1",
                  "catalog_model_id": "m1",
                  "runtime_model_id": "MODEL_PLACEHOLDER_M400",
                  "display_name": "M1",
                  "parameter_overrides": {"temperature": 0.5}
                }
              ]
            }
            """.trimIndent()
        )

        val store = ConfigStore(customRootDir = tempDir.toFile())

        assertEquals(8333, store.currentConfig.proxyPort)
        assertEquals(1, store.currentConfig.providers.size)
        assertEquals("p1", store.currentConfig.providers.first().id)
        assertEquals(1, store.currentConfig.providerModelBindings.size)
        assertEquals("b1", store.currentConfig.providerModelBindings.first().bindingId)
        assertEquals(1, store.currentConfig.modelRouteVariants.size)
        assertEquals("v1", store.currentConfig.modelRouteVariants.first().variantId)
        assertEquals(null, store.loadError.value)
        assertEquals(false, tempDir.resolve("config.v2.json.invalid").toFile().exists())
    }

    @Test
    fun resetErrorIsPreservedAcrossBackgroundStartupUpdates() {
        val configFile = tempDir.resolve("config.v2.json").toFile()
        configFile.writeText("""{"proxy_port": 9000}""") // 缺失 schema_version 触发重置

        val store = ConfigStore(customRootDir = tempDir.toFile())
        assertNotNull(store.loadError.value)
        assertTrue(store.loadError.value.orEmpty().contains("已备份至"))

        // 模拟 App 启动时后台检查更新写入时间戳
        store.updateConfig { it.copy(lastCheckUpdateTimestamp = 123456789L) }
        assertNotNull(store.loadError.value, "后台启动更新不应冲掉重置报错")
        assertTrue(store.loadError.value.orEmpty().contains("已备份至"))
    }

    @Test
    fun invalidReasoningMappingBacksUpAndResetsWholeConfig() {
        val provider = Provider(
            id = "provider",
            name = "Provider",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            baseUrl = "https://example.com/v1"
        )
        val binding = ProviderModelBinding(
            bindingId = "binding",
            providerConfigId = provider.id,
            providerModelId = "model",
            displayName = "Model",
            capabilities = ModelCapabilities(
                reasoning = ReasoningCapability(
                    supported = true,
                    levels = buildJsonObject {
                        put("ultra", buildJsonObject {
                            put("kind", "effort")
                            put("value", "high")
                        })
                    }
                )
            )
        )
        val config = AppConfig(
            providers = listOf(provider),
            providerModelBindings = listOf(binding),
            modelRouteVariants = listOf(
                ModelRouteVariant(
                    variantId = "variant",
                    bindingId = binding.bindingId,
                    catalogModelId = "byok-model",
                    runtimeModelId = "MODEL_PLACEHOLDER_M400",
                    displayName = binding.displayName
                )
            )
        )
        tempDir.resolve("config.v2.json").toFile().writeText(
            testJson.encodeToString(AppConfig.serializer(), config)
        )

        val store = ConfigStore(customRootDir = tempDir.toFile())

        assertTrue(store.currentConfig.providers.isEmpty())
        assertTrue(store.loadError.value.orEmpty().contains("已备份至"))
    }

    @Test
    fun backupFailurePreservesInvalidConfig() {
        val configFile = tempDir.resolve("config.v2.json").toFile()
        val invalidContent = """{"proxy_port": 9000}"""
        configFile.writeText(invalidContent)

        val store = ConfigStore(customRootDir = tempDir.toFile()) { _, _ ->
            throw IllegalStateException("模拟备份失败")
        }

        assertEquals(8321, store.currentConfig.proxyPort)
        assertEquals(invalidContent, configFile.readText())
        assertTrue(store.loadError.value.orEmpty().contains("已保留原文件"))
        assertTrue(tempDir.toFile().listFiles().orEmpty().none { it.name.startsWith("config.v2.json.invalid") })
    }

    @Test
    fun nonFileAccessFailureDoesNotDeleteTarget() {
        val configPath = tempDir.resolve("config.v2.json")
        Files.createDirectory(configPath)

        val store = ConfigStore(customRootDir = tempDir.toFile())

        assertTrue(Files.isDirectory(configPath))
        assertNotNull(store.loadError.value)
    }

    @Test
    fun danglingConfigSymlinkIsRemovedAndRebuilt() {
        val configPath = tempDir.resolve("config.v2.json")
        val symlinkCreated = runCatching {
            Files.createSymbolicLink(configPath, tempDir.resolve("missing-config.json"))
        }.isSuccess
        if (!symlinkCreated) return

        ConfigStore(customRootDir = tempDir.toFile())

        assertTrue(Files.isRegularFile(configPath))
        assertTrue(!Files.isSymbolicLink(configPath))
        assertEquals(AppConfig.CURRENT_SCHEMA_VERSION, readSchemaVersion(configPath))
    }

    @Test
    fun bindingWithoutRouteVariantIsRejected() {
        val store = ConfigStore(customRootDir = tempDir.toFile())
        val provider = Provider(
            id = "provider",
            name = "Provider",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            baseUrl = "https://example.com/v1"
        )
        val binding = ProviderModelBinding(
            bindingId = "binding",
            providerConfigId = provider.id,
            providerModelId = "model",
            displayName = "Model"
        )

        assertFailsWith<IllegalArgumentException> {
            store.saveConfig(
                AppConfig(
                    providers = listOf(provider),
                    providerModelBindings = listOf(binding)
                )
            )
        }
    }

    @Test
    fun currentSchemaLoadsWithoutCompatibilityProcessing() {
        val configFile = tempDir.resolve("config.v2.json").toFile()
        configFile.writeText(
            """{"schema_version": 2, "proxy_port": 9000, "language": "en", "theme_mode": "dark"}"""
        )
        tempDir.resolve("studio-settings.json").toFile().writeText(
            """{"language": "zh-CN", "theme_mode": "light"}"""
        )

        val store = ConfigStore(customRootDir = tempDir.toFile())

        assertEquals(9000, store.currentConfig.proxyPort)
        assertEquals("en", store.currentConfig.language)
        assertEquals("dark", store.currentConfig.themeMode)
        assertEquals(null, store.loadError.value)
    }

    @Test
    fun providersWithVariousHttpEndpointsAreAccepted() {
        val store = ConfigStore(customRootDir = tempDir.toFile())
        val testBaseUrls = listOf(
            "http://192.168.1.100:8000/v1",
            "http://10.0.0.5:8000/v1",
            "http://local_ai_gateway:8080/v1",
            "http://api.myserver.com:8080/v1",
            "https://my_service:443/v1"
        )
        testBaseUrls.forEachIndexed { index, url ->
            val provider = Provider(
                id = "provider_$index",
                name = "Provider $index",
                protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
                baseUrl = url
            )
            val binding = ProviderModelBinding(
                bindingId = "binding_$index",
                providerConfigId = provider.id,
                providerModelId = "model_$index",
                displayName = "Model $index"
            )
            val variant = ModelRouteVariant(
                variantId = "variant_$index",
                catalogModelId = "model_$index",
                runtimeModelId = "MODEL_PLACEHOLDER_M40${index}",
                bindingId = binding.bindingId,
                displayName = "Variant $index"
            )
            store.saveConfig(
                AppConfig(
                    providers = listOf(provider),
                    providerModelBindings = listOf(binding),
                    modelRouteVariants = listOf(variant)
                )
            )
            assertEquals(url, store.currentConfig.providers.first().baseUrl)
        }
    }

    @Test
    fun providerWithInvalidSchemeIsRejected() {
        val store = ConfigStore(customRootDir = tempDir.toFile())
        val provider = Provider(
            id = "provider_bad",
            name = "Bad Provider",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            baseUrl = "ftp://example.com/v1"
        )
        assertFailsWith<IllegalArgumentException> {
            store.saveConfig(
                AppConfig(
                    providers = listOf(provider)
                )
            )
        }
    }

    @Test
    fun providerWithCustomTimeoutsIsSavedAndLoadedCorrectly() {
        val store = ConfigStore(customRootDir = tempDir.toFile())
        val customProvider = Provider(
            id = "provider_custom_timeout",
            name = "Custom Timeout Provider",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            baseUrl = "https://example.com/v1",
            connectTimeoutMs = 45_000L,
            streamIdleTimeoutMs = 1_200_000L,
            requestTimeoutMs = 1_800_000L,
            maxRetries = 4,
            retryDelayMs = 1000L
        )
        store.saveConfig(AppConfig(providers = listOf(customProvider)))

        val reloadedStore = ConfigStore(customRootDir = tempDir.toFile())
        val saved = reloadedStore.currentConfig.providers.first()
        assertEquals(45_000L, saved.connectTimeoutMs)
        assertEquals(1_200_000L, saved.streamIdleTimeoutMs)
        assertEquals(1_800_000L, saved.requestTimeoutMs)
        assertEquals(4, saved.maxRetries)
        assertEquals(1000L, saved.retryDelayMs)
    }

    @Test
    fun modelValidationFailureProvidesHumanReadableErrorMessage() {
        val store = ConfigStore(customRootDir = tempDir.toFile())
        val provider = Provider(
            id = "test-provider",
            name = "Test Provider",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            baseUrl = "https://api.example.com"
        )
        val invalidBinding = ProviderModelBinding(
            bindingId = "uuid-1234-5678",
            providerConfigId = "test-provider",
            providerModelId = "deepseek/deepseek-flash",
            displayName = "DeepSeek V4.1 Flash",
            capabilities = ModelCapabilities(
                inputModalities = emptyList() // 缺少 TEXT 输入模态
            )
        )
        val exception = assertFailsWith<IllegalArgumentException> {
            store.saveConfig(
                AppConfig(
                    providers = listOf(provider),
                    providerModelBindings = listOf(invalidBinding)
                )
            )
        }
        assertTrue(
            exception.message?.contains("模型「DeepSeek V4.1 Flash」必须支持文本输入") == true,
            "错误信息必须包含模型显示名称且自然易懂，实际为: ${exception.message}"
        )
    }

    private fun readSchemaVersion(path: Path): Int {
        return Json.parseToJsonElement(path.toFile().readText())
            .jsonObject
            .getValue("schema_version")
            .jsonPrimitive
            .int
    }
}
