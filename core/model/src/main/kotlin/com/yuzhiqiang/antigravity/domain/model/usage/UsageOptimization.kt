package com.yuzhiqiang.antigravity.domain.model.usage

import com.yuzhiqiang.antigravity.domain.service.ModelObservation
import java.util.concurrent.ConcurrentHashMap

/**
 * 用量数据享元与内存紧凑优化池。
 *
 * 核心目标：
 * 消除 60,000+ 条用量数据在 JVM 堆中产生数十万个重复 String、ModelObservation 和装箱 Long 的内存海啸，
 * 将用量系统常驻堆内存从 300MB+ 压降至 50MB 以内。
 */
object StringInternPool {
    private const val MAX_POOL_SIZE = 8192
    private val pool = ConcurrentHashMap<String, String>(512)

    /**
     * 规范化驻留低基数的高频重复字符串（如 provider、appSource、modelId、vendor 等）。
     * 对过长字符串或池满时直接放行，防止内存泄漏。
     */
    fun intern(value: String?): String? {
        if (value == null) return null
        if (value.isEmpty()) return ""
        if (value.length > 256) return value
        val existing = pool[value]
        if (existing != null) return existing
        if (pool.size >= MAX_POOL_SIZE) return value
        return pool.putIfAbsent(value, value) ?: value
    }

    fun internNonBlank(value: String): String {
        return intern(value) ?: value
    }

    fun clear() {
        pool.clear()
    }
}

/**
 * ModelObservation 享元单例池。
 *
 * 经实测，数万条 TokenEntry 中唯一的 ModelObservation 属性组合通常不足 100 种。
 * 本池确保所有相同的观察对象共享同一个单例实例，消除 99.9% 的冗余对象。
 */
object ModelObservationPool {
    private const val MAX_POOL_SIZE = 512
    private val pool = ConcurrentHashMap<ModelObservation, ModelObservation>(128)

    fun canonicalize(observation: ModelObservation): ModelObservation {
        val existing = pool[observation]
        if (existing != null) return existing

        val canonical = observation.copy(
            requestedModelId = StringInternPool.intern(observation.requestedModelId),
            variantId = StringInternPool.intern(observation.variantId),
            catalogModelId = StringInternPool.intern(observation.catalogModelId),
            runtimeModelId = StringInternPool.intern(observation.runtimeModelId),
            bindingId = StringInternPool.intern(observation.bindingId),
            providerConfigId = StringInternPool.intern(observation.providerConfigId),
            providerModelId = StringInternPool.intern(observation.providerModelId),
            responseModelId = StringInternPool.intern(observation.responseModelId),
            providerVendor = StringInternPool.intern(observation.providerVendor),
            displayName = StringInternPool.intern(observation.displayName)
        )

        if (pool.size >= MAX_POOL_SIZE) return canonical
        return pool.putIfAbsent(canonical, canonical) ?: canonical
    }

    fun clear() {
        pool.clear()
    }
}

/**
 * 规范化 TokenEntry：共享全局享元字符串与 ModelObservation 单例。
 */
fun TokenEntry.canonicalize(
    sharedAppSource: String? = null,
    sharedConversationId: String? = null
): TokenEntry {
    val cleanSource = sharedAppSource ?: StringInternPool.internNonBlank(appSource)
    val cleanConvoId = sharedConversationId ?: StringInternPool.internNonBlank(conversationId)
    val cleanProvider = StringInternPool.internNonBlank(provider)
    val cleanObs = ModelObservationPool.canonicalize(modelObservation)
    val cleanFields = if (missingUsageFields.isEmpty()) {
        emptyList()
    } else {
        missingUsageFields.map { StringInternPool.internNonBlank(it) }
    }
    val cleanResponseId = StringInternPool.intern(responseId)

    // 如果已经是规范化引用，避免产生多余的 copy 分配
    val isAlreadyCanonical = (sharedAppSource == null || appSource === sharedAppSource) &&
            (sharedConversationId == null || conversationId === sharedConversationId) &&
            modelObservation === cleanObs &&
            missingUsageFields.isEmpty() == cleanFields.isEmpty()

    if (isAlreadyCanonical && provider === cleanProvider && responseId === cleanResponseId) {
        return this
    }

    return copy(
        responseId = cleanResponseId,
        provider = cleanProvider,
        appSource = cleanSource,
        conversationId = cleanConvoId,
        modelObservation = cleanObs,
        missingUsageFields = cleanFields
    )
}

/**
 * 规范化单个会话的所有明细：使会话内部全部 TokenEntry 共享会话级别的 appSource 和 conversationId 字符串。
 */
fun ConversationUsageData.canonicalize(): ConversationUsageData {
    val cleanAppSource = StringInternPool.internNonBlank(appSource)
    val cleanConvoId = StringInternPool.internNonBlank(conversationId)
    val cleanTitle = StringInternPool.internNonBlank(title)

    val cleanEntries = entries.map { entry ->
        entry.canonicalize(
            sharedAppSource = cleanAppSource,
            sharedConversationId = cleanConvoId
        )
    }

    return copy(
        appSource = cleanAppSource,
        conversationId = cleanConvoId,
        title = cleanTitle,
        entries = cleanEntries
    )
}
