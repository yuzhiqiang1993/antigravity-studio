package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.usage.UsageRepository
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import java.io.File
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals

class UsageDelegateTest {

    private lateinit var tempDir: File
    private lateinit var testScope: CoroutineScope

    @BeforeTest
    fun setUp() {
        tempDir = File.createTempFile("usage_del_test_", ".dir").apply {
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
    fun testDefaultAutoRefreshIntervalIs60Seconds() {
        val repository = UsageRepository(customRootDir = tempDir)
        val delegate = UsageDelegate(testScope, repository) { _, _ -> }

        assertEquals(
            60,
            UsageDelegate.DEFAULT_AUTO_REFRESH_INTERVAL_SECONDS,
            "用量默认自动刷新间隔应为 60 秒以匹配下拉菜单最大项"
        )
        assertEquals(
            60,
            delegate.autoRefreshInterval.value,
            "UsageDelegate 初始状态的自动刷新间隔应为 60 秒"
        )

        // 测试调整间隔
        delegate.setAutoRefreshInterval(30)
        assertEquals(30, delegate.autoRefreshInterval.value)

        delegate.setAutoRefreshInterval(0)
        assertEquals(0, delegate.autoRefreshInterval.value)

        // 负数应安全限制在 0
        delegate.setAutoRefreshInterval(-10)
        assertEquals(0, delegate.autoRefreshInterval.value)
    }
}
