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
import androidx.lifecycle.compose.collectAsStateWithLifecycle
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
import com.yuzhiqiang.antigravity.ui.theme.StudioDesignTokens
import com.yuzhiqiang.antigravity.ui.theme.isDark
import com.yuzhiqiang.antigravity.ui.theme.statusColors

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
    val progress by accountViewModel.wakeProgress.collectAsStateWithLifecycle()

    // 官方模型配置与禁用列表
    val officialModels by modelViewModel.officialModels.collectAsStateWithLifecycle()
    val probeModels by accountViewModel.probeCatalogModels.collectAsStateWithLifecycle()
    val isFetchingOfficialModels by modelViewModel.isFetchingOfficialModels.collectAsStateWithLifecycle()
    val config by modelViewModel.config.collectAsStateWithLifecycle()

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
                        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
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
                                        style = MaterialTheme.typography.labelSmall.copy(fontSize = 10.sp, fontWeight = FontWeight.SemiBold),
                                        color = MaterialTheme.colorScheme.primary,
                                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                    )
                                }
                            }
                            Text(
                                text = s.accountsWakeDesc,
                                style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.sp),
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
                                style = MaterialTheme.typography.bodySmall.copy(fontSize = 12.sp),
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
                                        style = MaterialTheme.typography.bodySmall.copy(fontWeight = FontWeight.SemiBold, fontSize = 12.sp),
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
