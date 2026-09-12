package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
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
    fun testPagingAndStateTransitions() {
        val store = ConfigStore(tempDir)
        val delegate = ActivityDelegate(testScope, store)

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
        delegate.setAutoScroll(true)
        assertTrue(store.currentConfig.activityAutoScroll)
        delegate.setAutoScroll(false)
        assertFalse(store.currentConfig.activityAutoScroll)
    }
}
