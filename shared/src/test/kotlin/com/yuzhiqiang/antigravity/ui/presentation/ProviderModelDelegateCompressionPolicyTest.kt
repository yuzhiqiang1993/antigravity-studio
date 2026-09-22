package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.CompressionPolicyTargetType
import com.yuzhiqiang.antigravity.domain.model.ModelCompressionPolicy
import com.yuzhiqiang.antigravity.domain.model.ModelCompressionPolicyAssignment
import com.yuzhiqiang.antigravity.domain.model.Provider
import com.yuzhiqiang.antigravity.domain.model.ProviderModelBinding
import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.runBlocking
import java.nio.file.Files
import java.nio.file.Path
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class ProviderModelDelegateCompressionPolicyTest {

    private lateinit var tempDir: Path
    private lateinit var configStore: ConfigStore
    private lateinit var delegate: ProviderModelDelegate
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)

    @BeforeTest
    fun setUp() {
        tempDir = Files.createTempDirectory("provider-model-delegate-test-")
        configStore = ConfigStore(customRootDir = tempDir.toFile())
        val accountStore = AccountStore(customRootDir = tempDir.toFile())
        delegate = ProviderModelDelegate(
            scope = scope,
            configStore = configStore,
            accountStore = accountStore,
            googleAuthService = GoogleAuthService(),
            configFlow = configStore.configState
        )
    }

    @AfterTest
    fun tearDown() {
        scope.cancel()
        tempDir.toFile().deleteRecursively()
    }

    @Test
    fun newlyAddedCustomModelGets256kCompressionPolicyByDefault() = runBlocking {
        val provider = Provider(
            id = "provider-1",
            name = "Provider 1",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            baseUrl = "https://example.com/v1"
        )
        val binding = ProviderModelBinding(
            bindingId = "binding-1",
            providerConfigId = provider.id,
            providerModelId = "custom/gpt-4o",
            displayName = "Custom GPT-4o"
        )

        val saved = delegate.saveProvider(provider, listOf(binding))
        assertTrue(saved)

        val assignments = configStore.currentConfig.compressionPolicyAssignments
        val modelPolicyAssignment = assignments.firstOrNull {
            it.targetType == CompressionPolicyTargetType.PROVIDER_MODEL_BINDING && it.targetId == "binding-1"
        }
        assertNotNull(modelPolicyAssignment)
        assertEquals(256_000L, modelPolicyAssignment.policy.maxTokenLimit)
        assertEquals(138_240L, modelPolicyAssignment.policy.tokenThreshold)
    }

    @Test
    fun savingProviderPreservesExistingCustomCompressionPolicy() = runBlocking {
        val provider = Provider(
            id = "provider-1",
            name = "Provider 1",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            baseUrl = "https://example.com/v1"
        )
        val binding = ProviderModelBinding(
            bindingId = "binding-1",
            providerConfigId = provider.id,
            providerModelId = "custom/gpt-4o",
            displayName = "Custom GPT-4o"
        )
        // 首次保存，自动注入 256k 策略
        val firstSave = delegate.saveProvider(provider, listOf(binding))
        assertTrue(firstSave)

        // 用户显式修改为 512k 策略
        val customPolicy = ModelCompressionPolicy(
            tokenThreshold = 280_000L,
            maxTokenLimit = 512_000L
        )
        delegate.saveCompressionPolicy(
            CompressionPolicyTargetType.PROVIDER_MODEL_BINDING,
            "binding-1",
            customPolicy
        )

        // 再次保存 Provider（例如修改 Provider 名称或更新其他字段），原有策略不被重置
        val secondSave = delegate.saveProvider(provider.copy(name = "Provider 1 Renamed"), listOf(binding))
        assertTrue(secondSave)

        val assignments = configStore.currentConfig.compressionPolicyAssignments
        val modelPolicyAssignment = assignments.firstOrNull {
            it.targetType == CompressionPolicyTargetType.PROVIDER_MODEL_BINDING && it.targetId == "binding-1"
        }
        assertNotNull(modelPolicyAssignment)
        assertEquals(512_000L, modelPolicyAssignment.policy.maxTokenLimit)
        assertEquals(280_000L, modelPolicyAssignment.policy.tokenThreshold)
    }

    @Test
    fun updateSingleModelAssignsDefaultPolicyWhenMissing() = runBlocking {
        val provider = Provider(
            id = "provider-1",
            name = "Provider 1",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            baseUrl = "https://example.com/v1"
        )
        val binding = ProviderModelBinding(
            bindingId = "binding-1",
            providerConfigId = provider.id,
            providerModelId = "custom/claude-3-5",
            displayName = "Custom Claude 3.5"
        )
        delegate.saveProvider(provider, listOf(binding))

        // 模拟清空其策略 assignment
        delegate.saveCompressionPolicy(
            CompressionPolicyTargetType.PROVIDER_MODEL_BINDING,
            "binding-1",
            null
        )
        assertTrue(configStore.currentConfig.compressionPolicyAssignments.none { it.targetId == "binding-1" })

        // 更新单个模型信息，应自动补充默认 256k 策略
        val updated = delegate.updateSingleModel(binding.copy(displayName = "Renamed Claude"))
        assertTrue(updated)

        val assignments = configStore.currentConfig.compressionPolicyAssignments
        val modelPolicyAssignment = assignments.firstOrNull {
            it.targetType == CompressionPolicyTargetType.PROVIDER_MODEL_BINDING && it.targetId == "binding-1"
        }
        assertNotNull(modelPolicyAssignment)
        assertEquals(256_000L, modelPolicyAssignment.policy.maxTokenLimit)
        assertEquals(138_240L, modelPolicyAssignment.policy.tokenThreshold)
    }

    @Test
    fun modelWithContextWindowGetsHalfCapacityAnd54PercentThreshold() = runBlocking {
        val provider = Provider(
            id = "provider-1",
            name = "Provider 1",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            baseUrl = "https://example.com/v1"
        )
        val binding = ProviderModelBinding(
            bindingId = "binding-1",
            providerConfigId = provider.id,
            providerModelId = "custom/gemini-pro",
            displayName = "Custom Gemini Pro",
            tokenLimits = com.yuzhiqiang.antigravity.domain.model.ModelTokenLimits(
                contextWindow = 1_000_000L,
                outputTokenLimit = 65_536L
            )
        )
        val saved = delegate.saveProvider(provider, listOf(binding))
        assertTrue(saved)

        val assignments = configStore.currentConfig.compressionPolicyAssignments
        val modelPolicyAssignment = assignments.firstOrNull {
            it.targetType == CompressionPolicyTargetType.PROVIDER_MODEL_BINDING && it.targetId == "binding-1"
        }
        assertNotNull(modelPolicyAssignment)
        assertEquals(500_000L, modelPolicyAssignment.policy.maxTokenLimit)
        assertEquals(270_000L, modelPolicyAssignment.policy.tokenThreshold)
        assertEquals(16_384L, modelPolicyAssignment.policy.maxOutputTokens)
    }
}
