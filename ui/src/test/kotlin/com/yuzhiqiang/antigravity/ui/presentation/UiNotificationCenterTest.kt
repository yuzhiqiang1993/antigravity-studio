package com.yuzhiqiang.antigravity.ui.presentation

import com.yuzhiqiang.antigravity.ui.components.NoticeKind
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
}
