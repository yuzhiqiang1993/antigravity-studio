package com.yuzhiqiang.antigravity.ui.screens.overview

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Extension
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.platform.LocalDesktopPlatform
import com.yuzhiqiang.antigravity.ui.presentation.HostViewModel
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark
import com.yuzhiqiang.antigravity.ui.theme.textColors

/**
 * 生态驾驶舱横幅卡片 (EcosystemCockpitBanner)。
 * 仅在用户已安装 IDE 且未安装 Cockpit 插件时温和呈现引导提示。
 */
@Composable
fun EcosystemCockpitBanner(
    modifier: Modifier = Modifier,
    hostViewModel: HostViewModel = org.koin.compose.viewmodel.koinViewModel()
) {
    val platform = LocalDesktopPlatform.current
    val s = strings()
    val isDark = MaterialTheme.isDark
    val isIdeInstalled by hostViewModel.isIdeInstalled.collectAsStateWithLifecycle()
    val isInstalled by produceState<Boolean?>(null, hostViewModel.service) {
        value = hostViewModel.service.isCockpitPluginInstalled()
    }
    var isDismissed by remember { mutableStateOf(false) }
    // 只有检测到用户安装了 IDE 并且没安装插件时，才显示此横幅，否则不打扰用户
    if (!isIdeInstalled || isInstalled != false || isDismissed) return

    val brandColor = MaterialTheme.colorScheme.primary
    val cardBg = if (isDark) {
        MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.35f)
    } else {
        MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.55f)
    }
    val borderColor = if (isDark) {
        brandColor.copy(alpha = 0.35f)
    } else {
        brandColor.copy(alpha = 0.25f)
    }

    Surface(
        modifier = modifier
            .fillMaxWidth()
            .border(
                width = 1.dp,
                color = borderColor,
                shape = RoundedCornerShape(14.dp)
            ),
        shape = RoundedCornerShape(14.dp),
        color = cardBg
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 18.dp, vertical = 14.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Row(
                modifier = Modifier.weight(1f),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(14.dp)
            ) {
                // 左侧 Logo 容器
                Surface(
                    shape = RoundedCornerShape(10.dp),
                    color = brandColor.copy(alpha = if (isDark) 0.25f else 0.15f),
                    border = BorderStroke(1.dp, brandColor.copy(alpha = 0.4f)),
                    modifier = Modifier.size(42.dp)
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Icon(
                            imageVector = Icons.Outlined.Extension,
                            contentDescription = null,
                            tint = brandColor,
                            modifier = Modifier.size(22.dp)
                        )
                    }
                }

                // 中间标题与特性亮点
                Column(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.xs)
                ) {
                    Text(
                        text = s.ecosystemCockpitTitle,
                        style = MaterialTheme.typography.titleSmall.copy(
                            fontWeight = FontWeight.SemiBold,
                            fontSize = StudioDesignTokens.TextSize.cardTitle
                        ),
                        color = MaterialTheme.textColors.primary
                    )
                    Text(
                        text = s.ecosystemCockpitSubtitle,
                        style = MaterialTheme.typography.bodySmall.copy(
                            fontSize = StudioDesignTokens.TextSize.bodySmall
                        ),
                        color = MaterialTheme.textColors.secondary,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis
                    )

                    Row(
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        modifier = Modifier.padding(top = 2.dp)
                    ) {
                        listOf(
                            s.ecosystemCockpitFeature1,
                            s.ecosystemCockpitFeature2,
                            s.ecosystemCockpitFeature3
                        ).forEach { feature ->
                            Surface(
                                shape = RoundedCornerShape(AppTokens.Radius.pill),
                                color = brandColor.copy(alpha = if (isDark) 0.18f else 0.10f),
                                border = BorderStroke(1.dp, brandColor.copy(alpha = 0.3f))
                            ) {
                                Text(
                                    text = feature,
                                    style = MaterialTheme.typography.labelSmall.copy(
                                        fontSize = StudioDesignTokens.TextSize.micro,
                                        fontWeight = FontWeight.SemiBold
                                    ),
                                    color = if (isDark) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onPrimaryContainer,
                                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp)
                                )
                            }
                        }
                    }
                }
            }

            Spacer(Modifier.width(16.dp))

            // 右侧操作区
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                OutlinedButton(
                    onClick = {
                        platform.openBrowser(
                            "https://open-vsx.org/extension/yuzhiqiang/antigravity-ide-cockpit"
                        )
                    },
                    shape = RoundedCornerShape(8.dp),
                    contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp),
                    modifier = Modifier.height(32.dp),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f))
                ) {
                    Text(
                        text = s.ecosystemCockpitOpenVsxBtn,
                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp)
                    )
                }

                Button(
                    onClick = {
                        platform.openBrowser(
                            "https://agycockpit.com/"
                        )
                    },
                    shape = RoundedCornerShape(8.dp),
                    contentPadding = PaddingValues(horizontal = 14.dp, vertical = 0.dp),
                    modifier = Modifier.height(32.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = brandColor)
                ) {
                    Text(
                        text = s.ecosystemCockpitWebsiteBtn,
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Bold,
                            color = Color.White
                        )
                    )
                }

                IconButton(
                    onClick = { isDismissed = true },
                    modifier = Modifier.size(28.dp)
                ) {
                    Icon(
                        imageVector = Icons.Outlined.Close,
                        contentDescription = s.commonClose,
                        tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.6f),
                        modifier = Modifier.size(16.dp)
                    )
                }
            }
        }
    }
}
