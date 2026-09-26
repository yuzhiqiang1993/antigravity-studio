package com.yuzhiqiang.antigravity.contracts.app.models

import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import kotlinx.coroutines.flow.StateFlow

interface ModelService {
    val config: StateFlow<AppConfig>
    val accounts: StateFlow<List<AccountInfo>>
    val catalogUpdates: StateFlow<List<OfficialCatalogModel>>
    suspend fun fetchOfficialModels(): Result<List<OfficialCatalogModel>>
    suspend fun fetchProviderCatalog(provider: Provider): ProviderCatalogResult
    suspend fun testModel(provider: Provider, modelId: String, imageOnly: Boolean): ModelConnectionResult
    suspend fun toggleOfficialModel(modelId: String)
    suspend fun toggleOfficialModelGroup(modelIds: Set<String>, enable: Boolean)
    suspend fun toggleCustomModel(bindingId: String)
    suspend fun saveProvider(provider: Provider, bindings: List<ProviderModelBinding>)
    suspend fun deleteProvider(providerId: String): String?
    suspend fun deleteSingleModel(bindingId: String): String?
    suspend fun updateSingleModel(binding: ProviderModelBinding)
    suspend fun saveCompressionPolicy(targetType: CompressionPolicyTargetType, targetId: String, policy: ModelCompressionPolicy?)
    fun getFormattedRawJson(): String = ""
    fun getFormattedModifiedJson(config: AppConfig, proxyPort: Int): String = ""
}
