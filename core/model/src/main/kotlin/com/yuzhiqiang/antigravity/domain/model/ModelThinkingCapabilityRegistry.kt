package com.yuzhiqiang.antigravity.domain.model


/**
 * 模型思考能力样式
 */
enum class ThinkingStyle {
    /** 数值预算型思考（如 Gemini 2.5 Flash / Flash-Lite，使用 thinkingBudget） */
    BUDGET,

    /** 档位分类型思考（如 Gemini 3 系列，使用 thinkingLevel） */
    LEVEL,

    /** 不支持思考配置的模型 */
    NONE
}

typealias GeminiThinkingStyle = ThinkingStyle

/**
 * 模型思考能力元数据
 */
data class ModelThinkingCapability(
    val style: ThinkingStyle,
    val minBudget: Int? = null,
    val maxBudget: Int? = null,
    val defaultBudget: Int? = null,
    val supportedLevels: List<ReasoningLevel> = emptyList()
)

/**
 * 模型思考能力感知注册中心
 *
 * 识别并管理各模型族（尤其是现代 Gemini 系列）的思考能力样式与配置边界：
 * - Gemini 3 系列（gemini-3*）：支持 thinkingLevel，使用 LEVEL 样式；
 * - Gemini 2.5 Flash 系列（gemini-2.5-flash* / 2.5-flash-lite*）：支持 thinkingBudget，使用 BUDGET 样式，具有合法 [0, 24576] 范围；
 * - 其他通用或旧模型：默认 NONE 样式。
 */
object ModelThinkingCapabilityRegistry {

    const val GEMINI_25_FLASH_MIN_BUDGET = 0
    const val GEMINI_25_FLASH_MAX_BUDGET = 24_576

    private val CAPABILITY_GEMINI_3 = ModelThinkingCapability(
        style = ThinkingStyle.LEVEL,
        supportedLevels = listOf(
            ReasoningLevel.OFF,
            ReasoningLevel.LOW,
            ReasoningLevel.MEDIUM,
            ReasoningLevel.HIGH
        )
    )

    private val CAPABILITY_GEMINI_25_FLASH = ModelThinkingCapability(
        style = ThinkingStyle.BUDGET,
        minBudget = GEMINI_25_FLASH_MIN_BUDGET,
        maxBudget = GEMINI_25_FLASH_MAX_BUDGET,
        supportedLevels = listOf(
            ReasoningLevel.OFF,
            ReasoningLevel.LOW,
            ReasoningLevel.MEDIUM,
            ReasoningLevel.HIGH
        )
    )

    private val CAPABILITY_NONE = ModelThinkingCapability(
        style = ThinkingStyle.NONE
    )

    private val lock = Any()
    @Volatile
    private var customOverrides = mapOf<String, ModelThinkingCapability>()

    /**
     * 注册或重写指定模型的思考能力
     */
    fun registerOverride(modelId: String, capability: ModelThinkingCapability) {
        val normalized = normalizeKey(modelId)
        val simple = normalizeModelId(modelId)
        synchronized(lock) {
            val updated = customOverrides.toMutableMap()
            updated[normalized] = capability
            if (simple != normalized && !updated.containsKey(simple)) {
                updated[simple] = capability
            }
            customOverrides = updated
        }
    }

    /**
     * 清理所有自定义注册能力
     */
    fun clearOverrides() {
        synchronized(lock) {
            customOverrides = emptyMap()
        }
    }

    /**
     * 获取指定模型的思考能力描述
     */
    fun getCapability(modelId: String): ModelThinkingCapability {
        val normalized = normalizeKey(modelId)
        val simple = normalizeModelId(modelId)
        val current = customOverrides
        current[normalized]?.let { return it }
        current[simple]?.let { return it }

        return when {
            isGemini3(normalized) || isGemini3(simple) -> CAPABILITY_GEMINI_3
            isGemini25Flash(normalized) || isGemini25Flash(simple) -> CAPABILITY_GEMINI_25_FLASH
            else -> CAPABILITY_NONE
        }
    }

    /**
     * 感知指定模型的思考样式
     */
    fun resolveThinkingStyle(modelId: String): ThinkingStyle {
        return getCapability(modelId).style
    }

    /**
     * 判断是否属于 Gemini 3 系列
     *
     * 覆盖如：
     * - gemini-3
     * - gemini-3-flash
     * - gemini-3.7-flash
     * - gemini-3.8-flash
     * - gemini-3-pro
     * - gemini-3.0-flash / gemini-3.0-pro 等
     */
    fun isGemini3(modelId: String): Boolean {
        val normalized = normalizeModelId(modelId).replace('_', '-')
        val pattern = Regex("""^(?:.*[/._-])?gemini[-_]?3(?:\D.*)?$""")
        return pattern.matches(normalized)
    }

    /**
     * 判断是否属于 Gemini 2.5 Flash 系列（支持 thinkingBudget）
     *
     * 覆盖如：
     * - gemini-2.5-flash
     * - gemini-2.5-flash-lite
     * - gemini-2.5-flash-preview / latest 等
     * - gemini_2.5_flash / gemini-2-5-flash 等变体
     */
    fun isGemini25Flash(modelId: String): Boolean {
        val normalized = normalizeModelId(modelId).replace('_', '-')
        return normalized.contains("2.5-flash") || normalized.contains("2-5-flash")
    }

    /**
     * 将数值预算 tokens 梯度转换为 Gemini 3 合法的 thinkingLevel：
     * - budget <= 0 -> "OFF"
     * - budget < 2048 -> "LOW"
     * - budget < 8192 -> "MEDIUM"
     * - 其它 (>= 8192) -> "HIGH"
     */
    fun budgetToThinkingLevel(budgetTokens: Int): String {
        return when {
            budgetTokens <= 0 -> "OFF"
            budgetTokens < 2048 -> "LOW"
            budgetTokens < 8192 -> "MEDIUM"
            else -> "HIGH"
        }
    }

    /**
     * 将 ReasoningLevel 枚举规整为 Gemini 3 合法的 thinkingLevel 字符串
     */
    fun normalizeThinkingLevel(level: ReasoningLevel): String {
        return when (level) {
            ReasoningLevel.OFF -> "OFF"
            ReasoningLevel.LOW -> "LOW"
            ReasoningLevel.MEDIUM -> "MEDIUM"
            ReasoningLevel.HIGH,
            ReasoningLevel.X_HIGH,
            ReasoningLevel.MAX -> "HIGH"
            ReasoningLevel.AUTO,
            ReasoningLevel.ADAPTIVE -> "MEDIUM"
        }
    }

    /**
     * 将原始字符串规整为 Gemini 3 合法的 thinkingLevel 字符串 (OFF, LOW, MEDIUM, HIGH)
     */
    fun normalizeThinkingLevelString(rawLevel: String): String {
        val trimmed = rawLevel.trim()
        trimmed.toIntOrNull()?.let { return budgetToThinkingLevel(it) }
        val normalized = trimmed.lowercase().replace('-', '_')
        return when (normalized) {
            "off", "none", "disabled" -> "OFF"
            "low", "minimal" -> "LOW"
            "medium", "auto", "adaptive" -> "MEDIUM"
            "high", "x_high", "xhigh", "max" -> "HIGH"
            else -> when {
                normalized.contains("low") -> "LOW"
                normalized.contains("off") -> "OFF"
                normalized.contains("high") -> "HIGH"
                else -> "MEDIUM"
            }
        }
    }

    /**
     * 对 Gemini 2.5 Flash 等 Budget 模型进行安全预算钳位
     */
    fun clampBudget(modelId: String, budget: Int): Int {
        val capability = getCapability(modelId)
        val min = capability.minBudget ?: GEMINI_25_FLASH_MIN_BUDGET
        val max = capability.maxBudget ?: GEMINI_25_FLASH_MAX_BUDGET
        return budget.coerceIn(min, max)
    }

    /**
     * 当收到 native_level 且目标为 Gemini 2.5 Flash 时，将档位映射为合理 budget
     */
    fun levelToBudget(level: ReasoningLevel): Int {
        return when (level) {
            ReasoningLevel.OFF -> 0
            ReasoningLevel.LOW -> 1024
            ReasoningLevel.MEDIUM -> 4096
            ReasoningLevel.HIGH,
            ReasoningLevel.X_HIGH,
            ReasoningLevel.MAX -> GEMINI_25_FLASH_MAX_BUDGET
            ReasoningLevel.AUTO,
            ReasoningLevel.ADAPTIVE -> 4096
        }
    }

    /**
     * 当收到字符串档位且目标为 Gemini 2.5 Flash 时，将档位映射为合理 budget
     */
    fun levelStringToBudget(rawLevel: String): Int {
        val trimmed = rawLevel.trim().lowercase().replace('-', '_')
        return when (trimmed) {
            "off", "none", "disabled" -> 0
            "low", "minimal" -> 1024
            "medium" -> 4096
            "high", "x_high", "xhigh", "max" -> GEMINI_25_FLASH_MAX_BUDGET
            else -> rawLevel.toIntOrNull()?.coerceIn(GEMINI_25_FLASH_MIN_BUDGET, GEMINI_25_FLASH_MAX_BUDGET) ?: 4096
        }
    }

    private fun normalizeKey(modelId: String): String {
        return modelId.trim().lowercase().removePrefix("models/")
    }

    private fun normalizeModelId(modelId: String): String {
        return normalizeKey(modelId).substringAfterLast('/')
    }
}
