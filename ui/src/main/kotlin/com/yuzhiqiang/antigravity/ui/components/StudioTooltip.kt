package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/**
 * StudioTooltip 默认视觉与尺寸令牌：
 * 摆脱原生 PlainTooltip 硬编码 200dp 的狭窄限制，提供桌面端合理的弹性宽度与层级质感。
 */
object StudioTooltipDefaults {
    /** 默认最大宽度：380dp。足够完整单行展示复合状态标签、完整邮箱与主号信息，避免难看的断词孤立换行 */
    val DefaultMaxWidth: Dp = 380.dp

    /** 宽模式最大宽度：480dp。专供长绝对文件路径、复杂多步说明等场景 */
    val WideMaxWidth: Dp = 480.dp

    /** 紧凑模式最大宽度：240dp。适用于短文本或微型操作提示 */
    val CompactMaxWidth: Dp = 240.dp

    /** 最小宽度 */
    val MinWidth: Dp = 32.dp

    /** 内边距：水平 10dp，垂直 6dp，更符合桌面端阅读视线与呼吸感 */
    val ContentPadding: PaddingValues = PaddingValues(horizontal = 10.dp, vertical = 6.dp)

    /** 精致圆角 */
    val Shape: Shape = RoundedCornerShape(7.dp)

    /** 阴影高度 */
    val ShadowElevation: Dp = 4.dp
}

/**
 * 统一的 Material Design 3 桌面端 Tooltip 提示浮层组件：
 * - 宽度弹性自适应内容（短文本自然包裹紧凑，中长文本单行优雅展示，长段落受控折行）；
 * - 具备视口边界自动避让与防遮挡能力；
 * - 桌面端高质感微光边框与层级阴影。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun StudioTooltip(
    text: String?,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    positioning: TooltipAnchorPosition = TooltipAnchorPosition.Above,
    maxWidth: Dp = StudioTooltipDefaults.DefaultMaxWidth,
    minWidth: Dp = StudioTooltipDefaults.MinWidth,
    content: @Composable () -> Unit
) {
    if (text.isNullOrBlank() || !enabled) {
        content()
    } else {
        StudioTooltip(
            tooltip = {
                Text(
                    text = text,
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = 11.5.sp,
                        lineHeight = 16.sp,
                        fontWeight = FontWeight.Medium
                    )
                )
            },
            modifier = modifier,
            enabled = enabled,
            positioning = positioning,
            maxWidth = maxWidth,
            minWidth = minWidth,
            content = content
        )
    }
}

/**
 * 支持自定义 Composable 浮层内容的 StudioTooltip 重载（如带标题、徽章、快捷键标签等富提示）
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun StudioTooltip(
    tooltip: @Composable () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    positioning: TooltipAnchorPosition = TooltipAnchorPosition.Above,
    maxWidth: Dp = StudioTooltipDefaults.DefaultMaxWidth,
    minWidth: Dp = StudioTooltipDefaults.MinWidth,
    shape: Shape = StudioTooltipDefaults.Shape,
    containerColor: Color = MaterialTheme.colorScheme.inverseSurface,
    contentColor: Color = MaterialTheme.colorScheme.inverseOnSurface,
    contentPadding: PaddingValues = StudioTooltipDefaults.ContentPadding,
    content: @Composable () -> Unit
) {
    if (!enabled) {
        content()
    } else {
        TooltipBox(
            positionProvider = TooltipDefaults.rememberTooltipPositionProvider(
                positioning = positioning
            ),
            tooltip = {
                Surface(
                    modifier = Modifier.widthIn(min = minWidth, max = maxWidth),
                    shape = shape,
                    color = containerColor,
                    contentColor = contentColor,
                    shadowElevation = StudioTooltipDefaults.ShadowElevation,
                    border = BorderStroke(
                        width = 0.5.dp,
                        color = contentColor.copy(alpha = 0.14f)
                    )
                ) {
                    Box(modifier = Modifier.padding(contentPadding)) {
                        tooltip()
                    }
                }
            },
            state = rememberTooltipState(),
            modifier = modifier
        ) {
            content()
        }
    }
}
