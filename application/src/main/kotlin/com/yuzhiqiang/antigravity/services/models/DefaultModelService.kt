package com.yuzhiqiang.antigravity.services.models

import com.yuzhiqiang.antigravity.contracts.app.models.ModelService
import com.yuzhiqiang.antigravity.contracts.app.settings.ConfigRepository
import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.service.ProviderModelSynchronizer
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

/**
 * 大模型目录、提供商绑定与模型探测管理服务默认实现。
 *
 * 负责官方目录拉取、第三方提供商（OpenAI/Claude兼容）模型动态发现、连接性测试、
 * 官方模型显隐开关以及自定义模型绑定的增删改查。
 *
 * 线程安全设计：
 * - 配置更新统一通过内部 [configWriteMutex] 互斥同步，杜绝并发覆写。
 * - IO 操作均派发至 [Dispatchers.IO] 上下文执行。
 *
 * @param configStore 配置仓储接口
 * @param accounts 账号列表状态流
 * @param catalogUpdates 官方模型目录动态更新流
 */
class DefaultModelService(
    private val configStore: ConfigRepository,
    override val accounts: StateFlow<List<AccountInfo>>,
    override val catalogUpdates: StateFlow<List<OfficialCatalogModel>>,
    private val activeAccount: () -> AccountInfo?,
    private val fetchCatalog: suspend (AccountInfo?, Set<String>) -> Result<List<OfficialCatalogModel>>,
    private val discoverModels: suspend (Provider) -> ProviderCatalogResult,
    private val probeModel: suspend (Provider, String, Boolean) -> ModelConnectionResult,
    private val rawCatalog: () -> String,
    private val modifiedCatalog: (AppConfig, Int) -> String
) : ModelService {
    override val config = configStore.configState
    private val configWriteMutex = Mutex()
    private val s get() = com.yuzhiqiang.antigravity.i18n.AppLanguage.fromCode(configStore.currentConfig.language).strings

    override suspend fun fetchOfficialModels(): Result<List<OfficialCatalogModel>> {
        val targetAccount = activeAccount() ?: accounts.value.firstOrNull()
            ?: return Result.failure(IllegalStateException(s.modelsNoAccountHint))
        return fetchCatalog(
            targetAccount,
            config.value.providerModelBindings.mapTo(mutableSetOf(), ProviderModelBinding::bindingId)
        )
    }
    override suspend fun fetchProviderCatalog(provider: Provider) = discoverModels(provider)
    override suspend fun testModel(provider: Provider, modelId: String, imageOnly: Boolean) =
        probeModel(provider, modelId, imageOnly)

    private suspend fun updateConfig(transform: (AppConfig) -> AppConfig) {
        configWriteMutex.withLock {
            withContext(Dispatchers.IO) { configStore.updateConfig(transform) }
        }
    }

    override suspend fun toggleOfficialModel(modelId: String): Unit = updateConfig { current ->
        val disabledIds = current.disabledOfficialCatalogModelIds.toMutableList()
        if (modelId in disabledIds) disabledIds.remove(modelId) else disabledIds.add(modelId)
        current.copy(disabledOfficialCatalogModelIds = disabledIds)
    }

    override suspend fun toggleOfficialModelGroup(modelIds: Set<String>, enable: Boolean): Unit = updateConfig { current ->
        val disabledIds = current.disabledOfficialCatalogModelIds.toMutableSet()
        if (enable) disabledIds.removeAll(modelIds) else disabledIds.addAll(modelIds)
        current.copy(disabledOfficialCatalogModelIds = disabledIds.toList())
    }

    override suspend fun toggleCustomModel(bindingId: String): Unit = updateConfig { current ->
        val updatedBindings = current.providerModelBindings.map { binding ->
            if (binding.bindingId == bindingId) binding.copy(enabled = !binding.enabled) else binding
        }
        val updatedBinding = updatedBindings.firstOrNull { it.bindingId == bindingId }
        val updatedVariants = if (updatedBinding != null) {
            current.modelRouteVariants.map { variant ->
                if (variant.bindingId == bindingId) variant.copy(enabled = updatedBinding.enabled) else variant
            }
        } else {
            current.modelRouteVariants
        }
        current.copy(
            providerModelBindings = updatedBindings,
            modelRouteVariants = updatedVariants
        )
    }

    override suspend fun saveProvider(provider: Provider, bindings: List<ProviderModelBinding>) {
        updateConfig { current ->
            val syncResult = ProviderModelSynchronizer.synchronize(
                config = current,
                provider = provider,
                selectedBindings = bindings
            ).getOrThrow()
            val updatedProviders = current.providers.filterNot { it.id == provider.id } + provider
            val retainedAssignments = retainValidCompressionPolicyAssignments(
                assignments = current.compressionPolicyAssignments,
                bindings = syncResult.providerModelBindings,
                variants = syncResult.modelRouteVariants
            )
            val existingBindingIds = retainedAssignments
                .filter { it.targetType == CompressionPolicyTargetType.PROVIDER_MODEL_BINDING }
                .mapTo(mutableSetOf()) { it.targetId }
            val newAssignments = syncResult.providerModelBindings
                .filter { it.bindingId !in existingBindingIds }
                .map { binding ->
                    ModelCompressionPolicyAssignment(
                        targetType = CompressionPolicyTargetType.PROVIDER_MODEL_BINDING,
                        targetId = binding.bindingId,
                        policy = binding.compressionPolicy ?: ModelCompressionPolicy.defaultForCustomModel(
                            contextWindow = binding.tokenLimits.contextWindow ?: binding.tokenLimits.inputTokenLimit,
                            outputTokenLimit = binding.tokenLimits.outputTokenLimit
                        )
                    )
                }
            current.copy(
                providers = updatedProviders,
                providerModelBindings = syncResult.providerModelBindings,
                modelRouteVariants = syncResult.modelRouteVariants,
                compressionPolicyAssignments = retainedAssignments + newAssignments
            )
        }
    }

    override suspend fun deleteProvider(providerId: String): String? = configWriteMutex.withLock {
        withContext(Dispatchers.IO) {
            var providerName: String? = null
            configStore.updateConfig { current ->
                val targetProvider = current.providers.find { it.id == providerId } ?: return@updateConfig current
                providerName = targetProvider.name
                val removedBindingIds = current.providerModelBindings
                    .filter { it.providerConfigId == providerId }
                    .mapTo(mutableSetOf(), ProviderModelBinding::bindingId)
                val removedVariantIds = current.modelRouteVariants
                    .filter { it.bindingId in removedBindingIds }
                    .mapTo(mutableSetOf(), ModelRouteVariant::variantId)
                current.copy(
                    providers = current.providers.filterNot { it.id == providerId },
                    providerModelBindings = current.providerModelBindings.filterNot {
                        it.bindingId in removedBindingIds
                    },
                    modelRouteVariants = current.modelRouteVariants.filterNot {
                        it.variantId in removedVariantIds
                    },
                    compressionPolicyAssignments = current.compressionPolicyAssignments.filterNot { assignment ->
                        assignment.targetsAny(removedBindingIds, removedVariantIds)
                    }
                )
            }
            providerName
        }
    }

    override suspend fun deleteSingleModel(bindingId: String): String? = configWriteMutex.withLock {
        withContext(Dispatchers.IO) {
            var modelName: String? = null
            configStore.updateConfig { current ->
                val targetBinding = current.providerModelBindings.find { it.bindingId == bindingId }
                    ?: return@updateConfig current
                modelName = targetBinding.effectiveName
                val removedVariantIds = current.modelRouteVariants
                    .filter { it.bindingId == bindingId }
                    .mapTo(mutableSetOf(), ModelRouteVariant::variantId)
                current.copy(
                    providerModelBindings = current.providerModelBindings.filterNot { it.bindingId == bindingId },
                    modelRouteVariants = current.modelRouteVariants.filterNot { it.variantId in removedVariantIds },
                    compressionPolicyAssignments = current.compressionPolicyAssignments.filterNot { assignment ->
                        assignment.targetsAny(setOf(bindingId), removedVariantIds)
                    }
                )
            }
            modelName
        }
    }

    override suspend fun updateSingleModel(binding: ProviderModelBinding) {
        val updatedBinding = binding
        updateConfig { current ->
            val provider = current.providers.firstOrNull { item -> item.id == updatedBinding.providerConfigId }
                ?: throw IllegalArgumentException(s.modelsProviderNotFound)
            val providerBindings = current.providerModelBindings.map { binding ->
                if (binding.bindingId == updatedBinding.bindingId) updatedBinding else binding
            }.filter { binding -> binding.providerConfigId == provider.id }
            val synchronized = ProviderModelSynchronizer.synchronize(
                config = current,
                provider = provider,
                selectedBindings = providerBindings
            ).getOrThrow()
            val retainedAssignments = retainValidCompressionPolicyAssignments(
                assignments = current.compressionPolicyAssignments,
                bindings = synchronized.providerModelBindings,
                variants = synchronized.modelRouteVariants
            )
            val existingBindingIds = retainedAssignments
                .filter { it.targetType == CompressionPolicyTargetType.PROVIDER_MODEL_BINDING }
                .mapTo(mutableSetOf()) { it.targetId }
            val newAssignments = synchronized.providerModelBindings
                .filter { it.bindingId !in existingBindingIds }
                .map { binding ->
                    ModelCompressionPolicyAssignment(
                        targetType = CompressionPolicyTargetType.PROVIDER_MODEL_BINDING,
                        targetId = binding.bindingId,
                        policy = binding.compressionPolicy ?: ModelCompressionPolicy.defaultForCustomModel(
                            contextWindow = binding.tokenLimits.contextWindow ?: binding.tokenLimits.inputTokenLimit,
                            outputTokenLimit = binding.tokenLimits.outputTokenLimit
                        )
                    )
                }
            current.copy(
                providerModelBindings = synchronized.providerModelBindings,
                modelRouteVariants = synchronized.modelRouteVariants,
                compressionPolicyAssignments = retainedAssignments + newAssignments
            )
        }
    }

    override suspend fun saveCompressionPolicy(targetType: CompressionPolicyTargetType, targetId: String, policy: ModelCompressionPolicy?) {
        updateConfig { current ->
            val retainedAssignments = current.compressionPolicyAssignments.filterNot { assignment ->
                assignment.targetType == targetType && assignment.targetId == targetId
            }
            current.copy(
                compressionPolicyAssignments = if (policy == null) {
                    retainedAssignments
                } else {
                    retainedAssignments + ModelCompressionPolicyAssignment(targetType, targetId, policy)
                }
            )
        }
    }

    private fun retainValidCompressionPolicyAssignments(
        assignments: List<ModelCompressionPolicyAssignment>,
        bindings: List<ProviderModelBinding>,
        variants: List<ModelRouteVariant>
    ): List<ModelCompressionPolicyAssignment> {
        val bindingIds = bindings.mapTo(mutableSetOf(), ProviderModelBinding::bindingId)
        val variantIds = variants.mapTo(mutableSetOf(), ModelRouteVariant::variantId)
        return assignments.filterNot { assignment ->
            when (assignment.targetType) {
                CompressionPolicyTargetType.OFFICIAL_CATALOG_MODEL -> false
                CompressionPolicyTargetType.PROVIDER_MODEL_BINDING -> assignment.targetId !in bindingIds
                CompressionPolicyTargetType.MODEL_ROUTE_VARIANT -> assignment.targetId !in variantIds
            }
        }
    }

    private fun ModelCompressionPolicyAssignment.targetsAny(
        bindingIds: Set<String>,
        variantIds: Set<String>
    ): Boolean = when (targetType) {
        CompressionPolicyTargetType.OFFICIAL_CATALOG_MODEL -> false
        CompressionPolicyTargetType.PROVIDER_MODEL_BINDING -> targetId in bindingIds
        CompressionPolicyTargetType.MODEL_ROUTE_VARIANT -> targetId in variantIds
    }

    override fun getFormattedRawJson(): String =
        rawCatalog()

    override fun getFormattedModifiedJson(config: AppConfig, proxyPort: Int): String =
        modifiedCatalog(config, proxyPort)
}
