package com.yuzhiqiang.antigravity.ui.dialogs.policy

import com.yuzhiqiang.antigravity.i18n.Strings

internal enum class PolicyPresetTab(
    val limitTokens: Long?,
    val thresholdTokens: Long?
) {
    DEFAULT(null, null),
    K256(256_000L, 140_000L),
    K384(384_000L, 210_000L),
    K512(512_000L, 280_000L),
    K640(640_000L, 350_000L),
    K768(768_000L, 420_000L),
    K896(896_000L, 490_000L),
    CUSTOM(null, null);

    val minCapacity: Long? get() = limitTokens

    fun label(s: Strings): String = when (this) {
        DEFAULT -> s.policyPresetDefault
        K256 -> "256K"
        K384 -> "384K"
        K512 -> "512K"
        K640 -> "640K"
        K768 -> "768K"
        K896 -> "896K"
        CUSTOM -> s.policyPresetCustom
    }

    fun description(s: Strings): String = when (this) {
        DEFAULT -> s.policyDefaultDesc
        CUSTOM -> s.policyCustomDesc
        else -> s.policyPresetDesc
    }
}
