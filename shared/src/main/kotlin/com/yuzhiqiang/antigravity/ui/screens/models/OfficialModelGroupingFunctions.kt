package com.yuzhiqiang.antigravity.ui.screens.models

import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel

fun filterMainAgentModels(models: List<OfficialCatalogModel>): List<OfficialCatalogModel> {
    val hasAgentMetadata = models.any { it.roles.isNotEmpty() }
    val filtered = if (hasAgentMetadata) {
        models.filter { it.roles.contains("agent") && !it.isDeprecated && it.isRecommended }
    } else {
        models.filterNot { it.isDeprecated }
    }

    return filtered.sortedWith(
        compareBy<OfficialCatalogModel> { it.agentSortOrder ?: Long.MAX_VALUE }
            .thenBy { it.catalogModelId }
    )
}

fun groupOfficialModels(models: List<OfficialCatalogModel>): List<GroupedOfficialModel> {
    val mainModels = filterMainAgentModels(models)
    if (mainModels.isEmpty()) return emptyList()

    val regex = Regex("""^(.*?)(?:\s*\((.*?)\))?$""")
    val groupMap = linkedMapOf<String, MutableList<OfficialModelVariant>>()
    val baseItemMap = mutableMapOf<String, OfficialCatalogModel>()

    for (model in mainModels) {
        val rawName = model.displayName.ifBlank { model.catalogModelId }
        val match = regex.find(rawName)
        val baseName = match?.groupValues?.getOrNull(1)?.trim() ?: rawName
        val variantLabel = match?.groupValues?.getOrNull(2)?.trim()?.ifBlank { null }
            ?: if (model.supportsReasoning) "Thinking" else "Default"
        baseItemMap.putIfAbsent(baseName, model)
        groupMap.getOrPut(baseName) { mutableListOf() }
            .add(OfficialModelVariant(variantLabel, model))
    }

    val levelOrder = mapOf(
        "High" to 1,
        "Medium" to 2,
        "Low" to 3,
        "Thinking" to 4,
        "Max" to 5,
        "Default" to 6
    )
    return groupMap.map { (baseName, variants) ->
        val sortedVariants = variants.sortedBy { levelOrder[it.label] ?: 99 }
        GroupedOfficialModel(
            baseName = baseName,
            baseItem = baseItemMap[baseName] ?: sortedVariants.first().model,
            variants = sortedVariants
        )
    }
}

/**
 * 结构化的会话生成可用官方模型项（与模型管理官方默认模型保持 100% 动态对齐）
 */
data class AiTitleModelOption(
    val id: String,
    val displayName: String,
    val groupName: String,
    val variantLabel: String = ""
)

val DEFAULT_OFFICIAL_GEMINI_TITLE_OPTIONS = listOf(
    AiTitleModelOption("gemini-3.8-flash-high", "Gemini 3.8 Flash (High)", "Gemini 3.8 Flash", "High"),
    AiTitleModelOption("gemini-3.8-flash-medium", "Gemini 3.8 Flash (Medium)", "Gemini 3.8 Flash", "Medium"),
    AiTitleModelOption("gemini-3.8-flash-low", "Gemini 3.8 Flash (Low)", "Gemini 3.8 Flash", "Low"),
    AiTitleModelOption("gemini-3.7-flash-high", "Gemini 3.7 Flash (High)", "Gemini 3.7 Flash", "High"),
    AiTitleModelOption("gemini-3.7-flash-medium", "Gemini 3.7 Flash (Medium)", "Gemini 3.7 Flash", "Medium"),
    AiTitleModelOption("gemini-3.7-flash-low", "Gemini 3.7 Flash (Low)", "Gemini 3.7 Flash", "Low"),
    AiTitleModelOption("gemini-3.6-flash-high", "Gemini 3.6 Flash (High)", "Gemini 3.6 Flash", "High"),
    AiTitleModelOption("gemini-3.6-flash-medium", "Gemini 3.6 Flash (Medium)", "Gemini 3.6 Flash", "Medium"),
    AiTitleModelOption("gemini-3.6-flash-low", "Gemini 3.6 Flash (Low)", "Gemini 3.6 Flash", "Low"),
    AiTitleModelOption("gemini-3.1-pro-high", "Gemini 3.1 Pro (High)", "Gemini 3.1 Pro", "High"),
    AiTitleModelOption("gemini-3.1-pro-low", "Gemini 3.1 Pro (Low)", "Gemini 3.1 Pro", "Low")
)

/**
 * 动态提取与「模型管理 -> 官方默认」完全一致的 Gemini 系列可用模型（自动剔除 Claude 等非 Gemini 系列）
 */
fun resolveOfficialGeminiTitleOptions(models: List<OfficialCatalogModel>): List<AiTitleModelOption> {
    if (models.isEmpty()) return DEFAULT_OFFICIAL_GEMINI_TITLE_OPTIONS

    // 与模型管理官方默认视图采用完全一致的分组解析，且严格只保留 Gemini 系列
    val geminiGroups = groupOfficialModels(models).filter { group ->
        group.baseName.contains("gemini", ignoreCase = true) ||
            group.baseItem.catalogModelId.contains("gemini", ignoreCase = true)
    }

    if (geminiGroups.isEmpty()) return DEFAULT_OFFICIAL_GEMINI_TITLE_OPTIONS

    val options = mutableListOf<AiTitleModelOption>()
    for (group in geminiGroups) {
        if (group.variants.isNotEmpty()) {
            for (variant in group.variants) {
                val model = variant.model
                val name = if (model.displayName.isNotBlank()) {
                    model.displayName
                } else if (variant.label.isNotBlank() && variant.label != "Default") {
                    "${group.baseName} (${variant.label})"
                } else {
                    group.baseName
                }
                options.add(
                    AiTitleModelOption(
                        id = model.catalogModelId,
                        displayName = name,
                        groupName = group.baseName,
                        variantLabel = variant.label
                    )
                )
            }
        } else {
            options.add(
                AiTitleModelOption(
                    id = group.baseItem.catalogModelId,
                    displayName = group.baseItem.displayName.ifBlank { group.baseName },
                    groupName = group.baseName,
                    variantLabel = ""
                )
            )
        }
    }
    return if (options.isNotEmpty()) options.distinctBy { it.id } else DEFAULT_OFFICIAL_GEMINI_TITLE_OPTIONS
}
