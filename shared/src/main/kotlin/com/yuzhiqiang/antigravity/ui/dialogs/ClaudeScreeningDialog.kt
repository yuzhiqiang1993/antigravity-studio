package com.yuzhiqiang.antigravity.ui.dialogs

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.i18n.currentStrings
import com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe
import com.yuzhiqiang.antigravity.services.account.AccountClaudeScreeningState
import com.yuzhiqiang.antigravity.services.account.ClaudeScreeningService
import com.yuzhiqiang.antigravity.services.account.ClaudeScreeningStatus
import com.yuzhiqiang.antigravity.ui.components.*
import com.yuzhiqiang.antigravity.ui.presentation.AppViewModel
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioBadgeColors
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark
import kotlinx.coroutines.launch

@Composable
fun ClaudeScreeningDialog(
    viewModel: AppViewModel,
    accounts: List<AccountInfo>,
    isPrivacyMode: Boolean,
    onDismiss: () -> Unit
) {
    val s = currentStrings()
    val isDark = MaterialTheme.isDark
    val scope = rememberCoroutineScope()
    val progress by viewModel.claudeScreeningService.progress.collectAsState()
    val officialModels by viewModel.officialModels.collectAsState()
    val probeModels by OfficialCatalogProbe.officialModelsFlow.collectAsState()
    val isFetchingOfficialModels by viewModel.isFetchingOfficialModels.collectAsState()
    val officialModelsError by viewModel.officialModelsError.collectAsState()

    val availableClaudeModels = remember(officialModels, probeModels) {
        val combined = officialModels.ifEmpty { probeModels }.ifEmpty { OfficialCatalogProbe.lastParsedModels }
        ClaudeScreeningService.extractClaudeModels(combined)
    }

    var testRounds by remember { mutableStateOf(3) }
    var selectedModelIds by remember { mutableStateOf<Set<String>>(emptySet()) }

    LaunchedEffect(Unit) {
        if (availableClaudeModels.isEmpty() && !isFetchingOfficialModels) {
            viewModel.fetchOfficialClaudeModels()
        }
        viewModel.claudeScreeningService.prepareScreening(
            accounts = accounts,
            defaultRounds = testRounds,
            modelCount = availableClaudeModels.size.coerceAtLeast(1)
        )
    }

    LaunchedEffect(availableClaudeModels) {
        if (availableClaudeModels.isNotEmpty() && !progress.isRunning) {
            val allIds = availableClaudeModels.map { it.id }.toSet()
            val validSelected = selectedModelIds.filter { it in allIds }.toSet()
            selectedModelIds = if (validSelected.isNotEmpty()) validSelected else allIds
            viewModel.claudeScreeningService.prepareScreening(
                accounts = accounts,
                defaultRounds = testRounds,
                modelCount = selectedModelIds.size.coerceAtLeast(1)
            )
        }
    }

    Dialog(onDismissRequest = onDismiss) {
        Surface(
            modifier = Modifier
                .width(620.dp)
                .heightIn(max = 680.dp),
            shape = RoundedCornerShape(16.dp),
            color = MaterialTheme.colorScheme.surface,
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.65f)),
            shadowElevation = 24.dp
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(22.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp)
            ) {
                // 1. 标题栏
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Surface(
                            shape = CircleShape,
                            color = MaterialTheme.colorScheme.primaryContainer,
                            modifier = Modifier.size(36.dp)
                        ) {
                            Box(contentAlignment = Alignment.Center) {
                                Icon(
                                    imageVector = Icons.Outlined.AutoAwesome,
                                    contentDescription = null,
                                    modifier = Modifier.size(20.dp),
                                    tint = MaterialTheme.colorScheme.primary
                                )
                            }
                        }
                        Column {
                            Text(
                                text = s.accountsClaudeScreeningTitle,
                                style = MaterialTheme.typography.titleMedium.copy(
                                    fontWeight = FontWeight.Bold,
                                    fontSize = 17.sp
                                )
                            )
                            Text(
                                text = s.accountsClaudeScreeningDesc,
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }

                    IconButton(
                        onClick = onDismiss,
                        modifier = Modifier.size(32.dp)
                    ) {
                        Icon(
                            Icons.Outlined.Close,
                            contentDescription = null,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f))

                // 2. 配置选项栏 (测试模型选择 + 测试轮数 + 自动归组开关)
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.35f))
                        .padding(horizontal = 14.dp, vertical = 10.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    // 第一行：测试模型多选 + 自动归组复选框
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            modifier = Modifier
                                .weight(1f, fill = false)
                                .horizontalScroll(rememberScrollState())
                        ) {
                            Text(
                                text = "${s.accountsClaudeScreeningModels}:",
                                style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.Medium),
                                color = MaterialTheme.colorScheme.onSurface
                            )

                            if (isFetchingOfficialModels) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    CircularProgressIndicator(
                                        modifier = Modifier.size(14.dp),
                                        strokeWidth = 2.dp,
                                        color = MaterialTheme.colorScheme.primary
                                    )
                                    Text(
                                        text = "正在从官方账号同步模型...",
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.primary,
                                        fontSize = 11.sp
                                    )
                                }
                            } else if (availableClaudeModels.isEmpty()) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                                ) {
                                    Text(
                                        text = "暂无官方 Claude 模型",
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        fontSize = 11.sp
                                    )
                                    IconButton(
                                        onClick = { viewModel.fetchOfficialClaudeModels() },
                                        modifier = Modifier.size(24.dp)
                                    ) {
                                        Icon(
                                            Icons.Outlined.Refresh,
                                            contentDescription = "重新拉取官方模型",
                                            modifier = Modifier.size(15.dp),
                                            tint = MaterialTheme.colorScheme.primary
                                        )
                                    }
                                }
                            } else {
                                availableClaudeModels.forEach { modelOption ->
                                    val isSelected = selectedModelIds.contains(modelOption.id)
                                    FilterChip(
                                        selected = isSelected,
                                        onClick = {
                                            if (!progress.isRunning) {
                                                if (isSelected) {
                                                    if (selectedModelIds.size > 1) {
                                                        val next = selectedModelIds - modelOption.id
                                                        selectedModelIds = next
                                                        viewModel.claudeScreeningService.prepareScreening(accounts, testRounds, next.size)
                                                    } else {
                                                        viewModel.showNotice(s.accountsClaudeScreeningSelectAtLeastOneModel, NoticeKind.WARNING)
                                                    }
                                                } else {
                                                    val next = selectedModelIds + modelOption.id
                                                    selectedModelIds = next
                                                    viewModel.claudeScreeningService.prepareScreening(accounts, testRounds, next.size)
                                                }
                                            }
                                        },
                                        enabled = !progress.isRunning,
                                        leadingIcon = if (isSelected) {
                                            {
                                                Icon(
                                                    Icons.Outlined.Check,
                                                    contentDescription = null,
                                                    modifier = Modifier.size(13.dp)
                                                )
                                            }
                                        } else null,
                                        label = {
                                            Text(
                                                text = modelOption.displayName,
                                                fontSize = 11.sp,
                                                fontWeight = if (isSelected) FontWeight.Bold else FontWeight.Normal
                                            )
                                        },
                                        modifier = Modifier.height(28.dp),
                                        colors = FilterChipDefaults.filterChipColors(
                                            selectedContainerColor = MaterialTheme.colorScheme.primaryContainer,
                                            selectedLabelColor = MaterialTheme.colorScheme.onPrimaryContainer
                                        )
                                    )
                                }
                            }
                        }
                    }

                    // 第二行：测试轮数
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Text(
                            text = "${s.accountsClaudeScreeningRounds}:",
                            style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.Medium),
                            color = MaterialTheme.colorScheme.onSurface
                        )

                        listOf(3, 4, 5).forEach { r ->
                            val isSelected = testRounds == r
                            FilterChip(
                                selected = isSelected,
                                onClick = {
                                    if (!progress.isRunning) {
                                        testRounds = r
                                        viewModel.claudeScreeningService.prepareScreening(accounts, r, selectedModelIds.size)
                                    }
                                },
                                enabled = !progress.isRunning,
                                label = {
                                    Text(
                                        text = if (r == 3) "3次 (推荐)" else "${r}次",
                                        fontSize = 11.sp,
                                        fontWeight = if (isSelected) FontWeight.Bold else FontWeight.Normal
                                    )
                                },
                                modifier = Modifier.height(28.dp),
                                colors = FilterChipDefaults.filterChipColors(
                                    selectedContainerColor = MaterialTheme.colorScheme.primaryContainer,
                                    selectedLabelColor = MaterialTheme.colorScheme.onPrimaryContainer
                                )
                            )
                        }
                    }
                }

                // 3. 全选/取消全选 + 进度统计
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        val allSelected = accounts.isNotEmpty() && accounts.all {
                            progress.states[it.id]?.isSelected == true
                        }
                        StudioCheckbox(
                            checked = allSelected,
                            onCheckedChange = {
                                if (!progress.isRunning) {
                                    viewModel.claudeScreeningService.setAllSelected(it)
                                }
                            },
                            enabled = !progress.isRunning
                        )
                        Text(
                            text = "选择要测试的账号 (${progress.totalCount}/${accounts.size})",
                            style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.Medium),
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }

                    if (progress.finishedCount > 0 || progress.isRunning) {
                        Text(
                            text = s.accountsClaudeScreeningSuccessCount(progress.successCount, progress.failedCount),
                            style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.Bold),
                            color = MaterialTheme.colorScheme.primary
                        )
                    }
                }

                // 4. 账号列表
                LazyColumn(
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f)
                        .clip(RoundedCornerShape(10.dp))
                        .border(
                            1.dp,
                            MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f),
                            RoundedCornerShape(10.dp)
                        ),
                    contentPadding = PaddingValues(8.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    items(accounts, key = { it.id }) { acc ->
                        val state = progress.states[acc.id] ?: AccountClaudeScreeningState(
                            accountId = acc.id,
                            email = acc.email,
                            totalAttempts = testRounds
                        )

                        val displayEmail = if (isPrivacyMode) acc.maskedEmail() else acc.email

                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .background(
                                    when (state.status) {
                                        ClaudeScreeningStatus.SUCCESS -> MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.25f)
                                        ClaudeScreeningStatus.FAILED -> MaterialTheme.colorScheme.errorContainer.copy(alpha = 0.20f)
                                        ClaudeScreeningStatus.TESTING -> MaterialTheme.colorScheme.secondaryContainer.copy(alpha = 0.25f)
                                        ClaudeScreeningStatus.PENDING -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.20f)
                                    }
                                )
                                .padding(horizontal = 10.dp, vertical = 8.dp),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                                modifier = Modifier.weight(1f)
                            ) {
                                StudioCheckbox(
                                    checked = state.isSelected,
                                    onCheckedChange = {
                                        if (!progress.isRunning) {
                                            viewModel.claudeScreeningService.toggleAccountSelection(acc.id, it)
                                        }
                                    },
                                    enabled = !progress.isRunning
                                )

                                Column(modifier = Modifier.weight(1f)) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                                    ) {
                                        Text(
                                            text = displayEmail,
                                            style = MaterialTheme.typography.bodyMedium.copy(fontWeight = FontWeight.SemiBold),
                                            color = MaterialTheme.colorScheme.onSurface,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )

                                        if (acc.claudeStatus != ClaudeStatus.UNTESTED) {
                                            ClaudeStatusBadge(status = acc.claudeStatus, isDark = isDark)
                                        }
                                    }

                                    if (state.message.isNotBlank()) {
                                        Text(
                                            text = state.message,
                                            style = MaterialTheme.typography.bodySmall,
                                            fontSize = 11.sp,
                                            color = when (state.status) {
                                                ClaudeScreeningStatus.SUCCESS -> MaterialTheme.colorScheme.primary
                                                ClaudeScreeningStatus.FAILED -> MaterialTheme.colorScheme.error
                                                else -> MaterialTheme.colorScheme.onSurfaceVariant
                                            },
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                }
                            }

                            // 状态标签
                            when (state.status) {
                                ClaudeScreeningStatus.PENDING -> {
                                    Text(
                                        text = "待测试",
                                        fontSize = 11.sp,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant
                                    )
                                }
                                ClaudeScreeningStatus.TESTING -> {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                                    ) {
                                        CircularProgressIndicator(
                                            modifier = Modifier.size(14.dp),
                                            strokeWidth = 2.dp,
                                            color = MaterialTheme.colorScheme.primary
                                        )
                                        Text(
                                            text = s.accountsClaudeScreeningStatusTesting(state.currentAttempt, state.totalAttempts),
                                            fontSize = 11.sp,
                                            fontWeight = FontWeight.Medium,
                                            color = MaterialTheme.colorScheme.primary
                                        )
                                    }
                                }
                                ClaudeScreeningStatus.SUCCESS -> {
                                    Surface(
                                        shape = RoundedCornerShape(4.dp),
                                        color = MaterialTheme.colorScheme.primaryContainer,
                                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.5f))
                                    ) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(3.dp),
                                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                        ) {
                                            Icon(
                                                Icons.Outlined.CheckCircle,
                                                contentDescription = null,
                                                modifier = Modifier.size(12.dp),
                                                tint = MaterialTheme.colorScheme.primary
                                            )
                                            Text(
                                                text = s.accountsClaudeScreeningStatusSuccess,
                                                fontSize = 11.sp,
                                                fontWeight = FontWeight.Bold,
                                                color = MaterialTheme.colorScheme.onPrimaryContainer
                                            )
                                        }
                                    }
                                }
                                ClaudeScreeningStatus.FAILED -> {
                                    if (state.assignedStatus == ClaudeStatus.RATE_LIMITED) {
                                        Surface(
                                            shape = RoundedCornerShape(4.dp),
                                            color = MaterialTheme.colorScheme.tertiaryContainer.copy(alpha = 0.6f),
                                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.tertiary.copy(alpha = 0.4f))
                                        ) {
                                            Row(
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.spacedBy(3.dp),
                                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                            ) {
                                                Icon(
                                                    Icons.Outlined.HourglassEmpty,
                                                    contentDescription = null,
                                                    modifier = Modifier.size(12.dp),
                                                    tint = MaterialTheme.colorScheme.tertiary
                                                )
                                                Text(
                                                    text = "偶发限流",
                                                    fontSize = 11.sp,
                                                    fontWeight = FontWeight.Bold,
                                                    color = MaterialTheme.colorScheme.onTertiaryContainer
                                                )
                                            }
                                        }
                                    } else {
                                        Surface(
                                            shape = RoundedCornerShape(4.dp),
                                            color = MaterialTheme.colorScheme.errorContainer.copy(alpha = 0.6f),
                                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.4f))
                                        ) {
                                            Row(
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.spacedBy(3.dp),
                                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                            ) {
                                                Icon(
                                                    Icons.Outlined.Cancel,
                                                    contentDescription = null,
                                                    modifier = Modifier.size(12.dp),
                                                    tint = MaterialTheme.colorScheme.error
                                                )
                                                Text(
                                                    text = if (state.isRateLimited) "首次限流" else s.accountsClaudeScreeningStatusFailed,
                                                    fontSize = 11.sp,
                                                    fontWeight = FontWeight.Bold,
                                                    color = MaterialTheme.colorScheme.onErrorContainer
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }

                // 5. 底部动作栏
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    if (progress.finishedCount > 0 && !progress.isRunning) {
                        FilledTonalButton(
                            onClick = {
                                scope.launch {
                                    val count = viewModel.claudeScreeningService.applyScreeningResults().getOrDefault(0)
                                    viewModel.showNotice("已将 $count 个账号的 Claude 状态更新至本地", NoticeKind.SUCCESS)
                                }
                            },
                            shape = RoundedCornerShape(8.dp)
                        ) {
                            Text(s.accountsClaudeScreeningApply)
                        }
                    } else {
                        Spacer(Modifier.width(1.dp))
                    }

                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        OutlinedButton(
                            onClick = onDismiss,
                            shape = RoundedCornerShape(8.dp)
                        ) {
                            Text(if (progress.isRunning) "后台运行" else "关闭")
                        }

                        if (progress.isRunning) {
                            Button(
                                onClick = { viewModel.stopClaudeScreening() },
                                shape = RoundedCornerShape(8.dp),
                                colors = ButtonDefaults.buttonColors(
                                    containerColor = MaterialTheme.colorScheme.error
                                )
                            ) {
                                Icon(Icons.Outlined.Stop, contentDescription = null, modifier = Modifier.size(16.dp))
                                Spacer(Modifier.width(4.dp))
                                Text(s.accountsClaudeScreeningStop)
                            }
                        } else {
                            Button(
                                onClick = {
                                    val targetModels = availableClaudeModels
                                        .filter { selectedModelIds.contains(it.id) }
                                    viewModel.startClaudeScreening(
                                        accounts = accounts,
                                        selectedModels = targetModels,
                                        rounds = testRounds
                                    )
                                },
                                enabled = progress.totalCount > 0 && selectedModelIds.isNotEmpty() && !progress.isRunning && !isFetchingOfficialModels,
                                shape = RoundedCornerShape(8.dp)
                            ) {
                                Icon(Icons.Outlined.PlayArrow, contentDescription = null, modifier = Modifier.size(16.dp))
                                Spacer(Modifier.width(4.dp))
                                Text(s.accountsClaudeScreeningStart)
                            }
                        }
                    }
                }
            }
        }
    }
}
