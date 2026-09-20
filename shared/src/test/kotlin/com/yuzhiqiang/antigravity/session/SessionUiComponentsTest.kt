package com.yuzhiqiang.antigravity.session

import com.yuzhiqiang.antigravity.session.domain.model.*
import com.yuzhiqiang.antigravity.session.ui.components.cleanDisplayTitle
import com.yuzhiqiang.antigravity.session.ui.components.formatBytes
import com.yuzhiqiang.antigravity.session.ui.components.formatDisplayPath
import com.yuzhiqiang.antigravity.session.ui.components.formatDuration
import kotlin.test.*

class SessionUiComponentsTest {

    @Test
    fun testFormatBytes() {
        assertEquals("0 B", formatBytes(0L))
        assertEquals("0 B", formatBytes(-5L))
        assertEquals("512 B", formatBytes(512L))
        assertEquals("1.0 KB", formatBytes(1024L))
        assertEquals("1.5 KB", formatBytes(1536L))
        assertEquals("1.0 MB", formatBytes(1024L * 1024L))
        assertEquals("2.5 GB", formatBytes((2.5 * 1024 * 1024 * 1024).toLong()))
    }

    @Test
    fun testCleanDisplayTitle() {
        val rawXml = "<USER_REQUEST>修复登录态并发问题</USER_REQUEST>"
        val cleaned = cleanDisplayTitle(rawXml, "7f3b8901-abcd")
        assertTrue(cleaned.contains("修复登录态并发问题"))
        assertFalse(cleaned.contains("<USER_REQUEST>"))

        val rawSlash = "/boost 优化网络连接重试机制"
        val cleanedSlash = cleanDisplayTitle(rawSlash, "7f3b8901-abcd")
        assertEquals("优化网络连接重试机制", cleanedSlash)

        val empty = cleanDisplayTitle("", "7f3b8901-abcd")
        assertEquals("研发任务 7f3b8901", empty)
    }

    @Test
    fun testFormatDisplayPath() {
        val userHome = System.getProperty("user.home") ?: ""
        if (userHome.isNotBlank()) {
            val fullPath = "$userHome/workspace/project-a"
            assertEquals("~/workspace/project-a", formatDisplayPath(fullPath))
            assertEquals("~/workspace/project-a", formatDisplayPath("file://$fullPath"))
        }
        assertEquals("/var/log/app", formatDisplayPath("/var/log/app"))
    }

    @Test
    fun testFormatDuration() {
        assertEquals("< 1m", formatDuration(0L))
        assertEquals("< 1m", formatDuration(-100L))
        assertEquals("45s", formatDuration(45_000L))
        assertEquals("12m", formatDuration(12 * 60_000L))
        assertEquals("2h 15m", formatDuration((2 * 3600 + 15 * 60) * 1000L))
        assertEquals("3d 4h", formatDuration((3 * 86400 + 4 * 3600) * 1000L))
    }

    @Test
    fun testVisibleSessionsNavigationLogic() {
        val s1 = SessionSummary("id-1", "Task 1", SessionSourceType.IDE, "/ws/a", "a", 5, 100L, 2000L, 1000L)
        val s2 = SessionSummary("id-2", "Task 2", SessionSourceType.IDE, "/ws/a", "a", 3, 50L, 3000L, 1000L)
        val s3 = SessionSummary("id-3", "Task 3", SessionSourceType.IDE, "/ws/b", "b", 8, 200L, 4000L, 1000L)

        val flatList = listOf(s1, s2, s3)

        // 模拟按向下键从无选中 -> 首项
        var currentActiveId: String? = null
        var currentIndex = flatList.indexOfFirst { it.id == currentActiveId }
        var nextIndex = if (currentIndex == -1) 0 else (currentIndex + 1).coerceAtMost(flatList.lastIndex)
        assertEquals(0, nextIndex)
        assertEquals("id-1", flatList[nextIndex].id)

        // 模拟从首项按向下键 -> 第2项
        currentActiveId = "id-1"
        currentIndex = flatList.indexOfFirst { it.id == currentActiveId }
        nextIndex = (currentIndex + 1).coerceAtMost(flatList.lastIndex)
        assertEquals(1, nextIndex)
        assertEquals("id-2", flatList[nextIndex].id)

        // 模拟从最后一项按向下键 -> 停留在末尾
        currentActiveId = "id-3"
        currentIndex = flatList.indexOfFirst { it.id == currentActiveId }
        nextIndex = (currentIndex + 1).coerceAtMost(flatList.lastIndex)
        assertEquals(2, nextIndex)
        assertEquals("id-3", flatList[nextIndex].id)

        // 模拟从首项按向上键 -> 停留在首项
        currentActiveId = "id-1"
        currentIndex = flatList.indexOfFirst { it.id == currentActiveId }
        val prevIndex = (currentIndex - 1).coerceAtLeast(0)
        assertEquals(0, prevIndex)
        assertEquals("id-1", flatList[prevIndex].id)
    }

    @Test
    fun testVisibleSessionsWithCollapsedGroups() {
        val s1 = SessionSummary("id-1", "Task 1", SessionSourceType.IDE, "/ws/a", "a", 5, 100L, 2000L, 1000L)
        val s2 = SessionSummary("id-2", "Task 2", SessionSourceType.IDE, "/ws/a", "a", 3, 50L, 3000L, 1000L)
        val s3 = SessionSummary("id-3", "Task 3", SessionSourceType.IDE, "/ws/b", "b", 8, 200L, 4000L, 1000L)

        val groupA = SessionGroup("group_a", "repo-a", "/ws/a", listOf(s1, s2), 1000L, isExpanded = true)
        val groupB = SessionGroup("group_b", "repo-b", "/ws/b", listOf(s3), 500L, isExpanded = false) // 折叠

        val groups = listOf(groupA, groupB)

        // 计算屏幕可见会话 (排除折叠组)
        val visibleSessions = groups.filter { it.isExpanded }.flatMap { it.items }
        assertEquals(2, visibleSessions.size)
        assertEquals(listOf("id-1", "id-2"), visibleSessions.map { it.id })
    }

    @Test
    fun testStepDistributionCountsFromDetail() {
        val summary = SessionSummary("id-1", "Task 1", SessionSourceType.IDE, "/ws/a", "a", 4, 100L, 2000L, 1000L)
        val messages = listOf(
            SessionMessage("m1", 1, StepType.USER_INPUT, MessageRole.USER, "Input", "Hello"),
            SessionMessage("m2", 2, StepType.PLANNER_RESPONSE, MessageRole.ASSISTANT, "Response", "Hi", modelName = "claude-3-5-sonnet", outputTokens = 120L),
            SessionMessage("m3", 3, StepType.VIEW_FILE, MessageRole.TOOL_EXECUTION, "view_file", "path: a.txt"),
            SessionMessage("m4", 4, StepType.PLANNER_RESPONSE, MessageRole.ASSISTANT, "Response", "Done", modelName = "claude-3-5-sonnet", outputTokens = 80L)
        )
        val detail = SessionDetail(summary, messages)

        val userCount = detail.messages.count { it.role == MessageRole.USER }
        val assistantCount = detail.messages.count { it.role == MessageRole.ASSISTANT }
        val toolCount = detail.messages.count { it.role == MessageRole.TOOL_EXECUTION }
        val totalTokens = detail.messages.sumOf { it.inputTokens + it.outputTokens }
        val primaryModel = detail.messages.firstOrNull { it.role == MessageRole.ASSISTANT && !it.modelName.isNullOrBlank() }?.modelName

        assertEquals(1, userCount)
        assertEquals(2, assistantCount)
        assertEquals(1, toolCount)
        assertEquals(200L, totalTokens)
        assertEquals("claude-3-5-sonnet", primaryModel)
    }

    @Test
    fun testBuildConversationCopyText() {
        // 1. 携带脑图绝对物理路径
        val textWithPath = buildConversationCopyText(
            id = "561330f4-37d8-42ef-84d7-bb32af3d236a",
            brainPath = "/Users/test/.gemini/antigravity-ide/brain/561330f4-37d8-42ef-84d7-bb32af3d236a"
        )
        assertEquals(
            "561330f4-37d8-42ef-84d7-bb32af3d236a (路径: /Users/test/.gemini/antigravity-ide/brain/561330f4-37d8-42ef-84d7-bb32af3d236a)",
            textWithPath
        )

        // 2. 脑图路径为空或空白时，仅复制纯会话 ID
        assertEquals("conv-123", buildConversationCopyText("conv-123", null))
        assertEquals("conv-123", buildConversationCopyText("conv-123", ""))
        assertEquals("conv-123", buildConversationCopyText("conv-123", "   "))
    }

    @Test
    fun testSessionSummaryCopyText() {
        val summaryWithPath = SessionSummary(
            id = "sess-001",
            title = "重构任务",
            sourceType = SessionSourceType.IDE,
            workspacePath = "/repo/app",
            workspaceName = "app",
            stepCount = 10,
            updatedAtEpochMillis = 1000L,
            createdAtEpochMillis = 1000L,
            brainPath = "/home/user/.gemini/antigravity-ide/brain/sess-001"
        )
        assertEquals("sess-001 (路径: /home/user/.gemini/antigravity-ide/brain/sess-001)", summaryWithPath.copyText)

        val summaryWithoutPath = SessionSummary(
            id = "sess-002",
            title = "CLI 临时会话",
            sourceType = SessionSourceType.CLI,
            workspacePath = "/repo/cli",
            workspaceName = "cli",
            stepCount = 2,
            updatedAtEpochMillis = 1000L,
            createdAtEpochMillis = 1000L,
            brainPath = ""
        )
        assertEquals("sess-002", summaryWithoutPath.copyText)
    }

    @Test
    fun testSessionSourceTypeDisplayName() {
        assertEquals("Antigravity 2.0", SessionSourceType.STANDALONE_APP.displayName())
        assertEquals("Custom 2.0", SessionSourceType.STANDALONE_APP.displayName("Custom 2.0"))
        assertEquals("Antigravity 2.0", SessionSourceType.STANDALONE_APP.displayName("standalone_app"))
        assertEquals("Antigravity 2.0", SessionSourceType.STANDALONE_APP.displayName("app"))
        assertEquals("Antigravity 2.0", SessionSourceType.STANDALONE_APP.displayName("antigravity"))
        assertEquals("Antigravity IDE", SessionSourceType.IDE.displayName())
        assertEquals("Cockpit Plugin", SessionSourceType.IDE.displayName("Cockpit Plugin"))
        assertEquals("Antigravity IDE", SessionSourceType.IDE.displayName(""))
        assertEquals("Antigravity IDE", SessionSourceType.IDE.displayName("   "))
        assertEquals("Antigravity IDE", SessionSourceType.IDE.displayName("ide"))
        assertEquals("Antigravity CLI", SessionSourceType.CLI.displayName())
        assertEquals("Custom CLI", SessionSourceType.CLI.displayName("Custom CLI"))
        assertEquals("Antigravity CLI", SessionSourceType.CLI.displayName("cli"))
        assertEquals("Zed", SessionSourceType.ZED.displayName())
        assertEquals("Zed", SessionSourceType.ZED.displayName("Zed Editor"))
        assertEquals("Zed", SessionSourceType.ZED.displayName("zed"))
        assertEquals("VS Code", SessionSourceType.VSCODE.displayName())
        assertEquals("Cursor", SessionSourceType.VSCODE.displayName("Cursor"))
        assertEquals("Windsurf", SessionSourceType.VSCODE.displayName("Windsurf"))
        assertEquals("VS Code", SessionSourceType.VSCODE.displayName(""))
        assertEquals("VS Code", SessionSourceType.VSCODE.displayName("vscode"))
        assertEquals("JetBrains", SessionSourceType.JETBRAINS.displayName())
        assertEquals("IntelliJ IDEA 2026.1", SessionSourceType.JETBRAINS.displayName("IntelliJ IDEA 2026.1"))
        assertEquals("JetBrains", SessionSourceType.JETBRAINS.displayName("jetbrains"))
        assertEquals("JetBrains", SessionSourceType.JETBRAINS.displayName("   "))
        assertEquals("ACP", SessionSourceType.ACP.displayName())
        assertEquals("ACP", SessionSourceType.ACP.displayName("acp"))
    }

    @Test
    fun testSessionSourceTypeFromStringAndFromStringOrNull() {
        // 1. ClientSourceDetector 常量与品牌全称
        assertEquals(SessionSourceType.STANDALONE_APP, SessionSourceType.fromStringOrNull("Antigravity 2.0"))
        assertEquals(SessionSourceType.STANDALONE_APP, SessionSourceType.fromStringOrNull("Antigravity  2.0"))
        assertEquals(SessionSourceType.STANDALONE_APP, SessionSourceType.fromStringOrNull("Antigravity App"))
        assertEquals(SessionSourceType.STANDALONE_APP, SessionSourceType.fromStringOrNull("Antigravity"))
        assertEquals(SessionSourceType.STANDALONE_APP, SessionSourceType.fromStringOrNull("antigravity2"))
        assertEquals(SessionSourceType.STANDALONE_APP, SessionSourceType.fromStringOrNull("antigravity-2-0"))
        assertEquals(SessionSourceType.CLI, SessionSourceType.fromStringOrNull("Antigravity CLI"))
        assertEquals(SessionSourceType.IDE, SessionSourceType.fromStringOrNull("Antigravity IDE"))
        assertEquals(SessionSourceType.IDE, SessionSourceType.fromStringOrNull("Cockpit Plugin"))
        assertEquals(SessionSourceType.VSCODE, SessionSourceType.fromStringOrNull("VS Code"))
        assertEquals(SessionSourceType.JETBRAINS, SessionSourceType.fromStringOrNull("JetBrains"))
        assertEquals(SessionSourceType.ZED, SessionSourceType.fromStringOrNull("Zed"))

        // 2. 枚举名及大小写变体
        assertEquals(SessionSourceType.STANDALONE_APP, SessionSourceType.fromStringOrNull("STANDALONE_APP"))
        assertEquals(SessionSourceType.STANDALONE_APP, SessionSourceType.fromStringOrNull("standalone_app"))
        assertEquals(SessionSourceType.CLI, SessionSourceType.fromStringOrNull("CLI"))
        assertEquals(SessionSourceType.CLI, SessionSourceType.fromStringOrNull("cli"))
        assertEquals(SessionSourceType.IDE, SessionSourceType.fromStringOrNull("IDE"))
        assertEquals(SessionSourceType.IDE, SessionSourceType.fromStringOrNull("ide"))
        assertEquals(SessionSourceType.VSCODE, SessionSourceType.fromStringOrNull("VSCODE"))
        assertEquals(SessionSourceType.VSCODE, SessionSourceType.fromStringOrNull("VSCODE_EXTENSION"))
        assertEquals(SessionSourceType.JETBRAINS, SessionSourceType.fromStringOrNull("JETBRAINS"))
        assertEquals(SessionSourceType.ZED, SessionSourceType.fromStringOrNull("ZED"))
        assertEquals(SessionSourceType.ACP, SessionSourceType.fromStringOrNull("ACP"))

        // 3. 常见客户端别名与缩写
        assertEquals(SessionSourceType.STANDALONE_APP, SessionSourceType.fromStringOrNull("app"))
        assertEquals(SessionSourceType.STANDALONE_APP, SessionSourceType.fromStringOrNull("standalone"))
        assertEquals(SessionSourceType.STANDALONE_APP, SessionSourceType.fromStringOrNull("agyhub"))
        assertEquals(SessionSourceType.CLI, SessionSourceType.fromStringOrNull("agy"))
        assertEquals(SessionSourceType.CLI, SessionSourceType.fromStringOrNull("terminal"))
        assertEquals(SessionSourceType.IDE, SessionSourceType.fromStringOrNull("cockpit"))
        assertEquals(SessionSourceType.IDE, SessionSourceType.fromStringOrNull("plugin"))
        assertEquals(SessionSourceType.VSCODE, SessionSourceType.fromStringOrNull("cursor"))
        assertEquals(SessionSourceType.VSCODE, SessionSourceType.fromStringOrNull("windsurf"))
        assertEquals(SessionSourceType.VSCODE, SessionSourceType.fromStringOrNull("code"))
        assertEquals(SessionSourceType.VSCODE, SessionSourceType.fromStringOrNull("visual_studio_code"))
        assertEquals(SessionSourceType.INTELLIJ_IDEA, SessionSourceType.fromStringOrNull("idea"))
        assertEquals(SessionSourceType.INTELLIJ_IDEA, SessionSourceType.fromStringOrNull("intellij"))
        assertEquals(SessionSourceType.JETBRAINS, SessionSourceType.fromStringOrNull("pycharm"))
        assertEquals(SessionSourceType.JETBRAINS, SessionSourceType.fromStringOrNull("rustrover"))
        assertEquals(SessionSourceType.JETBRAINS, SessionSourceType.fromStringOrNull("datagrip"))
        assertEquals(SessionSourceType.ZED, SessionSourceType.fromStringOrNull("zed editor"))
        assertEquals(SessionSourceType.ACP, SessionSourceType.fromStringOrNull("acp_agents"))

        // 4. 空值与未知字符串
        assertNull(SessionSourceType.fromStringOrNull(null))
        assertNull(SessionSourceType.fromStringOrNull(""))
        assertNull(SessionSourceType.fromStringOrNull("   "))
        assertNull(SessionSourceType.fromStringOrNull("Unknown Client"))
        assertNull(SessionSourceType.fromStringOrNull("some_random_source"))

        // 5. fromString 默认与自定义 fallback 行为
        assertEquals(SessionSourceType.IDE, SessionSourceType.fromString("unknown_xyz"))
        assertEquals(SessionSourceType.STANDALONE_APP, SessionSourceType.fromString("unknown_xyz", fallback = SessionSourceType.STANDALONE_APP))
        assertEquals(SessionSourceType.CLI, SessionSourceType.fromString(null, fallback = SessionSourceType.CLI))
        assertEquals(SessionSourceType.STANDALONE_APP, SessionSourceType.fromString("Antigravity 2.0", fallback = SessionSourceType.IDE))
    }

    @Test
    fun testSessionSourceTypePhysicalCompatibility() {
        // STANDALONE_APP 物理目录仅兼容 STANDALONE_APP 与 VSCODE 系列
        assertTrue(SessionSourceType.STANDALONE_APP.isCompatibleWith(SessionSourceType.STANDALONE_APP))
        assertTrue(SessionSourceType.VSCODE.isCompatibleWith(SessionSourceType.STANDALONE_APP))
        @Suppress("DEPRECATION")
        assertTrue(SessionSourceType.VSCODE_EXTENSION.isCompatibleWith(SessionSourceType.STANDALONE_APP))
        assertFalse(SessionSourceType.IDE.isCompatibleWith(SessionSourceType.STANDALONE_APP))
        assertFalse(SessionSourceType.CLI.isCompatibleWith(SessionSourceType.STANDALONE_APP))
        assertFalse(SessionSourceType.ACP.isCompatibleWith(SessionSourceType.STANDALONE_APP))
        assertFalse(SessionSourceType.JETBRAINS.isCompatibleWith(SessionSourceType.STANDALONE_APP))
        assertFalse(SessionSourceType.ZED.isCompatibleWith(SessionSourceType.STANDALONE_APP))

        // CLI 物理目录仅兼容 CLI
        assertTrue(SessionSourceType.CLI.isCompatibleWith(SessionSourceType.CLI))
        assertFalse(SessionSourceType.IDE.isCompatibleWith(SessionSourceType.CLI))
        assertFalse(SessionSourceType.STANDALONE_APP.isCompatibleWith(SessionSourceType.CLI))
        assertFalse(SessionSourceType.VSCODE.isCompatibleWith(SessionSourceType.CLI))

        // IDE 物理目录仅兼容 IDE
        assertTrue(SessionSourceType.IDE.isCompatibleWith(SessionSourceType.IDE))
        assertFalse(SessionSourceType.STANDALONE_APP.isCompatibleWith(SessionSourceType.IDE))
        assertFalse(SessionSourceType.CLI.isCompatibleWith(SessionSourceType.IDE))

        // ACP 物理目录兼容 ACP, ZED, JETBRAINS
        assertTrue(SessionSourceType.ACP.isCompatibleWith(SessionSourceType.ACP))
        assertTrue(SessionSourceType.ZED.isCompatibleWith(SessionSourceType.ACP))
        assertTrue(SessionSourceType.JETBRAINS.isCompatibleWith(SessionSourceType.ACP))
        assertFalse(SessionSourceType.IDE.isCompatibleWith(SessionSourceType.ACP))
        assertFalse(SessionSourceType.STANDALONE_APP.isCompatibleWith(SessionSourceType.ACP))
        assertFalse(SessionSourceType.CLI.isCompatibleWith(SessionSourceType.ACP))
    }
}

