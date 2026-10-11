package com.yuzhiqiang.antigravity.domain.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * 子代理（Subagent）模型策略模式。
 *
 * Antigravity 客户端拉起子代理时，会读取目录响应中的 `tieredModelIds` 档位表
 * （flash / pro / flashLite）来解析具体模型。Studio 通过改写该档位成员来影响子代理模型。
 *
 * 各模式与档位表的对应关系：
 * - [OFFICIAL_DEFAULT]：不干预，保持官方原生 tiered 模型；
 * - [CUSTOM]：把三个档位统一指向 [SubagentModelPolicy.modelId]（目录层可表达）；
 * - [INHERIT]：跟随父会话模型，目录是全局单值、表达不了，需请求期改写。
 */
@Serializable
enum class SubagentModelMode {
    /** 官方默认：不干预 */
    @SerialName("official_default")
    OFFICIAL_DEFAULT,

    /** 跟随主模型：子代理使用父会话当前模型 */
    @SerialName("inherit")
    INHERIT,

    /** 全局指定：所有子代理统一使用指定模型 */
    @SerialName("custom")
    CUSTOM
}

/**
 * 子代理模型策略：决定 Antigravity 拉起子代理时使用哪个模型。
 *
 * 注意 [modelId] 必须是目录 `models` 字典中已存在的 catalog id，
 * 否则客户端会报 `model not found` 导致子代理完全无法启动。
 */
@Serializable
data class SubagentModelPolicy(
    @SerialName("mode")
    val mode: SubagentModelMode = SubagentModelMode.OFFICIAL_DEFAULT,
    @SerialName("model_id")
    val modelId: String? = null
) {
    /** 是否需要在目录层改写 tieredModelIds 档位 */
    val overridesCatalog: Boolean
        get() = mode == SubagentModelMode.CUSTOM && !modelId.isNullOrBlank()
}
