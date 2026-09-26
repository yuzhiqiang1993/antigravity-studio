package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.usage.ConversationUsageData

data class ScannedUsageTarget(
    val conversationId: String,
    val appSource: String,
    val lastModified: Long
)

data class UsageScanSnapshot(
    val targets: List<ScannedUsageTarget>,
    val complete: Boolean,
    val incompleteSources: Set<String> = emptySet()
)

data class UsageParseBatchResult(
    val conversations: List<ConversationUsageData>,
    val successfulKeys: Set<String>,
    val failedKeys: Set<String>,
    val retryKeys: Set<String> = emptySet()
)

interface UsageScannerPort {
    fun discoverSnapshot(): UsageScanSnapshot
    suspend fun parseConversationResults(
        changedTargets: List<ScannedUsageTarget>,
        cachedByKey: Map<String, ConversationUsageData>
    ): UsageParseBatchResult
}
