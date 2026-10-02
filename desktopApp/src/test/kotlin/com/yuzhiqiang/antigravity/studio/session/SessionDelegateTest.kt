package com.yuzhiqiang.antigravity.studio.session

import com.yuzhiqiang.antigravity.contracts.testing.FakeDesktopPlatform
import com.yuzhiqiang.antigravity.contracts.fixtures.*

import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.host.session.repository.SessionRepositoryImpl
import com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType
import com.yuzhiqiang.antigravity.ui.session.presentation.SessionDelegate
import com.yuzhiqiang.antigravity.ui.session.presentation.SessionIntent
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import java.io.File
import kotlin.test.*

class SessionDelegateTest {

    private lateinit var tempUserHome: File

    @BeforeTest
    fun setup() {
        tempUserHome = File(System.getProperty("java.io.tmpdir"), "studio_delegate_test_${System.currentTimeMillis()}")
        tempUserHome.mkdirs()
    }

    @AfterTest
    fun tearDown() {
        tempUserHome.deleteRecursively()
    }

    @Test
    fun testTabSwitchingResetsSelectionAndActiveDetail() = runBlocking {
        val ideDir = File(tempUserHome, ".gemini/antigravity-ide")
        val convoDir = File(ideDir, "conversations").apply { mkdirs() }
        val brainDir = File(ideDir, "brain").apply { mkdirs() }

        val id1 = "session-tab-1"
        File(convoDir, "$id1.db").writeText("stub")
        File(brainDir, id1).apply { mkdirs() }
        File(File(brainDir, id1), "task.md").writeText("# IDE会话1")

        val repository = SessionRepositoryImpl(
            dispatchers = DefaultAppDispatchers(),
            customUserHome = tempUserHome
        )
        repository.syncSessions(force = true)

        val testScope = kotlinx.coroutines.CoroutineScope(kotlinx.coroutines.SupervisorJob() + DefaultAppDispatchers().default)
        try {
            val delegate = SessionDelegate(
                platform = FakeDesktopPlatform(),
                scope = testScope,
                sessionService = SessionServiceStub(repository),
                dispatchers = DefaultAppDispatchers()
            )

            // 等待 sessionsFlow 首次发射并同步
            delegate.uiState.first { it.sessions.any { s -> s.id == id1 } }

            // 选中会话并开启批量选择模式
            delegate.onIntent(SessionIntent.SelectSession(id1))
            delegate.uiState.first { it.activeSession?.id == id1 && it.activeSessionDetail != null }
            delegate.onIntent(SessionIntent.ToggleBatchMode)
            delegate.onIntent(SessionIntent.ToggleSelectSession(id1))

            assertTrue(delegate.uiState.value.isSelectionMode)
            assertTrue(delegate.uiState.value.selectedSessionIds.contains(id1))

            // 切换到 CLI Tab
            delegate.onIntent(SessionIntent.SwitchSourceTab(SessionSourceType.CLI))

            // 验证：跨 Tab 切换后，必须立即清空选中项集合与批量模式，并重置活跃会话
            assertEquals(SessionSourceType.CLI, delegate.uiState.value.activeSourceTab)
            assertTrue(delegate.uiState.value.selectedSessionIds.isEmpty(), "切换 Tab 必须清空选中集合，防止误删")
            assertFalse(delegate.uiState.value.isSelectionMode, "切换 Tab 必须重置批量选择模式")
            assertNull(delegate.uiState.value.activeSession, "切换 Tab 必须重置当前活跃会话")
            assertNull(delegate.uiState.value.activeSessionDetail, "切换 Tab 必须重置当前活跃会话详情")
        } finally {
            testScope.cancel()
        }
    }

    @Test
    fun testCollapsedGroupKeysDefaultExpandedAndIndividualToggle() = runBlocking {
        val ideDir = File(tempUserHome, ".gemini/antigravity-ide")
        val convoDir = File(ideDir, "conversations").apply { mkdirs() }
        val brainDir = File(ideDir, "brain").apply { mkdirs() }

        val id1 = "session-group-1"
        val id2 = "session-group-2"

        File(convoDir, "$id1.db").writeText("stub")
        File(brainDir, id1).apply { mkdirs() }
        File(File(brainDir, id1), "custom-meta.json").writeText("""{"workspacePath": "/project/alpha"}""")

        File(convoDir, "$id2.db").writeText("stub")
        File(brainDir, id2).apply { mkdirs() }
        File(File(brainDir, id2), "custom-meta.json").writeText("""{"workspacePath": "/project/beta"}""")

        val repository = SessionRepositoryImpl(
            dispatchers = DefaultAppDispatchers(),
            customUserHome = tempUserHome
        )
        repository.syncSessions(force = true)

        val testScope = kotlinx.coroutines.CoroutineScope(kotlinx.coroutines.SupervisorJob() + DefaultAppDispatchers().default)
        try {
            val delegate = SessionDelegate(
                platform = FakeDesktopPlatform(),
                scope = testScope,
                sessionService = SessionServiceStub(repository),
                dispatchers = DefaultAppDispatchers()
            )
            delegate.uiState.first { it.sessions.size >= 2 }

            // 开启分组
            delegate.onIntent(SessionIntent.ToggleGroupByPath)

            val groups = delegate.uiState.value.groups
            assertEquals(2, groups.size)
            // 默认情况下所有组均应展开
            assertTrue(groups.all { it.isExpanded }, "初始状态下所有分组默认全部展开")
            assertTrue(delegate.uiState.value.collapsedGroupKeys.isEmpty())

            // 折叠第一个分组
            val groupAlphaKey = groups.find { it.groupKey.contains("alpha") }!!.groupKey
            delegate.onIntent(SessionIntent.ToggleGroupExpanded(groupAlphaKey))

            val afterCollapse = delegate.uiState.value.groups
            val alphaGroup = afterCollapse.find { it.groupKey == groupAlphaKey }!!
            val betaGroup = afterCollapse.find { it.groupKey != groupAlphaKey }!!

            assertFalse(alphaGroup.isExpanded, "被折叠的分组应闭合")
            assertTrue(betaGroup.isExpanded, "未被折叠的分组必须保持展开状态，严禁全局坍塌")
            assertTrue(delegate.uiState.value.collapsedGroupKeys.contains(groupAlphaKey))

            // 再次点击展开该分组
            delegate.onIntent(SessionIntent.ToggleGroupExpanded(groupAlphaKey))
            val afterReopen = delegate.uiState.value.groups.find { it.groupKey == groupAlphaKey }!!
            assertTrue(afterReopen.isExpanded, "再次点击折叠键应恢复展开")
            assertFalse(delegate.uiState.value.collapsedGroupKeys.contains(groupAlphaKey))
        } finally {
            testScope.cancel()
        }
    }

    @Test
    fun testSearchAutoExpandsMatchingGroupsAndClearsSelection() = runBlocking {
        val ideDir = File(tempUserHome, ".gemini/antigravity-ide")
        val convoDir = File(ideDir, "conversations").apply { mkdirs() }
        val brainDir = File(ideDir, "brain").apply { mkdirs() }

        val id1 = "session-search-1"
        File(convoDir, "$id1.db").writeText("stub")
        File(brainDir, id1).apply { mkdirs() }
        File(File(brainDir, id1), "task.md").writeText("# 核心编译器重构")
        File(File(brainDir, id1), "custom-meta.json").writeText("""{"workspacePath": "/project/compiler"}""")

        val repository = SessionRepositoryImpl(
            dispatchers = DefaultAppDispatchers(),
            customUserHome = tempUserHome
        )
        repository.syncSessions(force = true)

        val testScope = kotlinx.coroutines.CoroutineScope(kotlinx.coroutines.SupervisorJob() + DefaultAppDispatchers().default)
        try {
            val delegate = SessionDelegate(
                platform = FakeDesktopPlatform(),
                scope = testScope,
                sessionService = SessionServiceStub(repository),
                dispatchers = DefaultAppDispatchers()
            )
            delegate.uiState.first { it.sessions.any { s -> s.id == id1 } }

            delegate.onIntent(SessionIntent.ToggleGroupByPath)
            val groupKey = delegate.uiState.value.groups.first().groupKey

            // 先将该组主动折叠
            delegate.onIntent(SessionIntent.ToggleGroupExpanded(groupKey))
            assertFalse(delegate.uiState.value.groups.first().isExpanded)

            // 选中有项
            delegate.onIntent(SessionIntent.ToggleSelectSession(id1))
            assertTrue(delegate.uiState.value.selectedSessionIds.contains(id1))

            // 输入搜索词“编译器”
            delegate.onIntent(SessionIntent.SearchQueryChanged("编译器"))

            // 验证 1：搜索变更时立即清空选择集
            assertTrue(delegate.uiState.value.selectedSessionIds.isEmpty(), "搜索变更时必须立即清空选择集")

            // 等待 debounce 200ms 后搜索与分组自动展开完成
            val stateAfterSearch = delegate.uiState.first {
                it.currentFilter.query == "编译器" && it.groups.isNotEmpty() && it.groups.first().isExpanded
            }

            // 验证 2：命中的分组必须强制自动展开
            val searchGroups = stateAfterSearch.groups
            assertEquals(1, searchGroups.size)
            assertTrue(searchGroups.first().isExpanded, "搜索命中的分组必须强制自动展开，避免伪空状态")
            assertEquals(1, stateAfterSearch.filteredSessions.size)
        } finally {
            testScope.cancel()
        }
    }

    @Test
    fun testCopySessionIdIntent() = runBlocking {
        val ideDir = File(tempUserHome, ".gemini/antigravity-ide")
        val convoDir = File(ideDir, "conversations").apply { mkdirs() }
        val brainDir = File(ideDir, "brain").apply { mkdirs() }

        val id1 = "session-copy-test-1"
        File(convoDir, "$id1.db").writeText("stub")
        val sessionBrainDir = File(brainDir, id1).apply { mkdirs() }
        File(sessionBrainDir, "task.md").writeText("# 测试复制任务")

        val repository = SessionRepositoryImpl(
            dispatchers = DefaultAppDispatchers(),
            customUserHome = tempUserHome
        )
        repository.syncSessions(force = true)

        val noticeMessage: String? = null
        val noticeKind: com.yuzhiqiang.antigravity.ui.components.NoticeKind? = null

        val testScope = kotlinx.coroutines.CoroutineScope(kotlinx.coroutines.SupervisorJob() + DefaultAppDispatchers().default)
        try {
            val delegate = SessionDelegate(
                platform = FakeDesktopPlatform(),
                scope = testScope,
                sessionService = SessionServiceStub(repository),
                dispatchers = DefaultAppDispatchers()
            )

            // 等待会话数据加载完成
            delegate.uiState.first { it.sessions.any { s -> s.id == id1 } }

            val session = delegate.uiState.value.sessions.find { it.id == id1 }
            assertNotNull(session, "会话必须被成功扫描加载")
            assertEquals(sessionBrainDir.absolutePath, session.brainPath, "SessionSummary 的 brainPath 必须是脑图的绝对路径")

            // 触发 CopySessionId 意图
            delegate.onIntent(SessionIntent.CopySessionId(id1))

            // 验证 notice 被成功唤起 (now through UiEventBus)
            val noticeState = com.yuzhiqiang.antigravity.ui.presentation.UiEventBus.notice.value
            assertNotNull(noticeState, "复制成功后必须弹出 Toast 提示")
            assertEquals(com.yuzhiqiang.antigravity.ui.components.NoticeKind.SUCCESS, noticeState.kind)
        } finally {
            // 清理 UiEventBus 状态
            com.yuzhiqiang.antigravity.ui.presentation.UiEventBus.dismissNotice()
            testScope.cancel()
        }
    }

    @Test
    fun testQuickSearchClearResetsDebounceQuery() = runBlocking {
        val repository = SessionRepositoryImpl(
            dispatchers = DefaultAppDispatchers(),
            customUserHome = tempUserHome
        )
        val testScope = kotlinx.coroutines.CoroutineScope(kotlinx.coroutines.SupervisorJob() + DefaultAppDispatchers().default)
        try {
            val delegate = SessionDelegate(
                platform = FakeDesktopPlatform(),
                scope = testScope,
                sessionService = SessionServiceStub(repository),
                dispatchers = DefaultAppDispatchers()
            )
            delegate.onIntent(SessionIntent.SearchQueryChanged("hello"))
            assertEquals("hello", delegate.uiState.value.currentFilter.query)

            // 快速清空输入
            delegate.onIntent(SessionIntent.SearchQueryChanged(""))
            assertEquals("", delegate.uiState.value.currentFilter.query)

            // 等待超过 200ms 防抖周期，断言旧词绝不会被防抖收集器复活
            delay(300.milliseconds)
            assertEquals("", delegate.uiState.value.currentFilter.query)
        } finally {
            testScope.cancel()
        }
    }

    @Test
    fun testSessionDetailRefreshesWhenMetadataEmittedBeforeSyncFinishes() {
        runBlocking {
            val ideDir = File(tempUserHome, ".gemini/antigravity-ide")
            val convoDir = File(ideDir, "conversations").apply { mkdirs() }
            val brainDir = File(ideDir, "brain").apply { mkdirs() }

            val sessionId = "session-refresh-test"
            File(convoDir, "$sessionId.db").writeText("stub")
            val sessBrainDir = File(brainDir, sessionId).apply { mkdirs() }
            val taskFile = File(sessBrainDir, "task.md").apply { writeText("# 初始标题") }

            val repository = SessionRepositoryImpl(
                dispatchers = DefaultAppDispatchers(),
                customUserHome = tempUserHome
            )
            repository.syncSessions(force = true)

            val testScope = kotlinx.coroutines.CoroutineScope(kotlinx.coroutines.SupervisorJob() + DefaultAppDispatchers().default)
            try {
                val delegate = SessionDelegate(
                    platform = FakeDesktopPlatform(),
                    scope = testScope,
                    sessionService = SessionServiceStub(repository),
                    dispatchers = DefaultAppDispatchers()
                )
                delegate.uiState.first { it.sessions.any { s -> s.id == sessionId } }

                // 1. 选中会话并等待详情加载
                delegate.onIntent(SessionIntent.SelectSession(sessionId))
                delegate.uiState.first { it.activeSession?.id == sessionId && it.activeSessionDetail != null }
                assertNotNull(delegate.uiState.value.activeSessionDetail)
                assertEquals(sessionId, delegate.uiState.value.activeSession?.id)

                // 2. 底层追加内容
                taskFile.writeText("# 初始标题\n追加第一轮反馈")
                repository.syncSessions(force = true)

                // 3. 触发刷新并等待完成
                delegate.onIntent(SessionIntent.Refresh(force = true))
                delegate.uiState.first { it.activeSessionDetail?.summary?.id == sessionId && !it.isScanning }

                // 4. 验证详情重新加载并同步最新元数据
                val refreshedDetail = delegate.uiState.value.activeSessionDetail
                assertNotNull(refreshedDetail)
                assertEquals(sessionId, refreshedDetail.summary.id)
            } finally {
                testScope.cancel()
            }
        }
    }

    @Test
    fun testHostSourceCountsAndSwitching() = runBlocking {
        val appDir = File(tempUserHome, ".gemini/antigravity")
        val convoDir = File(appDir, "conversations").apply { mkdirs() }
        val brainDir = File(appDir, "brain").apply { mkdirs() }

        val id1 = "vscode-session-1"
        val id2 = "app-only-session-2"

        File(convoDir, "$id1.db").writeText("stub")
        File(brainDir, id1).apply { mkdirs() }
        File(File(brainDir, id1), "custom-meta.json").writeText("""{"hostClient": "VS Code"}""")

        File(convoDir, "$id2.db").writeText("stub")
        File(brainDir, id2).apply { mkdirs() }
        File(File(brainDir, id2), "custom-meta.json").writeText("""{"hostClient": "App"}""")

        val repository = SessionRepositoryImpl(
            dispatchers = DefaultAppDispatchers(),
            customUserHome = tempUserHome
        )
        repository.syncSessions(force = true)

        val testScope = kotlinx.coroutines.CoroutineScope(kotlinx.coroutines.SupervisorJob() + DefaultAppDispatchers().default)
        try {
            val delegate = SessionDelegate(
                platform = FakeDesktopPlatform(),
                scope = testScope,
                sessionService = SessionServiceStub(repository),
                dispatchers = DefaultAppDispatchers()
            )
            delegate.uiState.first { it.sessions.size >= 2 }

            assertEquals(1, delegate.uiState.value.vscodeCount)
            assertEquals(1, delegate.uiState.value.appCount)
            assertEquals(2, delegate.uiState.value.filteredSessions.size)

            // 切换到 VS Code Tab
            delegate.onIntent(SessionIntent.SwitchSourceTab(SessionSourceType.VSCODE))
            assertEquals(1, delegate.uiState.value.filteredSessions.size)
            assertEquals(id1, delegate.uiState.value.filteredSessions.first().id)

            // 切换回全部
            delegate.onIntent(SessionIntent.SwitchSourceTab(null))
            assertEquals(2, delegate.uiState.value.filteredSessions.size)
        } finally {
            testScope.cancel()
        }
    }
}


