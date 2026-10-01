package com.yuzhiqiang.antigravity.ui.dialogs

import androidx.compose.animation.*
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
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material.icons.automirrored.outlined.ArrowForward
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.input.pointer.PointerIcon
import androidx.compose.ui.input.pointer.pointerHoverIcon
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import com.yuzhiqiang.antigravity.domain.model.account.*
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.ui.components.StudioCheckbox
import com.yuzhiqiang.antigravity.ui.components.StudioDialogSurface
import com.yuzhiqiang.antigravity.ui.components.StudioTooltip
import com.yuzhiqiang.antigravity.ui.presentation.AccountViewModel
import com.yuzhiqiang.antigravity.ui.presentation.ModelViewModel
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus
import com.yuzhiqiang.antigravity.ui.presentation.formattedCountdown
import com.yuzhiqiang.antigravity.ui.theme.isDark

private const val TAG_UNTAGGED_KEY = "__UNTAGGED__"

/**
 * 唤醒向导分步阶段
 */
enum class AccountWakeStep {
    SELECT_ACCOUNTS, // 步骤 1：先选账号
    CONFIGURE_MODELS // 步骤 2：配置模型与参数
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AccountWakeDialog(
    accountViewModel: AccountViewModel,
    modelViewModel: ModelViewModel = org.koin.compose.viewmodel.koinViewModel(),
    accounts: List<AccountInfo>,
    quotas: Map<String, AccountQuotaSnapshot>,
    isPrivacyMode: Boolean,
    initialSelectedAccountId: String? = null,
    onDismiss: () -> Unit
) {
    val s = com.yuzhiqiang.antigravity.ui.i18n.strings()
    val isDark = MaterialTheme.isDark
    val progress by accountViewModel.wakeProgress.collectAsState()

    // 官方模型配置与禁用列表
    val officialModels by modelViewModel.officialModels.collectAsState()
    val probeModels by accountViewModel.claudeScreeningService.catalogUpdates.collectAsState()
    val isFetchingOfficialModels by modelViewModel.isFetchingOfficialModels.collectAsState()
    val config by modelViewModel.config.collectAsState()

    // 向导步骤状态（若已有运行中的任务，直接停留在步骤 2 观察执行；否则从步骤 1 开始）
    var currentStep by remember {
        mutableStateOf(if (progress.isRunning) AccountWakeStep.CONFIGURE_MODELS else AccountWakeStep.SELECT_ACCOUNTS)
    }

    // 模型族激活开关
    var wakeGemini by remember { mutableStateOf(true) }
    var wakeClaude by remember { mutableStateOf(true) }

    // 直接从获取到的原始官方模型列表（OfficialCatalogModel）中解析，保持与远程 probe 实时同步
    val rawOfficialModels = remember(officialModels, probeModels) {
        if (officialModels.isNotEmpty()) officialModels
        else probeModels
    }

    val disabledModelIds = remember(config.disabledOfficialCatalogModelIds) {
        config.disabledOfficialCatalogModelIds.toSet()
    }

    // 直接提取原始官方数据中的 Gemini 选项（按官方 agentSortOrder 排序）
    val geminiOptions = remember(rawOfficialModels, disabledModelIds) {
        AccountWakeModelCatalog.extractGeminiWakeOptions(rawOfficialModels, disabledModelIds)
    }

    // 直接提取原始官方数据中的 Claude 选项（按官方 agentSortOrder 排序）
    val claudeOptions = remember(rawOfficialModels, disabledModelIds) {
        AccountWakeModelCatalog.extractClaudeWakeOptions(rawOfficialModels, disabledModelIds)
    }

    // 当前选中的模型 ID：Gemini 和 Claude 分别智能选取官方列表中排在靠前位置的有效模型作为默认预选
    var selectedGeminiModelId by remember {
        mutableStateOf(geminiOptions.first().id)
    }
    var selectedClaudeModelId by remember {
        mutableStateOf(claudeOptions.first().id)
    }

    var userCustomizedGeminiModel by remember { mutableStateOf(false) }
    var userCustomizedClaudeModel by remember { mutableStateOf(false) }

    // 当官方模型列表异步到达后，若用户尚未手动指定模型，自动同步为靠前位置的有效官方模型
    LaunchedEffect(geminiOptions) {
        if (geminiOptions.isNotEmpty()) {
            if (!userCustomizedGeminiModel || geminiOptions.none { it.id == selectedGeminiModelId }) {
                selectedGeminiModelId = geminiOptions.first().id
            }
        }
    }

    LaunchedEffect(claudeOptions) {
        if (claudeOptions.isNotEmpty()) {
            if (!userCustomizedClaudeModel || claudeOptions.none { it.id == selectedClaudeModelId }) {
                selectedClaudeModelId = claudeOptions.first().id
            }
        }
    }

    // 提示词与展开状态
    val defaultPrompt = s.accountsWakeDefaultPrompt
    var wakePrompt by remember(defaultPrompt) { mutableStateOf(defaultPrompt) }
    var expandedAccountIds by remember { mutableStateOf(setOf<String>()) }

    // 标签筛选与搜索状态
    var selectedTagFilter by remember { mutableStateOf<String?>(null) }
    var searchQuery by remember { mutableStateOf("") }

    val activeTargets = remember(wakeGemini, wakeClaude) {
        buildSet {
            if (wakeGemini) add(AccountWakeTarget.GEMINI)
            if (wakeClaude) add(AccountWakeTarget.CLAUDE)
        }
    }

    LaunchedEffect(Unit) {
        accountViewModel.prepareWakeup(accounts)
        if (initialSelectedAccountId != null) {
            accounts.forEach { acc ->
                accountViewModel.toggleWakeAccountSelection(acc.id, acc.id == initialSelectedAccountId)
            }
        }
        if (rawOfficialModels.isEmpty() && !isFetchingOfficialModels) {
            modelViewModel.fetchOfficialModels()
        }
    }

    // 标签分组统计
    val allAvailableTags = remember(accounts) {
        accounts.flatMap { it.tags }.distinct().sorted()
    }
    val hasUntaggedAccounts = remember(accounts) {
        accounts.any { it.tags.isEmpty() }
    }

    val tagStats = remember(accounts, progress.states, allAvailableTags) {
        allAvailableTags.associateWith { tag ->
            val tagAccounts = accounts.filter { tag in it.tags }
            val sel = tagAccounts.count { progress.states[it.id]?.isSelected == true }
            Pair(sel, tagAccounts.size)
        }
    }

    val untaggedStats = remember(accounts, progress.states) {
        val untaggedAccounts = accounts.filter { it.tags.isEmpty() }
        val sel = untaggedAccounts.count { progress.states[it.id]?.isSelected == true }
        Pair(sel, untaggedAccounts.size)
    }

    val totalStats = remember(accounts, progress.states) {
        val sel = accounts.count { progress.states[it.id]?.isSelected == true }
        Pair(sel, accounts.size)
    }

    // 过滤账号
    val filteredAccounts = remember(accounts, selectedTagFilter, searchQuery) {
        accounts.filter { acc ->
            val matchesTag = when (selectedTagFilter) {
                null -> true
                TAG_UNTAGGED_KEY -> acc.tags.isEmpty()
                else -> acc.tags.contains(selectedTagFilter)
            }
            val matchesQuery = searchQuery.isBlank() || acc.email.contains(searchQuery.trim(), ignoreCase = true)
            matchesTag && matchesQuery
        }
    }

    val filteredSelectedCount = remember(filteredAccounts, progress.states) {
        filteredAccounts.count { progress.states[it.id]?.isSelected == true }
    }
    val isAllFilteredSelected = filteredAccounts.isNotEmpty() && filteredSelectedCount == filteredAccounts.size

    val selectedCount = remember(accounts, progress.states) {
        accounts.count { acc -> progress.states[acc.id]?.isSelected == true }
    }

    // 选中的账号集合
    val selectedAccounts = remember(accounts, progress.states) {
        accounts.filter { acc -> progress.states[acc.id]?.isSelected == true }
    }

    // 并发控制计算
    val recommendedConcurrency = remember(selectedCount) {
        ((selectedCount + 1) / 2).coerceAtLeast(1)
    }

    var customConcurrency by remember { mutableStateOf<Int?>(null) }
    val effectiveConcurrency = remember(selectedCount, customConcurrency, recommendedConcurrency) {
        val base = customConcurrency ?: recommendedConcurrency
        base.coerceIn(1, selectedCount.coerceAtLeast(1))
    }

    Dialog(onDismissRequest = {
        if (!progress.isRunning) onDismiss()
    }) {
        StudioDialogSurface(
            modifier = Modifier
                .width(760.dp)
                .height(650.dp),
            shape = RoundedCornerShape(20.dp)
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(22.dp),
                verticalArrangement = Arrangement.spacedBy(16.dp)
            ) {
                // 1. 顶部 Header：现代大标题 + 渐变微光图标
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(14.dp)
                    ) {
                        Surface(
                            shape = RoundedCornerShape(12.dp),
                            color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.6f else 0.8f),
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)),
                            modifier = Modifier.size(44.dp)
                        ) {
                            Box(contentAlignment = Alignment.Center) {
                                Icon(
                                    imageVector = Icons.Outlined.Bolt,
                                    contentDescription = null,
                                    modifier = Modifier.size(24.dp),
                                    tint = MaterialTheme.colorScheme.primary
                                )
                            }
                        }
                        Column(verticalArrangement = Arrangement.spacedBy(3.dp)) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                Text(
                                    text = s.accountsWakeTitle,
                                    style = MaterialTheme.typography.titleMedium.copy(
                                        fontWeight = FontWeight.Bold,
                                        fontSize = 18.sp
                                    )
                                )
                                Surface(
                                    shape = RoundedCornerShape(6.dp),
                                    color = MaterialTheme.colorScheme.primary.copy(alpha = 0.12f)
                                ) {
                                    Text(
                                        text = "5H Window",
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp, fontWeight = FontWeight.SemiBold),
                                        color = MaterialTheme.colorScheme.primary,
                                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                    )
                                }
                            }
                            Text(
                                text = s.accountsWakeDesc,
                                style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.5.sp),
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }

                    IconButton(
                        onClick = onDismiss,
                        enabled = !progress.isRunning,
                        modifier = Modifier.size(32.dp)
                    ) {
                        Icon(
                            Icons.Outlined.Close,
                            contentDescription = null,
                            modifier = Modifier.size(18.dp)
                        )
                    }
                }

                // 2. 现代轻奢向导控制栏（Segmented Pill Bar）
                ModernSegmentedStepBar(
                    currentStep = currentStep,
                    selectedCount = selectedCount,
                    isRunning = progress.isRunning,
                    onSelectStep = { step ->
                        if (!progress.isRunning) {
                            if (step == AccountWakeStep.CONFIGURE_MODELS && selectedCount == 0) return@ModernSegmentedStepBar
                            currentStep = step
                        }
                    }
                )

                // 3. 内容展示区（左右平滑切换）
                AnimatedContent(
                    targetState = currentStep,
                    transitionSpec = {
                        if (targetState == AccountWakeStep.CONFIGURE_MODELS) {
                            (slideInHorizontally { width -> width / 4 } + fadeIn()).togetherWith(
                                slideOutHorizontally { width -> -width / 4 } + fadeOut()
                            )
                        } else {
                            (slideInHorizontally { width -> -width / 4 } + fadeIn()).togetherWith(
                                slideOutHorizontally { width -> width / 4 } + fadeOut()
                            )
                        }
                    },
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f)
                ) { step ->
                    when (step) {
                        AccountWakeStep.SELECT_ACCOUNTS -> {
                            StepSelectAccountsView(
                                modifier = Modifier.fillMaxSize(),
                                accounts = accounts,
                                filteredAccounts = filteredAccounts,
                                progress = progress,
                                quotas = quotas,
                                isPrivacyMode = isPrivacyMode,
                                allAvailableTags = allAvailableTags,
                                hasUntaggedAccounts = hasUntaggedAccounts,
                                selectedTagFilter = selectedTagFilter,
                                tagStats = tagStats,
                                untaggedStats = untaggedStats,
                                totalStats = totalStats,
                                searchQuery = searchQuery,
                                isAllFilteredSelected = isAllFilteredSelected,
                                onTagFilterChanged = { selectedTagFilter = it },
                                onSearchQueryChanged = { searchQuery = it },
                                onSelectAll = {
                                    val targetIds = filteredAccounts.map { it.id }
                                    accountViewModel.setAccountsWakeSelected(targetIds, true)
                                    customConcurrency = null
                                },
                                onDeselectAll = {
                                    val targetIds = filteredAccounts.map { it.id }
                                    accountViewModel.setAccountsWakeSelected(targetIds, false)
                                    customConcurrency = null
                                },
                                onSelectOnlyInactive = {
                                    val inactiveIds = filteredAccounts.filter { acc ->
                                        val snapshot = quotas[acc.id]
                                        if (snapshot == null) return@filter true
                                        val now = System.currentTimeMillis() / 1000L
                                        val geminiActive = snapshot.models.any {
                                            it.family.equals("gemini", ignoreCase = true) &&
                                                    it.window == QuotaWindow.FIVE_HOUR &&
                                                    (it.resetTimeEpochSeconds ?: 0L) > now
                                        }
                                        val claudeActive = snapshot.models.any {
                                            it.family.equals("claude", ignoreCase = true) &&
                                                    it.window == QuotaWindow.FIVE_HOUR &&
                                                    (it.resetTimeEpochSeconds ?: 0L) > now
                                        }
                                        (wakeGemini && !geminiActive) || (wakeClaude && !claudeActive)
                                    }.map { it.id }.toSet()

                                    accountViewModel.selectOnlyInactiveWake(
                                        accounts = accounts,
                                        inactiveAccountIds = inactiveIds,
                                        scopeAccountIds = filteredAccounts.map { it.id }
                                    )
                                    customConcurrency = null
                                },
                                onToggleAccountSelect = { accId, selected ->
                                    accountViewModel.toggleWakeAccountSelection(accId, selected)
                                    customConcurrency = null
                                }
                            )
                        }

                        AccountWakeStep.CONFIGURE_MODELS -> {
                            StepConfigureModelsView(
                                modifier = Modifier.fillMaxSize(),
                                selectedCount = selectedCount,
                                selectedAccounts = selectedAccounts,
                                wakeGemini = wakeGemini,
                                wakeClaude = wakeClaude,
                                geminiOptions = geminiOptions,
                                claudeOptions = claudeOptions,
                                selectedGeminiModelId = selectedGeminiModelId,
                                selectedClaudeModelId = selectedClaudeModelId,
                                effectiveConcurrency = effectiveConcurrency,
                                recommendedConcurrency = recommendedConcurrency,
                                wakePrompt = wakePrompt,
                                defaultPrompt = defaultPrompt,
                                progress = progress,
                                quotas = quotas,
                                isPrivacyMode = isPrivacyMode,
                                expandedAccountIds = expandedAccountIds,
                                onToggleWakeGemini = { if (!progress.isRunning) wakeGemini = it },
                                onToggleWakeClaude = { if (!progress.isRunning) wakeClaude = it },
                                onSelectGeminiModel = {
                                    selectedGeminiModelId = it
                                    userCustomizedGeminiModel = true
                                },
                                onSelectClaudeModel = {
                                    selectedClaudeModelId = it
                                    userCustomizedClaudeModel = true
                                },
                                onConcurrencyChange = { customConcurrency = it },
                                onPromptChange = { wakePrompt = it },
                                onResetPrompt = { wakePrompt = defaultPrompt },
                                onToggleExpanded = { accId ->
                                    expandedAccountIds = if (accId in expandedAccountIds) expandedAccountIds - accId else expandedAccountIds + accId
                                },
                                onBackToSelectAccounts = { currentStep = AccountWakeStep.SELECT_ACCOUNTS }
                            )
                        }
                    }
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f))

                // 4. 底部导航与操作栏
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    when (currentStep) {
                        AccountWakeStep.SELECT_ACCOUNTS -> {
                            val summaryText = if (selectedTagFilter != null) {
                                "${s.accountsWakeSelectedSummary(selectedCount, effectiveConcurrency)}${s.accountsWakeSelectedGroupSummary(filteredSelectedCount, filteredAccounts.size)}"
                            } else {
                                s.accountsWakeSelectedSummary(selectedCount, effectiveConcurrency)
                            }
                            Text(
                                text = summaryText,
                                style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.5.sp),
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                        AccountWakeStep.CONFIGURE_MODELS -> {
                            if (!progress.isRunning) {
                                TextButton(
                                    onClick = { currentStep = AccountWakeStep.SELECT_ACCOUNTS },
                                    shape = RoundedCornerShape(8.dp)
                                ) {
                                    Icon(Icons.AutoMirrored.Outlined.ArrowBack, contentDescription = null, modifier = Modifier.size(15.dp))
                                    Spacer(Modifier.width(4.dp))
                                    Text(text = s.accountsWakePrevStep, fontSize = 12.5.sp)
                                }
                            } else {
                                Text(
                                    text = s.accountsWakeStatusRunning(progress.finishedCount + 1, progress.totalCount),
                                    style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.SemiBold, fontSize = 12.5.sp),
                                    color = MaterialTheme.colorScheme.primary
                                )
                            }
                        }
                    }

                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        when (currentStep) {
                            AccountWakeStep.SELECT_ACCOUNTS -> {
                                OutlinedButton(
                                    onClick = onDismiss,
                                    shape = RoundedCornerShape(10.dp),
                                    modifier = Modifier.height(38.dp)
                                ) {
                                    Text(text = s.commonCancel, fontSize = 13.sp)
                                }

                                Button(
                                    onClick = { currentStep = AccountWakeStep.CONFIGURE_MODELS },
                                    enabled = selectedCount > 0,
                                    shape = RoundedCornerShape(10.dp),
                                    modifier = Modifier.height(38.dp)
                                ) {
                                    Text(text = "${s.accountsWakeNextStep} ($selectedCount)", fontSize = 13.sp)
                                    Spacer(modifier = Modifier.width(6.dp))
                                    Icon(
                                        imageVector = Icons.AutoMirrored.Outlined.ArrowForward,
                                        contentDescription = null,
                                        modifier = Modifier.size(15.dp)
                                    )
                                }
                            }

                            AccountWakeStep.CONFIGURE_MODELS -> {
                                if (progress.isRunning) {
                                    OutlinedButton(
                                        onClick = { accountViewModel.stopWakeup() },
                                        colors = ButtonDefaults.outlinedButtonColors(
                                            contentColor = MaterialTheme.colorScheme.error
                                        ),
                                        shape = RoundedCornerShape(10.dp),
                                        modifier = Modifier.height(38.dp)
                                    ) {
                                        Text(text = s.accountsWakeStopBtn, fontSize = 13.sp)
                                    }
                                } else {
                                    OutlinedButton(
                                        onClick = onDismiss,
                                        shape = RoundedCornerShape(10.dp),
                                        modifier = Modifier.height(38.dp)
                                    ) {
                                        Text(text = s.commonCancel, fontSize = 13.sp)
                                    }

                                    Button(
                                        onClick = {
                                            accountViewModel.startWakeup(
                                                accounts = accounts,
                                                targets = activeTargets,
                                                concurrency = effectiveConcurrency,
                                                prompt = wakePrompt,
                                                geminiModel = if (wakeGemini) selectedGeminiModelId else null,
                                                claudeModel = if (wakeClaude) selectedClaudeModelId else null
                                            ) { successCount, failedCount ->
                                                UiEventBus.showNotice(
                                                    s.accountsWakeSuccessNotice(successCount),
                                                    if (failedCount == 0) NoticeKind.SUCCESS else NoticeKind.WARNING
                                                )
                                            }
                                        },
                                        enabled = selectedCount > 0 && activeTargets.isNotEmpty(),
                                        shape = RoundedCornerShape(10.dp),
                                        modifier = Modifier.height(38.dp)
                                    ) {
                                        Icon(
                                            imageVector = Icons.Outlined.Bolt,
                                            contentDescription = null,
                                            modifier = Modifier.size(16.dp)
                                        )
                                        Spacer(modifier = Modifier.width(6.dp))
                                        Text(text = s.accountsWakeStartBtn, fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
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
 * 现代分段控制导航胶囊（Segmented Step Control）
 */
@Composable
private fun ModernSegmentedStepBar(
    currentStep: AccountWakeStep,
    selectedCount: Int,
    isRunning: Boolean,
    onSelectStep: (AccountWakeStep) -> Unit
) {
    val s = com.yuzhiqiang.antigravity.ui.i18n.strings()
    val isDark = MaterialTheme.isDark

    Surface(
        shape = RoundedCornerShape(12.dp),
        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.45f),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f)),
        modifier = Modifier.fillMaxWidth()
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(4.dp),
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            val isStep1 = currentStep == AccountWakeStep.SELECT_ACCOUNTS
            Surface(
                shape = RoundedCornerShape(9.dp),
                color = if (isStep1) MaterialTheme.colorScheme.surface else Color.Transparent,
                border = BorderStroke(1.dp, if (isStep1) MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f) else Color.Transparent),
                shadowElevation = if (isStep1) 1.dp else 0.dp,
                modifier = Modifier
                    .weight(1f)
                    .height(36.dp)
                    .pointerHoverIcon(if (!isRunning) PointerIcon.Hand else PointerIcon.Default)
                    .clickable(enabled = !isRunning) { onSelectStep(AccountWakeStep.SELECT_ACCOUNTS) }
            ) {
                Row(
                    modifier = Modifier.fillMaxSize(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.Center
                ) {
                    Icon(
                        imageVector = if (selectedCount > 0 && currentStep == AccountWakeStep.CONFIGURE_MODELS) Icons.Outlined.CheckCircle else Icons.Outlined.AccountCircle,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = if (isStep1) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline
                    )
                    Spacer(modifier = Modifier.width(6.dp))
                    Text(
                        text = s.accountsWakeStep1Title,
                        fontSize = 13.sp,
                        fontWeight = if (isStep1) FontWeight.Bold else FontWeight.Medium,
                        color = if (isStep1) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant
                    )
                    if (selectedCount > 0) {
                        Spacer(modifier = Modifier.width(6.dp))
                        Surface(
                            shape = CircleShape,
                            color = if (isStep1) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surfaceVariant
                        ) {
                            Text(
                                text = "$selectedCount",
                                fontSize = 11.sp,
                                fontWeight = FontWeight.Bold,
                                color = if (isStep1) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 1.dp)
                            )
                        }
                    }
                }
            }

            val isStep2 = currentStep == AccountWakeStep.CONFIGURE_MODELS
            val step2Enabled = !isRunning && selectedCount > 0
            Surface(
                shape = RoundedCornerShape(9.dp),
                color = if (isStep2) MaterialTheme.colorScheme.surface else Color.Transparent,
                border = BorderStroke(1.dp, if (isStep2) MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f) else Color.Transparent),
                shadowElevation = if (isStep2) 1.dp else 0.dp,
                modifier = Modifier
                    .weight(1f)
                    .height(36.dp)
                    .pointerHoverIcon(if (step2Enabled) PointerIcon.Hand else PointerIcon.Default)
                    .clickable(enabled = step2Enabled) { onSelectStep(AccountWakeStep.CONFIGURE_MODELS) }
            ) {
                Row(
                    modifier = Modifier.fillMaxSize(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.Center
                ) {
                    Icon(
                        imageVector = Icons.Outlined.Tune,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = if (isStep2) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline
                    )
                    Spacer(modifier = Modifier.width(6.dp))
                    Text(
                        text = s.accountsWakeStep2Title,
                        fontSize = 13.sp,
                        fontWeight = if (isStep2) FontWeight.Bold else FontWeight.Medium,
                        color = if (isStep2) MaterialTheme.colorScheme.onSurface else if (step2Enabled) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.outline
                    )
                }
            }
        }
    }
}

/**
 * 步骤一：选择目标账号视图
 */
@Composable
private fun StepSelectAccountsView(
    modifier: Modifier = Modifier,
    accounts: List<AccountInfo>,
    filteredAccounts: List<AccountInfo>,
    progress: com.yuzhiqiang.antigravity.domain.model.account.AccountWakeProgress,
    quotas: Map<String, AccountQuotaSnapshot>,
    isPrivacyMode: Boolean,
    allAvailableTags: List<String>,
    hasUntaggedAccounts: Boolean,
    selectedTagFilter: String?,
    tagStats: Map<String, Pair<Int, Int>>,
    untaggedStats: Pair<Int, Int>,
    totalStats: Pair<Int, Int>,
    searchQuery: String,
    isAllFilteredSelected: Boolean,
    onTagFilterChanged: (String?) -> Unit,
    onSearchQueryChanged: (String) -> Unit,
    onSelectAll: () -> Unit,
    onDeselectAll: () -> Unit,
    onSelectOnlyInactive: () -> Unit,
    onToggleAccountSelect: (String, Boolean) -> Unit
) {
    val s = com.yuzhiqiang.antigravity.ui.i18n.strings()

    Column(
        modifier = modifier,
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        // 1. 标签横向滚动药丸栏
        if (allAvailableTags.isNotEmpty() || hasUntaggedAccounts) {
            val tagScrollState = rememberScrollState()
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .horizontalScroll(tagScrollState),
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                val isAllSelected = selectedTagFilter == null
                TagFilterPill(
                    label = s.accountsTagAll,
                    countText = "${totalStats.first}/${totalStats.second}",
                    isSelected = isAllSelected,
                    enabled = !progress.isRunning,
                    onClick = { onTagFilterChanged(null) }
                )

                allAvailableTags.forEach { tag ->
                    val isSelectedTag = selectedTagFilter == tag
                    val stats = tagStats[tag] ?: Pair(0, 0)
                    TagFilterPill(
                        label = tag,
                        countText = "${stats.first}/${stats.second}",
                        isSelected = isSelectedTag,
                        enabled = !progress.isRunning,
                        onClick = { onTagFilterChanged(if (selectedTagFilter == tag) null else tag) }
                    )
                }

                if (hasUntaggedAccounts) {
                    val isUntaggedSelected = selectedTagFilter == TAG_UNTAGGED_KEY
                    TagFilterPill(
                        label = s.accountsTagUntagged,
                        countText = "${untaggedStats.first}/${untaggedStats.second}",
                        isSelected = isUntaggedSelected,
                        enabled = !progress.isRunning,
                        onClick = { onTagFilterChanged(if (selectedTagFilter == TAG_UNTAGGED_KEY) null else TAG_UNTAGGED_KEY) }
                    )
                }
            }
        }

        // 2. 快捷选择与搜索栏
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                StudioCheckbox(
                    checked = isAllFilteredSelected,
                    onCheckedChange = { check ->
                        if (check) onSelectAll() else onDeselectAll()
                    },
                    enabled = !progress.isRunning && filteredAccounts.isNotEmpty()
                )

                ActionRibbonButton(
                    text = "${s.accountsWakeSelectAll} (${filteredAccounts.size})",
                    onClick = onSelectAll,
                    enabled = !progress.isRunning && filteredAccounts.isNotEmpty()
                )

                ActionRibbonButton(
                    text = s.accountsWakeDeselectAll,
                    onClick = onDeselectAll,
                    enabled = !progress.isRunning && filteredAccounts.isNotEmpty()
                )

                ActionRibbonButton(
                    text = s.accountsWakeSelectOnlyInactive,
                    icon = Icons.Outlined.Schedule,
                    onClick = onSelectOnlyInactive,
                    enabled = !progress.isRunning && filteredAccounts.isNotEmpty()
                )
            }

            // 搜索框
            Surface(
                shape = RoundedCornerShape(8.dp),
                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.35f),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)),
                modifier = Modifier
                    .width(170.dp)
                    .height(30.dp)
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    modifier = Modifier.padding(horizontal = 8.dp)
                ) {
                    Icon(
                        imageVector = Icons.Outlined.Search,
                        contentDescription = null,
                        modifier = Modifier.size(13.dp),
                        tint = MaterialTheme.colorScheme.outline
                    )
                    Spacer(modifier = Modifier.width(4.dp))
                    Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                        if (searchQuery.isEmpty()) {
                            Text(
                                text = s.commonSearch,
                                style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.5.sp),
                                color = MaterialTheme.colorScheme.outline
                            )
                        }
                        BasicTextField(
                            value = searchQuery,
                            onValueChange = onSearchQueryChanged,
                            singleLine = true,
                            textStyle = TextStyle(
                                color = MaterialTheme.colorScheme.onSurface,
                                fontSize = 11.5.sp
                            ),
                            cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
                            modifier = Modifier.fillMaxWidth()
                        )
                    }
                    if (searchQuery.isNotEmpty()) {
                        Box(
                            modifier = Modifier
                                .size(16.dp)
                                .pointerHoverIcon(PointerIcon.Hand)
                                .clickable { onSearchQueryChanged("") },
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.Close,
                                contentDescription = s.commonClear,
                                modifier = Modifier.size(11.dp),
                                tint = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                    }
                }
            }
        }

        // 3. 账号列表（卡片级高质感）
        if (filteredAccounts.isEmpty()) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f)
                    .clip(RoundedCornerShape(12.dp))
                    .border(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f), RoundedCornerShape(12.dp)),
                contentAlignment = Alignment.Center
            ) {
                Column(
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Icon(Icons.Outlined.PersonSearch, contentDescription = null, modifier = Modifier.size(32.dp), tint = MaterialTheme.colorScheme.outline)
                    Text(
                        text = s.accountsWakeFilterEmpty,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                    if (selectedTagFilter != null || searchQuery.isNotEmpty()) {
                        TextButton(onClick = {
                            onTagFilterChanged(null)
                            onSearchQueryChanged("")
                        }) {
                            Text(text = s.accountsWakeResetFilter, fontSize = 12.sp)
                        }
                    }
                }
            }
        } else {
            LazyColumn(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f)
                    .clip(RoundedCornerShape(12.dp))
                    .border(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f), RoundedCornerShape(12.dp)),
                contentPadding = PaddingValues(8.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                items(
                    items = filteredAccounts,
                    key = { it.id },
                    contentType = { "account_select_card" }
                ) { acc ->
                    val itemState = progress.states[acc.id] ?: AccountWakeItemState(
                        accountId = acc.id,
                        email = acc.email
                    )
                    val displayEmail = if (isPrivacyMode) acc.maskedEmail() else acc.email
                    val snapshot = quotas[acc.id]
                    val geminiCountdown = snapshot?.models?.firstOrNull {
                        it.family.equals("gemini", ignoreCase = true) && it.window == QuotaWindow.FIVE_HOUR
                    }?.formattedCountdown(s)
                    val claudeCountdown = snapshot?.models?.firstOrNull {
                        it.family.equals("claude", ignoreCase = true) && it.window == QuotaWindow.FIVE_HOUR
                    }?.formattedCountdown(s)

                    AccountSelectRowCard(
                        acc = acc,
                        displayEmail = displayEmail,
                        isSelected = itemState.isSelected,
                        geminiCountdown = geminiCountdown,
                        claudeCountdown = claudeCountdown,
                        selectedTagFilter = selectedTagFilter,
                        isRunning = progress.isRunning,
                        onToggle = { onToggleAccountSelect(acc.id, !itemState.isSelected) }
                    )
                }
            }
        }
    }
}

/**
 * 步骤一账号选择卡片
 */
@Composable
private fun AccountSelectRowCard(
    acc: AccountInfo,
    displayEmail: String,
    isSelected: Boolean,
    geminiCountdown: String?,
    claudeCountdown: String?,
    selectedTagFilter: String?,
    isRunning: Boolean,
    onToggle: () -> Unit
) {
    val isDark = MaterialTheme.isDark
    Surface(
        shape = RoundedCornerShape(10.dp),
        color = if (isSelected) {
            MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.12f else 0.08f)
        } else {
            MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.18f else 0.28f)
        },
        border = BorderStroke(
            1.dp,
            if (isSelected) MaterialTheme.colorScheme.primary.copy(alpha = 0.5f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.20f)
        ),
        modifier = Modifier
            .fillMaxWidth()
            .pointerHoverIcon(PointerIcon.Hand)
            .clickable(enabled = !isRunning, onClick = onToggle)
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 12.dp, vertical = 9.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            StudioCheckbox(
                checked = isSelected,
                onCheckedChange = { if (!isRunning) onToggle() },
                enabled = !isRunning
            )

            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Text(
                        text = displayEmail,
                        style = MaterialTheme.typography.bodyMedium.copy(
                            fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
                            fontSize = 13.sp
                        ),
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )

                    if (acc.tags.isNotEmpty()) {
                        acc.tags.forEach { tag ->
                            val isCurrentFilter = selectedTagFilter == tag
                            Surface(
                                shape = RoundedCornerShape(4.dp),
                                color = if (isCurrentFilter) MaterialTheme.colorScheme.primary.copy(alpha = 0.15f) else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.6f)
                            ) {
                                Text(
                                    text = tag,
                                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp),
                                    color = if (isCurrentFilter) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                                    modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.dp)
                                )
                            }
                        }
                    }
                }

                Row(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    QuotaStatusPill(
                        label = "Gemini",
                        countdown = geminiCountdown,
                        activeColor = MaterialTheme.colorScheme.primary
                    )
                    QuotaStatusPill(
                        label = "Claude",
                        countdown = claudeCountdown,
                        activeColor = MaterialTheme.colorScheme.secondary
                    )
                }
            }
        }
    }
}

/**
 * 步骤二：选择模型与参数配置视图（集成执行审计回显流）
 */
@Composable
private fun StepConfigureModelsView(
    modifier: Modifier = Modifier,
    selectedCount: Int,
    selectedAccounts: List<AccountInfo>,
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
    progress: com.yuzhiqiang.antigravity.domain.model.account.AccountWakeProgress,
    quotas: Map<String, AccountQuotaSnapshot>,
    isPrivacyMode: Boolean,
    expandedAccountIds: Set<String>,
    onToggleWakeGemini: (Boolean) -> Unit,
    onToggleWakeClaude: (Boolean) -> Unit,
    onSelectGeminiModel: (String) -> Unit,
    onSelectClaudeModel: (String) -> Unit,
    onConcurrencyChange: (Int) -> Unit,
    onPromptChange: (String) -> Unit,
    onResetPrompt: () -> Unit,
    onToggleExpanded: (String) -> Unit,
    onBackToSelectAccounts: () -> Unit
) {
    val s = com.yuzhiqiang.antigravity.ui.i18n.strings()
    val isDark = MaterialTheme.isDark

    Column(
        modifier = modifier,
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        // 1. 已选账号资产横幅
        Surface(
            shape = RoundedCornerShape(12.dp),
            color = MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.16f else 0.22f),
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.30f)),
            modifier = Modifier.fillMaxWidth()
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 14.dp, vertical = 9.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Icon(
                        imageVector = Icons.Outlined.TaskAlt,
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.primary,
                        modifier = Modifier.size(16.dp)
                    )
                    Text(
                        text = s.accountsWakeStep2AccountSummary(selectedCount),
                        style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.SemiBold, fontSize = 12.5.sp),
                        color = MaterialTheme.colorScheme.onSurface
                    )
                }

                if (!progress.isRunning) {
                    Text(
                        text = s.accountsWakePrevStep,
                        style = MaterialTheme.typography.labelSmall.copy(
                            color = MaterialTheme.colorScheme.primary,
                            fontWeight = FontWeight.Bold,
                            fontSize = 11.5.sp
                        ),
                        modifier = Modifier
                            .pointerHoverIcon(PointerIcon.Hand)
                            .clickable(onClick = onBackToSelectAccounts)
                    )
                }
            }
        }

        // 2. 官方模型族双子卡片（Google Gemini & Anthropic Claude）
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            ModelDeckCard(
                modifier = Modifier.weight(1f),
                title = s.accountsWakeTargetGemini,
                badge = "Google",
                icon = Icons.Outlined.AutoAwesome,
                accentColor = MaterialTheme.colorScheme.primary,
                isChecked = wakeGemini,
                onCheckedChange = onToggleWakeGemini,
                options = geminiOptions,
                selectedId = selectedGeminiModelId,
                onSelectOption = onSelectGeminiModel,
                disabled = progress.isRunning
            )

            ModelDeckCard(
                modifier = Modifier.weight(1f),
                title = s.accountsWakeTargetClaude,
                badge = "Anthropic",
                icon = Icons.Outlined.Bolt,
                accentColor = MaterialTheme.colorScheme.secondary,
                isChecked = wakeClaude,
                onCheckedChange = onToggleWakeClaude,
                options = claudeOptions,
                selectedId = selectedClaudeModelId,
                onSelectOption = onSelectClaudeModel,
                disabled = progress.isRunning
            )
        }

        // 3. 执行策略与问候词控制台
        Surface(
            shape = RoundedCornerShape(12.dp),
            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.25f else 0.35f),
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f)),
            modifier = Modifier.fillMaxWidth()
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 14.dp, vertical = 9.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                // 并发数步进器
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Column {
                        Text(
                            text = "${s.accountsWakeConcurrencyLabel}:",
                            style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.Medium, fontSize = 12.sp),
                            color = MaterialTheme.colorScheme.onSurface
                        )
                        Text(
                            text = s.accountsWakeConcurrencyHint(
                                recommended = recommendedConcurrency,
                                min = 1,
                                max = selectedCount.coerceAtLeast(1)
                            ),
                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp),
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }

                    Surface(
                        shape = RoundedCornerShape(8.dp),
                        color = MaterialTheme.colorScheme.surface,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f))
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            modifier = Modifier.padding(horizontal = 4.dp, vertical = 2.dp)
                        ) {
                            IconButton(
                                onClick = {
                                    if (effectiveConcurrency > 1 && !progress.isRunning) {
                                        onConcurrencyChange(effectiveConcurrency - 1)
                                    }
                                },
                                enabled = !progress.isRunning && effectiveConcurrency > 1,
                                modifier = Modifier.size(24.dp)
                            ) {
                                Icon(Icons.Outlined.Remove, contentDescription = null, modifier = Modifier.size(13.dp))
                            }

                            Text(
                                text = "$effectiveConcurrency",
                                style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.Bold),
                                modifier = Modifier.padding(horizontal = 6.dp)
                            )

                            IconButton(
                                onClick = {
                                    if (effectiveConcurrency < selectedCount && !progress.isRunning) {
                                        onConcurrencyChange(effectiveConcurrency + 1)
                                    }
                                },
                                enabled = !progress.isRunning && effectiveConcurrency < selectedCount,
                                modifier = Modifier.size(24.dp)
                            ) {
                                Icon(Icons.Outlined.Add, contentDescription = null, modifier = Modifier.size(13.dp))
                            }
                        }
                    }
                }

                Box(
                    modifier = Modifier
                        .width(1.dp)
                        .height(26.dp)
                        .background(MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f))
                )

                // 探测提示词
                Row(
                    modifier = Modifier.weight(1f),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text(
                        text = "${s.accountsWakePromptLabel}:",
                        style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.Medium, fontSize = 12.sp),
                        color = MaterialTheme.colorScheme.onSurface
                    )

                    Surface(
                        shape = RoundedCornerShape(8.dp),
                        color = MaterialTheme.colorScheme.surface,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f)),
                        modifier = Modifier
                            .weight(1f)
                            .height(30.dp)
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            modifier = Modifier.padding(horizontal = 8.dp)
                        ) {
                            Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                                if (wakePrompt.isEmpty()) {
                                    Text(
                                        text = s.accountsWakePromptPlaceholder,
                                        style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.5.sp),
                                        color = MaterialTheme.colorScheme.outline
                                    )
                                }
                                BasicTextField(
                                    value = wakePrompt,
                                    onValueChange = { if (!progress.isRunning) onPromptChange(it) },
                                    enabled = !progress.isRunning,
                                    singleLine = true,
                                    textStyle = TextStyle(
                                        color = MaterialTheme.colorScheme.onSurface,
                                        fontSize = 11.5.sp
                                    ),
                                    cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
                                    modifier = Modifier.fillMaxWidth()
                                )
                            }

                            if (wakePrompt != defaultPrompt) {
                                Text(
                                    text = s.accountsWakePromptReset,
                                    fontSize = 11.sp,
                                    color = MaterialTheme.colorScheme.primary,
                                    fontWeight = FontWeight.SemiBold,
                                    modifier = Modifier
                                        .pointerHoverIcon(PointerIcon.Hand)
                                        .clickable(enabled = !progress.isRunning, onClick = onResetPrompt)
                                        .padding(start = 6.dp)
                                )
                            }
                        }
                    }
                }
            }
        }

        // 运行中进度条
        AnimatedVisibility(visible = progress.isRunning) {
            LinearProgressIndicator(
                progress = {
                    if (progress.totalCount > 0) progress.finishedCount.toFloat() / progress.totalCount.toFloat() else 0f
                },
                modifier = Modifier
                    .fillMaxWidth()
                    .height(4.dp)
                    .clip(RoundedCornerShape(2.dp)),
                color = MaterialTheme.colorScheme.primary,
                trackColor = MaterialTheme.colorScheme.surfaceVariant
            )
        }

        // 4. 执行状态与回显卡片流
        LazyColumn(
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f)
                .clip(RoundedCornerShape(12.dp))
                .border(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f), RoundedCornerShape(12.dp)),
            contentPadding = PaddingValues(8.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            items(
                items = selectedAccounts,
                key = { it.id },
                contentType = { "account_wake_audit_card" }
            ) { acc ->
                val itemState = progress.states[acc.id] ?: AccountWakeItemState(
                    accountId = acc.id,
                    email = acc.email
                )
                val displayEmail = if (isPrivacyMode) acc.maskedEmail() else acc.email
                val snapshot = quotas[acc.id]
                val geminiCountdown = snapshot?.models?.firstOrNull {
                    it.family.equals("gemini", ignoreCase = true) && it.window == QuotaWindow.FIVE_HOUR
                }?.formattedCountdown(s)
                val claudeCountdown = snapshot?.models?.firstOrNull {
                    it.family.equals("claude", ignoreCase = true) && it.window == QuotaWindow.FIVE_HOUR
                }?.formattedCountdown(s)
                val isExpanded = acc.id in expandedAccountIds

                AccountAuditCard(
                    acc = acc,
                    itemState = itemState,
                    displayEmail = displayEmail,
                    geminiCountdown = geminiCountdown,
                    claudeCountdown = claudeCountdown,
                    isExpanded = isExpanded,
                    isRunning = progress.isRunning,
                    progressFinishedCount = progress.finishedCount,
                    progressTotalCount = progress.totalCount,
                    wakePrompt = wakePrompt,
                    wakeGemini = wakeGemini,
                    wakeClaude = wakeClaude,
                    onToggleExpanded = { onToggleExpanded(acc.id) }
                )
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
    icon: androidx.compose.ui.graphics.vector.ImageVector,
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
        shape = RoundedCornerShape(14.dp),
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

                    Surface(
                        shape = RoundedCornerShape(8.dp),
                        color = if (isChecked) accentColor.copy(alpha = 0.15f) else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.4f),
                        modifier = Modifier.size(26.dp)
                    ) {
                        Box(contentAlignment = Alignment.Center) {
                            Icon(
                                imageVector = icon,
                                contentDescription = null,
                                modifier = Modifier.size(15.dp),
                                tint = if (isChecked) accentColor else MaterialTheme.colorScheme.outline
                            )
                        }
                    }

                    Text(
                        text = title,
                        style = MaterialTheme.typography.bodyMedium.copy(
                            fontWeight = if (isChecked) FontWeight.Bold else FontWeight.Medium,
                            fontSize = 13.5.sp
                        ),
                        color = if (isChecked) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.outline
                    )
                }

                Surface(
                    shape = RoundedCornerShape(5.dp),
                    color = if (isChecked) accentColor.copy(alpha = 0.12f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f),
                    border = BorderStroke(0.5.dp, if (isChecked) accentColor.copy(alpha = 0.35f) else Color.Transparent)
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
                    shape = RoundedCornerShape(10.dp),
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
                        .height(36.dp)
                        .pointerHoverIcon(if (triggerEnabled) PointerIcon.Hand else PointerIcon.Default)
                        .clickable(enabled = triggerEnabled) { expandedMenu = true }
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxSize()
                            .padding(horizontal = 11.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(
                            text = selectedOption.displayName,
                            style = MaterialTheme.typography.bodySmall.copy(
                                fontWeight = FontWeight.SemiBold,
                                fontSize = 12.5.sp
                            ),
                            color = if (triggerEnabled) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.outline,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )

                        Icon(
                            imageVector = Icons.Outlined.KeyboardArrowDown,
                            contentDescription = null,
                            modifier = Modifier.size(17.dp),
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
                                            fontSize = 12.5.sp
                                        ),
                                        color = if (isItemCurrent) accentColor else MaterialTheme.colorScheme.onSurface,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                    if (opt.displayName != opt.id && opt.id.isNotBlank()) {
                                        Text(
                                            text = opt.id,
                                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp),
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

            // 底部轻量提示
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(5.dp),
                modifier = Modifier.padding(start = 2.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(4.dp)
                        .clip(CircleShape)
                        .background(if (isChecked) accentColor.copy(alpha = 0.7f) else MaterialTheme.colorScheme.outline.copy(alpha = 0.4f))
                )
                Text(
                    text = if (isChecked) "已优选官方靠前模型 · 激活 5H 周期" else "当前模型族未勾选",
                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp),
                    color = if (isChecked) MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.85f) else MaterialTheme.colorScheme.outline
                )
            }
        }
    }
}

/**
 * 标签药丸 Chip
 */
@Composable
private fun TagFilterPill(
    label: String,
    countText: String,
    isSelected: Boolean,
    enabled: Boolean,
    onClick: () -> Unit
) {
    Surface(
        shape = RoundedCornerShape(20.dp),
        color = if (isSelected) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.35f),
        contentColor = if (isSelected) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurfaceVariant,
        border = BorderStroke(
            1.dp,
            if (isSelected) MaterialTheme.colorScheme.primary.copy(alpha = 0.5f) else Color.Transparent
        ),
        modifier = Modifier
            .pointerHoverIcon(if (enabled) PointerIcon.Hand else PointerIcon.Default)
            .clickable(enabled = enabled, onClick = onClick)
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(5.dp)
        ) {
            Text(
                text = label,
                fontSize = 12.sp,
                fontWeight = if (isSelected) FontWeight.Bold else FontWeight.Medium
            )
            Surface(
                shape = CircleShape,
                color = if (isSelected) MaterialTheme.colorScheme.primary.copy(alpha = 0.18f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)
            ) {
                Text(
                    text = countText,
                    fontSize = 10.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = if (isSelected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.dp)
                )
            }
        }
    }
}

/**
 * 快捷胶囊操作按钮
 */
@Composable
private fun ActionRibbonButton(
    text: String,
    icon: androidx.compose.ui.graphics.vector.ImageVector? = null,
    onClick: () -> Unit,
    enabled: Boolean
) {
    Surface(
        shape = RoundedCornerShape(6.dp),
        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.35f),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.30f)),
        modifier = Modifier
            .pointerHoverIcon(if (enabled) PointerIcon.Hand else PointerIcon.Default)
            .clickable(enabled = enabled, onClick = onClick)
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp)
        ) {
            if (icon != null) {
                Icon(icon, contentDescription = null, modifier = Modifier.size(12.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            Text(
                text = text,
                fontSize = 11.5.sp,
                fontWeight = FontWeight.Medium,
                color = if (enabled) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.outline
            )
        }
    }
}

/**
 * 配额重置状态徽章
 */
@Composable
private fun QuotaStatusPill(
    label: String,
    countdown: String?,
    activeColor: Color
) {
    val s = com.yuzhiqiang.antigravity.ui.i18n.strings()
    val isActive = countdown != null
    Surface(
        shape = RoundedCornerShape(6.dp),
        color = if (isActive) activeColor.copy(alpha = 0.12f) else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f),
        border = BorderStroke(
            0.5.dp,
            if (isActive) activeColor.copy(alpha = 0.40f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.30f)
        )
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.5.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(5.dp)
        ) {
            Box(
                modifier = Modifier
                    .size(5.5.dp)
                    .clip(CircleShape)
                    .background(if (isActive) activeColor else MaterialTheme.colorScheme.outline.copy(alpha = 0.6f))
            )
            Text(
                text = if (isActive) "$label 5H: $countdown" else "$label 5H: ${s.accountsWakeWindowInactive}",
                style = MaterialTheme.typography.labelSmall.copy(
                    fontSize = 10.5.sp,
                    fontWeight = if (isActive) FontWeight.SemiBold else FontWeight.Normal
                ),
                color = if (isActive) activeColor else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f)
            )
        }
    }
}

/**
 * 执行审计卡片（带高颜值状态徽章与折叠控制台）
 */
@Composable
private fun AccountAuditCard(
    acc: AccountInfo,
    itemState: AccountWakeItemState,
    displayEmail: String,
    geminiCountdown: String?,
    claudeCountdown: String?,
    isExpanded: Boolean,
    isRunning: Boolean,
    progressFinishedCount: Int,
    progressTotalCount: Int,
    wakePrompt: String,
    wakeGemini: Boolean,
    wakeClaude: Boolean,
    onToggleExpanded: () -> Unit
) {
    val s = com.yuzhiqiang.antigravity.ui.i18n.strings()
    val isDark = MaterialTheme.isDark

    Surface(
        shape = RoundedCornerShape(10.dp),
        color = when (itemState.status) {
            AccountWakeStatus.SUCCESS -> Color(0xFF1B873F).copy(alpha = if (isDark) 0.12f else 0.08f)
            AccountWakeStatus.PARTIAL_SUCCESS -> Color(0xFFE68A00).copy(alpha = if (isDark) 0.12f else 0.08f)
            AccountWakeStatus.RATE_LIMITED -> Color(0xFFD97706).copy(alpha = if (isDark) 0.15f else 0.10f)
            AccountWakeStatus.FAILED -> MaterialTheme.colorScheme.error.copy(alpha = if (isDark) 0.15f else 0.08f)
            AccountWakeStatus.RUNNING -> MaterialTheme.colorScheme.primary.copy(alpha = if (isDark) 0.15f else 0.08f)
            AccountWakeStatus.PENDING -> MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.18f else 0.28f)
        },
        border = BorderStroke(
            1.dp,
            when (itemState.status) {
                AccountWakeStatus.SUCCESS -> Color(0xFF1B873F).copy(alpha = 0.35f)
                AccountWakeStatus.RATE_LIMITED -> Color(0xFFD97706).copy(alpha = 0.45f)
                AccountWakeStatus.FAILED -> MaterialTheme.colorScheme.error.copy(alpha = 0.35f)
                AccountWakeStatus.RUNNING -> MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)
                else -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f)
            }
        ),
        modifier = Modifier.fillMaxWidth()
    ) {
        Column(modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp)) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .pointerHoverIcon(PointerIcon.Hand)
                    .clickable(onClick = onToggleExpanded),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                    Text(
                        text = displayEmail,
                        style = MaterialTheme.typography.bodyMedium.copy(
                            fontWeight = FontWeight.SemiBold,
                            fontSize = 13.sp
                        ),
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )

                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        QuotaStatusPill(label = "Gemini", countdown = geminiCountdown, activeColor = MaterialTheme.colorScheme.primary)
                        QuotaStatusPill(label = "Claude", countdown = claudeCountdown, activeColor = MaterialTheme.colorScheme.secondary)
                    }
                }

                // 状态指示徽章
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    when (itemState.status) {
                        AccountWakeStatus.RUNNING -> {
                            Surface(
                                shape = RoundedCornerShape(12.dp),
                                color = MaterialTheme.colorScheme.primary.copy(alpha = 0.15f)
                            ) {
                                Row(
                                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                                ) {
                                    CircularProgressIndicator(modifier = Modifier.size(11.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.primary)
                                    Text(
                                        text = s.accountsWakeStatusRunning(progressFinishedCount + 1, progressTotalCount),
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp, fontWeight = FontWeight.SemiBold),
                                        color = MaterialTheme.colorScheme.primary
                                    )
                                }
                            }
                        }
                        AccountWakeStatus.SUCCESS -> {
                            Surface(shape = RoundedCornerShape(12.dp), color = Color(0xFF1B873F).copy(alpha = 0.15f)) {
                                Row(modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                    Icon(Icons.Outlined.CheckCircle, contentDescription = null, tint = Color(0xFF1B873F), modifier = Modifier.size(13.dp))
                                    Text(text = s.accountsWakeStatusSuccess, style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp, fontWeight = FontWeight.Bold), color = Color(0xFF1B873F))
                                }
                            }
                        }
                        AccountWakeStatus.PARTIAL_SUCCESS -> {
                            Surface(shape = RoundedCornerShape(12.dp), color = Color(0xFFE68A00).copy(alpha = 0.15f)) {
                                Row(modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                    Icon(Icons.Outlined.CheckCircle, contentDescription = null, tint = Color(0xFFE68A00), modifier = Modifier.size(13.dp))
                                    Text(text = s.accountsWakeStatusPartial, style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp, fontWeight = FontWeight.Bold), color = Color(0xFFE68A00))
                                }
                            }
                        }
                        AccountWakeStatus.RATE_LIMITED -> {
                            Surface(shape = RoundedCornerShape(12.dp), color = Color(0xFFD97706).copy(alpha = 0.18f)) {
                                Row(modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                    Icon(Icons.Outlined.WarningAmber, contentDescription = null, tint = Color(0xFFD97706), modifier = Modifier.size(13.dp))
                                    Text(text = s.accountsWakeStatusRateLimited, style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp, fontWeight = FontWeight.Bold), color = Color(0xFFD97706))
                                }
                            }
                        }
                        AccountWakeStatus.FAILED -> {
                            Surface(shape = RoundedCornerShape(12.dp), color = MaterialTheme.colorScheme.error.copy(alpha = 0.15f)) {
                                Row(modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                    Icon(Icons.Outlined.ErrorOutline, contentDescription = null, tint = MaterialTheme.colorScheme.error, modifier = Modifier.size(13.dp))
                                    Text(text = s.accountsWakeStatusFailed, style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp, fontWeight = FontWeight.Bold), color = MaterialTheme.colorScheme.error)
                                }
                            }
                        }
                        AccountWakeStatus.PENDING -> {
                            Icon(Icons.Outlined.Schedule, contentDescription = null, tint = MaterialTheme.colorScheme.outlineVariant, modifier = Modifier.size(16.dp))
                        }
                    }

                    Icon(
                        imageVector = if (isExpanded) Icons.Outlined.ExpandLess else Icons.Outlined.ExpandMore,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                        tint = if (isExpanded) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline
                    )
                }
            }

            // 折叠控制台审计面板
            AnimatedVisibility(visible = isExpanded) {
                Surface(
                    shape = RoundedCornerShape(8.dp),
                    color = MaterialTheme.colorScheme.surface.copy(alpha = if (isDark) 0.65f else 0.9f),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = 8.dp)
                ) {
                    Column(
                        modifier = Modifier.padding(10.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        // Prompt
                        Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.Top) {
                            Text(
                                text = "${s.accountsWakeDetailsRequest}: ",
                                style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold),
                                color = MaterialTheme.colorScheme.onSurface,
                                modifier = Modifier.width(76.dp)
                            )
                            Text(
                                text = itemState.prompt ?: wakePrompt,
                                style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.5.sp),
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }

                        // Gemini
                        if (wakeGemini || itemState.geminiModel != null || itemState.geminiResponse != null) {
                            Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.Top) {
                                Text(
                                    text = "Gemini: ",
                                    style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold),
                                    color = MaterialTheme.colorScheme.primary,
                                    modifier = Modifier.width(76.dp)
                                )
                                Column(modifier = Modifier.weight(1f)) {
                                    if (itemState.geminiModel != null) {
                                        Text(
                                            text = "${s.accountsWakeDetailsModel}: ${itemState.geminiModel}",
                                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp),
                                            color = MaterialTheme.colorScheme.primary
                                        )
                                    }
                                    val geminiDisplay = when {
                                        itemState.geminiResponse != null -> itemState.geminiResponse
                                        itemState.geminiMessage != null -> itemState.geminiMessage
                                        itemState.status == AccountWakeStatus.RUNNING -> s.accountsWakeDetailsCalling
                                        itemState.status == AccountWakeStatus.PENDING -> s.accountsWakeDetailsPendingCall
                                        else -> s.accountsWakeDetailsNoResponse
                                    }
                                    Text(
                                        text = geminiDisplay.orEmpty(),
                                        style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.5.sp),
                                        color = if (itemState.geminiSuccess == false) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant
                                    )
                                }
                            }
                        }

                        // Claude
                        if (wakeClaude || itemState.claudeModel != null || itemState.claudeResponse != null) {
                            Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.Top) {
                                Text(
                                    text = "Claude: ",
                                    style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold),
                                    color = MaterialTheme.colorScheme.secondary,
                                    modifier = Modifier.width(76.dp)
                                )
                                Column(modifier = Modifier.weight(1f)) {
                                    if (itemState.claudeModel != null) {
                                        Text(
                                            text = "${s.accountsWakeDetailsModel}: ${itemState.claudeModel}",
                                            style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp),
                                            color = MaterialTheme.colorScheme.secondary
                                        )
                                    }
                                    val claudeDisplay = when {
                                        itemState.claudeResponse != null -> itemState.claudeResponse
                                        itemState.claudeMessage != null -> itemState.claudeMessage
                                        itemState.status == AccountWakeStatus.RUNNING -> s.accountsWakeDetailsCalling
                                        itemState.status == AccountWakeStatus.PENDING -> s.accountsWakeDetailsPendingCall
                                        else -> s.accountsWakeDetailsNoResponse
                                    }
                                    Text(
                                        text = claudeDisplay.orEmpty(),
                                        style = MaterialTheme.typography.bodySmall.copy(fontSize = 11.5.sp),
                                        color = if (itemState.claudeSuccess == false) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant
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
