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
}
