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
import androidx.compose.material.icons.automirrored.outlined.*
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
import com.yuzhiqiang.antigravity.ui.animation.StudioDialog as Dialog
import com.yuzhiqiang.antigravity.domain.model.account.*
import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import com.yuzhiqiang.antigravity.domain.model.quota.QuotaWindow
import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.ui.components.StudioButton
import com.yuzhiqiang.antigravity.ui.components.StudioCheckbox
import com.yuzhiqiang.antigravity.ui.components.StudioDialogSurface
import com.yuzhiqiang.antigravity.ui.components.StudioOutlinedButton
import com.yuzhiqiang.antigravity.ui.components.StudioSearchField
import com.yuzhiqiang.antigravity.ui.components.StudioSegmentedControl
import com.yuzhiqiang.antigravity.ui.components.StudioTabItem
import com.yuzhiqiang.antigravity.ui.components.StudioTonalButton
import com.yuzhiqiang.antigravity.ui.presentation.AccountViewModel
import com.yuzhiqiang.antigravity.ui.presentation.ModelViewModel
import com.yuzhiqiang.antigravity.ui.presentation.UiEventBus
import com.yuzhiqiang.antigravity.ui.presentation.formattedCountdown
import com.yuzhiqiang.antigravity.ui.theme.AppTokens
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark

/**
 * 唤醒向导分步阶段（三步走体系）
 */
enum class AccountWakeStep {
    SELECT_ACCOUNTS,   // 步骤 1：选账号
    CONFIGURE_MODELS,  // 步骤 2：选模型和配置以及并发数
    EXECUTION_RESULTS  // 步骤 3：显示结果，也可以选择后台执行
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

    // 向导步骤状态（若已有运行中的任务或已有结果，直接停留在步骤 3 观察执行；否则从步骤 1 开始）
    var currentStep by remember {
        mutableStateOf(
            if (progress.isRunning || progress.finishedCount > 0) {
                AccountWakeStep.EXECUTION_RESULTS
            } else {
                AccountWakeStep.SELECT_ACCOUNTS
            }
        )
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

    // 标签分组
    val allAvailableTags = remember(accounts) {
        accounts.flatMap { it.tags }.distinct().sorted()
    }

    // 过滤账号
    val filteredAccounts = remember(accounts, selectedTagFilter, searchQuery) {
        accounts.filter { acc ->
            val matchesTag = selectedTagFilter == null || acc.tags.contains(selectedTagFilter)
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
                .width(860.dp)
                .height(660.dp),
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

                // 2. 现代三步导航控制栏（Studio 统一滑动胶囊 Segmented Control）
                val tabItems = remember(selectedCount, progress.isRunning, progress.finishedCount, progress.totalCount) {
                    listOf(
                        StudioTabItem(
                            key = AccountWakeStep.SELECT_ACCOUNTS,
                            title = s.accountsWakeStep1Title,
                            badge = if (selectedCount > 0) "$selectedCount" else null
                        ),
                        StudioTabItem(
                            key = AccountWakeStep.CONFIGURE_MODELS,
                            title = s.accountsWakeStep2Title
                        ),
                        StudioTabItem(
                            key = AccountWakeStep.EXECUTION_RESULTS,
                            title = s.accountsWakeStep3Title,
                            badge = if (progress.isRunning) null else if (progress.finishedCount > 0 || progress.totalCount > 0) "${progress.finishedCount}/${progress.totalCount}" else null,
                            showDot = progress.isRunning
                        )
                    )
                }

                StudioSegmentedControl(
                    items = tabItems,
                    selectedKey = currentStep,
                    onSelect = { step ->
                        if (!progress.isRunning) {
                            if (step == AccountWakeStep.CONFIGURE_MODELS && selectedCount == 0) return@StudioSegmentedControl
                            if (step == AccountWakeStep.EXECUTION_RESULTS && progress.finishedCount == 0 && progress.totalCount == 0) return@StudioSegmentedControl
                            currentStep = step
                        }
                    },
                    height = 36.dp,
                    equalWidth = true,
                    modifier = Modifier.fillMaxWidth()
                )

                // 3. 内容展示区（左右平滑切换）
                AnimatedContent(
                    targetState = currentStep,
                    transitionSpec = {
                        if (targetState.ordinal > initialState.ordinal) {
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
                                filteredAccounts = filteredAccounts,
                                progress = progress,
                                quotas = quotas,
                                isPrivacyMode = isPrivacyMode,
                                allAvailableTags = allAvailableTags,
                                selectedTagFilter = selectedTagFilter,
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
                                onToggleWakeGemini = { wakeGemini = it },
                                onToggleWakeClaude = { wakeClaude = it },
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
                                onResetPrompt = { wakePrompt = defaultPrompt }
                            )
                        }

                        AccountWakeStep.EXECUTION_RESULTS -> {
                            StepExecutionResultsView(
                                modifier = Modifier.fillMaxSize(),
                                selectedAccounts = selectedAccounts,
                                progress = progress,
                                quotas = quotas,
                                isPrivacyMode = isPrivacyMode,
                                expandedAccountIds = expandedAccountIds,
                                wakePrompt = wakePrompt,
                                wakeGemini = wakeGemini,
                                wakeClaude = wakeClaude,
                                onToggleExpanded = { accId ->
                                    expandedAccountIds = if (accId in expandedAccountIds) expandedAccountIds - accId else expandedAccountIds + accId
                                }
                            )
                        }
                    }
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f))

                // 4. 底部导航与操作栏（Studio 统一设计风格）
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

                            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                                StudioOutlinedButton(
                                    text = s.commonCancel,
                                    onClick = onDismiss,
                                    height = 34.dp
                                )

                                StudioButton(
                                    text = "${s.accountsWakeNextStep} ($selectedCount)",
                                    icon = Icons.AutoMirrored.Outlined.ArrowForward,
                                    onClick = { currentStep = AccountWakeStep.CONFIGURE_MODELS },
                                    enabled = selectedCount > 0,
                                    height = 34.dp
                                )
                            }
                        }

                        AccountWakeStep.CONFIGURE_MODELS -> {
                            StudioTonalButton(
                                text = s.accountsWakePrevStep,
                                icon = Icons.AutoMirrored.Outlined.ArrowBack,
                                onClick = { currentStep = AccountWakeStep.SELECT_ACCOUNTS },
                                height = 34.dp
                            )

                            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                                StudioOutlinedButton(
                                    text = s.commonCancel,
                                    onClick = onDismiss,
                                    height = 34.dp
                                )

                                StudioButton(
                                    text = s.accountsWakeStartBtn,
                                    icon = Icons.Outlined.Bolt,
                                    onClick = {
                                        currentStep = AccountWakeStep.EXECUTION_RESULTS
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
                                    height = 34.dp
                                )
                            }
                        }

                        AccountWakeStep.EXECUTION_RESULTS -> {
                            if (progress.isRunning) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                ) {
                                    CircularProgressIndicator(
                                        modifier = Modifier.size(14.dp),
                                        strokeWidth = 2.dp,
                                        color = MaterialTheme.colorScheme.primary
                                    )
                                    Text(
                                        text = s.accountsWakeStatusRunning(progress.finishedCount + 1, progress.totalCount),
                                        style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.SemiBold, fontSize = 12.5.sp),
                                        color = MaterialTheme.colorScheme.primary
                                    )
                                }

                                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                                    StudioOutlinedButton(
                                        text = s.accountsWakeStopBtn,
                                        isDestructive = true,
                                        onClick = { accountViewModel.stopWakeup() },
                                        height = 34.dp
                                    )

                                    StudioButton(
                                        text = s.accountsWakeRunInBackground,
                                        icon = Icons.AutoMirrored.Outlined.OpenInNew,
                                        onClick = onDismiss,
                                        height = 34.dp
                                    )
                                }
                            } else {
                                StudioTonalButton(
                                    text = s.accountsWakeReconfigure,
                                    icon = Icons.Outlined.Tune,
                                    onClick = { currentStep = AccountWakeStep.CONFIGURE_MODELS },
                                    height = 34.dp
                                )

                                StudioButton(
                                    text = s.accountsWakeCompleteBtn,
                                    icon = Icons.Outlined.Check,
                                    onClick = onDismiss,
                                    height = 34.dp
                                )
                            }
                        }
                    }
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
    filteredAccounts: List<AccountInfo>,
    progress: com.yuzhiqiang.antigravity.domain.model.account.AccountWakeProgress,
    quotas: Map<String, AccountQuotaSnapshot>,
    isPrivacyMode: Boolean,
    allAvailableTags: List<String>,
    selectedTagFilter: String?,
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
        // 1. 标签横向滚动药丸栏（仅在存在标签时显示）
        if (allAvailableTags.isNotEmpty()) {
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
                    isSelected = isAllSelected,
                    enabled = !progress.isRunning,
                    onClick = { onTagFilterChanged(null) }
                )

                allAvailableTags.forEach { tag ->
                    val isSelectedTag = selectedTagFilter == tag
                    TagFilterPill(
                        label = tag,
                        isSelected = isSelectedTag,
                        enabled = !progress.isRunning,
                        onClick = { onTagFilterChanged(if (selectedTagFilter == tag) null else tag) }
                    )
                }
            }
        }

        // 2. 快捷选择与搜索栏（Studio 统一操作按钮与搜索框规范）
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

                StudioTonalButton(
                    text = "${s.accountsWakeSelectAll} (${filteredAccounts.size})",
                    onClick = onSelectAll,
                    enabled = !progress.isRunning && filteredAccounts.isNotEmpty(),
                    height = 28.dp,
                    shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                    contentPadding = PaddingValues(horizontal = 8.dp)
                )

                StudioTonalButton(
                    text = s.accountsWakeDeselectAll,
                    onClick = onDeselectAll,
                    enabled = !progress.isRunning && filteredAccounts.isNotEmpty(),
                    height = 28.dp,
                    shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                    contentPadding = PaddingValues(horizontal = 8.dp)
                )

                StudioTonalButton(
                    text = s.accountsWakeSelectOnlyInactive,
                    icon = Icons.Outlined.Schedule,
                    onClick = onSelectOnlyInactive,
                    enabled = !progress.isRunning && filteredAccounts.isNotEmpty(),
                    height = 28.dp,
                    shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
                    contentPadding = PaddingValues(horizontal = 8.dp)
                )
            }

            // 搜索框（Studio 标准统一搜索输入框）
            StudioSearchField(
                value = searchQuery,
                onValueChange = onSearchQueryChanged,
                placeholder = s.commonSearch,
                modifier = Modifier.width(180.dp)
            )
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
                        StudioTonalButton(
                            text = s.accountsWakeResetFilter,
                            onClick = {
                                onTagFilterChanged(null)
                                onSearchQueryChanged("")
                            },
                            height = 28.dp
                        )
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
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 12.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            // 第一行：复选框 + 邮箱 + 标签
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                StudioCheckbox(
                    checked = isSelected,
                    onCheckedChange = { if (!isRunning) onToggle() },
                    enabled = !isRunning
                )

                Text(
                    text = displayEmail,
                    style = MaterialTheme.typography.bodyMedium.copy(
                        fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
                        fontSize = 13.5.sp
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

            // 第二行：5H 配额窗口胶囊（缩进 26dp 与邮箱左对齐）
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(start = 26.dp),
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

/**
 * 步骤二：选模型和配置以及并发数视图（纯净配置面板）
 */
@Composable
private fun StepConfigureModelsView(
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
    val s = com.yuzhiqiang.antigravity.ui.i18n.strings()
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
                        style = MaterialTheme.typography.bodyMedium.copy(fontWeight = FontWeight.SemiBold, fontSize = 13.5.sp),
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
                        modifier = Modifier.padding(horizontal = 3.dp, vertical = 3.dp)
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
                            style = MaterialTheme.typography.bodyMedium.copy(fontWeight = FontWeight.Bold, fontSize = 13.5.sp),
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
                            modifier = Modifier.size(17.dp),
                            tint = MaterialTheme.colorScheme.primary
                        )
                        Text(
                            text = s.accountsWakePromptLabel,
                            style = MaterialTheme.typography.bodyMedium.copy(fontWeight = FontWeight.SemiBold, fontSize = 13.5.sp),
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
                                style = MaterialTheme.typography.bodyMedium.copy(fontSize = 13.sp, lineHeight = 20.sp),
                                color = MaterialTheme.colorScheme.outline
                            )
                        }
                        BasicTextField(
                            value = wakePrompt,
                            onValueChange = onPromptChange,
                            textStyle = TextStyle(
                                color = MaterialTheme.colorScheme.onSurface,
                                fontSize = 13.sp,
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
 * 步骤三：显示结果与后台执行视图（结果审计流面板）
 */
@Composable
private fun StepExecutionResultsView(
    modifier: Modifier = Modifier,
    selectedAccounts: List<AccountInfo>,
    progress: com.yuzhiqiang.antigravity.domain.model.account.AccountWakeProgress,
    quotas: Map<String, AccountQuotaSnapshot>,
    isPrivacyMode: Boolean,
    expandedAccountIds: Set<String>,
    wakePrompt: String,
    wakeGemini: Boolean,
    wakeClaude: Boolean,
    onToggleExpanded: (String) -> Unit
) {
    val s = com.yuzhiqiang.antigravity.ui.i18n.strings()
    val isDark = MaterialTheme.isDark

    val successCount = remember(progress.states) {
        progress.states.values.count { it.status == AccountWakeStatus.SUCCESS || it.status == AccountWakeStatus.PARTIAL_SUCCESS }
    }
    val failedCount = remember(progress.states) {
        progress.states.values.count { it.status == AccountWakeStatus.FAILED || it.status == AccountWakeStatus.RATE_LIMITED }
    }

    Column(
        modifier = modifier,
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        // 1. 顶部总览与进度面板
        Surface(
            shape = RoundedCornerShape(12.dp),
            color = if (progress.isRunning) {
                MaterialTheme.colorScheme.primaryContainer.copy(alpha = if (isDark) 0.16f else 0.22f)
            } else {
                MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.30f else 0.40f)
            },
            border = BorderStroke(
                1.dp,
                if (progress.isRunning) MaterialTheme.colorScheme.primary.copy(alpha = 0.35f) else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.30f)
            ),
            modifier = Modifier.fillMaxWidth()
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 14.dp, vertical = 10.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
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
                        if (progress.isRunning) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(15.dp),
                                strokeWidth = 2.dp,
                                color = MaterialTheme.colorScheme.primary
                            )
                            Text(
                                text = s.accountsWakeStep3RunningHint,
                                style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.SemiBold, fontSize = 12.5.sp),
                                color = MaterialTheme.colorScheme.primary
                            )
                        } else {
                            Icon(
                                imageVector = Icons.Outlined.CheckCircle,
                                contentDescription = null,
                                tint = Color(0xFF1B873F),
                                modifier = Modifier.size(16.dp)
                            )
                            Text(
                                text = s.accountsWakeStep3FinishedSummary(successCount, failedCount, progress.totalCount),
                                style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.SemiBold, fontSize = 12.5.sp),
                                color = MaterialTheme.colorScheme.onSurface
                            )
                        }
                    }

                    Surface(
                        shape = RoundedCornerShape(6.dp),
                        color = MaterialTheme.colorScheme.surface.copy(alpha = 0.7f),
                        border = BorderStroke(0.5.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f))
                    ) {
                        Text(
                            text = "${progress.finishedCount} / ${progress.totalCount}",
                            style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.Bold, fontSize = 11.sp),
                            color = if (progress.isRunning) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp)
                        )
                    }
                }

                // 进度条
                LinearProgressIndicator(
                    progress = {
                        if (progress.totalCount > 0) progress.finishedCount.toFloat() / progress.totalCount.toFloat() else 0f
                    },
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(4.dp)
                        .clip(RoundedCornerShape(2.dp)),
                    color = if (progress.isRunning) MaterialTheme.colorScheme.primary else Color(0xFF1B873F),
                    trackColor = MaterialTheme.colorScheme.surfaceVariant
                )
            }
        }

        // 2. 执行状态与回显卡片流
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
                            .padding(horizontal = 11.dp),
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
        }
    }
}

/**
 * 标签药丸 Chip (Studio 标准统一风格)
 */
@Composable
private fun TagFilterPill(
    label: String,
    isSelected: Boolean,
    enabled: Boolean,
    onClick: () -> Unit
) {
    val isDark = MaterialTheme.isDark
    val bg = if (isSelected) {
        MaterialTheme.colorScheme.primaryContainer
    } else {
        MaterialTheme.colorScheme.surfaceVariant.copy(alpha = if (isDark) 0.35f else 0.50f)
    }
    val contentColor = if (isSelected) {
        MaterialTheme.colorScheme.onPrimaryContainer
    } else {
        MaterialTheme.colorScheme.onSurfaceVariant
    }
    val borderColor = if (isSelected) {
        MaterialTheme.colorScheme.primary.copy(alpha = 0.6f)
    } else {
        MaterialTheme.colorScheme.outlineVariant.copy(alpha = if (isDark) 0.35f else 0.5f)
    }

    Surface(
        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
        color = bg,
        contentColor = contentColor,
        border = BorderStroke(1.dp, borderColor),
        modifier = Modifier
            .height(28.dp)
            .pointerHoverIcon(if (enabled) PointerIcon.Hand else PointerIcon.Default)
            .clickable(enabled = enabled, onClick = onClick)
    ) {
        Box(
            modifier = Modifier.padding(horizontal = 10.dp),
            contentAlignment = Alignment.Center
        ) {
            Text(
                text = label,
                fontSize = StudioDesignTokens.TextSize.body,
                fontWeight = if (isSelected) FontWeight.Bold else FontWeight.Medium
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
        shape = RoundedCornerShape(StudioDesignTokens.CornerRadius.sm),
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
                    .size(StudioDesignTokens.Sizes.avatarDotSize - 2.dp)
                    .clip(CircleShape)
                    .background(if (isActive) activeColor else MaterialTheme.colorScheme.outline.copy(alpha = 0.6f))
            )
            Text(
                text = if (isActive) "$label 5H: $countdown" else "$label 5H: ${s.accountsWakeWindowInactive}",
                style = MaterialTheme.typography.labelSmall.copy(
                    fontSize = 10.5.sp,
                    fontWeight = if (isActive) FontWeight.SemiBold else FontWeight.Normal
                ),
                color = if (isActive) activeColor else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f),
                maxLines = 1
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
        Column(
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 9.dp),
            verticalArrangement = Arrangement.spacedBy(7.dp)
        ) {
            // 第一行：邮箱标题 + 状态指示徽章 + 展开箭头
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .pointerHoverIcon(PointerIcon.Hand)
                    .clickable(onClick = onToggleExpanded),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                // 左侧：邮箱地址 + 标签
                Row(
                    modifier = Modifier.weight(1f, fill = false),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Text(
                        text = displayEmail,
                        style = MaterialTheme.typography.bodyMedium.copy(
                            fontWeight = FontWeight.SemiBold,
                            fontSize = 13.5.sp
                        ),
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )

                    if (acc.tags.isNotEmpty()) {
                        acc.tags.forEach { tag ->
                            Surface(
                                shape = RoundedCornerShape(4.dp),
                                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.6f)
                            ) {
                                Text(
                                    text = tag,
                                    style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp),
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.dp)
                                )
                            }
                        }
                    }
                }

                Spacer(modifier = Modifier.width(12.dp))

                // 右侧：状态指示徽章 + 展开/收起箭头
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
                            val availableBadges = buildList {
                                if (itemState.geminiAssignedStatus == com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.AVAILABLE) add("Gemini 可用")
                                if (itemState.claudeAssignedStatus == com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.AVAILABLE) add("Claude 可用")
                            }
                            val successLabel = if (availableBadges.isNotEmpty()) {
                                "${s.accountsWakeStatusSuccess} · ${availableBadges.joinToString(" & ")} ●"
                            } else {
                                s.accountsWakeStatusSuccess
                            }
                            Surface(shape = RoundedCornerShape(12.dp), color = Color(0xFF1B873F).copy(alpha = 0.15f)) {
                                Row(modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                    Icon(Icons.Outlined.CheckCircle, contentDescription = null, tint = Color(0xFF1B873F), modifier = Modifier.size(13.dp))
                                    Text(text = successLabel, style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.5.sp, fontWeight = FontWeight.Bold), color = Color(0xFF1B873F))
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

            // 第二行：5H 配额窗口倒计时胶囊独占整行展示
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .pointerHoverIcon(PointerIcon.Hand)
                    .clickable(onClick = onToggleExpanded),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                QuotaStatusPill(label = "Gemini", countdown = geminiCountdown, activeColor = MaterialTheme.colorScheme.primary)
                QuotaStatusPill(label = "Claude", countdown = claudeCountdown, activeColor = MaterialTheme.colorScheme.secondary)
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
                                    if (itemState.geminiAssignedStatus != null) {
                                        Surface(
                                            shape = RoundedCornerShape(4.dp),
                                            color = when (itemState.geminiAssignedStatus) {
                                                com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.AVAILABLE -> Color(0xFF1B873F).copy(alpha = 0.15f)
                                                com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.RESTRICTED -> MaterialTheme.colorScheme.error.copy(alpha = 0.15f)
                                                com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.RATE_LIMITED -> Color(0xFFD97706).copy(alpha = 0.15f)
                                                else -> MaterialTheme.colorScheme.surfaceVariant
                                            },
                                            modifier = Modifier.padding(top = 2.dp)
                                        ) {
                                            Text(
                                                text = when (itemState.geminiAssignedStatus) {
                                                    com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.AVAILABLE -> "Gemini 可用性状态已同步：可用 ●"
                                                    com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.RESTRICTED -> "Gemini 可用性状态已同步：受限 (403)"
                                                    com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.RATE_LIMITED -> "Gemini 可用性状态已同步：限流 (429)"
                                                    else -> ""
                                                },
                                                style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp, fontWeight = FontWeight.Bold),
                                                color = when (itemState.geminiAssignedStatus) {
                                                    com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.AVAILABLE -> Color(0xFF1B873F)
                                                    com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.RESTRICTED -> MaterialTheme.colorScheme.error
                                                    com.yuzhiqiang.antigravity.domain.model.account.ModelAvailabilityStatus.RATE_LIMITED -> Color(0xFFD97706)
                                                    else -> MaterialTheme.colorScheme.onSurfaceVariant
                                                },
                                                modifier = Modifier.padding(horizontal = 5.dp, vertical = 2.dp)
                                            )
                                        }
                                    }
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
                                    if (itemState.claudeAssignedStatus != null) {
                                        Surface(
                                            shape = RoundedCornerShape(4.dp),
                                            color = when (itemState.claudeAssignedStatus) {
                                                ClaudeStatus.AVAILABLE -> Color(0xFF1B873F).copy(alpha = 0.15f)
                                                ClaudeStatus.RESTRICTED -> MaterialTheme.colorScheme.error.copy(alpha = 0.15f)
                                                ClaudeStatus.RATE_LIMITED -> Color(0xFFD97706).copy(alpha = 0.15f)
                                                else -> MaterialTheme.colorScheme.surfaceVariant
                                            },
                                            modifier = Modifier.padding(top = 2.dp)
                                        ) {
                                            Text(
                                                text = when (itemState.claudeAssignedStatus) {
                                                    ClaudeStatus.AVAILABLE -> "Claude 可用性状态已同步：可用 ●"
                                                    ClaudeStatus.RESTRICTED -> "Claude 可用性状态已同步：受限 (403)"
                                                    ClaudeStatus.RATE_LIMITED -> "Claude 可用性状态已同步：限流 (429)"
                                                    else -> ""
                                                },
                                                style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp, fontWeight = FontWeight.Bold),
                                                color = when (itemState.claudeAssignedStatus) {
                                                    ClaudeStatus.AVAILABLE -> Color(0xFF1B873F)
                                                    ClaudeStatus.RESTRICTED -> MaterialTheme.colorScheme.error
                                                    ClaudeStatus.RATE_LIMITED -> Color(0xFFD97706)
                                                    else -> MaterialTheme.colorScheme.onSurfaceVariant
                                                },
                                                modifier = Modifier.padding(horizontal = 5.dp, vertical = 2.dp)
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
