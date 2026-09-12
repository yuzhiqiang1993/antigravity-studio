package com.yuzhiqiang.antigravity.i18n.sections

interface SessionStrings {
    val sessionsTitle: String
    val sessionsSubtitle: String
    val sessionsSearchPlaceholder: String
    val sessionsTabIde: String
    val sessionsTabApp: String
    val sessionsTabCli: String
    val sessionsScopeCurrent: String
    val sessionsScopeAll: String
    val sessionsGroupByPath: String
    val sessionsSortRecent: String
    val sessionsSortInteractions: String
    val sessionsSortTitle: String
    val sessionsCustomFilter: String
    val sessionsCleanupInactive: String
    val sessionsCleanupLowInteraction: String
    val sessionsCleanupAbnormal: String
    val sessionsApplyFilter: String
    val sessionsClearFilter: String
    val sessionsBatchManage: String
    fun sessionsBatchSelectedCount(count: Int): String
    val sessionsBatchSelectAll: String
    val sessionsBatchCancel: String
    val sessionsBatchDelete: String
    val sessionsFixConversations: String
    val sessionsFixConversationsTooltip: String
    val sessionsMoveWorkspace: String
    val sessionsMoveWorkspaceTitle: String
    val sessionsAiTitle: String
    val sessionsFilterAllWorkspaces: String
    val sessionsFilterAllSources: String
    val sessionsSourceAll: String
    val sessionsSourceIde: String
    val sessionsSourceApp: String
    val sessionsSourceCli: String
    val sessionsEmptyTitle: String
    val sessionsEmptyDesc: String
    val sessionsNoDetailTitle: String
    val sessionsNoDetailDesc: String
    fun sessionsStepsCount(count: Int): String
    val sessionsLoadMore: String
    val sessionsLoadingMore: String
    val sessionsRefresh: String
    val sessionsPin: String
    val sessionsUnpin: String
    val sessionsRename: String
    val sessionsDelete: String
    val sessionsDeleteConfirmTitle: String
    val sessionsDeleteConfirmDesc: String
    val sessionsRenameDialogTitle: String
    val sessionsRenameDialogPlaceholder: String
    val sessionsWorkspace: String
    val sessionsUpdated: String
    val sessionsTokens: String
    val sessionsAutoRefreshTooltip: String
    val sessionsAutoRefreshOff: String
    fun sessionsAutoRefreshSeconds(seconds: Int): String
    val sessionsOpenWorkspace: String
    val sessionsExpandAll: String
    val sessionsCollapseAll: String

    // 1. 重命名与 AI 智能提炼弹窗
    val sessionsRenameDialogSubtitle: String
    val sessionsRenameRestoreOriginal: String
    val sessionsRenameConfirm: String
    fun sessionsRenameOriginalLabel(original: String): String
    val sessionsRenameInputLabel: String
    val sessionsRenameInputPlaceholder: String
    val sessionsRenameNotLoggedIn: String
    val sessionsRenameGoToLogin: String
    val sessionsRenameAiGenerating: String
    val sessionsRenameAiAutoFilled: String
    fun sessionsRenameAiSuggested(title: String): String
    val sessionsRenameAiAdopt: String
    val sessionsRenameAiHint: String
    fun sessionsRenameModelTooltip(model: String): String
    val sessionsRenameAiButtonLoginRequired: String
    val sessionsRenameAiButtonGenerating: String
    val sessionsRenameAiButtonGenerate: String
    val sessionsRenameAiButtonRegenerate: String
    val sessionsRenameAiButtonAiGenerate: String

    // 2. 工作区迁移弹窗
    val sessionsMoveWorkspaceBatchTitle: String
    fun sessionsMoveWorkspaceBatchSubtitle(count: Int): String
    fun sessionsMoveWorkspaceSingleSubtitle(project: String): String
    fun sessionsMoveWorkspaceBatchConfirm(count: Int): String
    val sessionsMoveWorkspaceSearchPlaceholder: String
    val sessionsMoveWorkspaceBrowseTooltip: String
    val sessionsMoveWorkspacePickerTitle: String
    val sessionsMoveWorkspaceSelectPrompt: String
    val sessionsMoveWorkspaceSelectedTargetPrompt: String
    fun sessionsMoveWorkspaceCandidateCount(count: Int): String
    val sessionsMoveWorkspaceCustomProject: String
    val sessionsMoveWorkspaceNoMatches: String
    val sessionsMoveWorkspaceCurrentBadge: String
    fun sessionsMoveWorkspaceCount(count: Int): String
    val sessionsGeneralWorkspace: String
    val sessionsUnboundWorkspace: String
    val sessionsUncategorizedWorkspace: String

    // 3. 沉睡与损坏清理规则弹窗
    val sessionsCleanupDialogTitle: String
    val sessionsCleanupDialogSubtitle: String
    fun sessionsCleanupMatchedCount(count: Int, size: String): String
    fun sessionsCleanupNoRuleActive(total: Int): String
    val sessionsCleanupQuickPresets: String
    val sessionsCleanupPreset30Days: String
    val sessionsCleanupPresetLowInteraction: String
    val sessionsCleanupPresetCorruptedOnly: String
    val sessionsCleanupInactiveTitle: String
    val sessionsCleanupInactiveSubtitle: String
    fun sessionsCleanupDays(days: Int): String
    val sessionsCleanupLowInteractionTitle: String
    val sessionsCleanupLowInteractionSubtitle: String
    val sessionsCleanupStepZero: String
    fun sessionsCleanupStepMax(count: Int): String
    val sessionsCleanupAbnormalTitle: String
    val sessionsCleanupAbnormalSubtitle: String

    // 4. 会话主列表与筛选条
    fun sessionsSortTooltip(sort: String): String
    val sessionsFilterCleanupActiveTooltip: String
    val sessionsFilterCleanupInactiveTooltip: String
    val sessionsViewGroupedTooltip: String
    val sessionsViewFlatTooltip: String
    val sessionsBatchModeExitTooltip: String
    val sessionsBatchModeEnterTooltip: String
    fun sessionsAutoRefreshActive(seconds: Int): String
    val sessionsAutoRefreshInactive: String
    val sessionsDimensionSource: String
    val sessionsDimensionWorkspace: String
    fun sessionsMoreWorkspaces(count: Int): String
    val sessionsMore: String
    fun sessionsBatchMoveCount(count: Int): String
    fun sessionsBatchDeleteCount(count: Int): String
    val sessionsSearchWorkspacePlaceholder: String
    val sessionsViewAllSubtitle: String
    val sessionsNoMatchingWorkspaces: String
    fun sessionsGroupCount(count: Int): String

    // 5. 右键上下文菜单与卡片快捷操作
    val sessionsCopySessionId: String
    fun sessionsCopySessionIdTooltip(id: String = "", brainPath: String = ""): String
    val sessionsCopySessionIdSuccess: String
    fun sessionsCopyWorkspacePathTooltip(path: String): String
    fun sessionsUpdatedTime(time: String): String

    // 6. 执行时间线与主舞台
    val sessionsLoadingDetail: String
    fun sessionsUserInstruction(step: Int): String
    fun sessionsAgentResponse(step: Int): String
    fun sessionsToolExecution(step: Int): String
    val sessionsCollapseLogs: String
    val sessionsExpandLogs: String
    val sessionsExecutionLogs: String
    val sessionsCopyLogs: String
    val sessionsCopyLogsTooltip: String
    val sessionsNoConsoleOutput: String

    // 7. 指标看板
    val sessionsDefaultOfficialModel: String
    val sessionsMetricDuration: String
    val sessionsMetricInteractions: String
    fun sessionsInteractionsDetail(userCount: Int, toolCount: Int): String
    val sessionsMetricTokens: String
    val sessionsTokensUncounted: String
    val sessionsMetricSize: String

    // 8. 空白态与快捷键指引
    fun sessionsSearchNoResults(query: String): String
    val sessionsSearchNoResultsDesc: String
    val sessionsResetAllFilters: String
    val sessionsShortcutTitle: String
    val sessionsShortcutSwitchFocus: String
    val sessionsShortcutContextMenu: String
    val sessionsShortcutCopyId: String

    // 9. 业务代理层提示通知
    fun sessionsDeleteSuccess(count: Int): String
    fun sessionsDeleteFailed(error: String): String
    fun sessionsRenameSuccess(title: String): String
    val sessionsRenameFailed: String
    fun sessionsMoveSuccess(folder: String): String
    fun sessionsMoveWorkspaceSuccess(folder: String): String = sessionsMoveSuccess(folder)
    val sessionsMoveFailed: String
    val sessionsMoveWorkspaceFailed: String get() = sessionsMoveFailed
    fun sessionsBatchMoveSuccess(count: Int, folder: String): String
    fun sessionsBatchMovePartial(success: Int, failed: Int): String
    fun sessionsAiTitleSuccess(title: String): String
    fun sessionsAiTitleFailed(error: String): String
    fun sessionsFixSuccess(count: Int): String
    fun sessionsFixFailed(error: String): String

    val sessionsClear: String
    val sessionsUnknownError: String
    val sessionsEmptyDetailTitle: String get() = sessionsNoDetailTitle
    val sessionsEmptyDetailDesc: String get() = sessionsNoDetailDesc
}

object SessionStringsZh : SessionStrings {
    override val sessionsTitle = "会话管理"
    override val sessionsSubtitle = "跨端浏览、检索与审计 IDE、独立 App 与 CLI 的智能体会话与交互轨迹"
    override val sessionsSearchPlaceholder = "搜索标题、ID 或项目..."
    override val sessionsTabIde = "Antigravity IDE"
    override val sessionsTabApp = "Antigravity App"
    override val sessionsTabCli = "Antigravity CLI"
    override val sessionsScopeCurrent = "当前项目"
    override val sessionsScopeAll = "所有会话"
    override val sessionsGroupByPath = "按路径分组"
    override val sessionsSortRecent = "最近更新"
    override val sessionsSortInteractions = "交互最多"
    override val sessionsSortTitle = "按标题"
    override val sessionsCustomFilter = "自定义筛选"
    override val sessionsCleanupInactive = "长时间未用"
    override val sessionsCleanupLowInteraction = "几乎没聊过"
    override val sessionsCleanupAbnormal = "损坏会话"
    override val sessionsApplyFilter = "应用筛选"
    override val sessionsClearFilter = "清除筛选"
    override val sessionsBatchManage = "批量管理"
    override fun sessionsBatchSelectedCount(count: Int) = "已选择 $count 项"
    override val sessionsBatchSelectAll = "全选当前结果"
    override val sessionsBatchCancel = "取消"
    override val sessionsBatchDelete = "批量删除"
    override val sessionsFixConversations = "修复会话"
    override val sessionsFixConversationsTooltip = "扫描并重建本地会话索引，修复丢失会话"
    override val sessionsMoveWorkspace = "迁移工作区"
    override val sessionsMoveWorkspaceTitle = "迁移会话至新工作区"
    override val sessionsAiTitle = "AI 生成标题"
    override val sessionsFilterAllWorkspaces = "所有工作区"
    override val sessionsFilterAllSources = "全部来源"
    override val sessionsSourceAll = "全部"
    override val sessionsSourceIde = "IDE 插件"
    override val sessionsSourceApp = "独立 App"
    override val sessionsSourceCli = "CLI 终端"
    override val sessionsEmptyTitle = "未发现匹配会话"
    override val sessionsEmptyDesc = "没有找到符合筛选条件的会话记录，可在上方调整过滤条件或在 IDE 中开启新对话"
    override val sessionsNoDetailTitle = "未选择会话"
    override val sessionsNoDetailDesc = "请在左侧列表中选择一个会话以查看该任务的完整交互步骤、工具调用与思考过程"
    override fun sessionsStepsCount(count: Int) = "$count 步"
    override val sessionsLoadMore = "加载更早历史步骤"
    override val sessionsLoadingMore = "正在拉取历史步骤..."
    override val sessionsRefresh = "刷新会话"
    override val sessionsPin = "置顶会话"
    override val sessionsUnpin = "取消置顶"
    override val sessionsRename = "重命名标题"
    override val sessionsDelete = "删除会话"
    override val sessionsDeleteConfirmTitle = "确认删除所选会话？"
    override val sessionsDeleteConfirmDesc = "删除后将移除该会话的所有历史转录与本地数据，此操作不可撤销。"
    override val sessionsRenameDialogTitle = "修改会话标题"
    override val sessionsRenameDialogPlaceholder = "输入新的会话标题..."
    override val sessionsWorkspace = "工程工作区"
    override val sessionsUpdated = "最后修改"
    override val sessionsTokens = "总 Token"
    override val sessionsAutoRefreshTooltip = "设置会话管理自动刷新频率"
    override val sessionsAutoRefreshOff = "关闭自动刷新"
    override fun sessionsAutoRefreshSeconds(seconds: Int) = "${seconds}秒"
    override val sessionsOpenWorkspace = "打开所属项目目录"
    override val sessionsExpandAll = "全部展开"
    override val sessionsCollapseAll = "全部折叠"

    // 1. 重命名与 AI 智能提炼弹窗
    override val sessionsRenameDialogSubtitle = "可以手动输入，也可以让 AI 根据内容自动起名"
    override val sessionsRenameRestoreOriginal = "恢复原标题"
    override val sessionsRenameConfirm = "确认修改"
    override fun sessionsRenameOriginalLabel(original: String) = "原标题: $original"
    override val sessionsRenameInputLabel = "新会话标题"
    override val sessionsRenameInputPlaceholder = "请输入会话标题..."
    override val sessionsRenameNotLoggedIn = "未登录账号，AI 生成会话功能暂不可用"
    override val sessionsRenameGoToLogin = "前往登录"
    override val sessionsRenameAiGenerating = "AI 正在阅读对话，起标题中..."
    override val sessionsRenameAiAutoFilled = "已自动填入新标题，可直接保存或修改"
    override fun sessionsRenameAiSuggested(title: String) = "AI 建议: $title"
    override val sessionsRenameAiAdopt = "(点击采纳)"
    override val sessionsRenameAiHint = "不知道叫什么好？让 AI 帮你起一个"
    override fun sessionsRenameModelTooltip(model: String) = "提炼模型: $model (点击可切换)"
    override val sessionsRenameAiButtonLoginRequired = "未检测到登录账号，请先登录账号"
    override val sessionsRenameAiButtonGenerating = "提炼中..."
    override val sessionsRenameAiButtonGenerate = "✨ 点击让 AI 生成标题"
    override val sessionsRenameAiButtonRegenerate = "重新提炼"
    override val sessionsRenameAiButtonAiGenerate = "✨ AI 生成"

    // 2. 工作区迁移弹窗
    override val sessionsMoveWorkspaceBatchTitle = "批量迁移工作区"
    override fun sessionsMoveWorkspaceBatchSubtitle(count: Int) = "已选 $count 个会话统一重定向"
    override fun sessionsMoveWorkspaceSingleSubtitle(project: String) = "当前所属工程: $project"
    override fun sessionsMoveWorkspaceBatchConfirm(count: Int) = "确认迁移 ($count)"
    override val sessionsMoveWorkspaceSearchPlaceholder = "搜索工程名称，或输入/粘贴新目录路径..."
    override val sessionsMoveWorkspaceBrowseTooltip = "浏览本地其他工程目录..."
    override val sessionsMoveWorkspacePickerTitle = "选择目标工程工作区目录"
    override val sessionsMoveWorkspaceSelectPrompt = "选择要迁入的目标工程："
    override val sessionsMoveWorkspaceSelectedTargetPrompt = "已选目标:"
    override fun sessionsMoveWorkspaceCandidateCount(count: Int) = "共 $count 个候选"
    override val sessionsMoveWorkspaceCustomProject = "自定义工程"
    override val sessionsMoveWorkspaceNoMatches = "未找到匹配的工程，可尝试在上方输入新绝对路径"
    override val sessionsMoveWorkspaceCurrentBadge = "当前工程"
    override fun sessionsMoveWorkspaceCount(count: Int) = "$count 个会话"
    override val sessionsGeneralWorkspace = "通用工程"
    override val sessionsUnboundWorkspace = "未绑定工作区"
    override val sessionsUncategorizedWorkspace = "未归类工作区"

    // 3. 沉睡与损坏清理规则弹窗
    override val sessionsCleanupDialogTitle = "自定义筛选规则"
    override val sessionsCleanupDialogSubtitle = "按未活动天数、对话轮数或损坏状态，快速找出想清理的会话"
    override fun sessionsCleanupMatchedCount(count: Int, size: String) = "已找出 $count 个会话 ($size)"
    override fun sessionsCleanupNoRuleActive(total: Int) = "未开启任何规则（共 $total 个）"
    override val sessionsCleanupQuickPresets = "快捷预设："
    override val sessionsCleanupPreset30Days = "30天未打开"
    override val sessionsCleanupPresetLowInteraction = "几乎没聊过 (最多1步)"
    override val sessionsCleanupPresetCorruptedOnly = "仅损坏会话"
    override val sessionsCleanupInactiveTitle = "长时间未活动"
    override val sessionsCleanupInactiveSubtitle = "找出超过设定天数没有新对话的历史会话"
    override fun sessionsCleanupDays(days: Int) = "$days 天"
    override val sessionsCleanupLowInteractionTitle = "几乎没聊过"
    override val sessionsCleanupLowInteractionSubtitle = "不小心点开建了、或只说了两三句就没再用的会话"
    override val sessionsCleanupStepZero = "0 步 (空白)"
    override fun sessionsCleanupStepMax(count: Int) = "最多 $count 步"
    override val sessionsCleanupAbnormalTitle = "无法打开或损坏"
    override val sessionsCleanupAbnormalSubtitle = "历史记录丢失、数据库无法读取或文件损坏的会话"

    // 4. 会话主列表与筛选条
    override fun sessionsSortTooltip(sort: String) = "排序：$sort"
    override val sessionsFilterCleanupActiveTooltip = "已激活清理过滤规则，点击调整"
    override val sessionsFilterCleanupInactiveTooltip = "自定义沉睡与低互动清理筛选"
    override val sessionsViewGroupedTooltip = "当前按工程目录分组，点击切换平铺列表"
    override val sessionsViewFlatTooltip = "当前平铺展示，点击按工程目录分组"
    override val sessionsBatchModeExitTooltip = "退出批量选择模式"
    override val sessionsBatchModeEnterTooltip = "进入批量管理模式"
    override fun sessionsAutoRefreshActive(seconds: Int) = "自动刷新：每${seconds}秒（点击修改）"
    override val sessionsAutoRefreshInactive = "自动刷新：已关闭（点击设置）"
    override val sessionsDimensionSource = "来源"
    override val sessionsDimensionWorkspace = "工程"
    override fun sessionsMoreWorkspaces(count: Int) = "更多 ($count)"
    override val sessionsMore = "更多"
    override fun sessionsBatchMoveCount(count: Int) = "迁移 ($count)"
    override fun sessionsBatchDeleteCount(count: Int) = "删除 ($count)"
    override val sessionsSearchWorkspacePlaceholder = "搜索工程名称或路径..."
    override val sessionsViewAllSubtitle = "查看当前所有主会话"
    override val sessionsNoMatchingWorkspaces = "未找到匹配的工程"
    override fun sessionsGroupCount(count: Int) = "$count 个会话"

    // 5. 右键上下文菜单与卡片快捷操作
    override val sessionsCopySessionId = "复制会话 ID"
    override fun sessionsCopySessionIdTooltip(id: String, brainPath: String) = "复制会话 ID"
    override val sessionsCopySessionIdSuccess = "已复制会话 ID 与路径到剪贴板"
    override fun sessionsCopyWorkspacePathTooltip(path: String) = "工程绝对路径: $path\n点击复制路径"
    override fun sessionsUpdatedTime(time: String) = "更新于 $time"

    // 6. 执行时间线与主舞台
    override val sessionsLoadingDetail = "正在解析并加载会话轨迹明细..."
    override fun sessionsUserInstruction(step: Int) = "用户指令 #$step"
    override fun sessionsAgentResponse(step: Int) = "智能体响应 #$step"
    override fun sessionsToolExecution(step: Int) = "工具执行 #$step"
    override val sessionsCollapseLogs = "收起"
    override val sessionsExpandLogs = "展开日志"
    override val sessionsExecutionLogs = "执行输出日志"
    override val sessionsCopyLogs = "复制日志"
    override val sessionsCopyLogsTooltip = "复制执行日志"
    override val sessionsNoConsoleOutput = "（无控制台输出）"

    // 7. 指标看板
    override val sessionsDefaultOfficialModel = "官方默认模型"
    override val sessionsMetricDuration = "会话跨度"
    override val sessionsMetricInteractions = "步骤交互"
    override fun sessionsInteractionsDetail(userCount: Int, toolCount: Int) = "${userCount}问 · ${toolCount}工具"
    override val sessionsMetricTokens = "Token 消耗"
    override val sessionsTokensUncounted = "未计入"
    override val sessionsMetricSize = "物理体积"

    // 8. 空白态与快捷键指引
    override fun sessionsSearchNoResults(query: String) = "未找到与 \"$query\" 相关的会话"
    override val sessionsSearchNoResultsDesc = "请尝试更换关键词，或重置筛选条件重新检索"
    override val sessionsResetAllFilters = "重置所有筛选条件"
    override val sessionsShortcutTitle = "桌面原生快捷交互支持"
    override val sessionsShortcutSwitchFocus = "↑ / ↓ 切换焦点"
    override val sessionsShortcutContextMenu = "右键 唤起菜单"
    override val sessionsShortcutCopyId = "⌘C 复制 ID"

    // 9. 业务代理层提示通知
    override fun sessionsDeleteSuccess(count: Int) = "已成功删除 $count 个会话"
    override fun sessionsDeleteFailed(error: String) = "删除会话失败: $error"
    override fun sessionsRenameSuccess(title: String) = "会话标题已修改为：$title"
    override val sessionsRenameFailed = "修改标题失败"
    override fun sessionsMoveSuccess(folder: String) = "已成功迁移至工作区: $folder"
    override val sessionsMoveFailed = "迁移工作区失败"
    override fun sessionsBatchMoveSuccess(count: Int, folder: String) = "已成功将 $count 个会话迁移至工作区: $folder"
    override fun sessionsBatchMovePartial(success: Int, failed: Int) = "迁移完成: 成功 $success 个，失败 $failed 个"
    override fun sessionsAiTitleSuccess(title: String) = "已生成建议标题：$title"
    override fun sessionsAiTitleFailed(error: String) = "AI 生成标题失败: $error"
    override fun sessionsFixSuccess(count: Int) = "会话自愈修复完成，已更新 $count 个会话"
    override fun sessionsFixFailed(error: String) = "修复会话失败: $error"

    override val sessionsClear = "清空"
    override val sessionsUnknownError = "未知错误"
}

object SessionStringsEn : SessionStrings {
    override val sessionsTitle = "Session Management"
    override val sessionsSubtitle = "Browse, search, and audit AI agent session trajectories across IDE, Desktop App, and CLI"
    override val sessionsSearchPlaceholder = "Search by title, ID, or project..."
    override val sessionsTabIde = "Antigravity IDE"
    override val sessionsTabApp = "Antigravity App"
    override val sessionsTabCli = "Antigravity CLI"
    override val sessionsScopeCurrent = "Current Project"
    override val sessionsScopeAll = "All Conversations"
    override val sessionsGroupByPath = "Group by Path"
    override val sessionsSortRecent = "Recent"
    override val sessionsSortInteractions = "Most Interactions"
    override val sessionsSortTitle = "By Title"
    override val sessionsCustomFilter = "Custom Filter"
    override val sessionsCleanupInactive = "Inactive"
    override val sessionsCleanupLowInteraction = "Low Interactions"
    override val sessionsCleanupAbnormal = "Abnormal"
    override val sessionsApplyFilter = "Apply Filter"
    override val sessionsClearFilter = "Clear Filter"
    override val sessionsBatchManage = "Batch Manage"
    override fun sessionsBatchSelectedCount(count: Int) = "Selected $count items"
    override val sessionsBatchSelectAll = "Select All"
    override val sessionsBatchCancel = "Cancel"
    override val sessionsBatchDelete = "Batch Delete"
    override val sessionsFixConversations = "Fix Conversations"
    override val sessionsFixConversationsTooltip = "Scan and rebuild session indices, repair lost conversations"
    override val sessionsMoveWorkspace = "Move Workspace"
    override val sessionsMoveWorkspaceTitle = "Move Session to Another Workspace"
    override val sessionsAiTitle = "Generate Title with AI"
    override val sessionsFilterAllWorkspaces = "All Workspaces"
    override val sessionsFilterAllSources = "All Sources"
    override val sessionsSourceAll = "All"
    override val sessionsSourceIde = "IDE Plugin"
    override val sessionsSourceApp = "Standalone App"
    override val sessionsSourceCli = "CLI Terminal"
    override val sessionsEmptyTitle = "No Sessions Found"
    override val sessionsEmptyDesc = "No conversation records matched your filters. Try adjusting filter criteria or start a chat in IDE."
    override val sessionsNoDetailTitle = "No Session Selected"
    override val sessionsNoDetailDesc = "Select a session from the list on the left to inspect its detailed interaction steps, tool calls, and thinking traces."
    override fun sessionsStepsCount(count: Int) = "$count steps"
    override val sessionsLoadMore = "Load older steps"
    override val sessionsLoadingMore = "Loading older steps..."
    override val sessionsRefresh = "Refresh"
    override val sessionsPin = "Pin Session"
    override val sessionsUnpin = "Unpin Session"
    override val sessionsRename = "Rename Title"
    override val sessionsDelete = "Delete Session"
    override val sessionsDeleteConfirmTitle = "Delete Selected Session?"
    override val sessionsDeleteConfirmDesc = "This will permanently delete all session transcripts and local data. This action cannot be undone."
    override val sessionsRenameDialogTitle = "Rename Session Title"
    override val sessionsRenameDialogPlaceholder = "Enter new session title..."
    override val sessionsWorkspace = "Workspace"
    override val sessionsUpdated = "Last Active"
    override val sessionsTokens = "Total Tokens"
    override val sessionsAutoRefreshTooltip = "Set session auto-refresh interval"
    override val sessionsAutoRefreshOff = "Auto-refresh Off"
    override fun sessionsAutoRefreshSeconds(seconds: Int) = "${seconds}s"
    override val sessionsOpenWorkspace = "Open Project Directory"
    override val sessionsExpandAll = "Expand All"
    override val sessionsCollapseAll = "Collapse All"

    // 1. 重命名与 AI 智能提炼弹窗
    override val sessionsRenameDialogSubtitle = "Enter manually or let AI generate a title based on conversation context"
    override val sessionsRenameRestoreOriginal = "Restore Original"
    override val sessionsRenameConfirm = "Save"
    override fun sessionsRenameOriginalLabel(original: String) = "Original: $original"
    override val sessionsRenameInputLabel = "New Session Title"
    override val sessionsRenameInputPlaceholder = "Enter session title..."
    override val sessionsRenameNotLoggedIn = "Not signed in. AI title generation is unavailable."
    override val sessionsRenameGoToLogin = "Sign In"
    override val sessionsRenameAiGenerating = "AI is analyzing conversation and generating title..."
    override val sessionsRenameAiAutoFilled = "New title applied. Save or edit as needed."
    override fun sessionsRenameAiSuggested(title: String) = "AI Suggestion: $title"
    override val sessionsRenameAiAdopt = "(Click to adopt)"
    override val sessionsRenameAiHint = "Need ideas? Let AI name this session"
    override fun sessionsRenameModelTooltip(model: String) = "Distillation Model: $model (click to switch)"
    override val sessionsRenameAiButtonLoginRequired = "No signed-in account detected. Please sign in first."
    override val sessionsRenameAiButtonGenerating = "Generating..."
    override val sessionsRenameAiButtonGenerate = "✨ Let AI Generate Title"
    override val sessionsRenameAiButtonRegenerate = "Regenerate"
    override val sessionsRenameAiButtonAiGenerate = "✨ Generate with AI"

    // 2. 工作区迁移弹窗
    override val sessionsMoveWorkspaceBatchTitle = "Batch Move Workspace"
    override fun sessionsMoveWorkspaceBatchSubtitle(count: Int) = "Redirect $count selected sessions"
    override fun sessionsMoveWorkspaceSingleSubtitle(project: String) = "Current project: $project"
    override fun sessionsMoveWorkspaceBatchConfirm(count: Int) = "Move ($count)"
    override val sessionsMoveWorkspaceSearchPlaceholder = "Search project name or paste directory path..."
    override val sessionsMoveWorkspaceBrowseTooltip = "Browse local project directories..."
    override val sessionsMoveWorkspacePickerTitle = "Select Target Project Directory"
    override val sessionsMoveWorkspaceSelectPrompt = "Select target project:"
    override val sessionsMoveWorkspaceSelectedTargetPrompt = "Selected:"
    override fun sessionsMoveWorkspaceCandidateCount(count: Int) = "$count candidates"
    override val sessionsMoveWorkspaceCustomProject = "Custom Project"
    override val sessionsMoveWorkspaceNoMatches = "No matching projects found. Try entering an absolute path above."
    override val sessionsMoveWorkspaceCurrentBadge = "Current Project"
    override fun sessionsMoveWorkspaceCount(count: Int) = "$count sessions"
    override val sessionsGeneralWorkspace = "General Workspace"
    override val sessionsUnboundWorkspace = "Unbound Workspace"
    override val sessionsUncategorizedWorkspace = "Uncategorized Workspace"

    // 3. 沉睡与损坏清理规则弹窗
    override val sessionsCleanupDialogTitle = "Custom Filter Rules"
    override val sessionsCleanupDialogSubtitle = "Quickly find sessions to clean up by inactive days, steps, or corrupted state"
    override fun sessionsCleanupMatchedCount(count: Int, size: String) = "Matched $count sessions ($size)"
    override fun sessionsCleanupNoRuleActive(total: Int) = "No rules active ($total total)"
    override val sessionsCleanupQuickPresets = "Presets:"
    override val sessionsCleanupPreset30Days = "Inactive 30+ days"
    override val sessionsCleanupPresetLowInteraction = "Low interaction (≤ 1 step)"
    override val sessionsCleanupPresetCorruptedOnly = "Corrupted only"
    override val sessionsCleanupInactiveTitle = "Inactive for Long Period"
    override val sessionsCleanupInactiveSubtitle = "Find conversations with no new messages for specified days"
    override fun sessionsCleanupDays(days: Int) = "$days days"
    override val sessionsCleanupLowInteractionTitle = "Low Interactions"
    override val sessionsCleanupLowInteractionSubtitle = "Sessions created by accident or abandoned after a few messages"
    override val sessionsCleanupStepZero = "0 steps (empty)"
    override fun sessionsCleanupStepMax(count: Int) = "Up to $count steps"
    override val sessionsCleanupAbnormalTitle = "Unopenable or Corrupted"
    override val sessionsCleanupAbnormalSubtitle = "Lost transcripts, unreadable database, or corrupted files"

    // 4. 会话主列表与筛选条
    override fun sessionsSortTooltip(sort: String) = "Sort: $sort"
    override val sessionsFilterCleanupActiveTooltip = "Cleanup rule active. Click to adjust."
    override val sessionsFilterCleanupInactiveTooltip = "Custom inactive & low-interaction cleanup filter"
    override val sessionsViewGroupedTooltip = "Currently grouped by project. Click to switch to flat list."
    override val sessionsViewFlatTooltip = "Currently flat list. Click to group by project."
    override val sessionsBatchModeExitTooltip = "Exit batch selection mode"
    override val sessionsBatchModeEnterTooltip = "Enter batch management mode"
    override fun sessionsAutoRefreshActive(seconds: Int) = "Auto-refresh: every ${seconds}s (click to edit)"
    override val sessionsAutoRefreshInactive = "Auto-refresh: Off (click to set)"
    override val sessionsDimensionSource = "Source"
    override val sessionsDimensionWorkspace = "Project"
    override fun sessionsMoreWorkspaces(count: Int) = "More ($count)"
    override val sessionsMore = "More"
    override fun sessionsBatchMoveCount(count: Int) = "Move ($count)"
    override fun sessionsBatchDeleteCount(count: Int) = "Delete ($count)"
    override val sessionsSearchWorkspacePlaceholder = "Search project name or path..."
    override val sessionsViewAllSubtitle = "View all current main conversations"
    override val sessionsNoMatchingWorkspaces = "No matching projects found"
    override fun sessionsGroupCount(count: Int) = "$count sessions"

    // 5. 右键上下文菜单与卡片快捷操作
    override val sessionsCopySessionId = "Copy Session ID"
    override fun sessionsCopySessionIdTooltip(id: String, brainPath: String) = "Copy Session ID"
    override val sessionsCopySessionIdSuccess = "Session ID and path copied to clipboard"
    override fun sessionsCopyWorkspacePathTooltip(path: String) = "Project absolute path: $path\nClick to copy"
    override fun sessionsUpdatedTime(time: String) = "Updated $time"

    // 6. 执行时间线与主舞台
    override val sessionsLoadingDetail = "Parsing and loading session timeline..."
    override fun sessionsUserInstruction(step: Int) = "User Request #$step"
    override fun sessionsAgentResponse(step: Int) = "Agent Response #$step"
    override fun sessionsToolExecution(step: Int) = "Tool Execution #$step"
    override val sessionsCollapseLogs = "Collapse"
    override val sessionsExpandLogs = "Expand Logs"
    override val sessionsExecutionLogs = "Execution Output Logs"
    override val sessionsCopyLogs = "Copy Logs"
    override val sessionsCopyLogsTooltip = "Copy execution logs"
    override val sessionsNoConsoleOutput = "(No console output)"

    // 7. 指标看板
    override val sessionsDefaultOfficialModel = "Official Default Model"
    override val sessionsMetricDuration = "Session span"
    override val sessionsMetricInteractions = "Interactions"
    override fun sessionsInteractionsDetail(userCount: Int, toolCount: Int) = "${userCount} prompts · ${toolCount} tools"
    override val sessionsMetricTokens = "Tokens"
    override val sessionsTokensUncounted = "Uncounted"
    override val sessionsMetricSize = "Disk Size"

    // 8. 空白态与快捷键指引
    override fun sessionsSearchNoResults(query: String) = "No sessions found for \"$query\""
    override val sessionsSearchNoResultsDesc = "Try different keywords or reset filter criteria"
    override val sessionsResetAllFilters = "Reset all filters"
    override val sessionsShortcutTitle = "Desktop Keyboard Shortcuts"
    override val sessionsShortcutSwitchFocus = "↑ / ↓ Navigate"
    override val sessionsShortcutContextMenu = "Right Click Menu"
    override val sessionsShortcutCopyId = "⌘C Copy ID"

    // 9. 业务代理层提示通知
    override fun sessionsDeleteSuccess(count: Int) = "Successfully deleted $count sessions"
    override fun sessionsDeleteFailed(error: String) = "Failed to delete session: $error"
    override fun sessionsRenameSuccess(title: String) = "Session title updated to: $title"
    override val sessionsRenameFailed = "Failed to update session title"
    override fun sessionsMoveSuccess(folder: String) = "Successfully moved to workspace: $folder"
    override val sessionsMoveFailed = "Failed to move workspace"
    override fun sessionsBatchMoveSuccess(count: Int, folder: String) = "Successfully moved $count sessions to workspace: $folder"
    override fun sessionsBatchMovePartial(success: Int, failed: Int) = "Migration finished: $success succeeded, $failed failed"
    override fun sessionsAiTitleSuccess(title: String) = "Generated suggested title: $title"
    override fun sessionsAiTitleFailed(error: String) = "Failed to generate AI title: $error"
    override fun sessionsFixSuccess(count: Int) = "Session repair completed: updated $count sessions"
    override fun sessionsFixFailed(error: String) = "Failed to repair sessions: $error"

    override val sessionsClear = "Clear"
    override val sessionsUnknownError = "Unknown error"
}
