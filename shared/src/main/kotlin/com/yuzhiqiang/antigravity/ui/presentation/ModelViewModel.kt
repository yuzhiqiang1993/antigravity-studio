package com.yuzhiqiang.antigravity.ui.presentation

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.services.auth.GoogleAuthService
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.StateFlow

/**
 * 模型管理 ViewModel —— 从 AppViewModel 拆分。
 *
 * 负责官方模型目录获取、自定义服务商 CRUD、模型启停和连通性测试。
 */
class ModelViewModel(
    val configStore: ConfigStore,
    val accountStore: AccountStore,
    val googleAuthService: GoogleAuthService
) : ViewModel() {

    val config: StateFlow<AppConfig> = configStore.configState

    private val providerModelDelegate = ProviderModelDelegate(
        scope = viewModelScope,
        configStore = configStore,
        accountStore = accountStore,
        googleAuthService = googleAuthService,
        configFlow = config
    )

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

    fun saveProvider(provider: Provider, bindings: List<ProviderModelBinding>): Boolean =
        providerModelDelegate.saveProvider(provider, bindings)

    fun deleteProvider(providerId: String) = providerModelDelegate.deleteProvider(providerId)

    fun deleteSingleModel(modelId: String) = providerModelDelegate.deleteSingleModel(modelId)

    fun updateSingleModel(updatedBinding: ProviderModelBinding): Boolean =
        providerModelDelegate.updateSingleModel(updatedBinding)

    fun saveCompressionPolicy(
        targetType: CompressionPolicyTargetType,
        targetId: String,
        policy: ModelCompressionPolicy?
    ) = providerModelDelegate.saveCompressionPolicy(targetType, targetId, policy)

    fun testSingleModel(binding: ProviderModelBinding, provider: Provider) =
        providerModelDelegate.testSingleModel(binding, provider)

    fun testProviderModels(providerId: String) = providerModelDelegate.testProviderModels(providerId)
}
