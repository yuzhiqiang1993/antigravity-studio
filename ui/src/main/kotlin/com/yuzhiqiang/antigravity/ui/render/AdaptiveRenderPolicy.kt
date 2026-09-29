package com.yuzhiqiang.antigravity.ui.render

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
 * 自适应渲染策略引擎 (Adaptive Render Policy Engine)：
 * 自动探测宿主硬件算力（CPU 核心数）、图形渲染后端（Skiko SOFTWARE 软件光栅化）、JVM 内存上限、
 * 无头环境 (Headless) 以及省电/低功耗模式，
 * 动态提供动画过渡时长、折线降级与徽标精简策略，保障低算力/无独显环境下的极致渲染流畅度与零掉帧。
 */
object AdaptiveRenderPolicy {

    const val LOW_SPEC_CORE_THRESHOLD = 2
    const val LOW_SPEC_MEMORY_MB_THRESHOLD = 1024L
    const val SOFTWARE_RENDER_API = "SOFTWARE"

    @Volatile
    private var testOverride: HardwareProfile? = null

    /**
     * 当前宿主硬件性能画像评级
     */
    val currentProfile: HardwareProfile
        get() {
            testOverride?.let { return it }
            val forceProp = System.getProperty("antigravity.render.forceLowSpec")
            if (!forceProp.isNullOrBlank()) {
                return if (forceProp.toBoolean()) HardwareProfile.LOW_SPEC else HardwareProfile.HIGH_SPEC
            }
            val batteryModeProp = System.getProperty("antigravity.render.batteryMode")
            val isBatterySaver = batteryModeProp?.toBoolean() == true

            val isHeadless = try {
                java.awt.GraphicsEnvironment.isHeadless() || System.getProperty("java.awt.headless") == "true"
            } catch (_: Throwable) {
                false
            }

            val cores = Runtime.getRuntime().availableProcessors()
            val renderApi = System.getProperty("skiko.renderApi")
            val isSoftwareRender = renderApi?.trim()?.uppercase() == SOFTWARE_RENDER_API
            val maxMemoryMb = Runtime.getRuntime().maxMemory() / (1024 * 1024)

            return evaluate(
                cores = cores,
                isSoftwareRender = isSoftwareRender,
                maxMemoryMb = maxMemoryMb,
                isHeadless = isHeadless,
                isBatterySaver = isBatterySaver
            )
        }

    /**
     * 是否判定为低配硬件或纯软件光栅化渲染
     */
    val isLowSpecHardware: Boolean
        get() = currentProfile.isLowSpec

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
    fun shouldSkipTransitionAnimation(profile: HardwareProfile = currentProfile): Boolean =
        profile.isLowSpec

    fun shouldSkipTransitionAnimation(isLowSpec: Boolean): Boolean =
        isLowSpec

    /**
     * 是否使用简化几何（低配环境下使用直接折线替代高开销三次贝塞尔曲线）。
     */
    fun shouldUseSimplifiedGeometry(profile: HardwareProfile = currentProfile): Boolean =
        profile.isLowSpec

    fun shouldUseSimplifiedGeometry(isLowSpec: Boolean): Boolean =
        isLowSpec

    /**
     * 是否仅渲染峰值徽标（低配环境下跳过全量非峰值节点测量与碰撞检测）。
     */
    fun shouldRenderPeakBadgeOnly(profile: HardwareProfile = currentProfile): Boolean =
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

    fun getAnimationDurationMillis(defaultDurationMillis: Int = 350): Int =
        getAnimationDurationMillis(currentProfile.isLowSpec, defaultDurationMillis)

    /**
     * 设置测试覆盖画像（用于单测与基准测试）。
     */
    fun setTestOverride(profile: HardwareProfile?) {
        testOverride = profile
    }

    /**
     * 设置测试覆盖布尔值。
     */
    fun setTestOverride(isLowSpec: Boolean?) {
        testOverride = isLowSpec?.let { if (it) HardwareProfile.LOW_SPEC else HardwareProfile.HIGH_SPEC }
    }

    /**
     * 重置测试覆盖。
     */
    fun resetForTest() {
        testOverride = null
    }
}
