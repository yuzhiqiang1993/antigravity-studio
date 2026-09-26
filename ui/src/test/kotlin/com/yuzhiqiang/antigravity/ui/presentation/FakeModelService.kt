package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.contracts.app.models.ModelService
import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import kotlinx.coroutines.flow.MutableStateFlow

internal class FakeModelService : ModelService {
    override val config = MutableStateFlow(AppConfig())
    override val accounts = MutableStateFlow<List<AccountInfo>>(emptyList())
    override val catalogUpdates = MutableStateFlow<List<OfficialCatalogModel>>(emptyList())
    var fetch: suspend () -> Result<List<OfficialCatalogModel>> = { Result.success(emptyList()) }
    var save: suspend () -> Unit = {}
    var probe: suspend (Provider, String, Boolean) -> ModelConnectionResult = { _, _, _ -> ModelConnectionResult(true) }
    var savedProvider: Provider? = null
    var savedBindings: List<ProviderModelBinding> = emptyList()
    override suspend fun fetchOfficialModels() = fetch()
    override suspend fun fetchProviderCatalog(provider: Provider) = ProviderCatalogResult()
    override suspend fun testModel(provider: Provider, modelId: String, imageOnly: Boolean) = probe(provider, modelId, imageOnly)
    override suspend fun toggleOfficialModel(modelId: String) {}
    override suspend fun toggleOfficialModelGroup(modelIds: Set<String>, enable: Boolean) {}
    override suspend fun toggleCustomModel(bindingId: String) {}
    override suspend fun saveProvider(provider: Provider, bindings: List<ProviderModelBinding>) {
        save()
        savedProvider = provider
        savedBindings = bindings
    }
    override suspend fun deleteProvider(providerId: String): String? = providerId
    override suspend fun deleteSingleModel(bindingId: String): String? = bindingId
    override suspend fun updateSingleModel(binding: ProviderModelBinding) { save() }
    override suspend fun saveCompressionPolicy(targetType: CompressionPolicyTargetType, targetId: String, policy: ModelCompressionPolicy?) { save() }
}
