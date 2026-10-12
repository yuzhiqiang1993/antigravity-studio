package com.yuzhiqiang.antigravity.ui.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.account.AccountProChannelTier
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.host.HostType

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

val LocalAppQuotaColors = compositionLocalOf { StudioThemeColors.lightQuotaColors }

/**
 * 暗色系强调色徽章样式 (Dark-Toned Accent Badge Style)
 */
@Immutable
data class BadgeStyle(
    val bg: Color,
    val text: Color,
    val border: Color = Color.Transparent,
    val dot: Color = text,
    val brush: Brush? = null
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
            AccountTier.PRO -> proStandardBadge(isDark)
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
     * 商业直接付费 Pro 徽章（高贵皇家紫晶微渐变 + 晶莹细微边框，质感尊贵高级）
     */
    @Composable
    fun proPaidBadge(isDark: Boolean = MaterialTheme.isDark): BadgeStyle {
        return if (isDark) {
            BadgeStyle(
                bg = Color(0xFF2E1065).copy(alpha = 0.85f),
                text = Color(0xFFFAF5FF),
                border = Color(0xFFC084FC).copy(alpha = 0.45f),
                brush = Brush.horizontalGradient(
                    listOf(
                        Color(0xFF3B0764).copy(alpha = 0.90f),
                        Color(0xFF581C87).copy(alpha = 0.85f)
                    )
                )
            )
        } else {
            BadgeStyle(
                bg = Color(0xFFF3E8FF),
                text = Color(0xFF6B21A8),
                border = Color(0xFFA855F7).copy(alpha = 0.45f),
                brush = Brush.horizontalGradient(
                    listOf(
                        Color(0xFFF5F3FF),
                        Color(0xFFEDE9FE)
                    )
                )
            )
        }
    }

    /**
     * 其他非直接付费 / 促销赠送 / 渠道受限 Pro 徽章（低调纯粹、克制标准的中性轻微标）
     */
    @Composable
    fun proStandardBadge(isDark: Boolean = MaterialTheme.isDark): BadgeStyle {
        return if (isDark) {
            BadgeStyle(
                bg = Color.White.copy(alpha = 0.06f),
                text = Color(0xFFCBD5E1),
                border = Color.White.copy(alpha = 0.12f)
            )
        } else {
            BadgeStyle(
                bg = Color(0xFFF1F5F9),
                text = Color(0xFF475569),
                border = Color(0xFFCBD5E1).copy(alpha = 0.60f)
            )
        }
    }

    /**
     * 促销赠送过渡期 Pro 徽章（重定向至标准克制 Pro 样式）
     */
    @Composable
    fun proExpiringBadge(isDark: Boolean = MaterialTheme.isDark): BadgeStyle = proStandardBadge(isDark)

    /**
     * 渠道受限 Pro 徽章（重定向至标准克制 Pro 样式）
     */
    @Composable
    fun proGeminiOnlyBadge(isDark: Boolean = MaterialTheme.isDark): BadgeStyle = proStandardBadge(isDark)

    /**
     * 渠道细分徽章综合路由
     */
    @Composable
    fun proChannelBadge(
        channelTier: AccountProChannelTier,
        isDark: Boolean = MaterialTheme.isDark
    ): BadgeStyle {
        return when (channelTier) {
            AccountProChannelTier.COMMERCIAL_PAID -> proPaidBadge(isDark)
            AccountProChannelTier.PROMO_EXPIRING -> proStandardBadge(isDark)
            AccountProChannelTier.PROMO_GEMINI_ONLY -> proStandardBadge(isDark)
            AccountProChannelTier.FREE -> tierBadge(AccountTier.FREE, isDark)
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
     * 宿主让位/挂起状态徽章 (支持区分：良性待命中、额度告急、官方限流)
     */
    @Composable
    fun suspendedBadge(
        label: String? = null,
        isDark: Boolean = MaterialTheme.isDark
    ): BadgeStyle {
        val status = MaterialTheme.statusColors
        return when {
            label == "待命中" || label == "Standby" -> BadgeStyle(
                bg = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.65f else 0.85f),
                text = MaterialTheme.colorScheme.onSurfaceVariant,
                border = MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.45f else 0.35f)
            )
            label == "官方限流" || label == "Rate Limited" -> BadgeStyle(
                bg = status.errorContainer.copy(alpha = if (isDark) 0.50f else 0.65f),
                text = status.onErrorContainer,
                border = status.error.copy(alpha = if (isDark) 0.45f else 0.35f)
            )
            else -> BadgeStyle(
                bg = status.warningContainer.copy(alpha = if (isDark) 0.50f else 0.70f),
                text = status.onWarningContainer,
                border = status.warning.copy(alpha = if (isDark) 0.45f else 0.35f)
            )
        }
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
}

/**
 * 拓扑大盘宿主专属光缆与流光球色彩规范 (HostTopologyColors)
 * 赋予四大宿主（APP / EXTENSION / CLI / IDE）独立的主色调、回传响应色调、思考聚能光环与待机虚线
 */
@Immutable
data class HostTopologyColors(
    /** 发流穿透期光缆主管道颜色（从左到右） */
    val forwardPipe: Color,
    /** 发流穿透期微柔光外晕 */
    val forwardGlow: Color,
    /** 发流穿透期高能流光球粒子颜色 */
    val forwardBall: Color,
    /** 模型思考期端点聚能呼吸光环色 */
    val thinking: Color,
    /** 响应回传期光缆主管道颜色（从右到左） */
    val returnPipe: Color,
    /** 响应回传期微柔光外晕 */
    val returnGlow: Color,
    /** 响应回传期高能流光球粒子颜色 */
    val returnBall: Color,
    /** 该宿主静息时的底层占位虚线颜色 */
    val passiveDash: Color
)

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

    // =========================================================================
    // 2. 底槽、面板与边框色
    // =========================================================================
    val TrackLight = Color(0xFFE2E8F0)
    val TrackDark = Color(0xFF334155)

    val InnerCardDark = Color(0xFF1E293B)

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

    // 文字色彩 (方案 A 科技石板黑体系：全面达到 WCAG AAA/AA 级高对比度)
    val TextMuted = Color(0xFF475569)       // Slate-600 (7.1:1 扎实辅助文本，浅色模式默认)
    val TextPlaceholder = Color(0xFF94A3B8) // Slate-400 (仅限占位提示)

    val IconMuted = Color(0xFF64748B)         // Slate-500 (次要/禁用状态图标与未选中态)

    /**
     * 高对比度分级文字色彩自适应快捷获取 (基于明暗主题，绝不发灰发虚)
     */
    fun textPrimary(isDark: Boolean): Color = if (isDark) AppTokens.darkTextColors.primary else AppTokens.lightTextColors.primary
    fun textSecondary(isDark: Boolean): Color = if (isDark) AppTokens.darkTextColors.secondary else AppTokens.lightTextColors.secondary
    fun textTertiary(isDark: Boolean): Color = if (isDark) AppTokens.darkTextColors.tertiary else AppTokens.lightTextColors.tertiary
    fun textMuted(isDark: Boolean): Color = if (isDark) AppTokens.darkTextColors.muted else AppTokens.lightTextColors.muted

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

    /**
     * 根据模型名称推导品牌色（用于拓扑卡片文字、边框等视觉区分）
     */
    fun modelBrandColor(modelName: String, isDark: Boolean): Color {
        val lower = modelName.lowercase()
        return when {
            lower.contains("gemini") -> geminiModelColor(isDark)
            lower.contains("claude") -> claudeModelColor(isDark)
            lower.contains("gpt") -> if (isDark) Color(0xFF34D399) else Color(0xFF059669)           // OpenAI Green
            lower.contains("deepseek") -> if (isDark) Color(0xFF818CF8) else Color(0xFF4F46E5)    // DeepSeek Indigo
            lower.contains("qwen") || lower.contains("通义")
                -> if (isDark) Color(0xFFC084FC) else Color(0xFF7C3AED)                            // Qwen Purple
            lower.contains("llama") || lower.contains("meta")
                -> if (isDark) Color(0xFF38BDF8) else Color(0xFF0284C7)                            // Meta Sky Blue
            else -> if (isDark) Color(0xFF94A3B8) else Color(0xFF64748B)                           // Neutral Slate
        }
    }

    /**
     * Gemini 模型专属代表色（科技蓝）
     */
    fun geminiModelColor(isDark: Boolean): Color =
        if (isDark) Color(0xFF60A5FA) else Color(0xFF2563EB)

    /**
     * Claude 模型专属代表色（琥珀金）
     */
    fun claudeModelColor(isDark: Boolean): Color =
        if (isDark) Color(0xFFFBBF24) else Color(0xFFD97706)

    /**
     * 计算比当前主题色更深一个层次的流光颜色。
     * - 浅色模式下：底色为浅白/浅面板底，对主题色做约 30% 加深压暗处理 (0.70x)，
     *   在浅底上呈现为对比鲜明、深邃凝聚的高级流光线；
     * - 深色模式下：底色为暗黑底，保持纯正饱满的高亮主题色，确保在黑底上具备通透高能的可见度。
     */
    fun deeperServingStreamerColor(primary: Color, isDark: Boolean): Color {
        return if (isDark) {
            primary
        } else {
            Color(
                red = (primary.red * 0.70f).coerceIn(0f, 1f),
                green = (primary.green * 0.70f).coerceIn(0f, 1f),
                blue = (primary.blue * 0.70f).coerceIn(0f, 1f),
                alpha = 1.0f
            )
        }
    }

    /**
     * 会话中服务态静态边框规范：完全跟随当前主题色。
     */
    fun servingBorderColor(
        themePrimary: Color,
        isDark: Boolean
    ): Color = themePrimary

    /**
     * 兼容历史模型品牌边框色解析函数。
     */
    fun servingModelBorderColor(
        modelFamily: String?,
        isDark: Boolean,
        fallbackColor: Color
    ): Color {
        val family = modelFamily?.lowercase()?.trim() ?: return fallbackColor
        return when {
            family.contains("gemini") -> geminiModelColor(isDark)
            family.contains("claude") || family == "mixed" -> claudeModelColor(isDark)
            else -> fallbackColor
        }
    }

    /**
     * 会话中服务态跑马灯与边框色彩规范 (ServingGlowColors)
     * 卡片边框完全跟随主题色，跑马线为比主题色更深一个层次的颜色。
     */
    @Immutable
    data class ServingGlowColors(
        val headBeam: Color,
        val tailBeam: Color,
        val baseBorder: Color,
        val breathingGlow: Color
    )

    fun servingGlowColors(
        isDark: Boolean,
        defaultPrimary: Color,
        defaultTertiary: Color = defaultPrimary.copy(alpha = 0.55f)
    ): ServingGlowColors {
        val deeperStreamer = deeperServingStreamerColor(defaultPrimary, isDark)
        return ServingGlowColors(
            headBeam = deeperStreamer,
            tailBeam = defaultPrimary.copy(alpha = 0.55f),
            baseBorder = defaultPrimary,
            breathingGlow = defaultPrimary
        )
    }

    fun servingGlowColors(
        modelFamily: String?,
        isDark: Boolean,
        defaultPrimary: Color,
        defaultTertiary: Color
    ): ServingGlowColors = servingGlowColors(isDark, defaultPrimary, defaultTertiary)

    /**
     * 宿主官方品牌基准色（用于宿主卡片图标、文字强调等，在明暗主题下均具备高对比度）
     */
    fun hostBrandColor(hostType: HostType, isDark: Boolean): Color {
        return when (hostType) {
            HostType.APP -> if (isDark) Color(0xFF60A5FA) else Color(0xFF2563EB)
            HostType.EXTENSION -> if (isDark) Color(0xFFA855F7) else Color(0xFF7C3AED)
            HostType.CLI -> if (isDark) Color(0xFF34D399) else Color(0xFF059669)
            HostType.IDE -> if (isDark) Color(0xFFFB923C) else Color(0xFFEA580C)
        }
    }

    /**
     * 获取指定宿主的拓扑大盘光缆与流光球色彩配置
     *
     * 色彩设计原则（四分独立大色系，杜绝近色混淆）：
     * 1. APP (Antigravity 2.0)：经典科技蓝 (Blue)，发流 60A5FA/2563EB，回传 柔光冰蓝 93C5FD/1D4ED8；
     * 2. EXTENSION (VS Code 插件)：炫彩亮紫 (Purple/Violet)，发流 A855F7/7C3AED，回传 极光亮紫 C084FC/6D28D9；
     * 3. CLI (命令行终端)：极客终端绿 (Emerald)，发流 34D399/059669，回传 极光薄荷 6EE7B7/047857；
     * 4. IDE (核心 IDE)：活力暖橙 (Orange)，发流 FB923C/EA580C，回传 晨曦暖橙 FDBA74/C2410C。
     */
    fun hostTopologyColors(hostType: HostType?, isDark: Boolean): HostTopologyColors {
        return when (hostType) {
            HostType.APP -> if (isDark) {
                HostTopologyColors(
                    forwardPipe = Color(0xFF60A5FA),
                    forwardGlow = Color(0xFF60A5FA).copy(alpha = 0.35f),
                    forwardBall = Color(0xFF60A5FA),
                    thinking = Color(0xFF60A5FA),
                    returnPipe = Color(0xFF93C5FD),
                    returnGlow = Color(0xFF93C5FD).copy(alpha = 0.35f),
                    returnBall = Color(0xFF93C5FD),
                    passiveDash = Color(0xFF60A5FA).copy(alpha = 0.48f)
                )
            } else {
                HostTopologyColors(
                    forwardPipe = Color(0xFF2563EB),
                    forwardGlow = Color(0xFF2563EB).copy(alpha = 0.25f),
                    forwardBall = Color(0xFF2563EB),
                    thinking = Color(0xFF2563EB),
                    returnPipe = Color(0xFF1D4ED8),
                    returnGlow = Color(0xFF1D4ED8).copy(alpha = 0.25f),
                    returnBall = Color(0xFF1D4ED8),
                    passiveDash = Color(0xFF2563EB).copy(alpha = 0.52f)
                )
            }

            HostType.EXTENSION -> if (isDark) {
                HostTopologyColors(
                    forwardPipe = Color(0xFFA855F7),
                    forwardGlow = Color(0xFFA855F7).copy(alpha = 0.35f),
                    forwardBall = Color(0xFFA855F7),
                    thinking = Color(0xFFA855F7),
                    returnPipe = Color(0xFFC084FC),
                    returnGlow = Color(0xFFC084FC).copy(alpha = 0.35f),
                    returnBall = Color(0xFFC084FC),
                    passiveDash = Color(0xFFA855F7).copy(alpha = 0.48f)
                )
            } else {
                HostTopologyColors(
                    forwardPipe = Color(0xFF7C3AED),
                    forwardGlow = Color(0xFF7C3AED).copy(alpha = 0.25f),
                    forwardBall = Color(0xFF7C3AED),
                    thinking = Color(0xFF7C3AED),
                    returnPipe = Color(0xFF6D28D9),
                    returnGlow = Color(0xFF6D28D9).copy(alpha = 0.25f),
                    returnBall = Color(0xFF6D28D9),
                    passiveDash = Color(0xFF7C3AED).copy(alpha = 0.52f)
                )
            }

            HostType.CLI -> if (isDark) {
                HostTopologyColors(
                    forwardPipe = Color(0xFF34D399),
                    forwardGlow = Color(0xFF34D399).copy(alpha = 0.35f),
                    forwardBall = Color(0xFF34D399),
                    thinking = Color(0xFF34D399),
                    returnPipe = Color(0xFF6EE7B7),
                    returnGlow = Color(0xFF6EE7B7).copy(alpha = 0.35f),
                    returnBall = Color(0xFF6EE7B7),
                    passiveDash = Color(0xFF34D399).copy(alpha = 0.48f)
                )
            } else {
                HostTopologyColors(
                    forwardPipe = Color(0xFF059669),
                    forwardGlow = Color(0xFF059669).copy(alpha = 0.25f),
                    forwardBall = Color(0xFF059669),
                    thinking = Color(0xFF059669),
                    returnPipe = Color(0xFF047857),
                    returnGlow = Color(0xFF047857).copy(alpha = 0.25f),
                    returnBall = Color(0xFF047857),
                    passiveDash = Color(0xFF059669).copy(alpha = 0.52f)
                )
            }

            HostType.IDE, null -> if (isDark) {
                HostTopologyColors(
                    forwardPipe = Color(0xFFFB923C),
                    forwardGlow = Color(0xFFFB923C).copy(alpha = 0.35f),
                    forwardBall = Color(0xFFFB923C),
                    thinking = Color(0xFFFB923C),
                    returnPipe = Color(0xFFFDBA74),
                    returnGlow = Color(0xFFFDBA74).copy(alpha = 0.35f),
                    returnBall = Color(0xFFFDBA74),
                    passiveDash = Color(0xFFFB923C).copy(alpha = 0.48f)
                )
            } else {
                HostTopologyColors(
                    forwardPipe = Color(0xFFEA580C),
                    forwardGlow = Color(0xFFEA580C).copy(alpha = 0.25f),
                    forwardBall = Color(0xFFEA580C),
                    thinking = Color(0xFFEA580C),
                    returnPipe = Color(0xFFC2410C),
                    returnGlow = Color(0xFFC2410C).copy(alpha = 0.25f),
                    returnBall = Color(0xFFC2410C),
                    passiveDash = Color(0xFFEA580C).copy(alpha = 0.52f)
                )
            }
        }
    }
}

/**
 * Antigravity Studio 原生设计规范令牌 (StudioDesignTokens)
 * 严格遵循 Material Design 3 与跨模块 7 级统一排版规范，消灭模块间割裂与极小字号
 */
object StudioDesignTokens {
    object TextSize {
        val pageTitle = 24.sp      // L1 页面标题 (MD3 Title Large / Headline Small)
        val sectionTitle = 18.sp   // L2 分区/弹窗标题
        val cardTitle = 15.sp      // L3 卡片主标题 (全 App 统一为 15sp，消灭模块间撕裂)
        val bodyPrimary = 14.sp    // L4 标准主要正文
        val body = 14.sp           // L4 兼容旧代码标准正文 (14sp)
        val bodySecondary = 12.sp  // L5 次要辅助正文 (收拢至 12sp，消除与 14sp/15sp 的黏连)
        val bodySmall = 12.sp      // L5 兼容旧代码次级正文 (12sp)
        val label = 12.sp          // L6 交互标签/按钮 (MD3 Label Medium)
        val micro = 11.sp          // L7 微型徽章/代码/时间 (MD3 Label Small)
        val badge = 11.sp          // L7 兼容旧代码徽章 (11sp)
        val caption = 11.sp        // L7 兼容旧代码说明 (11sp)
        val resetCountdown = 11.sp // L7 兼容旧代码倒计时 (11sp)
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
        val checkboxSize = 16.dp         // 纯偶数 16dp
        val avatarDotSize = 8.dp         // 纯偶数 8dp
    }

    object CornerRadius {
        val xs = 4.dp
        val sm = 6.dp
        val md = 8.dp
        val card = 12.dp
        val pill = 1000.dp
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
