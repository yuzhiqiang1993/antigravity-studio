package com.yuzhiqiang.antigravity.ui.dialogs

import com.yuzhiqiang.antigravity.ui.animation.StudioDialogHost
import androidx.compose.animation.*
import androidx.compose.animation.core.tween
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.ui.animation.StudioDialog as Dialog
import androidx.compose.ui.window.DialogProperties
import com.yuzhiqiang.antigravity.domain.model.*
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.contracts.app.models.ModelService
import com.yuzhiqiang.antigravity.ui.components.StudioDialogSurface
import com.yuzhiqiang.antigravity.ui.dialogs.provider.*
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlin.uuid.ExperimentalUuidApi
import kotlin.uuid.Uuid

@OptIn(ExperimentalUuidApi::class)
@Composable
fun ProviderEditorDialog(
    modelService: ModelService,
    initialProvider: Provider? = null,
    initialModels: List<ProviderModelBinding> = emptyList(),
    editingSingleModel: ProviderModelBinding? = null,
    onDismiss: () -> Unit,
    onSave: suspend (Provider, List<ProviderModelBinding>) -> String?,
    isDebugMode: Boolean = false,
    onViewModelCatalog: (String) -> Unit = {}
) {
    val s = strings()
    val scope = rememberCoroutineScope()
    var isSaving by remember { mutableStateOf(false) }
    var saveError by remember { mutableStateOf<String?>(null) }

    val isSingleModelMode = editingSingleModel != null
    var currentStep by remember {
        mutableStateOf(
            when {
                isSingleModelMode -> ProviderEditStep.SELECT_MODELS
                initialProvider != null -> ProviderEditStep.CONFIG_CONNECTION
                else -> ProviderEditStep.SELECT_PRESET
            }
        )
    }

    val providerId by remember { mutableStateOf(initialProvider?.id ?: "p_${Uuid.random().toString().take(8)}") }
    var selectedPresetId by remember { mutableStateOf(initialProvider?.let { detectPresetId(it.baseUrl) }) }
    var name by remember { mutableStateOf(initialProvider?.name.orEmpty()) }
    var protocol by remember { mutableStateOf(initialProvider?.protocol ?: ProviderProtocol.OPENAI_CHAT_COMPLETIONS) }
    var baseUrl by remember { mutableStateOf(initialProvider?.baseUrl.orEmpty()) }
    var apiKey by remember { mutableStateOf(initialProvider?.apiKey.orEmpty()) }
    var modelsEndpoint by remember { mutableStateOf(initialProvider?.modelsEndpoint.orEmpty()) }
    var generateEndpoint by remember { mutableStateOf(initialProvider?.generateEndpoint.orEmpty()) }
    var connectTimeoutSeconds by remember {
        mutableStateOf(
            ((initialProvider?.connectTimeoutMs ?: 30_000L) / 1000L).toString()
        )
    }
    var streamIdleTimeoutSeconds by remember {
        mutableStateOf(
            ((initialProvider?.streamIdleTimeoutMs ?: 600_000L) / 1000L).toString()
        )
    }
    var requestTimeoutSeconds by remember {
        mutableStateOf(
            ((initialProvider?.requestTimeoutMs ?: 600_000L) / 1000L).toString()
        )
    }
    var maxRetriesText by remember {
        mutableStateOf(
            (initialProvider?.maxRetries ?: 2).toString()
        )
    }

    var isFetching by remember { mutableStateOf(false) }
    var isDebugFetching by remember { mutableStateOf(false) }
    var fetchError by remember { mutableStateOf<String?>(null) }
    var isDirty by remember { mutableStateOf(false) }
    var showDiscardConfirm by remember { mutableStateOf(false) }

    fun markDirty() {
        if (!isDirty) isDirty = true
        if (saveError != null) saveError = null
    }

    fun updateSuggestedEndpoints() {
        val (sugModels, sugGen) = suggestedEndpoints(baseUrl, protocol)
        if (modelsEndpoint.isBlank() || modelsEndpoint.contains("/models")) {
            modelsEndpoint = sugModels
        }
        if (generateEndpoint.isBlank() ||
            generateEndpoint.contains("/chat/completions") ||
            generateEndpoint.contains("/messages") ||
            generateEndpoint.contains("/responses") ||
            generateEndpoint.contains(":generateContent")
        ) {
            generateEndpoint = sugGen
        }
    }

    var fetchedModelConfigs by remember {
        mutableStateOf(
            editingSingleModel?.let { model ->
                listOf(ProviderModelConfigMapper.toCatalogModelConfig(model))
            } ?: if (initialModels.isNotEmpty()) {
                initialModels.map { ProviderModelConfigMapper.toCatalogModelConfig(it) }
            } else {
                emptyList()
            }
        )
    }

    var selectedModelIds by remember {
        mutableStateOf(
            if (editingSingleModel != null) {
                setOf(editingSingleModel.providerModelId)
            } else {
                initialModels.map { it.providerModelId }.toSet()
            }
        )
    }

    var reasoningModelId by remember { mutableStateOf<String?>(null) }

    fun ensureNormalizedBaseUrl() {
        val normalized = normalizeBaseUrl(baseUrl)
        if (normalized != baseUrl) {
            baseUrl = normalized
            updateSuggestedEndpoints()
        }
    }

    fun currentProvider(): Provider {
        ensureNormalizedBaseUrl()
        val (sugModels, sugGen) = suggestedEndpoints(baseUrl, protocol)
        val connectTimeoutMs = (connectTimeoutSeconds.toLongOrNull() ?: 30L).coerceAtLeast(1L) * 1000L
        val streamIdleTimeoutMs = (streamIdleTimeoutSeconds.toLongOrNull() ?: 600L).coerceAtLeast(5L) * 1000L
        val requestTimeoutMs = (requestTimeoutSeconds.toLongOrNull() ?: 600L).coerceAtLeast(1L) * 1000L
        val maxRetries = (maxRetriesText.toIntOrNull() ?: 2).coerceIn(0, 10)
        return Provider(
            id = providerId,
            name = name.trim(),
            protocol = protocol,
            baseUrl = baseUrl.trim(),
            apiKey = apiKey.trim().takeIf { it.isNotEmpty() },
            headers = initialProvider?.headers,
            headerOverrides = initialProvider?.headerOverrides,
            modelsEndpoint = modelsEndpoint.trim().ifBlank { sugModels },
            generateEndpoint = generateEndpoint.trim().ifBlank { sugGen },
            connectTimeoutMs = connectTimeoutMs,
            requestTimeoutMs = requestTimeoutMs,
            streamIdleTimeoutMs = streamIdleTimeoutMs,
            maxRetries = maxRetries,
            retryDelayMs = initialProvider?.retryDelayMs ?: 500L,
            enabled = initialProvider?.enabled ?: true
        )
    }

    fun skipFetchAndConfigureManually() {
        ensureNormalizedBaseUrl()
        fetchedModelConfigs = ProviderModelConfigMapper.createManualCatalogConfigs(initialModels)
        selectedModelIds = initialModels.map { it.providerModelId }.toSet()
        fetchError = null
        currentStep = ProviderEditStep.SELECT_MODELS
        markDirty()
    }

    fun fetchModelsFromRemote() {
        ensureNormalizedBaseUrl()
        scope.launch {
            isFetching = true
            fetchError = null
            try {
                val tempProvider = currentProvider()
                val catalogResult = withContext(Dispatchers.IO) {
                    modelService.fetchProviderCatalog(tempProvider)
                }
                val discoveredList = catalogResult.models
                val catalogErrorMessage = catalogResult.errorMessage
                if (catalogErrorMessage != null) {
                    fetchError = s.providerFetchFailedWithError(catalogErrorMessage)
                } else if (discoveredList.isNotEmpty()) {
                    val mergedConfigs = withContext(Dispatchers.Default) {
                        ProviderModelConfigMapper.mergeDiscoveredCatalogConfigs(
                            discoveredList = discoveredList,
                            initialModels = initialModels
                        )
                    }
                    fetchedModelConfigs = mergedConfigs
                    selectedModelIds = initialModels.map { it.providerModelId }.toSet()
                    currentStep = ProviderEditStep.SELECT_MODELS
                } else {
                    fetchError = s.providerFetchFailedCheckUrlKey
                }
            } catch (error: CancellationException) {
                throw error
            } catch (error: Exception) {
                fetchError = s.providerFetchFailedWithError(error.message ?: s.commonUnknown)
            } finally {
                isFetching = false
            }
        }
    }

    fun requestModelCatalogDebug() {
        ensureNormalizedBaseUrl()
        scope.launch {
            isDebugFetching = true
            try {
                val tempProvider = currentProvider()
                val result = withContext(Dispatchers.IO) {
                    modelService.fetchProviderCatalog(tempProvider)
                }
                val rawBody = result.rawBody?.takeIf { it.isNotBlank() }
                onViewModelCatalog(
                    rawBody ?: s.providerModelsResponseUnavailable(result.errorMessage ?: s.commonUnknown)
                )
            } catch (error: CancellationException) {
                throw error
            } catch (error: Exception) {
                onViewModelCatalog(
                    s.providerModelsResponseUnavailable(error.message ?: s.commonUnknown)
                )
            } finally {
                isDebugFetching = false
            }
        }
    }

    fun requestDismiss() {
        if (isSaving) return
        if (isDirty) {
            showDiscardConfirm = true
        } else {
            onDismiss()
        }
    }

    fun handleSave() {
        if (isSaving) return
        ensureNormalizedBaseUrl()
        val hasIncomplete = fetchedModelConfigs.any {
            it.id in selectedModelIds && (it.inputTokenLimit == null || it.inputTokenLimit <= 0L || it.outputTokenLimit == null || it.outputTokenLimit <= 0L)
        }
        if (hasIncomplete) return

        val finalProvider = currentProvider()
        val finalModels = ProviderModelConfigMapper.buildFinalProviderModelBindings(
            fetchedModelConfigs = fetchedModelConfigs,
            selectedModelIds = selectedModelIds,
            initialModels = initialModels,
            providerId = providerId,
            protocol = protocol
        )
        isSaving = true
        saveError = null
        scope.launch {
            try {
                val error = onSave(finalProvider, finalModels)
                if (error == null) {
                    onDismiss()
                } else {
                    saveError = error
                }
            } catch (error: CancellationException) {
                throw error
            } catch (error: Exception) {
                saveError = error.message ?: s.commonUnknown
            } finally {
                isSaving = false
            }
        }
    }

    Dialog(
        onDismissRequest = { requestDismiss() },
        properties = DialogProperties(usePlatformDefaultWidth = false)
    ) {
        StudioDialogSurface(
            modifier = Modifier
                .width(AppTokens.Size.dialogWidth)
                .height(if (isSingleModelMode) AppTokens.Size.singleModelDialogHeight else AppTokens.Size.dialogHeight),
            shape = RoundedCornerShape(20.dp)
        ) {
            Column(modifier = Modifier.fillMaxSize()) {
                ProviderEditorHeader(
                    isSingleModelMode = isSingleModelMode,
                    editingSingleModel = editingSingleModel,
                    initialProvider = initialProvider,
                    currentStep = currentStep,
                    isFetching = isFetching,
                    onStepSelect = { currentStep = it },
                    onClose = { requestDismiss() }
                )

                Box(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth()
                        .clipToBounds()
                ) {
                    AnimatedContent(
                        targetState = currentStep,
                        transitionSpec = {
                            if (targetState.ordinal > initialState.ordinal) {
                                (slideInHorizontally { width -> width / 3 } + fadeIn(tween(AppTokens.Motion.navigationEnter)))
                                    .togetherWith(slideOutHorizontally { width -> -width / 3 } + fadeOut(tween(AppTokens.Motion.stepTransitionExit)))
                            } else {
                                (slideInHorizontally { width -> -width / 3 } + fadeIn(tween(AppTokens.Motion.navigationEnter)))
                                    .togetherWith(slideOutHorizontally { width -> width / 3 } + fadeOut(tween(AppTokens.Motion.stepTransitionExit)))
                            }
                        },
                        label = "ProviderEditorStepAnimation"
                    ) { step ->
                        when (step) {
                            ProviderEditStep.SELECT_PRESET -> {
                                ProviderPresetStep(
                                    selectedPresetId = selectedPresetId,
                                    onSelectPreset = { preset ->
                                        selectedPresetId = preset.id
                                        val isZh = s === com.yuzhiqiang.antigravity.i18n.StringsZh
                                        name = preset.displayName(isZh)
                                        protocol = preset.protocol
                                        baseUrl = preset.defaultBaseUrl
                                        updateSuggestedEndpoints()
                                        markDirty()
                                        currentStep = ProviderEditStep.CONFIG_CONNECTION
                                    },
                                    onSelectCustom = {
                                        name = ""
                                        protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS
                                        baseUrl = ""
                                        updateSuggestedEndpoints()
                                        selectedPresetId = null
                                        isDirty = false
                                        currentStep = ProviderEditStep.CONFIG_CONNECTION
                                    }
                                )
                            }

                            ProviderEditStep.CONFIG_CONNECTION -> {
                                ProviderConnectionStep(
                                    name = name,
                                    onNameChange = {
                                        name = it
                                        markDirty()
                                    },
                                    protocol = protocol,
                                    onProtocolChange = {
                                        protocol = it
                                        updateSuggestedEndpoints()
                                        selectedPresetId = detectPresetId(baseUrl)
                                        markDirty()
                                    },
                                    baseUrl = baseUrl,
                                    onBaseUrlChange = {
                                        baseUrl = it
                                        updateSuggestedEndpoints()
                                        selectedPresetId = detectPresetId(it)
                                        markDirty()
                                    },
                                    apiKey = apiKey,
                                    onApiKeyChange = {
                                        apiKey = it
                                        markDirty()
                                    },
                                    modelsEndpoint = modelsEndpoint,
                                    onModelsEndpointChange = {
                                        modelsEndpoint = it
                                        markDirty()
                                    },
                                    generateEndpoint = generateEndpoint,
                                    onGenerateEndpointChange = {
                                        generateEndpoint = it
                                        markDirty()
                                    },
                                    connectTimeoutSeconds = connectTimeoutSeconds,
                                    onConnectTimeoutSecondsChange = {
                                        connectTimeoutSeconds = it
                                        markDirty()
                                    },
                                    streamIdleTimeoutSeconds = streamIdleTimeoutSeconds,
                                    onStreamIdleTimeoutSecondsChange = {
                                        streamIdleTimeoutSeconds = it
                                        markDirty()
                                    },
                                    requestTimeoutSeconds = requestTimeoutSeconds,
                                    onRequestTimeoutSecondsChange = {
                                        requestTimeoutSeconds = it
                                        markDirty()
                                    },
                                    maxRetriesText = maxRetriesText,
                                    onMaxRetriesTextChange = {
                                        maxRetriesText = it
                                        markDirty()
                                    },
                                    fetchError = fetchError,
                                    isFetching = isFetching || isDebugFetching,
                                    onSkipFetch = ::skipFetchAndConfigureManually
                                )
                            }

                            ProviderEditStep.SELECT_MODELS -> {
                                ProviderModelSelectionStep(
                                    testModel = modelService::testModel,
                                    fetchedModelConfigs = fetchedModelConfigs,
                                    selectedModelIds = selectedModelIds,
                                    onSelectedModelIdsChange = {
                                        selectedModelIds = it
                                        markDirty()
                                    },
                                    isSingleModelMode = isSingleModelMode,
                                    onConfigureReasoning = { reasoningModelId = it },
                                    onUpdateModelConfig = { updated ->
                                        fetchedModelConfigs = fetchedModelConfigs.map {
                                            if (it.id == updated.id) updated else it
                                        }
                                        markDirty()
                                    },
                                    onBatchUpdateModelConfigs = { updatedConfigs ->
                                        fetchedModelConfigs = updatedConfigs
                                        markDirty()
                                    },
                                    onAddNewModel = { newModel ->
                                        fetchedModelConfigs =
                                            listOf(newModel) + fetchedModelConfigs.filter { it.id != newModel.id }
                                        selectedModelIds = selectedModelIds + newModel.id
                                        markDirty()
                                    },
                                    currentProvider = ::currentProvider,
                                    coroutineScope = scope
                                )
                            }
                        }
                    }
                }

                val incompleteSelectedCount = remember(fetchedModelConfigs, selectedModelIds) {
                    fetchedModelConfigs.count {
                        it.id in selectedModelIds && (it.inputTokenLimit == null || it.inputTokenLimit <= 0L || it.outputTokenLimit == null || it.outputTokenLimit <= 0L)
                    }
                }

                ProviderEditorFooter(
                    isSaving = isSaving,
                    currentStep = currentStep,
                    isSingleModelMode = isSingleModelMode,
                    initialProvider = initialProvider,
                    isFetching = isFetching,
                    isDebugFetching = isDebugFetching,
                    isDebugMode = isDebugMode,
                    name = name,
                    baseUrl = baseUrl,
                    selectedModelCount = selectedModelIds.size,
                    incompleteSelectedCount = incompleteSelectedCount,
                    saveError = saveError,
                    onDismissSaveError = { saveError = null },
                    onPrevStep = {
                        saveError = null
                        currentStep = when (currentStep) {
                            ProviderEditStep.SELECT_MODELS -> ProviderEditStep.CONFIG_CONNECTION
                            ProviderEditStep.CONFIG_CONNECTION -> ProviderEditStep.SELECT_PRESET
                            else -> currentStep
                        }
                    },
                    onDebugCatalog = ::requestModelCatalogDebug,
                    onSkipFetch = ::skipFetchAndConfigureManually,
                    onFetchModels = ::fetchModelsFromRemote,
                    onCancel = { requestDismiss() },
                    onSave = ::handleSave
                )
            }
        }
    }

    StudioDialogHost(visible = showDiscardConfirm) {
        ConfirmDialog(
            title = s.providerDiscardConfirmTitle,
            message = s.providerDiscardConfirmMessage,
            isDestructive = true,
            onConfirm = {
                showDiscardConfirm = false
                onDismiss()
            },
            onDismiss = { showDiscardConfirm = false }
        )
    }

    StudioDialogHost(value = reasoningModelId) { modelId ->
        val modelConfig = fetchedModelConfigs.firstOrNull { config -> config.id == modelId }
        if (modelConfig != null) {
            ReasoningConfigDialog(
                modelName = modelConfig.name,
                protocol = protocol,
                outputTokenLimit = modelConfig.outputTokenLimit,
                initialDraft = modelConfig.reasoningDraft,
                onDismiss = { reasoningModelId = null },
                onConfirm = { draft ->
                    fetchedModelConfigs = fetchedModelConfigs.map { config ->
                        if (config.id == modelId) {
                            config.copy(
                                isReasoning = draft.enabled,
                                reasoningDraft = draft
                            )
                        } else {
                            config
                        }
                    }
                    reasoningModelId = null
                    markDirty()
                }
            )
        }
    }
}
