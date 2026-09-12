package com.yuzhiqiang.antigravity.ui.dialogs

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.yuzhiqiang.antigravity.domain.model.ModelCompressionPolicy
import com.yuzhiqiang.antigravity.i18n.strings
import com.yuzhiqiang.antigravity.ui.components.StudioDialogSurface
import com.yuzhiqiang.antigravity.ui.dialogs.policy.PolicyCapacityBarCard
import com.yuzhiqiang.antigravity.ui.dialogs.policy.PolicyCustomFieldCard
import com.yuzhiqiang.antigravity.ui.dialogs.policy.PolicyEditorFormState
import com.yuzhiqiang.antigravity.ui.dialogs.policy.PolicyMetricCard
import com.yuzhiqiang.antigravity.ui.dialogs.policy.PolicyPresetTab
import com.yuzhiqiang.antigravity.ui.dialogs.policy.rememberPolicyEditorFormState
import com.yuzhiqiang.antigravity.ui.dialogs.provider.formatTokenDisplay
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.statusColors

/**
 * 经典标准色板与完整三阶段生命周期卡片布局的上下文窗口配置弹窗。
 */
@Composable
fun PolicyEditorDialog(
    modelId: String,
    modelDisplayName: String? = null,
    initialPolicy: ModelCompressionPolicy? = null,
    defaultPolicy: ModelCompressionPolicy? = null,
    contextWindow: Long? = null,
    outputTokenLimit: Long? = null,
    isCustomModel: Boolean = false,
    onDismiss: () -> Unit,
    onSave: (ModelCompressionPolicy?) -> Unit
) {
    val s = strings()
    val state = rememberPolicyEditorFormState(
        modelId = modelId,
        initialPolicy = initialPolicy,
        contextWindow = contextWindow,
        outputTokenLimit = outputTokenLimit,
        defaultPolicy = defaultPolicy
    )
    val cleanDisplayName = remember(modelDisplayName, modelId) {
        PolicyEditorFormState.cleanModelDisplayName(modelDisplayName, modelId)
    }

    val isDark = MaterialTheme.colorScheme.surface.luminance() < 0.5f
    val byokAccent = MaterialTheme.colorScheme.primary
    val byokBorder = MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.8f)
    val byokSurfaceInner =
        if (isDark) MaterialTheme.colorScheme.surfaceContainerLow else MaterialTheme.colorScheme.surfaceContainerLowest
    val byokTextMain = MaterialTheme.colorScheme.onSurface
    val byokTextSecondary = MaterialTheme.colorScheme.onSurfaceVariant

    val validationError = state.calculateValidationError(s)
    val isValid = state.isDefaultMode || validationError == null

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(usePlatformDefaultWidth = false)
    ) {
        StudioDialogSurface(
            modifier = Modifier
                .widthIn(min = 700.dp, max = 840.dp)
                .fillMaxWidth(0.94f)
                .wrapContentHeight(),
            shape = RoundedCornerShape(20.dp)
        ) {
            Column(modifier = Modifier.fillMaxWidth()) {
                // 1. Header 顶栏
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 24.dp, vertical = 18.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Text(
                                text = s.modelsCompressionPolicy,
                                style = MaterialTheme.typography.titleLarge.copy(
                                    fontSize = 18.sp,
                                    fontWeight = FontWeight.Bold,
                                    color = byokTextMain
                                )
                            )
                            Box(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(AppTokens.Radius.xs))
                                    .background(MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.35f else 0.65f))
                                    .padding(horizontal = 8.dp, vertical = 2.dp)
                            ) {
                                Text(
                                    text = cleanDisplayName,
                                    style = MaterialTheme.typography.labelSmall.copy(
                                        fontSize = 11.sp,
                                        fontWeight = FontWeight.Bold,
                                        color = byokAccent
                                    )
                                )
                            }
                        }

                        if (contextWindow != null) {
                            Text(
                                text = s.policyModelContext(formatTokenDisplay(contextWindow)),
                                style = MaterialTheme.typography.bodySmall.copy(
                                    fontSize = 12.sp,
                                    color = byokTextSecondary
                                )
                            )
                        }
                    }

                    IconButton(
                        onClick = onDismiss,
                        modifier = Modifier.size(30.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.Close,
                            contentDescription = s.commonClose,
                            tint = byokTextSecondary,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                }

                HorizontalDivider(color = byokBorder)

                // 2. Body 内容区域
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .verticalScroll(rememberScrollState())
                        .padding(horizontal = 24.dp, vertical = 16.dp),
                    verticalArrangement = Arrangement.spacedBy(14.dp)
                ) {
                    // 底层核心约束（由系统自动在校验与保存时保障，不在 UI 上展示生硬公式增加用户认知负担）：
                    // 1. 会话容量上限 (maxTokenLimit) ≤ 模型物理上下文 (contextWindow) - 生成空间预留 (默认 16K)
                    // 2. 压缩预备线 (tokenThreshold) < 会话容量上限 (maxTokenLimit) - 生成空间预留 (默认 16K)
                    // 3. 压缩执行策略统一采用当前模型自身 (CHECKPOINT_STRATEGY_SAME_MODEL) 执行，开箱即用无需配置。


                    // 预设分段选择器
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Surface(
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(10.dp),
                            color = byokSurfaceInner,
                            border = BorderStroke(1.dp, byokBorder)
                        ) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(4.dp),
                                horizontalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                PolicyPresetTab.values().forEach { tab ->
                                    val isSelected = state.selectedTab == tab
                                    val isExceeded = !state.isPresetAvailable(tab)
                                    val isEnabled = !isExceeded

                                    val bg = if (isSelected) byokAccent else Color.Transparent
                                    val txt = when {
                                        isSelected -> Color.White
                                        !isEnabled -> byokTextSecondary.copy(alpha = 0.4f)
                                        else -> byokTextSecondary
                                    }

                                    val showRecommended = tab == PolicyPresetTab.DEFAULT

                                    Box(
                                        modifier = Modifier
                                            .weight(1f)
                                            .height(32.dp)
                                            .clip(RoundedCornerShape(7.dp))
                                            .background(bg)
                                            .clickable(enabled = isEnabled) {
                                                state.selectPreset(tab)
                                            },
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(3.dp)
                                        ) {
                                            Text(
                                                text = tab.label(s),
                                                style = MaterialTheme.typography.labelSmall.copy(
                                                    fontSize = 12.sp,
                                                    fontWeight = if (isSelected) FontWeight.Bold else FontWeight.Medium,
                                                    color = txt
                                                ),
                                                maxLines = 1
                                            )
                                            if (showRecommended) {
                                                Box(
                                                    modifier = Modifier
                                                        .clip(RoundedCornerShape(4.dp))
                                                        .background(
                                                            if (isSelected) MaterialTheme.colorScheme.onPrimary.copy(alpha = 0.25f)
                                                            else MaterialTheme.statusColors.successContainer
                                                        )
                                                        .padding(horizontal = 4.dp, vertical = 1.dp)
                                                ) {
                                                    Text(
                                                        text = s.policyRecommended,
                                                        style = MaterialTheme.typography.labelSmall.copy(
                                                            fontSize = 9.5.sp,
                                                            fontWeight = FontWeight.Bold,
                                                            color = if (isSelected) MaterialTheme.colorScheme.onPrimary else MaterialTheme.statusColors.onSuccessContainer
                                                        )
                                                    )
                                                }
                                            }
                                        }
                                    }
                                }
                            }
                        }

                        Text(
                            text = when {
                                state.isDefaultMode -> s.policyDefaultDesc
                                state.isCustomMode -> s.policyCustomDesc
                                else -> s.policyPresetDesc
                            },
                            style = MaterialTheme.typography.bodySmall.copy(
                                fontSize = 12.sp,
                                color = byokTextSecondary
                            )
                        )
                    }

                    // 3. 核心参数卡片（2 列精简布局）
                    if (!state.isCustomMode) {
                        // 预设 / 默认模式：等高 2 列指标卡片（先容量上限，后压缩预备线）
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(14.dp)
                        ) {
                            PolicyMetricCard(
                                title = s.policyContextLimit,
                                value = state.displayLimit,
                                badgeText = formatTokenDisplay(state.displayLimit),
                                modifier = Modifier.weight(1f)
                            )
                            PolicyMetricCard(
                                title = s.policyCheckpoint,
                                value = state.displayThreshold,
                                badgeText = formatTokenDisplay(state.displayThreshold),
                                modifier = Modifier.weight(1f)
                            )
                        }
                    } else {
                        // 自定义模式：等高 2 列智能输入卡片（先配置容量上限，预备线默认 54% 联动）
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(14.dp)
                        ) {
                            PolicyCustomFieldCard(
                                title = s.policyContextLimit,
                                badgeText = formatTokenDisplay(state.displayLimit),
                                unit = state.limitMode,
                                onUnitChange = { state.setLimitInputMode(it) },
                                inputValue = state.maxLimitText,
                                onValueChange = { state.updateLimit(it) },
                                helperText = state.getLimitHelperText(),
                                modifier = Modifier.weight(1f)
                            )

                            val thresholdPct = if (state.displayLimit > 0) {
                                kotlin.math.round((state.displayThreshold.toDouble() / state.displayLimit) * 100).toInt()
                            } else 0

                            PolicyCustomFieldCard(
                                title = s.policyCheckpoint,
                                badgeText = formatTokenDisplay(state.displayThreshold) + " (" + thresholdPct + "%)",
                                unit = state.thresholdMode,
                                onUnitChange = { state.setThresholdInputMode(it) },
                                inputValue = state.thresholdText,
                                onValueChange = { state.updateThreshold(it) },
                                helperText = state.getThresholdHelperText(),
                                modifier = Modifier.weight(1f)
                            )
                        }
                    }

                    // 4. 上下文容量分布卡片
                    PolicyCapacityBarCard(
                        threshold = state.displayThreshold,
                        limit = state.displayLimit,
                        capacity = contextWindow ?: (state.displayLimit * 2)
                    )
                }

                HorizontalDivider(color = byokBorder)

                // 5. Footer 底部操作栏
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(byokSurfaceInner)
                        .padding(horizontal = 24.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Box(modifier = Modifier.weight(1f).padding(end = 16.dp)) {
                        if (validationError != null) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.ErrorOutline,
                                    contentDescription = null,
                                    tint = MaterialTheme.colorScheme.error,
                                    modifier = Modifier.size(16.dp)
                                )
                                Text(
                                    text = validationError,
                                    style = MaterialTheme.typography.bodySmall.copy(
                                        color = MaterialTheme.colorScheme.error
                                    ),
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                    }

                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        OutlinedButton(
                            onClick = onDismiss,
                            shape = RoundedCornerShape(6.dp),
                            border = BorderStroke(1.dp, byokBorder),
                            colors = ButtonDefaults.outlinedButtonColors(containerColor = if (isDark) MaterialTheme.colorScheme.surface else Color.White),
                            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 6.dp),
                            modifier = Modifier.height(32.dp)
                        ) {
                            Text(
                                text = s.commonCancel,
                                style = MaterialTheme.typography.labelMedium.copy(
                                    fontSize = 12.5.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = byokTextMain
                                )
                            )
                        }

                        Button(
                            onClick = {
                                onSave(state.buildPolicyToSave())
                                onDismiss()
                            },
                            enabled = isValid,
                            shape = RoundedCornerShape(6.dp),
                            colors = ButtonDefaults.buttonColors(containerColor = byokAccent),
                            contentPadding = PaddingValues(horizontal = 18.dp, vertical = 6.dp),
                            modifier = Modifier.height(32.dp)
                        ) {
                            Text(
                                text = s.policySaveStrategy,
                                style = MaterialTheme.typography.labelMedium.copy(
                                    fontSize = 12.5.sp,
                                    fontWeight = FontWeight.Bold,
                                    color = Color.White
                                )
                            )
                        }
                    }
                }
            }
        }
    }
}
