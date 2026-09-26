package com.yuzhiqiang.antigravity.domain.model.account

import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel

object ClaudeModelCatalog {
    /**
     * 判断指定官方目录模型是否属于 Claude 族
     */
    fun isClaudeModel(model: OfficialCatalogModel): Boolean {
        val vendor = model.providerVendor.orEmpty()
        val apiProvider = model.catalogApiProvider.orEmpty()
        if (vendor.contains("anthropic", ignoreCase = true) || apiProvider.contains("anthropic", ignoreCase = true)) {
            return true
        }

        val claudeKeywords = listOf("claude", "sonnet", "opus", "haiku")
        fun String?.matchesClaude(): Boolean = this != null && claudeKeywords.any { this.contains(it, ignoreCase = true) }

        return model.catalogModelId.matchesClaude() ||
                model.displayName.matchesClaude() ||
                model.canonicalModelId.matchesClaude() ||
                model.providerModelId.matchesClaude() ||
                model.baseModelId.matchesClaude() ||
                model.runtimeModelId.matchesClaude() ||
                model.tags?.title.matchesClaude() ||
                model.tags?.description.matchesClaude()
    }

    /**
     * 从官方模型探针拉取的模型全集中，动态提取属于 Claude 族的官方模型列表
     */
    fun extractClaudeModels(models: List<OfficialCatalogModel>): List<ClaudeModelOption> {
        if (models.isEmpty()) return emptyList()

        val claudeModels = models.filter { isClaudeModel(it) }
        val nonDeprecated = claudeModels.filterNot { it.isDeprecated }
        val targetModels = if (nonDeprecated.isNotEmpty()) nonDeprecated else claudeModels

        val sorted = targetModels.sortedWith(
            compareBy<OfficialCatalogModel> { it.agentSortOrder ?: Long.MAX_VALUE }
                .thenBy { it.catalogModelId }
        )

        return sorted.map { model ->
            val candidateIds = buildList {
                add(model.catalogModelId)
                model.runtimeModelId?.takeIf { it.isNotBlank() }?.let { add(it) }
                model.canonicalModelId?.takeIf { it.isNotBlank() }?.let { add(it) }
                model.providerModelId?.takeIf { it.isNotBlank() }?.let { add(it) }
            }.map { it.trim() }.distinct()

            ClaudeModelOption(
                id = model.catalogModelId,
                displayName = model.displayName.ifBlank { model.catalogModelId },
                candidateIds = candidateIds.ifEmpty { listOf(model.catalogModelId) }
            )
        }.distinctBy { it.id }
    }

}
