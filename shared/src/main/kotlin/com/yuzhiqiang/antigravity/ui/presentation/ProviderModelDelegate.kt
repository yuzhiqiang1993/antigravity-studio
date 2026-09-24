package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.domain.service.ProviderModelSynchronizer
import com.yuzhiqiang.antigravity.network.ConnectionTester
import com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

enum class ModelTestStatusKind {
    PENDING, SUCCESS, ERROR
}

data class ModelTestStatus(
    val status: ModelTestStatusKind,
    val latencyMs: Long? = null,
    val error: String? = null
)

/**
 * 负责官方目录、Provider 配置、自定义模型及模型连通性测试。
 *
 * 模型状态仅由此处修改，界面与顶层 ViewModel 使用只读状态。
 */
class ProviderModelDelegate(
    private val scope: CoroutineScope,
    private val configStore: ConfigStore,
    private val accountStore: AccountStore,
    private val googleAuthService: GoogleAuthService,
    private val configFlow: StateFlow<AppConfig>
) {
    private val configWriteMutex = Mutex()

    private val officialModelsFlow = MutableStateFlow<List<OfficialCatalogModel>>(emptyList())
    val officialModels: StateFlow<List<OfficialCatalogModel>> = officialModelsFlow.asStateFlow()

    private val isFetchingOfficialModelsFlow = MutableStateFlow(false)
    val isFetchingOfficialModels: StateFlow<Boolean> = isFetchingOfficialModelsFlow.asStateFlow()

    private val officialModelsErrorFlow = MutableStateFlow<String?>(null)
    val officialModelsError: StateFlow<String?> = officialModelsErrorFlow.asStateFlow()

    private val modelTestStatusesFlow = MutableStateFlow<Map<String, ModelTestStatus>>(emptyMap())
    val modelTestStatuses: StateFlow<Map<String, ModelTestStatus>> = modelTestStatusesFlow.asStateFlow()

    private val providerTestingIdsFlow = MutableStateFlow<Set<String>>(emptySet())
    val providerTestingIds: StateFlow<Set<String>> = providerTestingIdsFlow.asStateFlow()

    private fun showNotice(message: String, kind: NoticeKind) = UiEventBus.showNotice(message, kind)

    private val s get() = com.yuzhiqiang.antigravity.i18n.I18nManager.strings

    fun updateOfficialModels(models: List<OfficialCatalogModel>) {
        officialModelsFlow.value = models
    }

    fun fetchOfficialModels(): Job {
        return scope.launch(Dispatchers.IO) {
            isFetchingOfficialModelsFlow.value = true
            officialModelsErrorFlow.value = null
            try {
                val currentAccount = accountStore.currentActiveAccount()
                    ?: accountStore.currentAccounts().firstOrNull()

                val excludedCustomIds = configStore.currentConfig.providerModelBindings
                    .map(ProviderModelBinding::bindingId)
                    .toSet()
                val result = OfficialCatalogProbe.fetchOfficialModels(
                    account = currentAccount,
                    tokenRefreshCallback = { refreshToken ->
                        googleAuthService.refreshAccessToken(refreshToken).map { it.accessToken }
                    },
                    excludedModelIds = excludedCustomIds
                )
                result.fold(
                    onSuccess = { models -> officialModelsFlow.value = models },
                    onFailure = { error ->
                        officialModelsErrorFlow.value = error.message ?: s.modelsOfficialSyncFailed(s.commonUnknown)
                    }
                )
            } catch (error: kotlinx.coroutines.CancellationException) {
                throw error
            } catch (error: Exception) {
                officialModelsErrorFlow.value = error.message ?: s.modelsOfficialSyncFailed(s.commonUnknown)
            } finally {
                isFetchingOfficialModelsFlow.value = false
            }
        }
    }

    private fun updateConfig(transform: (AppConfig) -> AppConfig): Job = scope.launch {
        configWriteMutex.withLock {
            withContext(Dispatchers.IO) {
                try {
                    configStore.updateConfig(transform)
                } catch (error: CancellationException) {
                    throw error
                } catch (error: Exception) {
                    showNotice(error.message ?: s.commonError, NoticeKind.ERROR)
                }
            }
        }
    }

    fun toggleOfficialModel(catalogModelId: String): Job = updateConfig { current ->
        val disabledIds = current.disabledOfficialCatalogModelIds.toMutableList()
        if (catalogModelId in disabledIds) disabledIds.remove(catalogModelId) else disabledIds.add(catalogModelId)
        current.copy(disabledOfficialCatalogModelIds = disabledIds)
    }

    fun toggleOfficialModelGroup(catalogModelIds: Set<String>, enable: Boolean): Job = updateConfig { current ->
        val disabledIds = current.disabledOfficialCatalogModelIds.toMutableSet()
        if (enable) disabledIds.removeAll(catalogModelIds) else disabledIds.addAll(catalogModelIds)
        current.copy(disabledOfficialCatalogModelIds = disabledIds.toList())
    }

    fun toggleCustomModel(bindingId: String): Job = updateConfig { current ->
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

    suspend fun saveProvider(provider: Provider, bindings: List<ProviderModelBinding>): Boolean = configWriteMutex.withLock {
        withContext(Dispatchers.IO) {
            try {
                configStore.updateConfig { current ->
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
                showNotice(s.modelsProviderSaved(provider.name), NoticeKind.SUCCESS)
                true
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                showNotice(s.modelsProviderSaveFailed(e.message ?: s.commonUnknown), NoticeKind.ERROR)
                false
            }
        }
    }

    fun deleteProvider(providerId: String): Job = scope.launch {
        configWriteMutex.withLock {
            withContext(Dispatchers.IO) {
                try {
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
                    providerName?.let { showNotice(s.modelsProviderDeleted(it), NoticeKind.SUCCESS) }
                } catch (e: CancellationException) {
                    throw e
                } catch (e: Exception) {
                    showNotice(s.modelsProviderDeleteFailed(e.message ?: s.commonUnknown), NoticeKind.ERROR)
                }
            }
        }
    }

    fun deleteSingleModel(bindingId: String): Job = scope.launch {
        configWriteMutex.withLock {
            withContext(Dispatchers.IO) {
                try {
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
                    modelName?.let { showNotice(s.modelsModelDeleted(it), NoticeKind.SUCCESS) }
                } catch (e: CancellationException) {
                    throw e
                } catch (e: Exception) {
                    showNotice(s.modelsModelDeleteFailed(e.message ?: s.commonUnknown), NoticeKind.ERROR)
                }
            }
        }
    }

    suspend fun updateSingleModel(updatedBinding: ProviderModelBinding): Boolean = configWriteMutex.withLock {
        withContext(Dispatchers.IO) {
            try {
                configStore.updateConfig { current ->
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
                showNotice(s.modelsModelUpdated(updatedBinding.effectiveName), NoticeKind.SUCCESS)
                true
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                showNotice(s.modelsModelUpdateFailed(e.message ?: s.commonUnknown), NoticeKind.ERROR)
                false
            }
        }
    }

    suspend fun saveCompressionPolicy(
        targetType: CompressionPolicyTargetType,
        targetId: String,
        policy: ModelCompressionPolicy?
    ): Boolean = configWriteMutex.withLock {
        withContext(Dispatchers.IO) {
            try {
                configStore.updateConfig { current ->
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
                true
            } catch (error: CancellationException) {
                throw error
            } catch (error: Exception) {
                showNotice(error.message ?: s.commonError, NoticeKind.ERROR)
                false
            }
        }
    }

    fun testSingleModel(binding: ProviderModelBinding, provider: Provider) {
        scope.launch(Dispatchers.IO) {
            modelTestStatusesFlow.update { current ->
                current + (binding.bindingId to ModelTestStatus(ModelTestStatusKind.PENDING))
            }

            val result = ConnectionTester.testProvider(provider, binding)
            val finalStatus = if (result.success) {
                showNotice(
                    s.modelsModelTestSuccess(binding.effectiveName, result.latencyMs),
                    NoticeKind.SUCCESS
                )
                ModelTestStatus(
                    status = ModelTestStatusKind.SUCCESS,
                    latencyMs = result.latencyMs
                )
            } else {
                showNotice(
                    s.modelsModelTestFailed(
                        binding.effectiveName,
                        result.error ?: result.statusCode.toString()
                    ),
                    NoticeKind.ERROR
                )
                ModelTestStatus(
                    status = ModelTestStatusKind.ERROR,
                    error = result.error ?: "HTTP ${result.statusCode}"
                )
            }
            modelTestStatusesFlow.update { current ->
                current + (binding.bindingId to finalStatus)
            }
        }
    }

    fun testProviderModels(providerId: String) {
        val current = configFlow.value
        val provider = current.providers.find { it.id == providerId } ?: return
        val models = current.providerModelBindings.filter { it.providerConfigId == providerId }
        if (models.isEmpty()) return

        scope.launch(Dispatchers.IO) {
            providerTestingIdsFlow.update { it + providerId }
            modelTestStatusesFlow.update { current ->
                current + models.associate { it.bindingId to ModelTestStatus(ModelTestStatusKind.PENDING) }
            }

            var successCount = 0
            val countMutex = Mutex()
            val semaphore = kotlinx.coroutines.sync.Semaphore(3)
            val jobs = models.map { model ->
                launch {
                    semaphore.acquire()
                    try {
                        val result = ConnectionTester.testProvider(provider, model)
                        val status = if (result.success) {
                            countMutex.withLock { successCount++ }
                            ModelTestStatus(
                                status = ModelTestStatusKind.SUCCESS,
                                latencyMs = result.latencyMs
                            )
                        } else {
                            ModelTestStatus(
                                status = ModelTestStatusKind.ERROR,
                                error = result.error ?: "HTTP ${result.statusCode}"
                            )
                        }
                        modelTestStatusesFlow.update { it + (model.bindingId to status) }
                    } finally {
                        semaphore.release()
                    }
                }
            }
            jobs.forEach { it.join() }
            providerTestingIdsFlow.update { it - providerId }

            val total = models.size
            if (successCount == total) {
                showNotice(s.modelsBatchTestSuccess(successCount, total), NoticeKind.SUCCESS)
            } else {
                showNotice(
                    s.modelsBatchTestPartial(successCount, total, total - successCount),
                    NoticeKind.ERROR
                )
            }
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
}
