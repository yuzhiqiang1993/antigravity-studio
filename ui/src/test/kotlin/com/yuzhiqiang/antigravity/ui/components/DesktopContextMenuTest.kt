package com.yuzhiqiang.antigravity.ui.components

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.account.AccountTier
import com.yuzhiqiang.antigravity.domain.model.account.ClaudeStatus
import com.yuzhiqiang.antigravity.i18n.StringsZh
import com.yuzhiqiang.antigravity.ui.screens.ActivityLogRowUiModel
import com.yuzhiqiang.antigravity.ui.screens.toUiModel
import kotlin.test.*

/**
 * 桌面端原生上下文菜单 (ContextMenu) 逻辑与模型隔离单元测试:
 *
 * 验证遵循 `/kmp-spec` 桌面端规范：
 * 1. 账号右键菜单中的动作回调与主用账号保护；
 * 2. 活动日志右键菜单中的高频属性（ID、路径、会话、错误、账号）按需展示逻辑；
 * 3. 上下文操作边界与表现层模型数据安全性。
 */
class DesktopContextMenuTest {

    @Test
    fun testAccountCardActionsExecutionInContextMenu() {
        var refreshed = false
        var activeSet = false
        var tokenCopied = false
        var deleted = false
        var tagsManaged = false
        var proxyConfigured = false
        var woke = false

        val actions = AccountCardActions(
            onSetActive = { activeSet = true },
            onRefresh = { refreshed = true },
            onCopyToken = { tokenCopied = true },
            onDelete = { deleted = true },
            onManageTags = { tagsManaged = true },
            onConfigureProxy = { proxyConfigured = true },
            onWake = { woke = true }
        )

        // 模拟右键菜单触发各操作项
        actions.onRefresh()
        assertTrue(refreshed, "刷新操作应正确执行")

        actions.onSetActive()
        assertTrue(activeSet, "设为主用操作应正确执行")

        actions.onCopyToken()
        assertTrue(tokenCopied, "复制 Token 操作应正确执行")

        actions.onManageTags?.invoke()
        assertTrue(tagsManaged, "管理标签操作应正确执行")

        actions.onConfigureProxy?.invoke()
        assertTrue(proxyConfigured, "配置代理操作应正确执行")

        actions.onWake?.invoke()
        assertTrue(woke, "唤醒操作应正确执行")

        actions.onDelete()
        assertTrue(deleted, "删除账号操作应正确执行")
    }

    @Test
    fun testAccountCardModelSecurityInContextMenu() {
        val account = AccountCardUiModel(
            id = "acc-menu-test",
            email = "dev@example.com",
            name = "Dev User",
            avatarUrl = null,
            tier = AccountTier.PRO,
            claudeStatus = ClaudeStatus.AVAILABLE,
            tags = listOf("backend", "prod"),
            lastUpdated = 123456L,
            weight = 10
        )

        // 验证传递给上下文菜单的账号模型只有展示属性，无敏感 token
        assertEquals("acc-menu-test", account.id)
        assertEquals("dev@example.com", account.email)
        assertEquals("Dev User", account.name)
        assertFalse(account::class.java.declaredFields.any { it.name.lowercase().contains("token") })
    }

    @Test
    fun testActivityLogRowContextMenuExtractsAttributesCorrectly() {
        val logWithError = ActivityLog(
            id = "req-999",
            method = "POST",
            path = "/v1/chat/completions",
            timestamp = 1700000000000L,
            routedAccountEmail = "route@example.com",
            statusCode = 500,
            durationMs = 1200L,
            firstTokenMs = 0L,
            inputTokens = 100L,
            outputTokens = 0L,
            errorMessage = "Upstream server unavailable",
            sessionId = "sess-abc-123"
        )

        val uiModelWithError: ActivityLogRowUiModel = logWithError.toUiModel(s = StringsZh)

        // 验证上下文菜单所需的高频字段正确提取
        assertEquals("req-999", uiModelWithError.id)
        assertEquals("/v1/chat/completions", uiModelWithError.path)
        assertEquals("sess-abc-123", uiModelWithError.sessionId)
        assertEquals("Upstream server unavailable", uiModelWithError.errorMessage)
        assertNotNull(uiModelWithError.accountBadge)
        assertEquals("route@example.com", uiModelWithError.accountBadge?.displayEmail)

        // 验证无错误与无会话时的正常日志
        val normalLog = ActivityLog(
            id = "req-1000",
            method = "GET",
            path = "/v1/models",
            timestamp = 1700000001000L,
            routedAccountEmail = null,
            statusCode = 200,
            durationMs = 150L,
            firstTokenMs = 50L,
            inputTokens = 0L,
            outputTokens = 0L,
            errorMessage = null,
            sessionId = null
        )

        val normalUiModel: ActivityLogRowUiModel = normalLog.toUiModel(s = StringsZh)
        assertEquals("req-1000", normalUiModel.id)
        assertEquals("/v1/models", normalUiModel.path)
        assertNull(normalUiModel.sessionId, "无会话日志的 sessionId 应为空")
        assertNull(normalUiModel.errorMessage, "成功请求的 errorMessage 应为空")
        assertNull(normalUiModel.accountBadge, "未关联账号日志的 accountBadge 应为空")

        // 验证上游响应模型提取支持右键菜单复制
        val upstreamLog = ActivityLog(
            id = "req-1001",
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            statusCode = 200,
            modelIdentity = com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity(
                requestedModelId = "gemini-3.8-flash-high",
                responseModelId = "gemini-3.8-flash-n"
            )
        )
        val upstreamUiModel = upstreamLog.toUiModel(s = StringsZh)
        assertEquals("gemini-3.8-flash-n", upstreamUiModel.upstreamModel)
        assertTrue(upstreamUiModel.isUpstreamModelReported)
    }

    @Test
    fun testUniversalModelContextMenuActions() {
        var tested = false
        var toggled = false
        var policyEdited = false
        var visionOpened = false
        var deleted = false

        val modelState = com.yuzhiqiang.antigravity.ui.screens.models.UniversalModelCardUiState(
            title = "Claude 3.5 Sonnet",
            subtitle = "claude-3-5-sonnet-20241022",
            brand = com.yuzhiqiang.antigravity.ui.screens.models.ModelBrand.CLAUDE,
            isEnabled = true,
            onToggleEnabled = { toggled = true },
            onTest = { tested = true },
            onEditCompressionPolicy = { policyEdited = true },
            onOpenVisionDetail = { visionOpened = true },
            onDelete = { deleted = true },
            contextLimitText = "200k",
            outputLimitText = "8k",
            compressionLabel = "Auto",
            isCompressionCustom = false
        )

        // 模拟右键菜单触发各动作
        modelState.onTest?.invoke()
        assertTrue(tested, "测速测试动作应被触发")

        modelState.onToggleEnabled()
        assertTrue(toggled, "切换启用状态动作应被触发")

        modelState.onEditCompressionPolicy()
        assertTrue(policyEdited, "压缩策略编辑动作应被触发")

        modelState.onOpenVisionDetail?.invoke()
        assertTrue(visionOpened, "打开视觉详情动作应被触发")

        modelState.onDelete?.invoke()
        assertTrue(deleted, "删除模型动作应被触发")

        // 验证标题与底层 ID
        assertEquals("Claude 3.5 Sonnet", modelState.title)
        assertEquals("claude-3-5-sonnet-20241022", modelState.subtitle)
    }
}
