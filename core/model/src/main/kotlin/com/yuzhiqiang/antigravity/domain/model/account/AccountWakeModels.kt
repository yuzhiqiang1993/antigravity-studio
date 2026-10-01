package com.yuzhiqiang.antigravity.domain.model.account

/**
 * 账号配额唤醒目标模型族
 */
enum class AccountWakeTarget(val id: String) {
    GEMINI("gemini"),
    CLAUDE("claude")
}

/**
 * 单个账号唤醒状态
 */
enum class AccountWakeStatus {
    PENDING,
    RUNNING,
    SUCCESS,
    PARTIAL_SUCCESS,
    RATE_LIMITED,
    FAILED
}

/**
 * 账号唤醒状态明细
 */
data class AccountWakeItemState(
    val accountId: String,
    val email: String,
    val status: AccountWakeStatus = AccountWakeStatus.PENDING,
    val geminiSuccess: Boolean? = null,
    val claudeSuccess: Boolean? = null,
    val geminiMessage: String? = null,
    val claudeMessage: String? = null,
    val isSelected: Boolean = true,
    val errorMessage: String? = null,
    val prompt: String? = null,
    val geminiModel: String? = null,
    val geminiResponse: String? = null,
    val claudeModel: String? = null,
    val claudeResponse: String? = null,
    val geminiAssignedStatus: ModelAvailabilityStatus? = null,
    val claudeAssignedStatus: ModelAvailabilityStatus? = null
)

/**
 * 账号唤醒批量进度
 */
data class AccountWakeProgress(
    val isRunning: Boolean = false,
    val totalCount: Int = 0,
    val finishedCount: Int = 0,
    val successCount: Int = 0,
    val failedCount: Int = 0,
    val states: Map<String, AccountWakeItemState> = emptyMap()
)

/**
 * 唤醒模型下拉选项
 */
data class WakeModelOption(
    val id: String,
    val displayName: String,
    val providerBadge: String? = null,
    val candidateIds: List<String> = emptyList()
)

/**
 * 账号唤醒官方模型目录解析与选项提取器。
 * 直接基于官方原生协议数据结构（OfficialCatalogModel），提取 Gemini 与 Claude 可选模型，
 * 并以官方排序（agentSortOrder 升序）优先将靠前的高效核心模型排在首位。
 */
object AccountWakeModelCatalog {

    val DEFAULT_GEMINI_OPTIONS = listOf(
        WakeModelOption("gemini-3.8-flash-high", "Gemini 3.8 Flash (High)", "Google", listOf("gemini-3.8-flash-high")),
        WakeModelOption("gemini-3.8-flash-tiered", "Gemini 3.8 Flash (Tiered)", "Google", listOf("gemini-3.8-flash-tiered")),
        WakeModelOption("gemini-3.7-flash-high", "Gemini 3.7 Flash (High)", "Google", listOf("gemini-3.7-flash-high")),
        WakeModelOption("gemini-2.5-flash", "Gemini 2.5 Flash", "Google", listOf("gemini-2.5-flash"))
    )

    val DEFAULT_CLAUDE_OPTIONS = listOf(
        WakeModelOption("claude-sonnet-4-6", "Claude Sonnet 4.6", "Anthropic", listOf("claude-sonnet-4-6")),
        WakeModelOption("claude-opus-4-6-thinking", "Claude Opus 4.6 (Thinking)", "Anthropic", listOf("claude-opus-4-6-thinking")),
        WakeModelOption("claude-3-7-sonnet", "Claude 3.7 Sonnet", "Anthropic", listOf("claude-3-7-sonnet"))
    )

    fun isClaudeModel(model: com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel): Boolean =
        ClaudeModelCatalog.isClaudeModel(model)

    fun isGeminiModel(model: com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel): Boolean {
        if (ClaudeModelCatalog.isClaudeModel(model)) return false
        val geminiKeywords = listOf("gemini")
        fun String?.matchesGemini(): Boolean = this != null && geminiKeywords.any { this.contains(it, ignoreCase = true) }

        return model.catalogModelId.matchesGemini() ||
                model.displayName.matchesGemini() ||
                model.canonicalModelId.matchesGemini() ||
                model.providerModelId.matchesGemini() ||
                model.baseModelId.matchesGemini() ||
                model.runtimeModelId.matchesGemini() ||
                model.tags?.title.matchesGemini() ||
                model.tags?.description.matchesGemini()
    }

    /**
     * 直接从获取到的原始官方模型列表中提取 Gemini 选项。
     * 按官方推荐顺序（agentSortOrder 升序，然后 catalogModelId）排序，排在靠前的模型即为默认推荐。
     */
    fun extractGeminiWakeOptions(
        models: List<com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel>,
        disabledModelIds: Set<String> = emptySet()
    ): List<WakeModelOption> {
        if (models.isEmpty()) return DEFAULT_GEMINI_OPTIONS
        val rawGemini = models.filter { isGeminiModel(it) }
        if (rawGemini.isEmpty()) return DEFAULT_GEMINI_OPTIONS

        val nonDeprecated = rawGemini.filterNot { it.isDeprecated }
        val candidates = if (nonDeprecated.isNotEmpty()) nonDeprecated else rawGemini

        val hasAgentRole = candidates.any { it.roles.contains("agent") }
        val conversational = if (hasAgentRole) {
            candidates.filter { it.roles.contains("agent") }
        } else {
            candidates.filterNot {
                it.roles.contains("tab") ||
                        it.roles.contains("image_generation") ||
                        it.roles.contains("audio_transcription")
            }
        }
        val usableCandidates = if (conversational.isNotEmpty()) conversational else candidates

        val enabled = usableCandidates.filterNot { it.catalogModelId in disabledModelIds }
        val targetList = if (enabled.isNotEmpty()) enabled else usableCandidates

        val sorted = targetList.sortedWith(
            compareBy<com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel> { it.agentSortOrder ?: Long.MAX_VALUE }
                .thenBy { it.catalogModelId }
        )

        val options = sorted.map { model ->
            val candidateIds = buildList {
                add(model.catalogModelId)
                model.canonicalModelId?.takeIf { it.isNotBlank() }?.let { add(it) }
                model.runtimeModelId?.takeIf { it.isNotBlank() }?.let { add(it) }
                model.providerModelId?.takeIf { it.isNotBlank() }?.let { add(it) }
            }.map { it.trim() }.distinct()

            WakeModelOption(
                id = model.catalogModelId,
                displayName = model.displayName.ifBlank { model.catalogModelId },
                providerBadge = "Google",
                candidateIds = candidateIds.ifEmpty { listOf(model.catalogModelId) }
            )
        }.distinctBy { it.id }

        return if (options.isNotEmpty()) options else DEFAULT_GEMINI_OPTIONS
    }

    /**
     * 直接从获取到的原始官方模型列表中提取 Claude 选项。
     * 按官方推荐顺序（agentSortOrder 升序，然后 catalogModelId）排序，排在靠前的模型即为默认推荐。
     */
    fun extractClaudeWakeOptions(
        models: List<com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel>,
        disabledModelIds: Set<String> = emptySet()
    ): List<WakeModelOption> {
        if (models.isEmpty()) return DEFAULT_CLAUDE_OPTIONS
        val rawClaude = models.filter { isClaudeModel(it) }
        if (rawClaude.isEmpty()) return DEFAULT_CLAUDE_OPTIONS

        val nonDeprecated = rawClaude.filterNot { it.isDeprecated }
        val candidates = if (nonDeprecated.isNotEmpty()) nonDeprecated else rawClaude

        val hasAgentRole = candidates.any { it.roles.contains("agent") }
        val conversational = if (hasAgentRole) {
            candidates.filter { it.roles.contains("agent") }
        } else {
            candidates.filterNot {
                it.roles.contains("tab") ||
                        it.roles.contains("image_generation") ||
                        it.roles.contains("audio_transcription")
            }
        }
        val usableCandidates = if (conversational.isNotEmpty()) conversational else candidates

        val enabled = usableCandidates.filterNot { it.catalogModelId in disabledModelIds }
        val targetList = if (enabled.isNotEmpty()) enabled else usableCandidates

        val sorted = targetList.sortedWith(
            compareBy<com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel> { it.agentSortOrder ?: Long.MAX_VALUE }
                .thenBy { it.catalogModelId }
        )

        val options = sorted.map { model ->
            val candidateIds = buildList {
                add(model.catalogModelId)
                model.canonicalModelId?.takeIf { it.isNotBlank() }?.let { add(it) }
                model.runtimeModelId?.takeIf { it.isNotBlank() }?.let { add(it) }
                model.providerModelId?.takeIf { it.isNotBlank() }?.let { add(it) }
            }.map { it.trim() }.distinct()

            WakeModelOption(
                id = model.catalogModelId,
                displayName = model.displayName.ifBlank { model.catalogModelId },
                providerBadge = "Anthropic",
                candidateIds = candidateIds.ifEmpty { listOf(model.catalogModelId) }
            )
        }.distinctBy { it.id }

        return if (options.isNotEmpty()) options else DEFAULT_CLAUDE_OPTIONS
    }
}

