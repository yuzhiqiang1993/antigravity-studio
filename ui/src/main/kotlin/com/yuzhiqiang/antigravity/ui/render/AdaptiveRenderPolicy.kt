package com.yuzhiqiang.antigravity.ui.render

import com.yuzhiqiang.antigravity.domain.model.platform.DesktopEnvironment

/**
 * 硬件性能画像评级 (Hardware Profile)
 */
enum class HardwareProfile {
    LOW_SPEC,
    HIGH_SPEC;

    val isLowSpec: Boolean
        get() = this == LOW_SPEC

    companion object {
        val STANDARD: HardwareProfile = HIGH_SPEC
    }
}

/**
 * 根据桌面入口提供的环境快照评估硬件画像，纯计算动画、几何与徽标策略。
 */
object AdaptiveRenderPolicy {

    const val LOW_SPEC_CORE_THRESHOLD = 2
    const val LOW_SPEC_MEMORY_MB_THRESHOLD = 1024L
    const val SOFTWARE_RENDER_API = "SOFTWARE"

    fun evaluate(environment: DesktopEnvironment): HardwareProfile {
        environment.forceLowSpec?.let { return if (it) HardwareProfile.LOW_SPEC else HardwareProfile.HIGH_SPEC }
        return evaluate(
            cores = environment.processorCount,
            isSoftwareRender = environment.renderApi?.trim()?.equals(SOFTWARE_RENDER_API, ignoreCase = true) == true,
            maxMemoryMb = environment.maxMemoryMb,
            isHeadless = environment.isHeadless,
            isBatterySaver = environment.isBatterySaver
        )
    }

    /**
     * 纯函数评估：根据 CPU 核心数、是否软件渲染、可用内存、是否无头环境及是否省电模式，确定硬件画像评级。
     */
    fun evaluate(
        cores: Int,
        isSoftwareRender: Boolean,
        maxMemoryMb: Long,
        isHeadless: Boolean = false,
        isBatterySaver: Boolean = false
    ): HardwareProfile {
        val isConstrainedCpu = cores <= LOW_SPEC_CORE_THRESHOLD
        val isConstrainedMemory = maxMemoryMb < LOW_SPEC_MEMORY_MB_THRESHOLD
        val isLow = isSoftwareRender || isConstrainedCpu || isConstrainedMemory || isHeadless || isBatterySaver
        return if (isLow) HardwareProfile.LOW_SPEC else HardwareProfile.HIGH_SPEC
    }

    /**
     * 纯函数评估：根据 CPU 核心数、Skiko 渲染 API 字符串及可用内存进行评估。
     */
    fun evaluate(cores: Int, renderApi: String?, maxMemoryMb: Long): HardwareProfile {
        val isSoftware = renderApi?.trim()?.uppercase() == SOFTWARE_RENDER_API
        return evaluate(cores = cores, isSoftwareRender = isSoftware, maxMemoryMb = maxMemoryMb)
    }

    /**
     * 是否跳过过渡动效（低配环境下瞬时 snap，避免高频逐帧插值导致掉帧）。
     */
    fun shouldSkipTransitionAnimation(profile: HardwareProfile): Boolean =
        profile.isLowSpec

    fun shouldSkipTransitionAnimation(isLowSpec: Boolean): Boolean =
        isLowSpec

    /**
     * 是否使用简化几何（低配环境下使用直接折线替代高开销三次贝塞尔曲线）。
     */
    fun shouldUseSimplifiedGeometry(profile: HardwareProfile): Boolean =
        profile.isLowSpec

    fun shouldUseSimplifiedGeometry(isLowSpec: Boolean): Boolean =
        isLowSpec

    /**
     * 是否仅渲染峰值徽标（低配环境下跳过全量非峰值节点测量与碰撞检测）。
     */
    fun shouldRenderPeakBadgeOnly(profile: HardwareProfile): Boolean =
        profile.isLowSpec

    fun shouldRenderPeakBadgeOnly(isLowSpec: Boolean): Boolean =
        isLowSpec

    /**
     * 根据当前策略获取动画持续时长（毫秒）。
     * 低配环境下返回 0（即时生效），高配环境下返回正常时长（默认 350ms）。
     */
    fun getAnimationDurationMillis(isLowSpec: Boolean, defaultDurationMillis: Int = 350): Int =
        if (isLowSpec) 0 else defaultDurationMillis

    fun getAnimationDurationMillis(profile: HardwareProfile, defaultDurationMillis: Int = 350): Int =
        getAnimationDurationMillis(profile.isLowSpec, defaultDurationMillis)

}
