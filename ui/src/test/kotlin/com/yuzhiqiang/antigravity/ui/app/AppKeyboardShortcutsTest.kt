package com.yuzhiqiang.antigravity.ui.app

import androidx.compose.ui.input.key.KeyEvent
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.foundation.focusable
import androidx.compose.ui.Modifier
import com.yuzhiqiang.antigravity.ui.presentation.NavTab
import java.awt.Canvas
import java.awt.event.InputEvent
import java.awt.event.KeyEvent as AwtKeyEvent
import kotlin.test.*

class AppKeyboardShortcutsTest {

    private val dummyComponent = Canvas()

    private val toComposeEventMethod by lazy {
        Class.forName("androidx.compose.ui.input.key.KeyEvent_desktopKt")
            .getDeclaredMethod("toComposeEvent", AwtKeyEvent::class.java)
            .apply { isAccessible = true }
    }

    private fun createComposeKeyEvent(
        keyCode: Int,
        keyChar: Char = ' ',
        isCtrl: Boolean = false,
        isMeta: Boolean = false,
        isAlt: Boolean = false,
        isKeyDown: Boolean = true
    ): KeyEvent {
        var modifiers = 0
        if (isCtrl) modifiers = modifiers or InputEvent.CTRL_DOWN_MASK
        if (isMeta) modifiers = modifiers or InputEvent.META_DOWN_MASK
        if (isAlt) modifiers = modifiers or InputEvent.ALT_DOWN_MASK

        val id = if (isKeyDown) AwtKeyEvent.KEY_PRESSED else AwtKeyEvent.KEY_RELEASED
        val awtEvent = AwtKeyEvent(
            dummyComponent,
            id,
            System.currentTimeMillis(),
            modifiers,
            keyCode,
            keyChar
        )
        val result = toComposeEventMethod.invoke(null, awtEvent)
        return if (result is KeyEvent) {
            result
        } else {
            val ctor = KeyEvent::class.java.getDeclaredConstructor(Any::class.java).apply { isAccessible = true }
            ctor.newInstance(result)
        }
    }

    @Test
    fun testTabNavigationShortcutsWithCtrl() {
        val testCases = listOf(
            AwtKeyEvent.VK_1 to AppShortcutAction.NAVIGATE_OVERVIEW,
            AwtKeyEvent.VK_2 to AppShortcutAction.NAVIGATE_ACCOUNTS,
            AwtKeyEvent.VK_3 to AppShortcutAction.NAVIGATE_MODELS,
            AwtKeyEvent.VK_4 to AppShortcutAction.NAVIGATE_SESSIONS,
            AwtKeyEvent.VK_5 to AppShortcutAction.NAVIGATE_USAGE,
            AwtKeyEvent.VK_6 to AppShortcutAction.NAVIGATE_ACTIVITY,
            AwtKeyEvent.VK_7 to AppShortcutAction.NAVIGATE_SETTINGS,
            AwtKeyEvent.VK_COMMA to AppShortcutAction.NAVIGATE_SETTINGS,
            AwtKeyEvent.VK_B to AppShortcutAction.TOGGLE_SIDEBAR,
            AwtKeyEvent.VK_R to AppShortcutAction.GLOBAL_REFRESH
        )

        for ((keyCode, expectedAction) in testCases) {
            val event = createComposeKeyEvent(keyCode = keyCode, isCtrl = true)
            assertEquals(
                expectedAction,
                AppKeyboardShortcuts.resolveAction(event),
                "Key code $keyCode with Ctrl should resolve to $expectedAction"
            )
        }
    }

    @Test
    fun testTabNavigationShortcutsWithMeta() {
        // macOS Command (Meta) 键测试
        val testCases = listOf(
            AwtKeyEvent.VK_1 to AppShortcutAction.NAVIGATE_OVERVIEW,
            AwtKeyEvent.VK_2 to AppShortcutAction.NAVIGATE_ACCOUNTS,
            AwtKeyEvent.VK_3 to AppShortcutAction.NAVIGATE_MODELS,
            AwtKeyEvent.VK_4 to AppShortcutAction.NAVIGATE_SESSIONS,
            AwtKeyEvent.VK_5 to AppShortcutAction.NAVIGATE_USAGE,
            AwtKeyEvent.VK_6 to AppShortcutAction.NAVIGATE_ACTIVITY,
            AwtKeyEvent.VK_7 to AppShortcutAction.NAVIGATE_SETTINGS,
            AwtKeyEvent.VK_COMMA to AppShortcutAction.NAVIGATE_SETTINGS,
            AwtKeyEvent.VK_B to AppShortcutAction.TOGGLE_SIDEBAR,
            AwtKeyEvent.VK_R to AppShortcutAction.GLOBAL_REFRESH
        )

        for ((keyCode, expectedAction) in testCases) {
            val event = createComposeKeyEvent(keyCode = keyCode, isMeta = true)
            assertEquals(
                expectedAction,
                AppKeyboardShortcuts.resolveAction(event),
                "Key code $keyCode with Meta should resolve to $expectedAction"
            )
        }
    }

    @Test
    fun testShortcutsRequireCtrlOrMeta() {
        // 无修饰键时严禁触发
        val eventWithoutModifier = createComposeKeyEvent(keyCode = AwtKeyEvent.VK_1, isCtrl = false, isMeta = false)
        assertNull(AppKeyboardShortcuts.resolveAction(eventWithoutModifier))

        val eventBWithoutModifier = createComposeKeyEvent(keyCode = AwtKeyEvent.VK_B, isCtrl = false, isMeta = false)
        assertNull(AppKeyboardShortcuts.resolveAction(eventBWithoutModifier))

        val eventRWithoutModifier = createComposeKeyEvent(keyCode = AwtKeyEvent.VK_R, isCtrl = false, isMeta = false)
        assertNull(AppKeyboardShortcuts.resolveAction(eventRWithoutModifier))
    }

    @Test
    fun testShortcutsOnlyTriggerOnKeyDown() {
        // KeyUp 事件不触发快捷键
        val keyUpEvent = createComposeKeyEvent(keyCode = AwtKeyEvent.VK_1, isCtrl = true, isKeyDown = false)
        assertNull(AppKeyboardShortcuts.resolveAction(keyUpEvent))
    }

    @Test
    fun testUnmappedKeysReturnNull() {
        val eventA = createComposeKeyEvent(keyCode = AwtKeyEvent.VK_A, isCtrl = true)
        assertNull(AppKeyboardShortcuts.resolveAction(eventA))

        val eventEnter = createComposeKeyEvent(keyCode = AwtKeyEvent.VK_ENTER, isCtrl = true)
        assertNull(AppKeyboardShortcuts.resolveAction(eventEnter))
    }

    @Test
    fun testHandleKeyEventDispatchesCorrectly() {
        var selectedTab: NavTab? = null
        var sidebarToggled = false
        var refreshTriggered = false

        val handle: (KeyEvent) -> Boolean = { event ->
            AppKeyboardShortcuts.handleKeyEvent(
                keyEvent = event,
                onSelectTab = { selectedTab = it },
                onToggleSidebar = { sidebarToggled = true },
                onRefreshAll = { refreshTriggered = true }
            )
        }

        // 1. 测试切 Tab (NavTab.ACCOUNTS)
        val event2 = createComposeKeyEvent(keyCode = AwtKeyEvent.VK_2, isCtrl = true)
        assertTrue(handle(event2))
        assertEquals(NavTab.ACCOUNTS, selectedTab)

        // 2. 测试切设置 (Key.Comma)
        val eventComma = createComposeKeyEvent(keyCode = AwtKeyEvent.VK_COMMA, isMeta = true)
        assertTrue(handle(eventComma))
        assertEquals(NavTab.SETTINGS, selectedTab)

        // 3. 测试切换侧边栏 (Key.B)
        val eventB = createComposeKeyEvent(keyCode = AwtKeyEvent.VK_B, isCtrl = true)
        assertTrue(handle(eventB))
        assertTrue(sidebarToggled)

        // 4. 测试全局刷新 (Key.R)
        val eventR = createComposeKeyEvent(keyCode = AwtKeyEvent.VK_R, isCtrl = true)
        assertTrue(handle(eventR))
        assertTrue(refreshTriggered)

        // 5. 测试未映射键返回 false 且无副作用
        selectedTab = null
        sidebarToggled = false
        refreshTriggered = false
        val eventX = createComposeKeyEvent(keyCode = AwtKeyEvent.VK_X, isCtrl = true)
        assertFalse(handle(eventX))
        assertNull(selectedTab)
        assertFalse(sidebarToggled)
        assertFalse(refreshTriggered)
    }

    @Test
    fun testAltModifierBlocksShortcuts() {
        // 关键防御：Alt 键（如 Windows 下 AltGr 组合键）被按下时，严禁误触发全局快捷键
        val eventWithAltAndCtrl = createComposeKeyEvent(keyCode = AwtKeyEvent.VK_2, isCtrl = true, isAlt = true)
        assertNull(AppKeyboardShortcuts.resolveAction(eventWithAltAndCtrl), "Ctrl+Alt 组合键（或 AltGr）严禁误触发快捷键")

        val eventWithAltAndMeta = createComposeKeyEvent(keyCode = AwtKeyEvent.VK_R, isMeta = true, isAlt = true)
        assertNull(AppKeyboardShortcuts.resolveAction(eventWithAltAndMeta), "Meta+Alt 组合键严禁误触发快捷键")
    }

    @OptIn(androidx.compose.ui.ExperimentalComposeUiApi::class)
    @Test
    fun testRootSurfaceFocusReceivesKeyEventsInComposeScene() {
        var intercepted = false
        val scene = androidx.compose.ui.ImageComposeScene(width = 800, height = 600)
        try {
            val rootFocusRequester = FocusRequester()
            scene.setContent {
                androidx.compose.material3.Surface(
                    modifier = Modifier
                        .focusRequester(rootFocusRequester)
                        .focusable()
                        .onPreviewKeyEvent { event: KeyEvent ->
                            intercepted = AppKeyboardShortcuts.handleKeyEvent(
                                keyEvent = event,
                                onSelectTab = {},
                                onToggleSidebar = {},
                                onRefreshAll = {}
                            )
                            intercepted
                        }
                ) {
                }
            }
            rootFocusRequester.requestFocus()
            val event = createComposeKeyEvent(keyCode = AwtKeyEvent.VK_1, isCtrl = true)
            scene.sendKeyEvent(event)
            assertTrue(intercepted, "Root Surface onPreviewKeyEvent must intercept key event when root surface is focused")
        } finally {
            scene.close()
        }
    }

    @OptIn(androidx.compose.ui.ExperimentalComposeUiApi::class)
    @Test
    fun testOnPreviewKeyEventInComposeSceneWithChildFocus() {
        var intercepted = false
        val scene = androidx.compose.ui.ImageComposeScene(width = 800, height = 600)
        try {
            val childFocusRequester = FocusRequester()
            scene.setContent {
                androidx.compose.material3.Surface(
                    modifier = Modifier
                        .onPreviewKeyEvent { event: KeyEvent ->
                            intercepted = AppKeyboardShortcuts.handleKeyEvent(
                                keyEvent = event,
                                onSelectTab = {},
                                onToggleSidebar = {},
                                onRefreshAll = {}
                            )
                            intercepted
                        }
                ) {
                    androidx.compose.foundation.layout.Box(
                        modifier = Modifier
                            .focusRequester(childFocusRequester)
                            .focusable()
                    )
                }
            }
            childFocusRequester.requestFocus()
            val event = createComposeKeyEvent(keyCode = AwtKeyEvent.VK_2, isCtrl = true)
            scene.sendKeyEvent(event)
            assertTrue(intercepted, "Root Surface onPreviewKeyEvent must intercept key events when child is focused")
        } finally {
            scene.close()
        }
    }
}
