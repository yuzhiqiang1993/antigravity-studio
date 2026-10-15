package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.contracts.app.models.ModelService
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.updateAndGet
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.sync.withPermit


enum class ModelTestStatusKind {
    PENDING, SUCCESS, ERROR
}

data class ModelTestStatus(
    val status: ModelTestStatusKind,
    val latencyMs: Long? = null,
    val error: String? = null,
    internal val requestId: Long = 0
)

/**
 * 负责官方目录、Provider 配置、自定义模型及模型连通性测试。
 *
 * 模型状态仅由此处修改，界面与顶层 ViewModel 使用只读状态。
 */
class ProviderModelDelegate(
    private val scope: CoroutineScope,
    val service: ModelService
) {
    private val fetchMutex = Mutex()
    private val probeSequenceLock = Any()
    private var probeSequenceCounter = 0L
    val config get() = service.config
    val accounts get() = service.accounts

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

    init {
        scope.launch {
            service.catalogUpdates.collect { models ->
                if (models.isNotEmpty()) updateOfficialModels(models)
            }
        }
        scope.launch {
            service.accounts.collect { accs ->
                if (accs.isEmpty()) {
                    officialModelsFlow.value = emptyList()
                }
            }
        }
    }

    fun updateOfficialModels(models: List<OfficialCatalogModel>) {
        officialModelsFlow.value = models
    }

    fun fetchOfficialModels(): Job {
        return scope.launch(Dispatchers.IO) {
            fetchMutex.withLock {
                isFetchingOfficialModelsFlow.value = true
                officialModelsErrorFlow.value = null
                try {
                    val result = service.fetchOfficialModels()
                    (result.exceptionOrNull() as? CancellationException)?.let { throw it }
                    result.fold(
                        onSuccess = { models -> officialModelsFlow.value = models },
                        onFailure = { error ->
                            officialModelsErrorFlow.value = error.message ?: s.modelsOfficialSyncFailed(s.commonUnknown)
                        }
                    )
                } catch (error: CancellationException) {
                    throw error
                } catch (error: Exception) {
                    officialModelsErrorFlow.value = error.message ?: s.modelsOfficialSyncFailed(s.commonUnknown)
                } finally {
                    isFetchingOfficialModelsFlow.value = false
                }
            }
        }
    }

    private suspend fun command(errorMessage: (Exception) -> String, action: suspend () -> Unit): Boolean {
        return try {
            action()
            true
        } catch (error: CancellationException) {
            throw error
        } catch (error: Exception) {
            showNotice(errorMessage(error), NoticeKind.ERROR)
            false
        }
    }

    fun toggleOfficialModel(modelId: String): Job = scope.launch {
        command({ it.message ?: s.commonError }) { service.toggleOfficialModel(modelId) }
    }

    fun toggleOfficialModelGroup(modelIds: Set<String>, enable: Boolean): Job = scope.launch {
        command({ it.message ?: s.commonError }) { service.toggleOfficialModelGroup(modelIds, enable) }
    }

    fun toggleCustomModel(bindingId: String): Job = scope.launch {
        command({ it.message ?: s.commonError }) { service.toggleCustomModel(bindingId) }
    }

    private fun humanizeSaveErrorMessage(
        rawMessage: String?,
        bindings: List<ProviderModelBinding> = emptyList()
    ): String {
        if (rawMessage.isNullOrBlank()) return s.commonUnknown
        var message = rawMessage

        // 识别形如 Binding <uuid> 并替换为用户看得懂的模型名称
        val bindingRegex = Regex("""Binding\s+([a-zA-Z0-9_\-]+)""")
        message = bindingRegex.replace(message) { matchResult ->
            val id = matchResult.groupValues[1]
            val matchedModel = bindings.firstOrNull { it.bindingId == id }
            if (matchedModel != null) {
                "模型「${matchedModel.effectiveName}」"
            } else {
                "模型"
            }
        }

        // 去除生硬残留的机器术语
        message = message
            .replace("必须支持 text 输入", "必须支持文本输入")
            .replace("text 输入", "文本输入")
            .replace("text 输出", "文本输出")
            .replace("image 输出", "图像输出")

        return message
    }

    suspend fun saveProviderDetailed(
        provider: Provider,
        bindings: List<ProviderModelBinding>
    ): String? {
        return try {
            service.saveProvider(provider, bindings)
            showNotice(s.modelsProviderSaved(provider.name), NoticeKind.SUCCESS)
            null
        } catch (error: CancellationException) {
            throw error
        } catch (error: Exception) {
            val humanizedError = humanizeSaveErrorMessage(error.message, bindings)
            val fullErrorText = s.modelsProviderSaveFailed(humanizedError)
            showNotice(fullErrorText, NoticeKind.ERROR)
            fullErrorText
        }
    }

    suspend fun saveProvider(provider: Provider, bindings: List<ProviderModelBinding>): Boolean =
        saveProviderDetailed(provider, bindings) == null

    fun deleteProvider(providerId: String): Job = scope.launch {
        command({ s.modelsProviderDeleteFailed(it.message ?: s.commonUnknown) }) {
            service.deleteProvider(providerId)?.let { showNotice(s.modelsProviderDeleted(it), NoticeKind.SUCCESS) }
        }
    }

    fun deleteSingleModel(bindingId: String): Job = scope.launch {
        command({ s.modelsModelDeleteFailed(it.message ?: s.commonUnknown) }) {
            service.deleteSingleModel(bindingId)?.let { showNotice(s.modelsModelDeleted(it), NoticeKind.SUCCESS) }
        }
    }

    suspend fun updateSingleModelDetailed(binding: ProviderModelBinding): String? {
        return try {
            service.updateSingleModel(binding)
            showNotice(s.modelsModelUpdated(binding.effectiveName), NoticeKind.SUCCESS)
            null
        } catch (error: CancellationException) {
            throw error
        } catch (error: Exception) {
            val humanizedError = humanizeSaveErrorMessage(error.message, listOf(binding))
            val fullErrorText = s.modelsModelUpdateFailed(humanizedError)
            showNotice(fullErrorText, NoticeKind.ERROR)
            fullErrorText
        }
    }

    suspend fun updateSingleModel(binding: ProviderModelBinding): Boolean =
        updateSingleModelDetailed(binding) == null

    suspend fun saveCompressionPolicy(
        targetType: CompressionPolicyTargetType,
        targetId: String,
        policy: ModelCompressionPolicy?
    ): Boolean = command({ it.message ?: s.commonError }) {
        service.saveCompressionPolicy(targetType, targetId, policy)
    }

    private suspend fun probe(provider: Provider, binding: ProviderModelBinding): ModelConnectionResult =
        try {
            service.testModel(
                provider, binding.providerModelId,
                imageOnly = ModelRole.IMAGE_GENERATION in binding.capabilities.roles && ModelRole.AGENT !in binding.capabilities.roles
            ).also { currentCoroutineContext().ensureActive() }
        } catch (error: CancellationException) {
            throw error
        } catch (error: Exception) {
            currentCoroutineContext().ensureActive()
            ModelConnectionResult(false, error = error.message ?: s.commonUnknown)
        }

    private fun ModelConnectionResult.toStatus() = if (success) {
        ModelTestStatus(ModelTestStatusKind.SUCCESS, latencyMs = latencyMs)
    } else {
        ModelTestStatus(ModelTestStatusKind.ERROR, error = error ?: "HTTP $statusCode")
    }

    // Distinct revisions prevent StateFlow equality from retaining an older pending object.
    private fun pendingStatus() = ModelTestStatus(
        ModelTestStatusKind.PENDING,
        requestId = synchronized(probeSequenceLock) { ++probeSequenceCounter }
    )

    // Each pending object belongs to one request, including overlapping single/batch tests.
    private fun publishResult(id: String, pending: ModelTestStatus, result: ModelConnectionResult): Boolean {
        val status = result.toStatus()
        val updated = modelTestStatusesFlow.updateAndGet { current ->
            if (current[id] === pending) current + (id to status) else current
        }
        return updated[id] === status
    }

    private fun clearPending(pending: Map<String, ModelTestStatus>) {
        modelTestStatusesFlow.update { current ->
            current.filterNot { (id, status) -> pending[id] === status }
        }
    }

    fun testSingleModel(binding: ProviderModelBinding, provider: Provider): Job = scope.launch(Dispatchers.IO) {
        val pending = pendingStatus()
        modelTestStatusesFlow.update { it + (binding.bindingId to pending) }
        try {
            val result = probe(provider, binding)
            if (publishResult(binding.bindingId, pending, result)) {
                if (result.success) {
                    showNotice(s.modelsModelTestSuccess(binding.effectiveName, result.latencyMs), NoticeKind.SUCCESS)
                } else {
                    showNotice(
                        s.modelsModelTestFailed(binding.effectiveName, result.error ?: result.statusCode.toString()),
                        NoticeKind.ERROR
                    )
                }
            }
        } finally {
            clearPending(mapOf(binding.bindingId to pending))
        }
    }

    private fun claimProviderTest(providerId: String): Boolean {
        while (true) {
            val current = providerTestingIdsFlow.value
            if (providerId in current) return false
            if (providerTestingIdsFlow.compareAndSet(current, current + providerId)) return true
        }
    }

    fun testProviderModels(providerId: String): Job? {
        val current = service.config.value
        val provider = current.providers.find { it.id == providerId } ?: return null
        val models = current.providerModelBindings.filter { it.providerConfigId == providerId }
        if (models.isEmpty()) return null

        return scope.launch(Dispatchers.IO) {
            if (!claimProviderTest(providerId)) return@launch
            val pending = models.associate { it.bindingId to pendingStatus() }
            try {
                modelTestStatusesFlow.update { it + pending }
                val semaphore = Semaphore(3)
                val results = models.map { model ->
                    async {
                        semaphore.withPermit {
                            val result = probe(provider, model)
                            publishResult(model.bindingId, pending.getValue(model.bindingId), result)
                            result
                        }
                    }
                }.awaitAll()
                val successCount = results.count { it.success }
                val total = models.size
                if (successCount == total) {
                    showNotice(s.modelsBatchTestSuccess(successCount, total), NoticeKind.SUCCESS)
                } else {
                    showNotice(s.modelsBatchTestPartial(successCount, total, total - successCount), NoticeKind.ERROR)
                }
            } finally {
                clearPending(pending)
                providerTestingIdsFlow.update { it - providerId }
            }
        }
    }
}
