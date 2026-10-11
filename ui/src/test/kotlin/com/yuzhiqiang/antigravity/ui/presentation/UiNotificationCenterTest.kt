package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.ui.components.NoticeKind
import com.yuzhiqiang.antigravity.ui.components.NoticeState
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runTest
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class UiNotificationCenterTest {

    private lateinit var notificationCenter: UiNotificationCenter

    @BeforeTest
    fun setUp() {
        notificationCenter = UiNotificationCenter()
    }

    @AfterTest
    fun tearDown() {
        notificationCenter.reset()
    }

    @Test
    fun testNoticeFlowEmitsAndClears() {
        assertNull(notificationCenter.notice.value)

        notificationCenter.showNotice("Test Success", NoticeKind.SUCCESS)
        assertNotNull(notificationCenter.notice.value)
        assertEquals("Test Success", notificationCenter.notice.value?.message)
        assertEquals(NoticeKind.SUCCESS, notificationCenter.notice.value?.kind)

        notificationCenter.dismissNotice()
        assertNull(notificationCenter.notice.value)
    }

    @Test
    fun testNoticeEventsChannelEmits() = runTest {
        val received = mutableListOf<NoticeState>()
        val job = backgroundScope.launch {
            notificationCenter.noticeEvents.collect {
                received.add(it)
            }
        }
        testScheduler.runCurrent()

        notificationCenter.showNotice("Event 1", NoticeKind.INFO)
        notificationCenter.showNotice("Event 2", NoticeKind.SUCCESS)
        testScheduler.runCurrent()

        assertEquals(2, received.size)
        assertEquals("Event 1", received[0].message)
        assertEquals(NoticeKind.INFO, received[0].kind)
        assertEquals("Event 2", received[1].message)
        assertEquals(NoticeKind.SUCCESS, received[1].kind)

        job.cancel()
    }

    @Test
    fun testConfirmDialogFlowEmitsAndClears() {
        assertNull(notificationCenter.confirmDialog.value)

        var confirmed = false
        val dialogState = UiNotificationCenter.ConfirmDialogState(
            title = "Confirm Title",
            message = "Confirm Message",
            confirmLabel = "OK",
            cancelLabel = "Cancel",
            isDestructive = true,
            onConfirm = { confirmed = true }
        )

        notificationCenter.showConfirmDialog(dialogState)
        assertNotNull(notificationCenter.confirmDialog.value)
        assertEquals("Confirm Title", notificationCenter.confirmDialog.value?.title)
        assertEquals(true, notificationCenter.confirmDialog.value?.isDestructive)

        notificationCenter.confirmDialog.value?.onConfirm?.invoke()
        assertTrue(confirmed)

        notificationCenter.dismissConfirmDialog()
        assertNull(notificationCenter.confirmDialog.value)
    }

    @Test
    fun testUiEventBusBridgesToManagedCenter() {
        UiEventBus.initialize(notificationCenter)

        UiEventBus.showNotice("Bus Notice", NoticeKind.WARNING)
        assertEquals("Bus Notice", notificationCenter.notice.value?.message)
        assertEquals(NoticeKind.WARNING, notificationCenter.notice.value?.kind)

        UiEventBus.dismissNotice()
        assertNull(notificationCenter.notice.value)
    }

    @Test
    fun testNoticeDebouncePreventsRapidDuplicateEmissions() {
        val center = UiNotificationCenter(debounceWindowMs = 500L)
        center.showNotice("Duplicate Msg", NoticeKind.ERROR)
        assertEquals("Duplicate Msg", center.notice.value?.message)

        // 立即尝试再次发出相同消息，应被防抖拦截
        center.showNotice("Duplicate Msg", NoticeKind.INFO)
        // 依然是先前的 ERROR 类型，没有被二次发射覆盖
        assertEquals(NoticeKind.ERROR, center.notice.value?.kind)

        // 发送不同消息应立即通过
        center.showNotice("Different Msg", NoticeKind.SUCCESS)
        assertEquals("Different Msg", center.notice.value?.message)
        assertEquals(NoticeKind.SUCCESS, center.notice.value?.kind)
    }

    @Test
    fun testDismissNoticeClearsDebounceLock() {
        val center = UiNotificationCenter(debounceWindowMs = 5000L)
        center.showNotice("Msg 1", NoticeKind.INFO)
        assertEquals("Msg 1", center.notice.value?.message)

        center.dismissNotice()
        assertNull(center.notice.value)

        // dismiss 后再次发送相同消息能够成功发出
        center.showNotice("Msg 1", NoticeKind.SUCCESS)
        assertEquals("Msg 1", center.notice.value?.message)
        assertEquals(NoticeKind.SUCCESS, center.notice.value?.kind)
    }
}
