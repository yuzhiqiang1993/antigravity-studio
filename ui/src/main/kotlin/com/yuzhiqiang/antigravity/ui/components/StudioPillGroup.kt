package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens

/**
 * 胶囊单选项数据模型。
 */
data class StudioPillOption<T>(
    val value: T,
    val label: String,
    val badge: String? = null
)

/**
 * 紧凑型胶囊单选组 (StudioPillGroup)：
 * 统一设置页面行内（SettingRow）选项切换的设计风格：
 * - 全圆角药丸胶囊外框与子项（Radius.pill）；
 * - 选中项实心 Primary 主色高亮背景 + OnPrimary 白色文字；
 * - 未选中项透明背景 + OnSurface 文字；
 * - 紧凑自适应宽度排布；
 * - 可选未选中项徽标 (Badge) 展示与桌面手型光标交互。
 */
@Composable
fun <T> StudioPillGroup(
    options: List<StudioPillOption<T>>,
    selectedValue: T,
    onSelect: (T) -> Unit,
    modifier: Modifier = Modifier,
    height: Dp = 28.dp,
    itemHorizontalPadding: Dp = 10.dp,
    fontSize: TextUnit = 12.sp
) {
    Row(
        modifier = modifier
            .height(height)
            .clip(RoundedCornerShape(AppTokens.Radius.pill))
            .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.55f))
            .border(
                width = 1.dp,
                color = MaterialTheme.colorScheme.outline.copy(alpha = 0.25f),
                shape = RoundedCornerShape(AppTokens.Radius.pill)
            )
            .padding(2.dp),
        horizontalArrangement = Arrangement.spacedBy(2.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        options.forEach { option ->
            val selected = selectedValue == option.value
            val bg = if (selected) MaterialTheme.colorScheme.primary else Color.Transparent
            val text = if (selected) MaterialTheme.colorScheme.onPrimary else MaterialTheme.colorScheme.onSurface

            Row(
                modifier = Modifier
                    .fillMaxHeight()
                    .clip(RoundedCornerShape(AppTokens.Radius.pill))
                    .background(bg)
                    .pointerHoverIcon(PointerIcon.Hand)
                    .clickable { onSelect(option.value) }
                    .padding(horizontal = itemHorizontalPadding),
                horizontalArrangement = Arrangement.spacedBy(4.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Text(
                    text = option.label,
                    style = MaterialTheme.typography.labelSmall.copy(fontSize = fontSize),
                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                    color = text
                )
                if (option.badge != null && !selected) {
                    Box(
                        modifier = Modifier
                            .clip(RoundedCornerShape(AppTokens.Radius.pill))
                            .background(MaterialTheme.colorScheme.primary.copy(alpha = 0.15f))
                            .padding(horizontal = 4.dp, vertical = 1.dp)
                    ) {
                        Text(
                            text = option.badge,
                            style = MaterialTheme.typography.labelSmall.copy(fontSize = StudioDesignTokens.TextSize.micro),
                            color = MaterialTheme.colorScheme.primary,
                            fontWeight = FontWeight.SemiBold
                        )
                    }
                }
            }
        }
    }
}
