package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.usage.ConversationUsageData

class FakeUsageScanner(
    var snapshot: UsageScanSnapshot = UsageScanSnapshot(emptyList(), true),
    var parseResult: UsageParseBatchResult = UsageParseBatchResult(emptyList(), emptySet(), emptySet())
) : UsageScannerPort {

    override fun discoverSnapshot(): UsageScanSnapshot = snapshot

    override suspend fun parseConversationResults(
        changedTargets: List<ScannedUsageTarget>,
        cachedByKey: Map<String, ConversationUsageData>
    ): UsageParseBatchResult = parseResult
}
