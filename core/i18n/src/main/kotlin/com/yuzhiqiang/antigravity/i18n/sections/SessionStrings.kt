package com.yuzhiqiang.antigravity.i18n.sections

interface SessionStrings {
    val sessionsTitle: String
    val sessionsSubtitle: String
    val sessionsSearchPlaceholder: String
    val sessionsSortRecent: String
    val sessionsSortInteractions: String
    val sessionsSortTitle: String
    val sessionsCleanupAbnormal: String
    val sessionsApplyFilter: String
    val sessionsClearFilter: String
    val sessionsBatchMode: String
    val sessionsBatchModeExit: String
    fun sessionsBatchSelectedCount(count: Int): String
    val sessionsBatchSelectAll: String
    val sessionsBatchCancel: String
    val sessionsMoveWorkspace: String
    val sessionsMoveWorkspaceTitle: String
    val sessionsFilterAllWorkspaces: String
    val sessionsSourceAll: String
    val sessionsEmptyTitle: String
    val sessionsEmptyDesc: String
    val sessionsScanFailedTitle: String
    val sessionsScanFailedDesc: String
    val sessionsScanRetry: String
    val sessionsSyncFailedBanner: String
    val sessionsDismiss: String
    fun sessionsStepsCount(count: Int): String
    val sessionsRefresh: String
    val sessionsRename: String
    val sessionsDelete: String
    val sessionsDeleteConfirmTitle: String
    val sessionsDeleteConfirmDesc: String
    val sessionsRenameDialogTitle: String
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
    fun sessionsRenameAiCandidateCount(count: Int): String
    val sessionsRenameAiSelected: String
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
    val sessionsUncategorizedWorkspace: String

    // 3. 沉睡与损坏清理规则弹窗
    val sessionsCleanupDialogTitle: String
    val sessionsCleanupDialogSubtitle: String
    fun sessionsCleanupMatchedCount(count: Int, size: String): String
    fun sessionsCleanupNoRuleActive(total: Int): String
    val sessionsCleanupQuickPresets: String
    val sessionsCleanupPresetRecommended: String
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
    val sessionsQuickFilter: String
    val sessionsQuickFilterActiveBadge: String

    // 4. 会话主列表与筛选条
    fun sessionsSortTooltip(sort: String): String
    val sessionsViewGroupedTooltip: String
    val sessionsViewFlatTooltip: String
    val sessionsViewGrouped: String
    val sessionsViewFlat: String
    val sessionsCleanupActiveBanner: String
    val sessionsCleanupSelectAllPrompt: String
    fun sessionsAutoRefreshActive(seconds: Int): String
    val sessionsAutoRefreshInactive: String
    val sessionsDimensionSource: String
    val sessionsDimensionWorkspace: String
    fun sessionsBatchMoveCount(count: Int): String
    fun sessionsBatchDeleteCount(count: Int): String
    val sessionsSearchWorkspacePlaceholder: String
    val sessionsViewAllSubtitle: String
    val sessionsNoMatchingWorkspaces: String
    fun sessionsGroupCount(count: Int): String

    // 5. 右键上下文菜单与卡片快捷操作
    val sessionsCopySessionId: String
    val sessionsCopySessionIdSuccess: String


    // 7. 指标看板

    // 8. 空白态与快捷键指引
    fun sessionsSearchNoResults(query: String): String
    val sessionsSearchNoResultsDesc: String
    val sessionsResetAllFilters: String

    // 9. 业务代理层提示通知
    fun sessionsDeleteSuccess(count: Int): String
    fun sessionsDeleteFailed(error: String): String
    fun sessionsRenameSuccess(title: String): String
    val sessionsRenameFailed: String
    fun sessionsMoveWorkspaceSuccess(folder: String): String
    val sessionsMoveWorkspaceFailed: String
    fun sessionsBatchMoveSuccess(count: Int, folder: String): String
    fun sessionsBatchMovePartial(success: Int, failed: Int): String
    fun sessionsAiTitleSuccess(title: String): String
    fun sessionsAiTitleFailed(error: String): String
    fun sessionsFixSuccess(count: Int): String
    fun sessionsFixFailed(error: String): String

    val sessionsClear: String
    val sessionsUnknownError: String
}

object SessionStringsZh : SessionStrings {
    override val sessionsTitle = "会话管理"
    override val sessionsSubtitle = "跨端浏览、检索与审计 IDE、独立 App 与 CLI 的智能体会话与交互轨迹"
    override val sessionsSearchPlaceholder = "搜索标题、ID 或项目..."
    override val sessionsSortRecent = "最近更新"
    override val sessionsSortInteractions = "交互最多"
    override val sessionsSortTitle = "按标题"
    override val sessionsCleanupAbnormal = "损坏会话"
    override val sessionsApplyFilter = "筛选"
    override val sessionsClearFilter = "清除筛选"
    override val sessionsBatchMode = "批量管理"
    override val sessionsBatchModeExit = "退出批量"
    override fun sessionsBatchSelectedCount(count: Int) = "已选择 $count 项"
    override val sessionsBatchSelectAll = "全选当前结果"
    override val sessionsBatchCancel = "取消"
    override val sessionsMoveWorkspace = "迁移工作区"
    override val sessionsMoveWorkspaceTitle = "迁移会话至新工作区"
    override val sessionsFilterAllWorkspaces = "所有工作区"
    override val sessionsSourceAll = "全部"
    override val sessionsEmptyTitle = "未发现匹配会话"
    override val sessionsEmptyDesc = "没有找到符合筛选条件的会话记录，可在上方调整过滤条件或在 IDE 中开启新对话"
    override val sessionsScanFailedTitle = "会话扫描失败"
    override val sessionsScanFailedDesc = "读取宿主会话记录时发生异常，请检查本地宿主会话路径或稍后重试"
    override val sessionsScanRetry = "重新扫描"
    override val sessionsSyncFailedBanner = "会话同步失败：未能获取最新会话更新"
    override val sessionsDismiss = "关闭"
    override fun sessionsStepsCount(count: Int) = "$count 步"
    override val sessionsRefresh = "刷新会话"
    override val sessionsRename = "重命名标题"
    override val sessionsDelete = "删除会话"
    override val sessionsDeleteConfirmTitle = "确认删除所选会话？"
    override val sessionsDeleteConfirmDesc = "删除后将移除该会话的所有历史转录与本地数据，此操作不可撤销。"
    override val sessionsRenameDialogTitle = "修改会话标题"
    override val sessionsAutoRefreshOff = "关闭自动刷新"
    override fun sessionsAutoRefreshSeconds(seconds: Int) = "${seconds}秒"
    override val sessionsOpenWorkspace = "打开所属项目目录"
    override val sessionsExpandAll = "全部展开"
    override val sessionsCollapseAll = "全部折叠"

    // 1. 重命名与 AI 智能提炼弹窗
    override val sessionsRenameDialogSubtitle = "支持手动输入，也可让 AI 根据对话内容提炼"
    override val sessionsRenameRestoreOriginal = "恢复原标题"
    override val sessionsRenameConfirm = "确认修改"
    override fun sessionsRenameOriginalLabel(original: String) = "原标题: $original"
    override val sessionsRenameInputLabel = "会话标题"
    override val sessionsRenameInputPlaceholder = "输入会话标题..."
    override val sessionsRenameNotLoggedIn = "未登录账号，暂无法使用 AI 提炼标题"
    override val sessionsRenameGoToLogin = "去登录"
    override val sessionsRenameAiGenerating = "正在分析会话内容，提炼标题中..."
    override fun sessionsRenameAiCandidateCount(count: Int) = if (count < 4) "已生成 $count 个标题（未满 4 个），不满意可换一批" else "已生成 $count 个标题，点击即可填入"
    override val sessionsRenameAiSelected = "已选择"
    override val sessionsRenameAiAutoFilled = "已自动填入新标题，可直接保存或修改"
    override fun sessionsRenameAiSuggested(title: String) = "AI 建议: $title"
    override val sessionsRenameAiAdopt = "(点击采纳)"
    override val sessionsRenameAiHint = "让 AI 提炼 4 个候选标题，点击即可填入微调"
    override fun sessionsRenameModelTooltip(model: String) = "提炼模型: $model（点击切换）"
    override val sessionsRenameAiButtonLoginRequired = "未登录账号，请先登录"
    override val sessionsRenameAiButtonGenerating = "提炼中..."
    override val sessionsRenameAiButtonGenerate = "让 AI 提炼"
    override val sessionsRenameAiButtonRegenerate = "换一批"
    override val sessionsRenameAiButtonAiGenerate = "AI 提炼"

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
    override val sessionsUncategorizedWorkspace = "未归类工作区"

    // 3. 沉睡与损坏清理规则弹窗
    override val sessionsCleanupDialogTitle = "自定义筛选规则"
    override val sessionsCleanupDialogSubtitle = "按未活动天数、对话轮数或损坏状态，快速找出想清理的会话"
    override fun sessionsCleanupMatchedCount(count: Int, size: String) = "已找出 $count 个会话 ($size)"
    override fun sessionsCleanupNoRuleActive(total: Int) = "未开启任何规则（共 $total 个）"
    override val sessionsCleanupQuickPresets = "快捷预设："
    override val sessionsCleanupPresetRecommended = "✦ 推荐快速清理"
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
    override val sessionsQuickFilter = "快速筛选"
    override val sessionsQuickFilterActiveBadge = "已启用快速筛选"

    // 4. 会话主列表与筛选条
    override fun sessionsSortTooltip(sort: String) = "排序：$sort"
    override val sessionsViewGroupedTooltip = "当前按工程目录分组，点击切换平铺列表"
    override val sessionsViewFlatTooltip = "当前平铺展示，点击按工程目录分组"
    override val sessionsViewGrouped = "目录分组"
    override val sessionsViewFlat = "平铺列表"
    override val sessionsCleanupActiveBanner = "已筛选出符合清理条件的会话"
    override val sessionsCleanupSelectAllPrompt = "一键全选并批量清理"
    override fun sessionsAutoRefreshActive(seconds: Int) = "自动刷新：每${seconds}秒（点击修改）"
    override val sessionsAutoRefreshInactive = "自动刷新：已关闭（点击设置）"
    override val sessionsDimensionSource = "来源"
    override val sessionsDimensionWorkspace = "工程"
    override fun sessionsBatchMoveCount(count: Int) = "迁移 ($count)"
    override fun sessionsBatchDeleteCount(count: Int) = "删除 ($count)"
    override val sessionsSearchWorkspacePlaceholder = "搜索工程名称或路径..."
    override val sessionsViewAllSubtitle = "查看当前所有主会话"
    override val sessionsNoMatchingWorkspaces = "未找到匹配的工程"
    override fun sessionsGroupCount(count: Int) = "$count 个会话"

    // 5. 右键上下文菜单与卡片快捷操作
    override val sessionsCopySessionId = "复制会话 ID"
    override val sessionsCopySessionIdSuccess = "已复制会话 ID 与路径到剪贴板"


    // 7. 指标看板

    // 8. 空白态与快捷键指引
    override fun sessionsSearchNoResults(query: String) = "未找到与 \"$query\" 相关的会话"
    override val sessionsSearchNoResultsDesc = "请尝试更换关键词，或重置筛选条件重新检索"
    override val sessionsResetAllFilters = "重置所有筛选条件"

    // 9. 业务代理层提示通知
    override fun sessionsDeleteSuccess(count: Int) = "已成功删除 $count 个会话"
    override fun sessionsDeleteFailed(error: String) = "删除会话失败: $error"
    override fun sessionsRenameSuccess(title: String) = "会话标题已修改为：$title"
    override val sessionsRenameFailed = "修改标题失败"
    override fun sessionsMoveWorkspaceSuccess(folder: String) = "已成功迁移至工作区目录：$folder"
    override val sessionsMoveWorkspaceFailed = "迁移工作区失败"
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
    override val sessionsSortRecent = "Recent"
    override val sessionsSortInteractions = "Most Interactions"
    override val sessionsSortTitle = "By Title"
    override val sessionsCleanupAbnormal = "Abnormal"
    override val sessionsApplyFilter = "Filter"
    override val sessionsClearFilter = "Clear Filter"
    override val sessionsBatchMode = "Batch"
    override val sessionsBatchModeExit = "Exit Batch"
    override fun sessionsBatchSelectedCount(count: Int) = "Selected $count items"
    override val sessionsBatchSelectAll = "Select All"
    override val sessionsBatchCancel = "Cancel"
    override val sessionsMoveWorkspace = "Move Workspace"
    override val sessionsMoveWorkspaceTitle = "Move Session to Another Workspace"
    override val sessionsFilterAllWorkspaces = "All Workspaces"
    override val sessionsSourceAll = "All"
    override val sessionsEmptyTitle = "No Sessions Found"
    override val sessionsEmptyDesc = "No conversation records matched your filters. Try adjusting filter criteria or start a chat in IDE."
    override val sessionsScanFailedTitle = "Session Scan Failed"
    override val sessionsScanFailedDesc = "An error occurred while scanning host sessions. Please check the session path or try again."
    override val sessionsScanRetry = "Retry Scan"
    override val sessionsSyncFailedBanner = "Session sync failed: unable to fetch recent updates"
    override val sessionsDismiss = "Dismiss"
    override fun sessionsStepsCount(count: Int) = "$count steps"
    override val sessionsRefresh = "Refresh"
    override val sessionsRename = "Rename Title"
    override val sessionsDelete = "Delete Session"
    override val sessionsDeleteConfirmTitle = "Delete Selected Session?"
    override val sessionsDeleteConfirmDesc = "This will permanently delete all session transcripts and local data. This action cannot be undone."
    override val sessionsRenameDialogTitle = "Rename Session Title"
    override val sessionsAutoRefreshOff = "Auto-refresh Off"
    override fun sessionsAutoRefreshSeconds(seconds: Int) = "${seconds}s"
    override val sessionsOpenWorkspace = "Open Project Directory"
    override val sessionsExpandAll = "Expand All"
    override val sessionsCollapseAll = "Collapse All"

    // 1. 重命名与 AI 智能提炼弹窗
    override val sessionsRenameDialogSubtitle = "Type a title manually or let AI draft one from the chat"
    override val sessionsRenameRestoreOriginal = "Restore Original"
    override val sessionsRenameConfirm = "Save"
    override fun sessionsRenameOriginalLabel(original: String) = "Original: $original"
    override val sessionsRenameInputLabel = "Session Title"
    override val sessionsRenameInputPlaceholder = "Enter session title..."
    override val sessionsRenameNotLoggedIn = "Not signed in. AI title generation is unavailable."
    override val sessionsRenameGoToLogin = "Sign In"
    override val sessionsRenameAiGenerating = "Analyzing conversation and drafting titles..."
    override fun sessionsRenameAiCandidateCount(count: Int) = if (count < 4) "Generated $count ideas (fewer than 4). Click \"More ideas\" to retry." else "Generated $count ideas — click any title to apply"
    override val sessionsRenameAiSelected = "Selected"
    override val sessionsRenameAiAutoFilled = "New title applied. Save or edit as needed."
    override fun sessionsRenameAiSuggested(title: String) = "AI Suggestion: $title"
    override val sessionsRenameAiAdopt = "(Click to adopt)"
    override val sessionsRenameAiHint = "Generate 4 title ideas to pick and refine"
    override fun sessionsRenameModelTooltip(model: String) = "Model: $model (click to switch)"
    override val sessionsRenameAiButtonLoginRequired = "Not signed in. Please sign in first."
    override val sessionsRenameAiButtonGenerating = "Drafting..."
    override val sessionsRenameAiButtonGenerate = "Generate with AI"
    override val sessionsRenameAiButtonRegenerate = "More ideas"
    override val sessionsRenameAiButtonAiGenerate = "AI Draft"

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
    override val sessionsUncategorizedWorkspace = "Uncategorized Workspace"

    // 3. 沉睡与损坏清理规则弹窗
    override val sessionsCleanupDialogTitle = "Custom Filter Rules"
    override val sessionsCleanupDialogSubtitle = "Quickly find sessions to clean up by inactive days, steps, or corrupted state"
    override fun sessionsCleanupMatchedCount(count: Int, size: String) = "Matched $count sessions ($size)"
    override fun sessionsCleanupNoRuleActive(total: Int) = "No rules active ($total total)"
    override val sessionsCleanupQuickPresets = "Presets:"
    override val sessionsCleanupPresetRecommended = "✦ Recommended Quick Cleanup"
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
    override val sessionsQuickFilter = "Quick Filter"
    override val sessionsQuickFilterActiveBadge = "Quick Filter Active"

    // 4. 会话主列表与筛选条
    override fun sessionsSortTooltip(sort: String) = "Sort: $sort"
    override val sessionsViewGroupedTooltip = "Currently grouped by project. Click to switch to flat list."
    override val sessionsViewFlatTooltip = "Currently flat list. Click to group by project."
    override val sessionsViewGrouped = "Grouped"
    override val sessionsViewFlat = "Flat List"
    override val sessionsCleanupActiveBanner = "Filtered sessions matching cleanup rules"
    override val sessionsCleanupSelectAllPrompt = "Select All & Batch Clean"
    override fun sessionsAutoRefreshActive(seconds: Int) = "Auto-refresh: every ${seconds}s (click to edit)"
    override val sessionsAutoRefreshInactive = "Auto-refresh: Off (click to set)"
    override val sessionsDimensionSource = "Source"
    override val sessionsDimensionWorkspace = "Project"
    override fun sessionsBatchMoveCount(count: Int) = "Move ($count)"
    override fun sessionsBatchDeleteCount(count: Int) = "Delete ($count)"
    override val sessionsSearchWorkspacePlaceholder = "Search project name or path..."
    override val sessionsViewAllSubtitle = "View all current main conversations"
    override val sessionsNoMatchingWorkspaces = "No matching projects found"
    override fun sessionsGroupCount(count: Int) = "$count sessions"

    // 5. 右键上下文菜单与卡片快捷操作
    override val sessionsCopySessionId = "Copy Session ID"
    override val sessionsCopySessionIdSuccess = "Session ID and path copied to clipboard"


    // 7. 指标看板

    // 8. 空白态与快捷键指引
    override fun sessionsSearchNoResults(query: String) = "No sessions found for \"$query\""
    override val sessionsSearchNoResultsDesc = "Try different keywords or reset filter criteria"
    override val sessionsResetAllFilters = "Reset all filters"

    // 9. 业务代理层提示通知
    override fun sessionsDeleteSuccess(count: Int) = "Successfully deleted $count sessions"
    override fun sessionsDeleteFailed(error: String) = "Failed to delete session: $error"
    override fun sessionsRenameSuccess(title: String) = "Session title updated to: $title"
    override val sessionsRenameFailed = "Failed to update session title"
    override fun sessionsMoveWorkspaceSuccess(folder: String) = "Successfully moved to workspace: $folder"
    override val sessionsMoveWorkspaceFailed = "Failed to move workspace"
    override fun sessionsBatchMoveSuccess(count: Int, folder: String) = "Successfully moved $count sessions to workspace: $folder"
    override fun sessionsBatchMovePartial(success: Int, failed: Int) = "Migration finished: $success succeeded, $failed failed"
    override fun sessionsAiTitleSuccess(title: String) = "Generated suggested title: $title"
    override fun sessionsAiTitleFailed(error: String) = "Failed to generate AI title: $error"
    override fun sessionsFixSuccess(count: Int) = "Session repair completed: updated $count sessions"
    override fun sessionsFixFailed(error: String) = "Failed to repair sessions: $error"

    override val sessionsClear = "Clear"
    override val sessionsUnknownError = "Unknown error"
}
