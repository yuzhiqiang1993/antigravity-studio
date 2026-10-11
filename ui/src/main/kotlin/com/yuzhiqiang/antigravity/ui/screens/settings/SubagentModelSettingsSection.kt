package com.yuzhiqiang.antigravity.ui.screens.settings

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.Shield
import androidx.compose.material.icons.outlined.SmartToy
import androidx.compose.material.icons.outlined.Sync
import androidx.compose.material.icons.outlined.Tune
import androidx.compose.material.icons.outlined.WarningAmber
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.ModelVariantKind
import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import com.yuzhiqiang.antigravity.domain.model.SubagentModelMode
import com.yuzhiqiang.antigravity.domain.model.SubagentModelPolicy
import com.yuzhiqiang.antigravity.i18n.Strings
import com.yuzhiqiang.antigravity.ui.components.StudioCard
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenu
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownMenuItem
import com.yuzhiqiang.antigravity.ui.components.StudioDropdownTrigger
import com.yuzhiqiang.antigravity.ui.components.StudioMenuDivider
import com.yuzhiqiang.antigravity.ui.components.StudioMenuSectionHeader
import com.yuzhiqiang.antigravity.ui.components.StudioPillGroup
import com.yuzhiqiang.antigravity.ui.components.StudioPillOption
import com.yuzhiqiang.antigravity.ui.screens.models.groupOfficialModels
import com.yuzhiqiang.antigravity.ui.theme.AppTokens

/**
 * 宿主客户端可见的可用模型候选结构。
 *
 * 严格与 Antigravity IDE 宿主端及 Studio 模型管理页面当前已启用的模型 100% 对齐：
 * - 官方模型：排除所有处于禁用名单中的模型；
 * - 三方服务商：仅包含已启用服务商中已启用绑定的生效模型。
 */
data class SubagentModelCandidate(
    val id: String,
    val displayName: String,
    val sourceName: String,
    val isOfficial: Boolean
)

/**
 * 子代理模型策略设置节。
 *
 * 选项包含三种清晰策略：
 * 1. 官方默认（保底/兜底配置）：保持 Antigravity 官方原生策略；
 * 2. 子代理模型跟随主模型：子代理自动继承当前会话的主模型；
 * 3. 全局设置子代理的模型：强制统一使用选定的模型（仅从宿主能显示出来的可用模型中挑选）。
 */
@Composable
fun SubagentModelSettingsSection(
    config: AppConfig,
    officialModels: List<OfficialCatalogModel>,
    onUpdatePolicy: (SubagentModelPolicy) -> Unit,
    s: Strings,
    modifier: Modifier = Modifier
) {
    val policy = config.subagentModelPolicy
    val candidates = remember(config, officialModels, s) {
        resolveHostVisibleSubagentCandidates(config, officialModels, s)
    }

    // 官方兜底模式实际使用的模型：直接从实时目录数据的档位归属解析，不依赖本地配置
    val officialTierModelNames = remember(officialModels) {
        resolveOfficialTierModelNames(officialModels)
    }

    val isCurrentModelAvailable = policy.mode != SubagentModelMode.CUSTOM ||
            policy.modelId.isNullOrBlank() ||
            candidates.any { it.id == policy.modelId }

    Column(
        modifier = modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.md)
    ) {
        StudioCard(modifier = Modifier.fillMaxWidth()) {
            Column(
                modifier = Modifier.padding(
                    horizontal = AppTokens.Spacing.card,
                    vertical = AppTokens.Spacing.md
                ),
                verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.md)
            ) {
                // 卡片标题
                SettingsCardTitle(Icons.Outlined.SmartToy, s.settingsSubagentModel)
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f))

                // 1. 执行策略胶囊切换器 (与网络代理连接方式完全保持一致)
                SettingRow(
                    icon = Icons.Outlined.Tune,
                    title = s.settingsSubagentModeTitle,
                    description = s.settingsSubagentModeDesc,
                    modifier = Modifier.padding(vertical = 4.dp)
                ) {
                    SubagentModelModePillGroup(
                        selectedMode = policy.mode,
                        onSelectMode = { newMode ->
                            val targetModelId = if (newMode == SubagentModelMode.CUSTOM) {
                                policy.modelId ?: candidates.firstOrNull()?.id
                            } else {
                                policy.modelId
                            }
                            onUpdatePolicy(SubagentModelPolicy(mode = newMode, modelId = targetModelId))
                        },
                        s = s
                    )
                }

                // 2. 模式说明横幅（明确告知用户当前模式的工作机制与兜底关系）
                PolicyModeBanner(
                    mode = policy.mode,
                    isModelAvailable = isCurrentModelAvailable,
                    s = s
                )

                // 3. 目标模型行：仅在「官方默认」与「全局指定模型」下展示。
                //    官方默认展示实时目录档位指向的模型，全局指定提供下拉选择；
                //    「跟随主模型」的模型由主会话决定，这里不展示以免误导。
                val isTargetModelVisible = policy.mode != SubagentModelMode.INHERIT
                val isOfficialMode = policy.mode == SubagentModelMode.OFFICIAL_DEFAULT

                AnimatedVisibility(
                    visible = isTargetModelVisible,
                    enter = fadeIn() + expandVertically(),
                    exit = fadeOut() + shrinkVertically()
                ) {
                    Column(verticalArrangement = Arrangement.spacedBy(AppTokens.Spacing.sm)) {
                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.7f))

                        val rowDescription = if (isOfficialMode && officialTierModelNames.isNotEmpty()) {
                            s.settingsSubagentOfficialTargetDesc
                        } else {
                            s.settingsSubagentTargetModelDesc
                        }

                        SettingRow(
                            icon = Icons.Outlined.SmartToy,
                            title = s.settingsSubagentTargetModel,
                            description = rowDescription,
                            modifier = Modifier.padding(vertical = 4.dp)
                        ) {
                            // 官方兜底：只读展示实时档位模型，不做下拉交互
                            if (isOfficialMode) {
                                OfficialTierModelChips(modelNames = officialTierModelNames, s = s)
                                return@SettingRow
                            }

                            var expanded by remember { mutableStateOf(false) }
                            val activeCandidate = candidates.firstOrNull { it.id == policy.modelId }
                            val triggerText = when {
                                activeCandidate != null -> "[${activeCandidate.sourceName}] ${activeCandidate.displayName}"
                                !policy.modelId.isNullOrBlank() -> policy.modelId.orEmpty()
                                else -> s.commonNotSet
                            }

                            Box {
                                StudioDropdownTrigger(
                                    text = triggerText,
                                    onClick = { expanded = !expanded },
                                    isActive = expanded,
                                    leadingIcon = Icons.Outlined.SmartToy,
                                    fillWidth = true,
                                    height = 32.dp,
                                    fontSize = 12.sp,
                                    modifier = Modifier.width(280.dp)
                                )

                                StudioDropdownMenu(
                                    expanded = expanded,
                                    onDismissRequest = { expanded = false },
                                    modifier = Modifier.width(280.dp)
                                ) {
                                    val groupedCandidates = candidates.groupBy { it.sourceName }
                                    groupedCandidates.entries.forEachIndexed { groupIndex, (sourceName, items) ->
                                        if (groupIndex > 0) {
                                            StudioMenuDivider()
                                        }
                                        StudioMenuSectionHeader(sourceName)
                                        items.forEach { candidate ->
                                            val isSelected = candidate.id == policy.modelId
                                            StudioDropdownMenuItem(
                                                text = candidate.displayName,
                                                isSelected = isSelected,
                                                showCheckSlot = true,
                                                fontSize = 12.sp,
                                                onClick = {
                                                    onUpdatePolicy(
                                                        SubagentModelPolicy(
                                                            mode = SubagentModelMode.CUSTOM,
                                                            modelId = candidate.id
                                                        )
                                                    )
                                                    expanded = false
                                                }
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

/**
 * 子代理执行策略胶囊单选组：
 * 样式与网络代理连接方式 (OutboundProxyModePillGroup) 100% 保持完全统一的设计语言与交互风格。
 */
@Composable
internal fun SubagentModelModePillGroup(
    selectedMode: SubagentModelMode,
    onSelectMode: (SubagentModelMode) -> Unit,
    s: Strings,
    modifier: Modifier = Modifier
) {
    val options = remember(s) {
        listOf(
            StudioPillOption(SubagentModelMode.OFFICIAL_DEFAULT, s.settingsSubagentModeOfficial),
            StudioPillOption(SubagentModelMode.INHERIT, s.settingsSubagentModeInherit),
            StudioPillOption(SubagentModelMode.CUSTOM, s.settingsSubagentModeCustom)
        )
    }

    StudioPillGroup(
        options = options,
        selectedValue = selectedMode,
        onSelect = onSelectMode,
        modifier = modifier
    )
}

/**
 * 官方兜底模式的只读档位模型展示。
 *
 * 这些名称直接来自实时拉取的目录数据（各模型通过 tierGroupIds 标注所属档位），
 * 因此目录刷新后展示会同步更新，无需用户手动干预。
 */
@Composable
private fun OfficialTierModelChips(
    modelNames: List<String>,
    s: Strings,
    modifier: Modifier = Modifier
) {
    Row(
        modifier = modifier,
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(AppTokens.Spacing.xs)
    ) {
        if (modelNames.isEmpty()) {
            Text(
                text = s.commonNotSet,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
            return
        }

        modelNames.forEach { name ->
            Box(
                modifier = Modifier
                    .clip(RoundedCornerShape(6.dp))
                    .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.7f))
                    .border(
                        1.dp,
                        MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f),
                        RoundedCornerShape(6.dp)
                    )
                    .padding(horizontal = 8.dp, vertical = 3.dp)
            ) {
                Text(
                    text = name,
                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 11.5.sp),
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1
                )
            }
        }
    }
}

/**
 * 策略模式视觉提示横幅。
 */
@Composable
private fun PolicyModeBanner(
    mode: SubagentModelMode,
    isModelAvailable: Boolean,
    s: Strings,
    modifier: Modifier = Modifier
) {
    val (icon, title, desc, tintColor) = when {
        mode == SubagentModelMode.CUSTOM && !isModelAvailable -> {
            Quad(
                Icons.Outlined.WarningAmber,
                s.commonError,
                s.settingsSubagentModelNotFound,
                MaterialTheme.colorScheme.error
            )
        }
        mode == SubagentModelMode.OFFICIAL_DEFAULT -> {
            Quad(
                Icons.Outlined.Shield,
                s.settingsSubagentModeOfficial,
                s.settingsSubagentModeOfficialDesc,
                MaterialTheme.colorScheme.primary
            )
        }
        mode == SubagentModelMode.INHERIT -> {
            Quad(
                Icons.Outlined.Sync,
                s.settingsSubagentModeInherit,
                s.settingsSubagentModeInheritDesc,
                MaterialTheme.colorScheme.tertiary
            )
        }
        else -> {
            Quad(
                Icons.Outlined.Info,
                s.settingsSubagentModeCustom,
                s.settingsSubagentModeCustomDesc,
                MaterialTheme.colorScheme.primary
            )
        }
    }

    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(8.dp))
            .background(tintColor.copy(alpha = 0.08f))
            .border(1.dp, tintColor.copy(alpha = 0.2f), RoundedCornerShape(8.dp))
            .padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = tintColor,
            modifier = Modifier.size(18.dp)
        )
        Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                text = title,
                style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
                color = MaterialTheme.colorScheme.onSurface
            )
            Text(
                text = desc,
                style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.5.sp),
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
        }
    }
}

private data class Quad<A, B, C, D>(val first: A, val second: B, val third: C, val fourth: D)

/**
 * 严格提取宿主客户端可见且已启用的可用模型候选列表：
 *
 * 1. 官方已启用模型（对齐 groupOfficialModels，且严格排除处于 disabledOfficialCatalogModelIds 的模型）；
 * 2. 三方服务商模型（对齐各启用服务商下已启用绑定的生效变体）。
 */
fun resolveHostVisibleSubagentCandidates(
    config: AppConfig,
    officialModels: List<OfficialCatalogModel>,
    s: Strings
): List<SubagentModelCandidate> {
    val candidates = mutableListOf<SubagentModelCandidate>()
    val disabledOfficialIds = config.disabledOfficialCatalogModelIds.toSet()

    // 1. 提取官方启用模型
    val officialGroups = groupOfficialModels(officialModels)
    for (group in officialGroups) {
        // 过滤出该分组中未被禁用的变体
        val enabledVariants = group.variants.filter { it.model.catalogModelId !in disabledOfficialIds }
        for (variant in enabledVariants) {
            val model = variant.model
            val name = if (model.displayName.isNotBlank()) {
                model.displayName
            } else if (variant.label.isNotBlank() && variant.label != "Default") {
                "${group.baseName} (${variant.label})"
            } else {
                group.baseName
            }
            candidates.add(
                SubagentModelCandidate(
                    id = model.catalogModelId,
                    displayName = name,
                    sourceName = s.modelsOfficialDefault,
                    isOfficial = true
                )
            )
        }
    }

    // 2. 提取自定义服务商启用模型
    val providersById = config.providers.associateBy { it.id }
    val enabledBindings = config.providerModelBindings.filter { it.enabled }
    val enabledVariants = config.modelRouteVariants.filter {
        it.kind != ModelVariantKind.TIERED && it.enabled && it.catalogModelId.isNotBlank()
    }

    for (binding in enabledBindings) {
        val provider = providersById[binding.providerConfigId] ?: continue
        val bindingVariants = enabledVariants.filter { it.bindingId == binding.bindingId }
        for (variant in bindingVariants) {
            candidates.add(
                SubagentModelCandidate(
                    id = variant.catalogModelId,
                    displayName = variant.displayName.ifBlank { binding.effectiveName },
                    sourceName = provider.name.ifBlank { "Custom" },
                    isOfficial = false
                )
            )
        }
    }

    return candidates.distinctBy { it.id }
}

/**
 * 从实时拉取的官方目录数据中解析子代理档位实际指向的模型名称。
 *
 * Antigravity 客户端拉起子代理时读取 `tieredModelIds` 的 flash / pro / flashLite 三档，
 * 而每个模型在目录里通过 `tierGroupIds` 反向标注自己所属的档位组。这里按档位顺序
 * 取出各档当前指向的模型，因此展示结果始终跟随最新拉取的目录，不依赖任何本地缓存配置。
 *
 * 同一档位命中多个模型时只取首个，避免展示过长。
 */
fun resolveOfficialTierModelNames(officialModels: List<OfficialCatalogModel>): List<String> {
    if (officialModels.isEmpty()) return emptyList()
    return SUBAGENT_TIER_KEYS.mapNotNull { tierKey ->
        officialModels
            .firstOrNull { model -> model.tierGroupIds.any { it.equals(tierKey, ignoreCase = true) } }
            ?.let { model -> model.displayName.ifBlank { model.catalogModelId } }
    }.distinct()
}

/** Antigravity 客户端解析子代理模型的三个档位键，与 CatalogInjector 的改写目标一致。 */
private val SUBAGENT_TIER_KEYS = listOf("flash", "pro", "flashLite")

