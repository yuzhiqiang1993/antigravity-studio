package com.yuzhiqiang.antigravity.ui.dialogs

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.ChatBubbleOutline
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material.icons.outlined.Remove
import androidx.compose.material.icons.outlined.Speed
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.account.WakeModelOption
import com.yuzhiqiang.antigravity.ui.components.StudioCheckbox
import com.yuzhiqiang.antigravity.ui.components.StudioTonalButton
import com.yuzhiqiang.antigravity.ui.i18n.strings
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark

/**
 * 步骤二：选模型和配置以及并发数视图（纯净配置面板）
 */
@Composable
internal fun StepConfigureModelsView(
    modifier: Modifier = Modifier,
    selectedCount: Int,
    wakeGemini: Boolean,
    wakeClaude: Boolean,
    geminiOptions: List<WakeModelOption>,
    claudeOptions: List<WakeModelOption>,
    selectedGeminiModelId: String,
    selectedClaudeModelId: String,
    effectiveConcurrency: Int,
    recommendedConcurrency: Int,
    wakePrompt: String,
    defaultPrompt: String,
    onToggleWakeGemini: (Boolean) -> Unit,
    onToggleWakeClaude: (Boolean) -> Unit,
    onSelectGeminiModel: (String) -> Unit,
    onSelectClaudeModel: (String) -> Unit,
    onConcurrencyChange: (Int) -> Unit,
    onPromptChange: (String) -> Unit,
    onResetPrompt: () -> Unit
) {
    val s = strings()
    val isDark = MaterialTheme.isDark

    Column(
        modifier = modifier,
        verticalArrangement = Arrangement.spacedBy(14.dp)
    ) {
        // 1. 官方模型族双子卡片（Google Gemini & Anthropic Claude）
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            ModelDeckCard(
                modifier = Modifier.weight(1f),
                title = s.accountsWakeTargetGemini,
                badge = "Google",
                accentColor = MaterialTheme.colorScheme.primary,
                isChecked = wakeGemini,
                onCheckedChange = onToggleWakeGemini,
                options = geminiOptions,
                selectedId = selectedGeminiModelId,
                onSelectOption = onSelectGeminiModel,
                disabled = false
            )

            ModelDeckCard(
                modifier = Modifier.weight(1f),
                title = s.accountsWakeTargetClaude,
                badge = "Anthropic",
                accentColor = MaterialTheme.colorScheme.secondary,
                isChecked = wakeClaude,
                onCheckedChange = onToggleWakeClaude,
                options = claudeOptions,
                selectedId = selectedClaudeModelId,
                onSelectOption = onSelectClaudeModel,
                disabled = false
            )
        }

        // 2. 并发数控制栏（Studio 紧凑型步进器）
        Surface(
            shape = RoundedCornerShape(12.dp),
            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.25f else 0.35f),
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f)),
            modifier = Modifier.fillMaxWidth()
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Icon(
                        imageVector = Icons.Outlined.Speed,
                        contentDescription = null,
                        modifier = Modifier.size(18.dp),
                        tint = MaterialTheme.colorScheme.primary
                    )
                    Text(
                        text = s.accountsWakeConcurrencyLabel,
                        style = MaterialTheme.typography.bodyMedium.copy(fontWeight = FontWeight.SemiBold, fontSize = 14.sp),
                        color = MaterialTheme.colorScheme.onSurface
                    )
                    Text(
                        text = "(${s.accountsWakeConcurrencyHint(recommendedConcurrency, 1, selectedCount.coerceAtLeast(1))})",
                        style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.sp),
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }

                Surface(
                    shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                    color = MaterialTheme.colorScheme.surface,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f))
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        modifier = Modifier.padding(horizontal = 4.dp, vertical = 4.dp)
                    ) {
                        StudioTonalButton(
                            text = "",
                            icon = Icons.Outlined.Remove,
                            onClick = {
                                if (effectiveConcurrency > 1) {
                                    onConcurrencyChange(effectiveConcurrency - 1)
                                }
                            },
                            enabled = effectiveConcurrency > 1,
                            height = 26.dp,
                            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                            contentPadding = PaddingValues(horizontal = 6.dp)
                        )

                        Text(
                            text = "$effectiveConcurrency",
                            style = MaterialTheme.typography.bodyMedium.copy(fontWeight = FontWeight.Bold, fontSize = 14.sp),
                            modifier = Modifier.padding(horizontal = 10.dp)
                        )

                        StudioTonalButton(
                            text = "",
                            icon = Icons.Outlined.Add,
                            onClick = {
                                if (effectiveConcurrency < selectedCount) {
                                    onConcurrencyChange(effectiveConcurrency + 1)
                                }
                            },
                            enabled = effectiveConcurrency < selectedCount,
                            height = 26.dp,
                            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                            contentPadding = PaddingValues(horizontal = 6.dp)
                        )
                    }
                }
            }
        }

        // 3. 唤醒提示词大输入框区域（自适应占据空间）
        Surface(
            shape = RoundedCornerShape(14.dp),
            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.25f else 0.35f),
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f)),
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f)
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.ChatBubbleOutline,
                            contentDescription = null,
                            modifier = Modifier.size(18.dp),
                            tint = MaterialTheme.colorScheme.primary
                        )
                        Text(
                            text = s.accountsWakePromptLabel,
                            style = MaterialTheme.typography.bodyMedium.copy(fontWeight = FontWeight.SemiBold, fontSize = 14.sp),
                            color = MaterialTheme.colorScheme.onSurface
                        )
                    }

                    if (wakePrompt != defaultPrompt) {
                        StudioTonalButton(
                            text = s.accountsWakePromptReset,
                            onClick = onResetPrompt,
                            height = 24.dp,
                            shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.xs),
                            contentPadding = PaddingValues(horizontal = 8.dp)
                        )
                    }
                }

                // 大多行输入框
                Surface(
                    shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                    color = MaterialTheme.colorScheme.surface,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f)),
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f)
                ) {
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .padding(12.dp),
                        contentAlignment = Alignment.TopStart
                    ) {
                        if (wakePrompt.isEmpty()) {
                            Text(
                                text = s.accountsWakePromptPlaceholder,
                                style = MaterialTheme.typography.bodyMedium.copy(fontSize = 14.sp, lineHeight = 20.sp),
                                color = MaterialTheme.colorScheme.outline
                            )
                        }
                        BasicTextField(
                            value = wakePrompt,
                            onValueChange = onPromptChange,
                            textStyle = TextStyle(
                                color = MaterialTheme.colorScheme.onSurface,
                                fontSize = 14.sp,
                                lineHeight = 20.sp
                            ),
                            cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
                            modifier = Modifier.fillMaxSize()
                        )
                    }
                }
            }
        }
    }
}

/**
 * 官方模型卡片（Model Deck Card）
 */
@Composable
private fun ModelDeckCard(
    modifier: Modifier = Modifier,
    title: String,
    badge: String,
    accentColor: Color,
    isChecked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    options: List<WakeModelOption>,
    selectedId: String,
    onSelectOption: (String) -> Unit,
    disabled: Boolean
) {
    val isDark = MaterialTheme.isDark
    val selectedOption = options.firstOrNull { it.id == selectedId }
        ?: options.firstOrNull()
        ?: WakeModelOption(selectedId, selectedId)

    var expandedMenu by remember { mutableStateOf(false) }

    Surface(
        shape = RoundedCornerShape(12.dp),
        color = if (isChecked) {
            accentColor.copy(alpha = if (isDark) 0.08f else 0.04f)
        } else {
            MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.16f else 0.22f)
        },
        border = BorderStroke(
            1.dp,
            if (isChecked) accentColor.copy(alpha = 0.40f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.22f)
        ),
        modifier = modifier
    ) {
        Column(
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    StudioCheckbox(
                        checked = isChecked,
                        onCheckedChange = { if (!disabled) onCheckedChange(it) },
                        enabled = !disabled
                    )

                    Text(
                        text = title,
                        style = MaterialTheme.typography.bodyMedium.copy(
                            fontWeight = if (isChecked) FontWeight.Bold else FontWeight.Medium,
                            fontSize = 14.sp
                        ),
                        color = if (isChecked) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.outline
                    )
                }

                Surface(
                    shape = RoundedCornerShape(4.dp),
                    color = if (isChecked) accentColor.copy(alpha = 0.12f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f),
                    border = BorderStroke(1.dp, if (isChecked) accentColor.copy(alpha = 0.35f) else Color.Transparent)
                ) {
                    Text(
                        text = badge,
                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp, fontWeight = FontWeight.SemiBold),
                        color = if (isChecked) accentColor else MaterialTheme.colorScheme.outline,
                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                    )
                }
            }

            Box {
                val triggerEnabled = isChecked && !disabled
                Surface(
                    shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                    color = if (triggerEnabled) MaterialTheme.colorScheme.surface else MaterialTheme.colorScheme.surface.copy(alpha = 0.5f),
                    border = BorderStroke(
                        1.dp,
                        if (triggerEnabled) {
                            if (expandedMenu) accentColor.copy(alpha = 0.8f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f)
                        } else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f)
                    ),
                    shadowElevation = if (triggerEnabled && expandedMenu) 2.dp else 0.dp,
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(StudioDesignTokens.Sizes.topButtonHeight)
                        .pointerHoverIcon(if (triggerEnabled) PointerIcon.Hand else PointerIcon.Default)
                        .clickable(enabled = triggerEnabled) { expandedMenu = true }
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxSize()
                            .padding(horizontal = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = selectedOption.displayName,
                            style = MaterialTheme.typography.bodySmall.copy(
                                fontWeight = FontWeight.SemiBold,
                                fontSize = StudioDesignTokens.TextSize.body
                            ),
                            color = if (triggerEnabled) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.outline,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )

                        Icon(
                            imageVector = Icons.Outlined.KeyboardArrowDown,
                            contentDescription = null,
                            modifier = Modifier.size(18.dp),
                            tint = if (triggerEnabled) accentColor else MaterialTheme.colorScheme.outline
                        )
                    }
                }

                DropdownMenu(
                    expanded = expandedMenu,
                    onDismissRequest = { expandedMenu = false },
                    modifier = Modifier
                        .widthIn(min = 280.dp, max = 360.dp)
                        .heightIn(max = 260.dp)
                ) {
                    options.forEach { opt ->
                        val isItemCurrent = opt.id == selectedId
                        DropdownMenuItem(
                            text = {
                                Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                    Text(
                                        text = opt.displayName,
                                        style = MaterialTheme.typography.bodySmall.copy(
                                            fontWeight = if (isItemCurrent) FontWeight.Bold else FontWeight.Medium,
                                            fontSize = 14.sp
                                        ),
                                        color = if (isItemCurrent) accentColor else MaterialTheme.colorScheme.onSurface,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                    if (opt.displayName != opt.id && opt.id.isNotBlank()) {
                                        Text(
                                            text = opt.id,
                                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 12.sp),
                                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.65f),
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                }
                            },
                            trailingIcon = {
                                if (isItemCurrent) {
                                    Icon(
                                        imageVector = Icons.Outlined.Check,
                                        contentDescription = null,
                                        tint = accentColor,
                                        modifier = Modifier.size(16.dp)
                                    )
                                }
                            },
                            onClick = {
                                onSelectOption(opt.id)
                                expandedMenu = false
                            }
                        )
                    }
                }
            }
        }
    }
}
