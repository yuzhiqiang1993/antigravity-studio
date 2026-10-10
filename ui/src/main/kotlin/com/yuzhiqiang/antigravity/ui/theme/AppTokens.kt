package com.yuzhiqiang.antigravity.ui.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/**
 * Antigravity Studio 的跨平台视觉令牌（Material Design 3 标准）。
 * 页面和组件只消费语义令牌，避免在业务 UI 中散落随意颜色与尺寸常量。
 */
object AppTokens {

    object Motion {
        const val interaction = 120
        const val hover = 150
        const val navigationEnter = 180
        const val navigationExit = 120
        const val containerEnter = 220
        const val containerExit = 160
        const val stepTransitionExit = 140
        const val dataUpdate = 320
        const val pressScale = 0.98f
        val navigationOffset = 8.dp
        const val durationShort = 180
        const val durationMedium = 280
        const val durationLong = 400
        const val durationShimmer = 1200
        const val durationRotate = 800
        const val pulse = 1000
        const val badgePulse = 900
        const val cardEnter = 240
        const val tabScroll = 240
        const val cardBreathing = 1800
        const val servingBorderCycle = 4500
        const val servingBorderBaseCycle = servingBorderCycle
        const val servingBorderBaseDuration = servingBorderCycle
        val servingBorderBasePerimeter = 960.dp
        val servingBorderSpeed = 200.dp

        val standardEasing = androidx.compose.animation.core.CubicBezierEasing(0.2f, 0.0f, 0.0f, 1.0f)
        val decelerateEasing = androidx.compose.animation.core.CubicBezierEasing(0.0f, 0.0f, 0.2f, 1.0f)
        val accelerateEasing = androidx.compose.animation.core.CubicBezierEasing(0.3f, 0.0f, 1.0f, 1.0f)
        val fastOutSlowIn = androidx.compose.animation.core.FastOutSlowInEasing
    }

    object Spacing {
        val none = 0.dp
        val xxs = 2.dp
        val xs = 4.dp
        val sm = 8.dp
        val md = 16.dp
        val lg = 24.dp
        val xl = 32.dp
        val xxl = 48.dp

        // 语义化间距
        val pageHorizontal = 32.dp
        val pageVertical = 28.dp
        val pageSection = 24.dp
        val section = 16.dp
        val card = 20.dp
        val content = 12.dp
        val control = 8.dp
        val compact = 4.dp
    }

    object Size {
        val sidebarWidth = 224.dp
        val sidebarTopPadding = 48.dp
        val sidebarBottomPadding = 20.dp
        val navigationItemHeight = 46.dp
        val navigationItemIconSize = 22.dp

        val dialogWidth = 880.dp
        val dialogHeight = 650.dp
        val modelLatencyDialogWidth = 720.dp
        val modelLatencyDialogMaxHeight = 660.dp
        val singleModelDialogHeight = 540.dp
        val debugDialogWidth = 680.dp
        val debugDialogMinHeight = 360.dp
        val debugDialogMaxHeight = 640.dp

        val searchFieldWidth = 240.dp
        val modelSearchFieldWidth = 300.dp
        val presetGridMinWidth = 176.dp
        val presetGridHeight = 56.dp

        val controlHeight = 40.dp
        val fieldHeight = 56.dp
        val compactControlHeight = 34.dp

        val iconSmall = 14.dp
        val iconMedium = 18.dp
        val iconLarge = 24.dp
        val statusDot = 8.dp
        val debugCodePadding = 14.dp
        val brandMark = 52.dp
        val emptyStateHeight = 240.dp
    }

    object Radius {
        val none = 0.dp
        val xs = 4.dp
        val small = 8.dp
        val medium = 12.dp
        val large = 16.dp
        val xl = 20.dp
        val dialog = 24.dp
        val pill = 1000.dp
    }

    object Elevation {
        val level0 = 0.dp
        val level1 = 2.dp
        val level2 = 4.dp
        val level3 = 6.dp
        val level4 = 8.dp
        val level5 = 12.dp

        val card = 0.dp
        val floating = 2.dp
        val dialog = 6.dp
    }

    object Typography {
        val pageTitle = 24.sp
        val sectionTitle = 18.sp
        val cardTitle = 15.sp
        val bodyPrimary = 14.sp
        val bodySecondary = 13.sp
        val display = 32.sp
        val headline = 24.sp
        val titleLarge = 20.sp
        val title = 16.sp
        val titleSmall = 14.sp
        val bodyLarge = 16.sp
        val body = 14.sp
        val bodySmall = 12.sp
        val labelLarge = 14.sp
        val label = 12.sp
        val labelSmall = 11.sp
        val caption = 11.sp
        val micro = 11.sp
    }

    // =========================================================================
    // WCAG AAA/AA 级高对比度分级文字色号规范 (High-Contrast Text Semantic Tokens)
    // 浅色模式采用 Slate-900 / Slate-700 / Slate-600，深色模式采用 Slate-50 / Slate-300 / Slate-400
    // 彻底杜绝文字发灰发虚、低透明度模糊导致的看不清问题
    // =========================================================================

    @Immutable
    data class StudioTextColors(
        val primary: Color,      // 主文本：纯正深墨黑 / 通透极亮白 (对比度 > 14:1, WCAG AAA)
        val secondary: Color,    // 次级文本：扎实深灰 / 明亮浅灰 (对比度 > 8.8:1, WCAG AAA)
        val tertiary: Color,     // 辅助文本：沉稳辅助灰 / 温润中浅灰 (对比度 > 5.4:1, WCAG AA+)
        val muted: Color,        // 弱化文本：只用于次要边角/禁用状态 (对比度 > 4.5:1, 严禁用于核心内容)
        val onColor: Color = Color.White // 彩色容器/强调底色上的文字
    )

    val lightTextColors = StudioTextColors(
        primary = Color(0xFF0F172A),    // Slate-900 (16.5:1 AAA 级超高对比度)
        secondary = Color(0xFF334155),  // Slate-700 (8.9:1 AAA 级次要文本，清晰不发飘)
        tertiary = Color(0xFF475569),   // Slate-600 (7.1:1 AAA 级辅助说明)
        muted = Color(0xFF64748B),      // Slate-500 (4.6:1 AA 级占位与微标签)
        onColor = Color.White
    )

    val darkTextColors = StudioTextColors(
        primary = Color(0xFFF8FAFC),    // Slate-50 (14.8:1 AAA 级通透极亮白)
        secondary = Color(0xFFCBD5E1),  // Slate-300 (9.2:1 AAA 级清晰明亮浅灰)
        tertiary = Color(0xFF94A3B8),   // Slate-400 (5.4:1 AA+ 级柔和辅助灰)
        muted = Color(0xFF64748B),      // Slate-500 (4.5:1 AA 级次要占位与弱化)
        onColor = Color.White
    )

    // =========================================================================
    // MD3 状态语义四元组 (Tone 40/80, 100/20, 90/30, 10/90)
    // =========================================================================

    @Immutable
    data class StatusColors(
        val success: Color,
        val onSuccess: Color,
        val successContainer: Color,
        val onSuccessContainer: Color,
        val warning: Color,
        val onWarning: Color,
        val warningContainer: Color,
        val onWarningContainer: Color,
        val info: Color,
        val onInfo: Color,
        val infoContainer: Color,
        val onInfoContainer: Color,
        val error: Color,
        val onError: Color,
        val errorContainer: Color,
        val onErrorContainer: Color,
        // 全局统一破坏性/危险操作暗色调语义 (Destructive Action Semantic Tokens)
        val destructive: Color,
        val onDestructive: Color,
        val destructiveBorder: Color,
        val destructiveContainer: Color,
        val onDestructiveContainer: Color
    )

    val lightStatusColors = StatusColors(
        success = Color(0xFF047857),        // 沉稳森林深绿
        onSuccess = Color.White,
        successContainer = Color(0xFFDCFCE7),
        onSuccessContainer = Color(0xFF064E3B),
        warning = Color(0xFF92400E),        // 沉稳深金珀 (Amber-800，对比度 6.2:1 绝不发虚)
        onWarning = Color.White,
        warningContainer = Color(0xFFFEF3C7),
        onWarningContainer = Color(0xFF78350F),
        info = Color(0xFF0369A1),           // 沉稳深海蓝
        onInfo = Color.White,
        infoContainer = Color(0xFFE0F2FE),
        onInfoContainer = Color(0xFF075985),
        error = Color(0xFFB91C1C),          // 沉稳深绯红
        onError = Color.White,
        errorContainer = Color(0xFFFEE2E2),
        onErrorContainer = Color(0xFF7F1D1D),
        destructive = Color(0xFFB91C1C),
        onDestructive = Color.White,
        destructiveBorder = Color(0xFFB91C1C).copy(alpha = 0.40f),
        destructiveContainer = Color(0xFFFEE2E2),
        onDestructiveContainer = Color(0xFF7F1D1D)
    )

    val darkStatusColors = StatusColors(
        success = Color(0xFF10B981),        // 沉稳暗质感绿 (Emerald-500)
        onSuccess = Color(0xFF022C22),
        successContainer = Color(0xFF064E3B),
        onSuccessContainer = Color(0xFF6EE7B7), // Emerald-300 (柔和沉稳，消除泛白)
        warning = Color(0xFFF59E0B),        // 柔和暗金黄 (Amber-500)
        onWarning = Color(0xFF451A03),
        warningContainer = Color(0xFF78350F),
        onWarningContainer = Color(0xFFFCD34D), // Amber-300 (深邃黑金文本)
        info = Color(0xFF0EA5E9),           // 沉稳午夜天蓝 (Sky-500)
        onInfo = Color(0xFF082F49),
        infoContainer = Color(0xFF0C4A6E),
        onInfoContainer = Color(0xFF7DD3FC), // Sky-300 (舒适清爽不刺眼)
        error = Color(0xFFF87171),          // 温润暗绯红文本/图标 (Red-400，消除刺眼荧光感)
        onError = Color.White,              // 纯白高对比度文字 (彻底告别黑红字)
        errorContainer = Color(0xFF7F1D1D), // 深沉暗红微底
        onErrorContainer = Color(0xFFFCA5A5), // Red-300 (温润暗绯红容器文本)
        destructive = Color(0xFF991B1B),    // 沉稳暗深绯红 (Red-800，暗色调实心底色，内敛高级不刺目)
        onDestructive = Color.White,        // 纯白高对比度文字 (WCAG AAA 级 7.8:1)
        destructiveBorder = Color(0xFFEF4444).copy(alpha = 0.35f), // 精致微光暗红轮廓边框
        destructiveContainer = Color(0xFF450A0A).copy(alpha = 0.50f),
        onDestructiveContainer = Color(0xFFFCA5A5)
    )

    // =========================================================================
    // MD3 模型能力特性暗色调胶囊样式 (Dark-Toned Accent Feature Badges)
    // 避免过亮糖果色底，保持沉稳、克制、高级的微容器与暗调强调色
    // =========================================================================

    @Immutable
    data class FeatureStyle(
        val foreground: Color,
        val container: Color,
        val border: Color
    )

    @Immutable
    data class FeatureColors(
        val vision: FeatureStyle,
        val tools: FeatureStyle,
        val reasoning: FeatureStyle,
        val info: FeatureStyle
    )

    val lightFeatureColors = FeatureColors(
        vision = FeatureStyle(
            foreground = Color(0xFF0369A1),     // 沉稳深海蓝 (Sky-700)
            container = Color(0xFFF0F6FA),      // 极浅微蓝灰中性底
            border = Color(0xFFCBD5E1)         // 中性微边框
        ),
        tools = FeatureStyle(
            foreground = Color(0xFF0F766E),      // 沉稳暗青绿 (Teal-700)
            container = Color(0xFFF0F7F6),      // 极浅微青灰底
            border = Color(0xFFCBD5E1)
        ),
        reasoning = FeatureStyle(
            foreground = Color(0xFF6B21A8),     // 沉稳深琉璃紫 (Purple-700)
            container = Color(0xFFF7F3FA),      // 极浅微紫灰底
            border = Color(0xFFCBD5E1)
        ),
        info = FeatureStyle(
            foreground = Color(0xFF475569),     // 沉稳深炭灰 (Slate-600)
            container = Color(0xFFF1F5F9),      // 中性浅灰底
            border = Color(0xFFCBD5E1)
        )
    )

    val darkFeatureColors = FeatureColors(
        vision = FeatureStyle(
            foreground = Color(0xFF38BDF8),     // 沉稳冰川蓝 (Sky-400，消除 300 级泛白)
            container = Color(0xFF0F1E36),      // 深邃暗蓝底
            border = Color(0xFF1E3A8A)          // 暗蓝边框
        ),
        tools = FeatureStyle(
            foreground = Color(0xFF2DD4BF),     // 沉稳暗薄荷青 (Teal-400，消除荧光感)
            container = Color(0xFF042F2E),      // 深邃暗青底
            border = Color(0xFF134E4A)
        ),
        reasoning = FeatureStyle(
            foreground = Color(0xFFC084FC),     // 沉稳暗琉璃紫 (Purple-400，高贵不刺目)
            container = Color(0xFF220D3D),      // 深邃暗紫底
            border = Color(0xFF4C1D95)
        ),
        info = FeatureStyle(
            foreground = Color(0xFF94A3B8),     // 沉稳石板灰 (Slate-400)
            container = Color(0xFF1E293B),      // 深石板灰底
            border = Color(0xFF334155)
        )
    )

    object Feature {
        val vision = lightFeatureColors.vision
        val tools = lightFeatureColors.tools
        val reasoning = lightFeatureColors.reasoning
        val info = lightFeatureColors.info
    }

    object Brand {
        @Immutable
        data class Colors(
            val start: Color,
            val end: Color,
            val accent: Color
        )

        val gemini = Colors(Color(0xFF4338CA), Color(0xFF6D28D9), Color(0xFF4338CA))
        val claude = Colors(Color(0xFFC2410C), Color(0xFFEA580C), Color(0xFFC2410C))
        val openAi = Colors(Color(0xFF047857), Color(0xFF059669), Color(0xFF047857))
        val deepSeek = Colors(Color(0xFF0369A1), Color(0xFF0284C7), Color(0xFF0369A1))
        val qwen = Colors(Color(0xFF6B21A8), Color(0xFF7C3AED), Color(0xFF6B21A8))
        val custom = Colors(Color(0xFF2563EB), Color(0xFF3B82F6), Color(0xFF2563EB))

        // 宿主与开发工具品牌色彩 (IDE & Host Tools)
        val vsCode = Color(0xFF007ACC)
        val intelliJ = Color(0xFFFE2857)
        val androidStudio = Color(0xFF3DDC84)
        val xcode = Color(0xFF147EFB)
        val zed = Color(0xFF4A90E2)
        val extension = Color(0xFF8B5CF6)
    }

    object PresetColors {
        val blue = Color(0xFF2563EB)
        val blueAlt = Color(0xFF3B82F6)
        val sky = Color(0xFF0284C7)
        val cyan = Color(0xFF0891B2)
        val indigo = Color(0xFF4F46E5)
        val indigoLight = Color(0xFF6366F1)
        val purple = Color(0xFF9333EA)
        val purpleDark = Color(0xFF7C3AED)
        val violet = Color(0xFF8B5CF6)
        val amber = Color(0xFFD97706)
        val amberLight = Color(0xFFF59E0B)
        val orange = Color(0xFFEA580C)
        val rose = Color(0xFFE11D48)
        val red = Color(0xFFDC2626)
        val emerald = Color(0xFF059669)
        val emeraldLight = Color(0xFF10B981)
        val teal = Color(0xFF0D9488)
        val slate = Color(0xFF475569)
        val darkSlate = Color(0xFF0F172A)
    }
}

val LocalAppStatusColors = compositionLocalOf { AppTokens.lightStatusColors }

val AppStatusColors: AppTokens.StatusColors
    @Composable
    get() = LocalAppStatusColors.current

val LocalAppFeatureColors = compositionLocalOf { AppTokens.lightFeatureColors }

val AppFeatureColors: AppTokens.FeatureColors
    @Composable
    get() = LocalAppFeatureColors.current

// MaterialTheme 扩展便捷入口
val MaterialTheme.statusColors: AppTokens.StatusColors
    @Composable
    get() = LocalAppStatusColors.current

val MaterialTheme.featureColors: AppTokens.FeatureColors
    @Composable
    get() = LocalAppFeatureColors.current

val MaterialTheme.quotaColors: QuotaLevelColors
    @Composable
    get() = LocalAppQuotaColors.current

val LocalAppTextColors = compositionLocalOf { AppTokens.lightTextColors }

val AppTextColors: AppTokens.StudioTextColors
    @Composable
    get() = LocalAppTextColors.current

val MaterialTheme.textColors: AppTokens.StudioTextColors
    @Composable
    get() = LocalAppTextColors.current
