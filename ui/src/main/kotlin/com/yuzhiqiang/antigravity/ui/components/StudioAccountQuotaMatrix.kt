package com.yuzhiqiang.antigravity.ui.components

import androidx.compose.animation.core.*
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import com.yuzhiqiang.antigravity.ui.presentation.formattedCountdown
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.graphicsLayer
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.ui.screens.AccountModelTab
import com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus
import com.yuzhiqiang.antigravity.domain.model.quota.ModelQuotaInfo
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaGroup
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.ui.presentation.resetDisplayText
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.animation.*
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioThemeColors
import com.yuzhiqiang.antigravity.ui.theme.isDark
import com.yuzhiqiang.antigravity.ui.theme.statusColors

/**
 * 仪表盘核心矩阵容器：
 * - 采用无缝 StudioCrossfade 交叉淡入溶解过渡动画，消除数据加载完成时的生硬跳变
 * - 支持流光骨架屏与真实配额仪表盘之间的丝滑切换
 */
@Composable
internal fun RingQuotaMatrixBlock(
    groups: List<QuotaGroup>,
    isDark: Boolean,
    modifier: Modifier = Modifier,
    modelTab: AccountModelTab = AccountModelTab.GEMINI,
    isRefreshing: Boolean = false,
    geminiStatus: com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus = com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.UNTESTED,
    claudeStatus: ClaudeStatus = ClaudeStatus.UNTESTED,
    isForbidden: Boolean = false,
    isError: Boolean = false,
    isDebugMode: Boolean = false,
    geminiUrgencyDiagnosis: com.yuzhiqiang.antigravity.domain.model.quota.AccountUrgencyDiagnosis? = null,
    claudeUrgencyDiagnosis: com.yuzhiqiang.antigravity.domain.model.quota.AccountUrgencyDiagnosis? = null,
    isGeminiActive: Boolean = false,
    isClaudeActive: Boolean = false,
    headerTrailingContent: (@Composable RowScope.() -> Unit)? = null
) {
    Box(
        modifier = modifier
            .fillMaxWidth()
            .padding(vertical = 2.dp)
    ) {
        val themeServingColor = MaterialTheme.colorScheme.primary

        StudioCrossfade(
            targetState = groups to modelTab,
            label = "quota_matrix_crossfade"
        ) { (currentGroups, activeTab) ->
            if (currentGroups.isEmpty()) {
                // 骨架屏仪表盘：保持高度与正常单卡 100% 严格一致，流光呼吸加载
                QuotaDashboardSkeleton(
                    borderClr = if (isDark) MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f) else MaterialTheme.colorScheme.primary.copy(
                        alpha = 0.15f
                    ),
                    isDark = isDark,
                    modelTab = activeTab,
                    isRefreshing = isRefreshing,
                    geminiStatus = geminiStatus,
                    claudeStatus = claudeStatus,
                    isForbidden = isForbidden,
                    isError = isError,
                    isGeminiActive = isGeminiActive,
                    isClaudeActive = isClaudeActive,
                    headerTrailingContent = headerTrailingContent
                )
            } else {
                val s = strings()
                val targetGroup = if (activeTab == AccountModelTab.GEMINI) {
                    currentGroups.firstOrNull { it.family == "gemini" }
                } else {
                    currentGroups.firstOrNull { it.family == "claude" }
                }

                if (activeTab == AccountModelTab.GEMINI) {
                    if (targetGroup != null) {
                        RingFamilySection(
                            group = targetGroup,
                            isDark = isDark,
                            modelStatus = geminiStatus,
                            urgencyDiagnosis = if (isDebugMode) geminiUrgencyDiagnosis else null,
                            isServing = isGeminiActive,
                            servingColor = themeServingColor,
                            headerTrailingContent = headerTrailingContent
                        )
                    } else {
                        SkeletonFamilyBlock(
                            title = s.accountsModelFamily("Gemini"),
                            isDark = isDark,
                            isRefreshing = isRefreshing,
                            modelStatus = geminiStatus,
                            isForbidden = isForbidden,
                            isError = isError,
                            isServing = isGeminiActive,
                            servingColor = themeServingColor,
                            headerTrailingContent = headerTrailingContent
                        )
                    }
                } else {
                    // Claude 视角：单模型配额双环展示
                    if (targetGroup != null) {
                        RingFamilySection(
                            group = targetGroup,
                            isDark = isDark,
                            modelStatus = claudeStatus,
                            urgencyDiagnosis = if (isDebugMode) claudeUrgencyDiagnosis else null,
                            isServing = isClaudeActive,
                            servingColor = themeServingColor,
                            headerTrailingContent = headerTrailingContent
                        )
                    } else {
                        SkeletonFamilyBlock(
                            title = s.accountsModelFamily("Claude"),
                            isDark = isDark,
                            isRefreshing = isRefreshing,
                            modelStatus = claudeStatus,
                            isForbidden = isForbidden,
                            isError = isError,
                            isServing = isClaudeActive,
                            servingColor = themeServingColor,
                            headerTrailingContent = headerTrailingContent
                        )
                    }
                }
            }
        }
    }
}

/**
 * 仪表盘流光骨架屏组件：
 * 结构与真实数据 1:1 镜像，引入智能流光扫光 (studioShimmer)，保证高度 100% 绝对一致
 */
@Composable
private fun QuotaDashboardSkeleton(
    borderClr: Color,
    isDark: Boolean,
    modelTab: AccountModelTab = AccountModelTab.GEMINI,
    isRefreshing: Boolean = false,
    geminiStatus: com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus = com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.UNTESTED,
    claudeStatus: ClaudeStatus = ClaudeStatus.UNTESTED,
    isForbidden: Boolean = false,
    isError: Boolean = false,
    isGeminiActive: Boolean = false,
    isClaudeActive: Boolean = false,
    headerTrailingContent: (@Composable RowScope.() -> Unit)? = null
) {
    val s = strings()
    val themeServingColor = MaterialTheme.colorScheme.primary
    if (modelTab == AccountModelTab.GEMINI) {
        SkeletonFamilyBlock(
            title = s.accountsModelFamily("Gemini"),
            isDark = isDark,
            isRefreshing = isRefreshing,
            modelStatus = geminiStatus,
            isForbidden = isForbidden,
            isError = isError,
            isServing = isGeminiActive,
            servingColor = themeServingColor,
            headerTrailingContent = headerTrailingContent
        )
    } else {
        SkeletonFamilyBlock(
            title = s.accountsModelFamily("Claude"),
            isDark = isDark,
            isRefreshing = isRefreshing,
            modelStatus = claudeStatus,
            isForbidden = isForbidden,
            isError = isError,
            isServing = isClaudeActive,
            servingColor = themeServingColor,
            headerTrailingContent = headerTrailingContent
        )
    }
}

/**
 * 渠道受限（仅 Gemini）时的 Claude 暗调锁定卡片组件：
 * 优雅替代长驻骨架屏假加载，展示明确的锁定状态与说明。
 */
@Composable
private fun ClaudeRestrictedFamilySection(
    isDark: Boolean,
    claudeStatus: ClaudeStatus = ClaudeStatus.RESTRICTED
) {
    val s = strings()
    val containerShape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm)
    val bgColor = if (isDark) {
        Color.White.copy(alpha = 0.035f)
    } else {
        MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.35f)
    }
    val borderColor = if (isDark) {
        Color.White.copy(alpha = 0.08f)
    } else {
        MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)
    }

    StudioTooltip(
        text = s.accountsClaudeRestrictedTooltip,
        positioning = TooltipAnchorPosition.Below
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .background(color = bgColor, shape = containerShape)
                .border(width = 1.dp, color = borderColor, shape = containerShape)
                .clip(containerShape)
                .padding(horizontal = 8.dp, vertical = 7.dp),
            verticalArrangement = Arrangement.spacedBy(5.dp)
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Text(
                    text = s.accountsClaudeRestrictedTitle,
                    style = MaterialTheme.typography.bodyMedium.copy(
                        fontWeight = FontWeight.Bold,
                        fontSize = StudioDesignTokens.TextSize.body
                    ),
                    color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.6f)
                )

                ModelStatusBadge(
                    status = ModelAvailabilityStatus.RESTRICTED,
                    modelFamily = "Claude",
                    isDark = isDark
                )
            }

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(vertical = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Icon(
                    imageVector = Icons.Outlined.Lock,
                    contentDescription = null,
                    modifier = Modifier.size(15.dp),
                    tint = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.65f)
                )
                Text(
                    text = s.accountsClaudeRestrictedDescription,
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = StudioDesignTokens.TextSize.resetCountdown,
                        fontWeight = FontWeight.Medium
                    ),
                    color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.75f),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }
    }
}

@Composable
private fun SkeletonFamilyBlock(
    title: String,
    isDark: Boolean,
    isRefreshing: Boolean = false,
    modelStatus: com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus? = null,
    isForbidden: Boolean = false,
    isError: Boolean = false,
    isServing: Boolean = false,
    servingColor: Color = MaterialTheme.colorScheme.primary,
    headerTrailingContent: (@Composable RowScope.() -> Unit)? = null
) {
    val s = strings()
    val motion = LocalStudioMotion.current
    val shouldBreathe = isServing && motion.repeat
    val minAlpha = if (isDark) 0.05f else 0.025f
    val maxAlpha = if (isDark) 0.10f else 0.065f
    val staticAlpha = if (isDark) 0.075f else 0.045f
    val spotlightAlpha by if (shouldBreathe) {
        val spotlightTransition = rememberInfiniteTransition(label = "skeletonSpotlight")
        spotlightTransition.animateFloat(
            initialValue = minAlpha,
            targetValue = maxAlpha,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = AppTokens.Motion.cardBreathing, easing = FastOutSlowInEasing),
                repeatMode = RepeatMode.Reverse
            ),
            label = "skeletonSpotlightAlpha"
        )
    } else {
        rememberUpdatedState(if (isServing) staticAlpha else 0f)
    }

    val containerShape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm)
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .background(
                color = if (isServing) servingColor.copy(alpha = spotlightAlpha) else Color.Transparent,
                shape = containerShape
            )
            .then(
                if (isServing) {
                    Modifier.border(
                        width = 1.dp,
                        color = servingColor.copy(
                            alpha = (spotlightAlpha * 2.0f).coerceIn(
                                if (isDark) 0.10f else 0.06f,
                                if (isDark) 0.24f else 0.15f
                            )
                        ),
                        shape = containerShape
                    )
                } else Modifier
            )
            .clip(containerShape)
            .padding(horizontal = 6.dp, vertical = 6.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 20.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Text(
                    text = title,
                    style = MaterialTheme.typography.bodyMedium.copy(
                        fontWeight = FontWeight.Bold,
                        fontSize = StudioDesignTokens.TextSize.body
                    ),
                    color = if ((modelStatus != null && modelStatus != com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.UNTESTED) || isServing) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurface.copy(alpha = 0.6f)
                )
                if (modelStatus != null) {
                    ModelStatusBadge(
                        status = modelStatus,
                        modelFamily = title,
                        isDark = isDark
                    )
                }
                if (isRefreshing) {
                    Box(
                        modifier = Modifier
                            .size(6.dp)
                            .clip(CircleShape)
                            .studioShimmer(shape = CircleShape, isDark = isDark)
                    )
                }
            }

            if (headerTrailingContent != null) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(3.dp)
                ) {
                    headerTrailingContent()
                }
            }
        }

        SkeletonQuotaRow(
            title = s.accountsQuotaFiveHour,
            isDark = isDark,
            isRefreshing = isRefreshing,
            isForbidden = isForbidden,
            isError = isError
        )
        SkeletonQuotaRow(
            title = s.accountsQuotaWeekly,
            isDark = isDark,
            isRefreshing = isRefreshing,
            isForbidden = isForbidden,
            isError = isError
        )
    }
}

@Composable
private fun SkeletonQuotaRow(
    title: String,
    isDark: Boolean,
    isRefreshing: Boolean = false,
    isForbidden: Boolean = false,
    isError: Boolean = false
) {
    val s = strings()
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 2.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically
    ) {
        // 左侧骨架
        Column(
            modifier = Modifier.weight(1f).padding(end = 8.dp),
            verticalArrangement = Arrangement.spacedBy(4.dp)
        ) {
            Text(
                text = title,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontSize = StudioDesignTokens.TextSize.label,
                    fontWeight = FontWeight.SemiBold
                ),
                color = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.6f)
            )

            if (isRefreshing) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .height(10.dp)
                            .width(86.dp)
                            .studioShimmer(shape = RoundedCornerShape(4.dp), isDark = isDark)
                    )
                    Text(
                        text = s.accountsFetchingQuota,
                        style = MaterialTheme.typography.labelSmall.copy(
                            fontSize = StudioDesignTokens.TextSize.resetCountdown
                        ),
                        color = MaterialTheme.colorScheme.primary.copy(alpha = 0.75f),
                        maxLines = 1
                    )
                }
            } else {
                val statusText = when {
                    isForbidden -> s.accountsQuotaRestricted
                    isError -> s.accountsQuotaFetchFailed
                    else -> s.accountsNoQuotaData
                }
                val textColor = when {
                    isForbidden || isError -> MaterialTheme.colorScheme.error.copy(alpha = 0.85f)
                    else -> MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f)
                }
                Text(
                    text = statusText,
                    style = MaterialTheme.typography.labelSmall.copy(
                        fontSize = StudioDesignTokens.TextSize.resetCountdown,
                        fontWeight = FontWeight.Medium
                    ),
                    color = textColor,
                    maxLines = 1
                )
            }
        }

        // 右侧骨架：占位数值 + 流光扫光空圆环
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Text(
                text = "--%",
                style = MaterialTheme.typography.titleMedium.copy(
                    fontFamily = FontFamily.Monospace,
                    fontWeight = FontWeight.Bold,
                    fontSize = StudioDesignTokens.TextSize.cardTitle
                ),
                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.45f),
                textAlign = TextAlign.End,
                modifier = Modifier.width(42.dp)
            )

            // 占位圆环（流光动画）
            Box(
                modifier = Modifier
                    .size(22.dp)
                    .studioShimmer(shape = CircleShape, isDark = isDark)
            )
        }
    }
}


@Composable
private fun RingFamilySection(
    group: QuotaGroup,
    isDark: Boolean = MaterialTheme.colorScheme.surface.luminance() < 0.5f,
    modelStatus: com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus? = null,
    urgencyDiagnosis: com.yuzhiqiang.antigravity.domain.model.quota.AccountUrgencyDiagnosis? = null,
    isServing: Boolean = false,
    servingColor: Color = MaterialTheme.colorScheme.primary,
    headerTrailingContent: (@Composable RowScope.() -> Unit)? = null
) {
    val s = strings()
    val motion = LocalStudioMotion.current
    val shouldBreathe = isServing && motion.repeat
    val minAlpha = if (isDark) 0.05f else 0.025f
    val maxAlpha = if (isDark) 0.10f else 0.065f
    val staticAlpha = if (isDark) 0.075f else 0.045f
    val spotlightAlpha by if (shouldBreathe) {
        val spotlightTransition = rememberInfiniteTransition(label = "familySpotlight")
        spotlightTransition.animateFloat(
            initialValue = minAlpha,
            targetValue = maxAlpha,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = AppTokens.Motion.cardBreathing, easing = FastOutSlowInEasing),
                repeatMode = RepeatMode.Reverse
            ),
            label = "spotlightAlpha"
        )
    } else {
        rememberUpdatedState(if (isServing) staticAlpha else 0f)
    }

    val fiveHour = group.buckets.firstOrNull { it.window == QuotaWindow.FIVE_HOUR }
        ?: group.buckets.firstOrNull()
    val weekly = group.buckets.firstOrNull { it.window == QuotaWindow.WEEKLY }
        ?: group.buckets.getOrNull(1)

    val containerShape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm)
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .background(
                color = if (isServing) servingColor.copy(alpha = spotlightAlpha) else Color.Transparent,
                shape = containerShape
            )
            .then(
                if (isServing) {
                    Modifier.border(
                        width = 1.dp,
                        color = servingColor.copy(
                            alpha = (spotlightAlpha * 2.0f).coerceIn(
                                if (isDark) 0.10f else 0.06f,
                                if (isDark) 0.24f else 0.15f
                            )
                        ),
                        shape = containerShape
                    )
                } else Modifier
            )
            .clip(containerShape)
            .padding(horizontal = 6.dp, vertical = 6.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        // 模型族标题栏 (左侧：模型族名与状态点；右侧：运行时状态标签与紧迫度微指标，两端对齐且恒定行高)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 20.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Text(
                    text = s.accountsModelFamily(group.label),
                    style = MaterialTheme.typography.bodyMedium.copy(
                        fontWeight = FontWeight.Bold,
                        fontSize = StudioDesignTokens.TextSize.body
                    ),
                    color = MaterialTheme.colorScheme.onSurface
                )

                if (modelStatus != null) {
                    ModelStatusBadge(
                        status = modelStatus,
                        modelFamily = group.label,
                        isDark = isDark
                    )
                }
            }

            // 右对齐展示运行时状态标签与紧迫性得分微胶囊 (与下方右侧百分比/进度圈垂直拉齐)
            if (headerTrailingContent != null || urgencyDiagnosis != null) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(3.dp)
                ) {
                    headerTrailingContent?.invoke(this)
                    if (urgencyDiagnosis != null) {
                        UrgencyScoreBadge(
                            diagnosis = urgencyDiagnosis,
                            isDark = isDark
                        )
                    }
                }
            }
        }

        val isWeeklyExhausted = weekly != null && (weekly.percentage <= 0 || weekly.isExhausted)
        val weeklyResetCountdown = if (isWeeklyExhausted) weekly.formattedCountdown(s) else null

        fiveHour?.let { item ->
            RingQuotaRow(
                groupName = group.label,
                title = s.accountsQuotaFiveHour,
                item = item,
                isDark = isDark,
                isBlockedByWeekly = isWeeklyExhausted,
                weeklyResetCountdown = weeklyResetCountdown
            )
        }

        weekly?.let { item ->
            RingQuotaRow(groupName = group.label, title = s.accountsQuotaWeekly, item = item, isDark = isDark)
        }
    }
}

/**
 * 账号模型可用性健康状态圆点 (ModelStatusBadge)
 * - 稳定可用 (AVAILABLE): 绿色微圆点 (提示“此账号 {模型族} 模型稳定可用（体检通过）”)
 * - 偶发限流 (RATE_LIMITED): 黄色/警告色微圆点 (提示“此账号 {模型族} 模型遭遇限流 (429)”)
 * - 不可用/受限 (RESTRICTED): 红色/错误色微圆点 (提示“此账号 {模型族} 模型暂时不可用 (403/受限)”)
 * - 未检测 (UNTESTED): 不显示圆点，保持干净纯粹
 */
@Composable
fun ModelStatusBadge(
    status: com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus,
    modifier: Modifier = Modifier,
    modelFamily: String = "模型",
    isDark: Boolean = MaterialTheme.isDark
) {
    if (status == com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.UNTESTED) return

    val s = com.yuzhiqiang.antigravity.ui.i18n.LocalStrings.current
    val isEnglish = s === com.yuzhiqiang.antigravity.i18n.StringsEn
    val effectiveFamily = if ((modelFamily == "模型" || modelFamily == "Model") && isEnglish) "Model" else modelFamily

    val statusColors = MaterialTheme.statusColors
    val (dotColor, haloColor, tooltipText) = when (status) {
        com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.AVAILABLE -> Triple(
            statusColors.success,
            statusColors.success.copy(alpha = if (isDark) 0.25f else 0.16f),
            if (isEnglish) "$effectiveFamily is healthy and available" else "$modelFamily 稳定可用（体检通过）"
        )
        com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.RATE_LIMITED -> Triple(
            statusColors.warning,
            statusColors.warning.copy(alpha = if (isDark) 0.28f else 0.20f),
            if (isEnglish) "$effectiveFamily is rate-limited (429)" else "$modelFamily 偶发限流（429 限流）"
        )
        com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.RESTRICTED -> Triple(
            statusColors.error,
            statusColors.error.copy(alpha = if (isDark) 0.25f else 0.16f),
            if (isEnglish) "$effectiveFamily is restricted (403)" else "$modelFamily 暂时不可用（受限/403）"
        )
        com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.UNTESTED -> return
    }

    StudioTooltip(text = tooltipText) {
        Box(
            modifier = modifier
                .padding(start = 2.dp)
                .size(16.dp),
            contentAlignment = Alignment.Center
        ) {
            // 外圈柔和微发光晕
            Box(
                modifier = Modifier
                    .size(12.dp)
                    .clip(CircleShape)
                    .background(haloColor)
            )
            // 内圈实心高亮精致状态圆点
            Box(
                modifier = Modifier
                    .size(6.dp)
                    .clip(CircleShape)
                    .background(dotColor)
            )
        }
    }
}

/**
 * 兼容旧组件名称
 */
@Composable
fun ClaudeStatusBadge(
    status: ClaudeStatus,
    modifier: Modifier = Modifier,
    isDark: Boolean = MaterialTheme.isDark
) {
    ModelStatusBadge(status = status, modifier = modifier, modelFamily = "Claude", isDark = isDark)
}

/**
 * 单条配额环形条目：
 * - 左侧：名称 + 高亮倒计时
 * - 右侧：动态滚动递增数值 (Animated Numeric Counter) + 弹性 Spring 环形进度圈
 */
@Composable
private fun RingQuotaRow(
    groupName: String,
    title: String,
    item: ModelQuotaInfo,
    isDark: Boolean = MaterialTheme.colorScheme.surface.luminance() < 0.5f,
    isBlockedByWeekly: Boolean = false,
    weeklyResetCountdown: String? = null
) {
    val s = strings()
    val targetPct = item.percentage.coerceIn(0, 100)
    val textMutedColor = if (isDark) StudioThemeColors.TextPlaceholder else StudioThemeColors.TextMuted
    val barColor = if (isBlockedByWeekly) textMutedColor else StudioThemeColors.quotaColor(targetPct, isDark)
    val isFull = targetPct >= 100
    val (resetDescription, formattedDate) = item.resetDisplayText(s)

    // 复用全局统一的智能记忆滚动数字计数动画 (首次挂载 snap 稳定呈现，数据真实变更才平滑动画)
    val animatedPctFloat by rememberAnimatedQuotaPercentage(targetPercentage = targetPct)

    // 精简沉稳倒计时与精确时间点 (2天 20小时后重置 · 08/28 14:53)，满额时使用独立的健康暗绿色
    val fullColor = StudioThemeColors.quotaColor(100, isDark)
    val textSecondary = MaterialTheme.colorScheme.onSurfaceVariant
    val textTertiary = textMutedColor

    val descAnnotated = remember(s, resetDescription, formattedDate, isFull, fullColor, textSecondary, textTertiary, isBlockedByWeekly) {
        if (isBlockedByWeekly && formattedDate == null) {
            buildAnnotatedString {
                withStyle(
                    SpanStyle(
                        color = textTertiary,
                        fontWeight = FontWeight.Medium
                    )
                ) {
                    append(s.accountsQuotaWaitWeeklyReset(""))
                }
            }
        } else {
            buildAnnotatedString {
                withStyle(
                    SpanStyle(
                        color = if (isBlockedByWeekly) textTertiary else if (isFull) fullColor else textSecondary,
                        fontWeight = FontWeight.SemiBold
                    )
                ) {
                    append(resetDescription)
                }
                if (formattedDate != null) {
                    withStyle(
                        SpanStyle(
                            color = if (isBlockedByWeekly) textTertiary else if (isFull) fullColor else textTertiary,
                            fontWeight = FontWeight.Normal,
                            fontFamily = FontFamily.Monospace
                        )
                    ) {
                        append(" ($formattedDate)")
                    }
                }
            }
        }
    }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 2.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically
    ) {
        // 左侧：名称 + 高亮完整时间文案
        Column(
            modifier = Modifier.weight(1f).padding(end = 4.dp),
            verticalArrangement = Arrangement.spacedBy(1.dp)
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                Text(
                    text = title,
                    style = MaterialTheme.typography.bodySmall.copy(
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium
                    ),
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                if (isBlockedByWeekly) {
                    Surface(
                        shape = RoundedCornerShape(3.dp),
                        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.5f else 0.8f),
                        border = BorderStroke(0.5.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f))
                    ) {
                        Text(
                            text = s.accountsQuotaWeeklyExhaustedBadge,
                            style = MaterialTheme.typography.labelSmall.copy(
                                fontSize = 10.sp,
                                fontWeight = FontWeight.Medium
                            ),
                            color = textMutedColor,
                            modifier = Modifier.padding(horizontal = 4.dp, vertical = 0.5.dp)
                        )
                    }
                }
            }

            Text(
                text = descAnnotated,
                style = MaterialTheme.typography.labelSmall.copy(
                    fontSize = StudioDesignTokens.TextSize.resetCountdown
                ),
                maxLines = 1,
                softWrap = false,
                overflow = TextOverflow.Ellipsis
            )
        }

        // 右侧：绝对垂直拉齐的 [平滑滚动百分比] + [弹性 Spring 环形圈 Gauge]
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Text(
                text = "${animatedPctFloat.toInt()}%",
                style = MaterialTheme.typography.titleMedium.copy(
                    fontFamily = FontFamily.Monospace,
                    fontWeight = FontWeight.Bold,
                    fontSize = StudioDesignTokens.TextSize.cardTitle
                ),
                color = barColor,
                textAlign = TextAlign.End,
                modifier = Modifier.width(42.dp)
            )

            StudioCircularGauge(
                percentage = targetPct,
                barColor = barColor,
                size = 22.dp,
                strokeWidth = 4.dp
            )
        }
    }
}
