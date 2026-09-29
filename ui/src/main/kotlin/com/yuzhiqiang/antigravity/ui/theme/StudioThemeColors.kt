package com.yuzhiqiang.antigravity.ui.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus

/**
 * 独立的配额进度条暗色调色彩体系 (Independent Dark-Toned Quota Palette)
 * 严格按照高质感、沉稳不刺眼的暗色调设计：
 * - 额度健康 (>= 50%) -> 沉稳森林绿 / 暗翡翠绿 (Dark Forest Green)
 * - 额度紧张 (20% ~ 49%) -> 沉稳暗琥珀 / 焦糖金 (Dark Amber / Muted Gold)
 * - 额度即将用尽 (< 20%) -> 沉稳深绯红 / 暗酒红 (Dark Crimson / Muted Red)
 */
@Immutable
data class QuotaLevelStyle(
    val main: Color,           // 进度条/圆环主色 (沉稳暗色调)
    val onMain: Color,         // 主色上的文字
    val container: Color,      // 徽章与底槽容器色
    val onContainer: Color     // 容器文本与图标
)

/**
 * 完整配额健康度色彩集
 */
@Immutable
data class QuotaLevelColors(
    val full: QuotaLevelStyle,     // 健康 (>=50%)
    val good: QuotaLevelStyle,     // 良好 (>=50% 兼容别名)
    val warning: QuotaLevelStyle,  // 紧张提示 (20%~49%)
    val critical: QuotaLevelStyle  // 告警 (<20%)
)

val LocalAppQuotaColors = compositionLocalOf<QuotaLevelColors> { StudioThemeColors.lightQuotaColors }

/**
 * 暗色系强调色徽章样式 (Dark-Toned Accent Badge Style)
 */
@Immutable
data class BadgeStyle(
    val bg: Color,
    val text: Color,
    val border: Color = Color.Transparent,
    val dot: Color = text
)

/**
 * 强调色徽章样式 (Accent Badge Style - 严格呼应当前主题的主色与辅助色)
 */
object StudioBadgeColors {
    /**
     * 账号等级徽章 (Pro, Ultra, Enterprise, Free)
     * 严格消费当前主题的强调色 (Primary / Tertiary / SurfaceVariant) 产生同频呼应
     */
    @Composable
    fun tierBadge(tier: AccountTier, isDark: Boolean = MaterialTheme.isDark): BadgeStyle {
        return when (tier) {
            AccountTier.ULTRA -> BadgeStyle(
                bg = MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = if (isDark) 0.65f else 0.85f),
                text = MaterialTheme.colorScheme.onTertiaryContainer,
                border = MaterialTheme.colorScheme.tertiary.copy(alpha = if (isDark) 0.40f else 0.25f)
            )
            AccountTier.PRO -> BadgeStyle(
                bg = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.65f else 0.85f),
                text = MaterialTheme.colorScheme.onPrimaryContainer,
                border = MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.40f else 0.25f)
            )
            AccountTier.ENTERPRISE -> BadgeStyle(
                bg = MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.20f else 0.12f),
                text = MaterialTheme.colorScheme.primary,
                border = MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.45f else 0.30f)
            )
            AccountTier.FREE -> BadgeStyle(
                bg = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.40f else 0.65f),
                text = MaterialTheme.colorScheme.onSurfaceVariant,
                border = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.40f)
            )
        }
    }

    /**
     * 宿主环境激活徽章 (IDE, App & CLI, DualActive)
     */
    @Composable
    fun hostBadge(
        isDualActive: Boolean,
        isIdeActive: Boolean,
        isDark: Boolean = MaterialTheme.isDark
    ): BadgeStyle {
        val status = MaterialTheme.statusColors
        return when {
            isDualActive -> BadgeStyle(
                bg = status.successContainer.copy(alpha = if (isDark) 0.55f else 0.70f),
                text = status.onSuccessContainer,
                border = status.success.copy(alpha = if (isDark) 0.45f else 0.30f)
            )
            isIdeActive -> BadgeStyle(
                bg = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.65f else 0.85f),
                text = MaterialTheme.colorScheme.onPrimaryContainer,
                border = MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.40f else 0.25f)
            )
            else -> BadgeStyle(
                bg = MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = if (isDark) 0.65f else 0.85f),
                text = MaterialTheme.colorScheme.onTertiaryContainer,
                border = MaterialTheme.colorScheme.tertiary.copy(alpha = if (isDark) 0.40f else 0.25f)
            )
        }
    }

    /**
     * 宿主挂起状态徽章 (宿主账号因额度不足被接力代跑 - 琥珀橙黄)
     */
    @Composable
    fun suspendedBadge(isDark: Boolean = MaterialTheme.isDark): BadgeStyle {
        val status = MaterialTheme.statusColors
        return BadgeStyle(
            bg = status.warningContainer.copy(alpha = if (isDark) 0.50f else 0.70f),
            text = status.onWarningContainer,
            border = status.warning.copy(alpha = if (isDark) 0.45f else 0.35f)
        )
    }

    /**
     * 接力中服务徽章 (接力账号处于接力中状态 - 绿色)
     */
    @Composable
    fun relayServingBadge(isDark: Boolean = MaterialTheme.isDark): BadgeStyle {
        val status = MaterialTheme.statusColors
        return BadgeStyle(
            bg = status.successContainer.copy(alpha = if (isDark) 0.55f else 0.70f),
            text = status.onSuccessContainer,
            border = status.success.copy(alpha = if (isDark) 0.45f else 0.35f)
        )
    }

    /**
     * Gemini 模型族接力徽章 (蓝紫强调色)
     */
    @Composable
    fun geminiRelayBadge(isDark: Boolean = MaterialTheme.isDark): BadgeStyle {
        return BadgeStyle(
            bg = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.55f else 0.70f),
            text = MaterialTheme.colorScheme.primary,
            border = MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.40f else 0.25f)
        )
    }

    /**
     * Claude 模型族接力徽章 (暖橙/琥珀色)
     */
    @Composable
    fun claudeRelayBadge(isDark: Boolean = MaterialTheme.isDark): BadgeStyle {
        return BadgeStyle(
            bg = if (isDark) Color(0x33D97706) else Color(0x1AD97706),
            text = if (isDark) Color(0xFFFBBF24) else Color(0xFFD97706),
            border = if (isDark) Color(0x66F59E0B) else Color(0x40D97706)
        )
    }

    /**
     * 待命候补徽章 (接力账号处于待命状态 - 灰色)
     */
    @Composable
    fun relayStandbyBadge(isDark: Boolean = MaterialTheme.isDark): BadgeStyle {
        return BadgeStyle(
            bg = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.40f else 0.60f),
            text = MaterialTheme.colorScheme.onSurfaceVariant,
            border = MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.50f)
        )
    }

    /**
     * 账号异常/受限徽章 (403 受限、凭据失效、探测异常等 - 沉稳绯红)
     */
    @Composable
    fun errorBadge(isDark: Boolean = MaterialTheme.isDark): BadgeStyle {
        val status = MaterialTheme.statusColors
        return BadgeStyle(
            bg = status.errorContainer.copy(alpha = if (isDark) 0.55f else 0.75f),
            text = status.onErrorContainer,
            border = status.error.copy(alpha = if (isDark) 0.50f else 0.35f)
        )
    }

    /**
     * 开发者模式紧迫性得分微徽章 (Debug 专用，分梯队自适应质感配色)
     */
    @Composable
    fun debugUrgencyBadge(
        tier: com.yuzhiqiang.antigravity.domain.model.quota.AccountUrgencyDiagnosis.UrgencyTier = com.yuzhiqiang.antigravity.domain.model.quota.AccountUrgencyDiagnosis.UrgencyTier.NORMAL,
        isDark: Boolean = MaterialTheme.isDark
    ): BadgeStyle {
        return when (tier) {
            com.yuzhiqiang.antigravity.domain.model.quota.AccountUrgencyDiagnosis.UrgencyTier.WEEKLY_URGENT -> BadgeStyle(
                bg = if (isDark) Color(0x2ECA8A04) else Color(0x18F59E0B),
                text = if (isDark) Color(0xFFFBBF24) else Color(0xFFB45309),
                border = if (isDark) Color(0x59F59E0B) else Color(0x3DF59E0B)
            )
            com.yuzhiqiang.antigravity.domain.model.quota.AccountUrgencyDiagnosis.UrgencyTier.FIVE_HOUR_SPRINT -> BadgeStyle(
                bg = if (isDark) Color(0x260284C7) else Color(0x140284C7),
                text = if (isDark) Color(0xFF38BDF8) else Color(0xFF0284C7),
                border = if (isDark) Color(0x590EA5E9) else Color(0x330284C7)
            )
            com.yuzhiqiang.antigravity.domain.model.quota.AccountUrgencyDiagnosis.UrgencyTier.NORMAL -> BadgeStyle(
                bg = if (isDark) Color(0x1F64748B) else Color(0x0F64748B),
                text = if (isDark) Color(0xFF94A3B8) else Color(0xFF64748B),
                border = if (isDark) Color(0x4064748B) else Color(0x2664748B)
            )
            com.yuzhiqiang.antigravity.domain.model.quota.AccountUrgencyDiagnosis.UrgencyTier.NEAR_DEATH -> BadgeStyle(
                bg = if (isDark) Color(0x26EF4444) else Color(0x14EF4444),
                text = if (isDark) Color(0xFFF87171) else Color(0xFFDC2626),
                border = if (isDark) Color(0x59EF4444) else Color(0x33EF4444)
            )
        }
    }

    /**
     * 开发者模式配额容量与价值微徽章 (Debug 专用，蓝青精致高对比配色)
     */
    @Composable
    fun debugCapacityBadge(
        isDark: Boolean = MaterialTheme.isDark
    ): BadgeStyle {
        return BadgeStyle(
            bg = if (isDark) Color(0x1F38BDF8) else Color(0x120284C7),
            text = if (isDark) Color(0xFF38BDF8) else Color(0xFF0369A1),
            border = if (isDark) Color(0x4038BDF8) else Color(0x2E0284C7)
        )
    }
}

/**
 * Antigravity Studio 原生设计系统的色彩规范 (StudioThemeColors)
 * 进度条与徽章拥有独立的暗色调色彩体系，不随主题主色干扰
 */
object StudioThemeColors {

    // =========================================================================
    // 1. 独立配额健康度暗色调色彩体系 (严格与 AppTokens.StatusColors 同源映射)
    // =========================================================================

    val lightQuotaColors = run {
        val s = AppTokens.lightStatusColors
        val healthGreen = QuotaLevelStyle(
            main = s.success,
            onMain = s.onSuccess,
            container = s.successContainer,
            onContainer = s.onSuccessContainer
        )
        QuotaLevelColors(
            full = healthGreen,
            good = healthGreen,
            warning = QuotaLevelStyle(
                main = s.warning,
                onMain = s.onWarning,
                container = s.warningContainer,
                onContainer = s.onWarningContainer
            ),
            critical = QuotaLevelStyle(
                main = s.error,
                onMain = s.onError,
                container = s.errorContainer,
                onContainer = s.onErrorContainer
            )
        )
    }

    val darkQuotaColors = run {
        val s = AppTokens.darkStatusColors
        val healthGreen = QuotaLevelStyle(
            main = s.success,
            onMain = s.onSuccess,
            container = s.successContainer,
            onContainer = s.onSuccessContainer
        )
        QuotaLevelColors(
            full = healthGreen,
            good = healthGreen,
            warning = QuotaLevelStyle(
                main = s.warning,
                onMain = s.onWarning,
                container = s.warningContainer,
                onContainer = s.onWarningContainer
            ),
            critical = QuotaLevelStyle(
                main = s.error,
                onMain = s.onError,
                container = s.errorContainer,
                onContainer = s.onErrorContainer
            )
        )
    }

    // 兼容旧代码的便捷别名
    val QuotaLevelFullLight = lightQuotaColors.full.main
    val QuotaLevelGoodLight = lightQuotaColors.good.main
    val QuotaLevelWarningLight = lightQuotaColors.warning.main
    val QuotaLevelCriticalLight = lightQuotaColors.critical.main

    val QuotaLevelFullDark = darkQuotaColors.full.main
    val QuotaLevelGoodDark = darkQuotaColors.good.main
    val QuotaLevelWarningDark = darkQuotaColors.warning.main
    val QuotaLevelCriticalDark = darkQuotaColors.critical.main

    val QuotaLevelFull = QuotaLevelFullLight
    val QuotaLevelGood = QuotaLevelGoodLight
    val QuotaLevelWarning = QuotaLevelWarningLight
    val QuotaLevelCritical = QuotaLevelCriticalLight

    val QuotaHealthy = QuotaLevelFullLight
    val QuotaWarning = QuotaLevelWarningLight
    val QuotaCritical = QuotaLevelCriticalLight

    // =========================================================================
    // 2. 底槽、面板与边框色
    // =========================================================================
    val TrackLight = Color(0xFFE2E8F0)
    val TrackDark = Color(0xFF334155)

    val InnerCardLight = Color(0xFFF8FAFC)
    val InnerCardDark = Color(0xFF1E293B)

    val BorderCardLight = Color(0xFFE2E8F0)
    val BorderSubtleLight = Color(0xFFEEF2F6)
    val BorderOutlineLight = Color(0xFFCBD5E1) // Slate-300 通用浅色细微轮廓边框

    // 通用微容器与胶囊背景色
    val ContainerPillLight = Color(0xFFF1F3F5)       // 微型切换胶囊浅色底
    val ContainerInputLight = Color(0xFFF8FAFC)      // 输入框浅底 Slate-50
    val ContainerInputHoverLight = Color(0xFFF1F5F9) // 输入框悬停浅灰底 Slate-100
    val ContainerInputDark = Color(0xFF0F172A)       // 输入框暗底 Slate-900

    // 中性灰度边框与状态 (待命候补、次级悬停边框等)
    val NeutralBorderLight = Color(0xFF6B7280) // Gray-500
    val NeutralBorderDark = Color(0xFF9CA3AF)  // Gray-400

    // 导览遮罩卡片文本色彩 (纯白卡片上的高对比度深色文本)
    val TourTextPrimary = Color(0xFF111827)   // Gray-900
    val TourTextSecondary = Color(0xFF4B5563) // Gray-600
    val TourTextMuted = Color(0xFF6B7280)     // Gray-500

    // 悬浮气泡 Tooltip 专用色彩与高亮令牌
    val TooltipDarkBg = Color(0xFF18181B)          // Zinc-900 悬浮窗深黑底
    val HighlightGreen = Color(0xFF10B981)         // Emerald-500 暗翡翠绿高亮 (Token 统计等)
    val HighlightViolet = Color(0xFF8B5CF6)        // Violet-500 经典紫色高亮 (图表切片、扩展宿主)
    val HighlightVioletLight = Color(0xFFA78BFA)   // Violet-400 柔和浅紫高亮 (花费金额高亮)

    // 宿主扩展类型品牌色快捷别名 (对齐 AppTokens.Brand.extension)
    val HostExtension = AppTokens.Brand.extension

    val ActiveBorder = Color(0xFF0284C7)
    val ActiveBgLight = Color(0xFFFFFFFF)

    val CardIdeActiveBorder = Color(0xFF1976D2)
    val CardCliActiveBorder = Color(0xFF5E35B1)
    val CardDualActiveBorder = Color(0xFF00796B)

    // 徽章旧兼容色
    val BadgeUltraBg = Color(0xFF6B21A8)
    val BadgeUltraText = Color(0xFFFFFFFF)
    val BadgeProBg = Color(0xFF1E40AF)
    val BadgeProText = Color(0xFFFFFFFF)
    val BadgeEnterpriseBg = Color(0xFF0369A1)
    val BadgeEnterpriseText = Color(0xFFFFFFFF)
    val BadgeActiveBg = Color(0xFF047857)
    val BadgeActiveText = Color(0xFFFFFFFF)
    val BadgeIdeBg = Color(0xFF0284C7)
    val BadgeIdeText = Color(0xFFFFFFFF)
    val BadgeCliBg = Color(0xFF7C3AED)
    val BadgeCliText = Color(0xFFFFFFFF)
    val BadgeFreeBg = Color(0xFF475569)
    val BadgeFreeText = Color(0xFFFFFFFF)

    // 文字色彩 (方案 A 科技石板黑体系：全面达到 WCAG AAA/AA 级高对比度)
    val TextPrimary = Color(0xFF0F172A)     // Slate-900 (16.5:1 超高对比度)
    val TextSecondary = Color(0xFF334155)   // Slate-700 (9.5:1 饱满石板黑)
    val TextMuted = Color(0xFF475569)       // Slate-600 (7.1:1 扎实辅助文本，拒绝发灰发虚)
    val TextPlaceholder = Color(0xFF94A3B8) // Slate-400 (仅限占位提示)

    val ActionIconDefault = Color(0xFF334155) // Slate-700 (高对比度操作图标，杜绝假禁用态)
    val ActionIconDelete = Color(0xFFB91C1C)  // Red-700 (沉稳绯红删除图标)
    val IconMuted = Color(0xFF64748B)         // Slate-500 (次要/禁用状态图标与未选中态)

    /**
     * 根据百分比与明暗模式计算健康的配额颜色 (独立暗色调体系)
     */
   fun quotaColor(percentage: Int, isDark: Boolean = false): Color {
       val scheme = if (isDark) darkQuotaColors else lightQuotaColors
       return when {
            percentage >= 70 -> scheme.full.main
            percentage >= 30 -> scheme.warning.main
           else             -> scheme.critical.main
       }
   }
}

/**
 * Antigravity Studio 原生设计规范令牌 (StudioDesignTokens)
 * 严格遵循 Material Design 3 偶数与 4dp/8dp 网格体系，严禁奇数与小数
 */
object StudioDesignTokens {
    object TextSize {
        val pageTitle = 24.sp      // MD3 Title Large
        val cardTitle = 14.sp      // MD3 Title Small (纯偶数)
        val body = 12.sp           // MD3 Body Medium (纯偶数)
        val label = 12.sp          // MD3 Label Medium (纯偶数)
        val badge = 10.sp          // MD3 Label Small (纯偶数)
        val caption = 10.sp        // MD3 Caption (纯偶数)
        val resetCountdown = 10.sp // MD3 Mono Micro Text (纯偶数)
    }

    object Sizes {
        val searchFieldWidth = 260.dp
        val searchFieldHeight = 40.dp
        val topButtonHeight = 36.dp
        val topIconButtonSize = 36.dp
        val topIconInnerSize = 18.dp
        val chipHeight = 36.dp
        val cardActionSize = 28.dp
        val cardActionIconSize = 16.dp   // 纯偶数 16dp
        val progressBarHeight = 4.dp     // 纯偶数 4dp
        val checkboxSize = 18.dp         // 纯偶数 18dp
        val avatarDotSize = 8.dp         // 纯偶数 8dp
    }

    object CornerRadius {
        val xs = 4.dp
        val sm = 6.dp
        val md = 8.dp
        val card = 12.dp
        val pill = 999.dp
    }

    object Padding {
        val cardInner = 16.dp            // 纯偶数 16dp
        val innerBlock = 12.dp           // 纯偶数 12dp
        val spaceBetweenRows = 10.dp     // 纯偶数 10dp
        val spaceBetweenColumns = 14.dp  // 纯偶数 14dp
        val topBarHorizontal = 16.dp     // 纯偶数 16dp
        val topBarVertical = 10.dp       // 纯偶数 10dp
    }
}
