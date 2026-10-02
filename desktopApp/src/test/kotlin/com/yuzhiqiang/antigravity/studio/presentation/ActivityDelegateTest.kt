package com.yuzhiqiang.antigravity.studio.presentation

import com.yuzhiqiang.antigravity.ui.presentation.*

import com.yuzhiqiang.antigravity.services.activity.DefaultActivityService
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.flow.MutableStateFlow
import com.yuzhiqiang.antigravity.data.activity.DefaultActivityRepository
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import java.io.File
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ActivityDelegateTest {

    private lateinit var tempDir: File
    private lateinit var testScope: CoroutineScope

    @BeforeTest
    fun setUp() {
        tempDir = File.createTempFile("act_del_test_", ".dir").apply {
            delete()
            mkdirs()
        }
        testScope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    }

    @AfterTest
    fun tearDown() {
        testScope.cancel()
        tempDir.deleteRecursively()
    }

    @Test
    fun testPagingAndStateTransitions() = runBlocking {
        val store = ConfigStore(tempDir)
        val repository = DefaultActivityRepository(scope = testScope, liveActivityBuffer = ActivityRecorder)
        try {
            val delegate = ActivityDelegate(testScope, DefaultActivityService(repository, store, MutableStateFlow(emptyList()), liveActivityBuffer = ActivityRecorder))

            // 默认状态
            assertEquals(1, delegate.currentPage.value)
            assertEquals(50, delegate.pageSize.value)
            assertFalse(delegate.isPrivacyMode.value)

            // 切换页码与每页大小
            delegate.setPage(3)
            assertEquals(3, delegate.currentPage.value)

            delegate.setPageSize(20)
            assertEquals(20, delegate.pageSize.value)
            assertEquals(1, delegate.currentPage.value, "修改每页条数应自动重置到第 1 页")

            delegate.setPage(5)
            assertEquals(5, delegate.currentPage.value)
            delegate.jumpToLatestPage()
            assertEquals(1, delegate.currentPage.value, "跳转最新页必须回到第 1 页")

            // 隐私模式切换
            delegate.togglePrivacyMode()
            assertTrue(delegate.isPrivacyMode.value)
            delegate.togglePrivacyMode()
            assertFalse(delegate.isPrivacyMode.value)

            // 自动滚动配置
            delegate.setAutoScroll(true).join()
            assertTrue(store.currentConfig.activityAutoScroll)
            delegate.setAutoScroll(false).join()
            assertFalse(store.currentConfig.activityAutoScroll)
        } finally {
            repository.close()
        }
    }

    @Test
    fun rapidAutoScrollChangesKeepTheLastRequestedState() = runBlocking {
        val store = ConfigStore(tempDir)
        val uiScope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        val repository = DefaultActivityRepository(scope = uiScope, liveActivityBuffer = ActivityRecorder)
        try {
            val delegate = ActivityDelegate(uiScope, DefaultActivityService(repository, store, MutableStateFlow(emptyList()), liveActivityBuffer = ActivityRecorder))
            val writes = (1..12).map { delegate.setAutoScroll(it % 2 == 1) }
            writes.forEach { it.join() }
            assertFalse(store.currentConfig.activityAutoScroll)
            assertFalse(ConfigStore(tempDir).currentConfig.activityAutoScroll)
        } finally {
            repository.close()
            uiScope.cancel()
        }
    }

    @Test
    fun testPaginationWhenPageSizeExceedsMaxLogs() = runBlocking {
        val dbDir = File(tempDir, "db").apply { mkdirs() }
        val repository = DefaultActivityRepository(scope = testScope, liveActivityBuffer = ActivityRecorder)
        repository.initialize(retentionDays = 7, dataDir = dbDir)
        ActivityRecorder.clear()

        try {
            // 生成 120 条测试日志，时间戳递减（最新的时间戳最大）
            val now = System.currentTimeMillis()
            for (i in 1..120) {
                val log = ActivityLog(
                    id = "log-$i",
                    timestamp = now + i * 1000L,
                    method = "POST",
                    path = "/v1/chat/completions",
                    statusCode = 200,
                    durationMs = 100L
                )
                repository.recordLog(log)
            }
            repository.flush()

            val store = ConfigStore(tempDir)
            val delegate = ActivityDelegate(testScope, DefaultActivityService(repository, store, MutableStateFlow(emptyList()), liveActivityBuffer = ActivityRecorder))

            // 1. 设置 pageSize = 100 (> MAX_LOGS = 50)
            delegate.setPageSize(100)
            assertEquals(1, delegate.currentPage.value)
            assertEquals(100, delegate.pageSize.value)

            // 等待 activityLogs 收集到来自数据库的 100 条数据
            val page1Logs = withTimeout(3.seconds) {
                delegate.activityLogs.filter { it.size == 100 }.first()
            }
            assertEquals(100, page1Logs.size, "第 1 页在 pageSize=100 时必须返回完整 100 条日志，不能被截断为 50 条")
            // 验证最新的日志排在前面（按 timestamp DESC）
            assertEquals("log-120", page1Logs.first().id)
            assertEquals("log-21", page1Logs.last().id)

            // 2. 切换到第 2 页
            delegate.setPage(2)
            assertEquals(2, delegate.currentPage.value)

            val page2Logs = withTimeout(3.seconds) {
                delegate.activityLogs.filter { it.size == 20 }.first()
            }
            assertEquals(20, page2Logs.size, "第 2 页应返回剩余 20 条日志 (offset=100)")
            assertEquals("log-20", page2Logs.first().id)
            assertEquals("log-1", page2Logs.last().id)

            // 验证日志 51~100 在第 1 页中完好存在，没有被跳过
            val page1Ids = page1Logs.map { it.id }.toSet()
            for (i in 21..120) {
                assertTrue("log-$i" in page1Ids, "log-$i 必须包含在第 1 页中")
            }

            // 3. 从第 2 页 jumpToLatestPage() 回到第 1 页
            delegate.jumpToLatestPage()
            assertEquals(1, delegate.currentPage.value)

            val reloadedPage1 = withTimeout(3.seconds) {
                delegate.activityLogs.filter { it.size == 100 }.first()
            }
            assertEquals(100, reloadedPage1.size, "回到第 1 页应重新从数据库加载完整的 100 条日志")

            // 4. 关键回归验证：在大页面 (pageSize=100) 下，新来的实时流式请求必须立刻出现在第 1 页顶部
            val liveLogId = ActivityRecorder.startActivity(
                method = "POST",
                path = "/v1/chat/completions",
                providerName = "test-provider",
                isOfficialPassthrough = true
            )
            val page1WithLive = withTimeout(3.seconds) {
                delegate.activityLogs.filter { it.firstOrNull()?.id == liveLogId }.first()
            }
            assertEquals(100, page1WithLive.size, "页面总条数仍应受限于 pageSize=100")
            assertEquals(liveLogId, page1WithLive.first().id, "新 live 请求必须立即出现在第 1 页头部")
            assertTrue(page1WithLive.first().isPending, "新请求初始状态必须为 isPending=true")

            // 实时更新工具调用名称
            ActivityRecorder.updateToolCallName(liveLogId, "code_search")
            val page1WithTool = withTimeout(3.seconds) {
                delegate.activityLogs.filter { it.firstOrNull()?.toolCallName == "code_search" }.first()
            }
            assertEquals("code_search", page1WithTool.first().toolCallName, "流式途中的工具调用更新必须实时反映在列表中")

            // 5. 边界值限制校验
            delegate.setPage(-5)
            assertEquals(1, delegate.currentPage.value, "页码小于 1 时必须被安全限制为 1")

            delegate.setPageSize(500)
            assertEquals(200, delegate.pageSize.value, "页大小超过 200 时必须被安全限制为 200")

            delegate.setPageSize(-10)
            assertEquals(1, delegate.pageSize.value, "页大小小于 1 时必须被安全限制为 1")

            // 6. 清空日志行为
            delegate.clearLogs()
            val clearedLogs = withTimeout(3.seconds) {
                delegate.activityLogs.filter { it.isEmpty() }.first()
            }
            assertTrue(clearedLogs.isEmpty(), "clearLogs 后 activityLogs 必须为空列表")
        } finally {
            repository.clearAll()
            repository.close()
        }
    }
}
