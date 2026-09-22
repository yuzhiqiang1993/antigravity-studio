package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import com.yuzhiqiang.antigravity.domain.model.*
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.StateFlow

/**
 * 模型管理 ViewModel —— 从 AppViewModel 拆分。
 *
 * 负责官方模型目录获取、自定义服务商 CRUD、模型启停和连通性测试。
 */
class ModelViewModel(runtime: AppRuntime) : ViewModel() {
    val configStore = runtime.configStore
    val accountStore = runtime.accountStore
    val googleAuthService = runtime.googleAuthService
    val config = runtime.config
    private val providerModelDelegate = runtime.providerModelDelegate

    val officialModels: StateFlow<List<OfficialCatalogModel>> get() = providerModelDelegate.officialModels
    val isFetchingOfficialModels: StateFlow<Boolean> get() = providerModelDelegate.isFetchingOfficialModels
    val officialModelsError: StateFlow<String?> get() = providerModelDelegate.officialModelsError
    val modelTestStatuses: StateFlow<Map<String, ModelTestStatus>> get() = providerModelDelegate.modelTestStatuses
    val providerTestingIds: StateFlow<Set<String>> get() = providerModelDelegate.providerTestingIds

    fun fetchOfficialModels(): Job = providerModelDelegate.fetchOfficialModels()

    fun updateOfficialModels(models: List<OfficialCatalogModel>) = providerModelDelegate.updateOfficialModels(models)

    fun toggleOfficialModel(modelId: String) = providerModelDelegate.toggleOfficialModel(modelId)

    fun toggleOfficialModelGroup(modelIds: Set<String>, enable: Boolean) =
        providerModelDelegate.toggleOfficialModelGroup(modelIds, enable)

    fun toggleCustomModel(modelId: String) = providerModelDelegate.toggleCustomModel(modelId)

    suspend fun saveProvider(provider: Provider, bindings: List<ProviderModelBinding>): Boolean =
        providerModelDelegate.saveProvider(provider, bindings)

    fun deleteProvider(providerId: String) = providerModelDelegate.deleteProvider(providerId)

    fun deleteSingleModel(modelId: String) = providerModelDelegate.deleteSingleModel(modelId)

    suspend fun updateSingleModel(updatedBinding: ProviderModelBinding): Boolean =
        providerModelDelegate.updateSingleModel(updatedBinding)

    suspend fun saveCompressionPolicy(
        targetType: CompressionPolicyTargetType,
        targetId: String,
        policy: ModelCompressionPolicy?
    ) = providerModelDelegate.saveCompressionPolicy(targetType, targetId, policy)

    fun testSingleModel(binding: ProviderModelBinding, provider: Provider) =
        providerModelDelegate.testSingleModel(binding, provider)

    fun testProviderModels(providerId: String) = providerModelDelegate.testProviderModels(providerId)
}
