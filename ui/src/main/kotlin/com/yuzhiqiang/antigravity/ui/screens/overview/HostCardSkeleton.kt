package com.yuzhiqiang.antigravity.ui.screens.overview

import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.ui.animation.studioShimmer
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioGlassTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark

/**
 * 宿主环境卡片流光骨架屏组件 (HostCardSkeleton)：
 * 在首次启动或探测宿主状态时展示，保持与正式卡片严格一致的高度、外轮廓与栅格间距，
 * 消除布局突跳与生硬闪烁感。
 */
@Composable
fun HostCardSkeleton(
    brush: Brush,
    modifier: Modifier = Modifier
) {
    val isDark = MaterialTheme.isDark
    val cardBg = StudioGlassTokens.cardBackgroundColor(isDark)
    val borderColor = StudioGlassTokens.cleanBorderColor(isDark, false)

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .border(
                width = StudioGlassTokens.borderWidth,
                color = borderColor,
                shape = RoundedCornerShape(14.dp)
            ),
        shape = RoundedCornerShape(14.dp),
        color = cardBg,
        shadowElevation = 0.dp,
        tonalElevation = 0.dp
    ) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            // 1. Header 占位: 图标 + 标题/版本 + 状态胶囊
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .size(40.dp)
                            .studioShimmer(brush, RoundedCornerShape(10.dp))
                    )

                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Box(
                            modifier = Modifier
                                .size(width = 110.dp, height = 15.dp)
                                .studioShimmer(brush, RoundedCornerShape(4.dp))
                        )
                        Box(
                            modifier = Modifier
                                .size(width = 80.dp, height = 11.dp)
                                .studioShimmer(brush, RoundedCornerShape(4.dp))
                        )
                    }
                }

                Box(
                    modifier = Modifier
                        .size(width = 56.dp, height = 22.dp)
                        .studioShimmer(brush, RoundedCornerShape(AppTokens.Radius.pill))
                )
            }

            // 2. 核心代理模式嵌板占位
            Surface(
                shape = RoundedCornerShape(10.dp),
                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.45f),
                border = androidx.compose.foundation.BorderStroke(
                    1.dp,
                    MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.30f else 0.40f)
                ),
                modifier = Modifier.fillMaxWidth()
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Box(
                            modifier = Modifier
                                .size(20.dp)
                                .clip(CircleShape)
                                .studioShimmer(brush, CircleShape)
                        )
                        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Box(
                                modifier = Modifier
                                    .size(width = 70.dp, height = 12.dp)
                                    .studioShimmer(brush, RoundedCornerShape(3.dp))
                            )
                            Box(
                                modifier = Modifier
                                    .size(width = 160.dp, height = 11.dp)
                                    .studioShimmer(brush, RoundedCornerShape(3.dp))
                            )
                        }
                    }

                    Box(
                        modifier = Modifier
                            .size(width = 44.dp, height = 20.dp)
                            .studioShimmer(brush, RoundedCornerShape(AppTokens.Radius.pill))
                    )
                }
            }

            // 弹性占位
            Spacer(modifier = Modifier.weight(1f))

            // 3. 底部操作栏占位
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Box(
                        modifier = Modifier
                            .size(width = 90.dp, height = 32.dp)
                            .studioShimmer(brush, RoundedCornerShape(8.dp))
                    )
                    Box(
                        modifier = Modifier
                            .size(width = 72.dp, height = 32.dp)
                            .studioShimmer(brush, RoundedCornerShape(8.dp))
                    )
                }

                Row(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Box(
                        modifier = Modifier
                            .size(32.dp)
                            .studioShimmer(brush, RoundedCornerShape(7.dp))
                    )
                    Box(
                        modifier = Modifier
                            .size(32.dp)
                            .studioShimmer(brush, RoundedCornerShape(7.dp))
                    )
                }
            }
        }
    }
}
