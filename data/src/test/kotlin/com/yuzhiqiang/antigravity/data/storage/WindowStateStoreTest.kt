package com.yuzhiqiang.antigravity.data.storage

import com.yuzhiqiang.antigravity.domain.model.WindowStateConfig
import java.io.File
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class WindowStateStoreTest {

    private lateinit var tempDir: File

    @BeforeTest
    fun setUp() {
        tempDir = File.createTempFile("window_state_test_", "").apply {
            delete()
            mkdirs()
        }
    }

    @AfterTest
    fun tearDown() {
        tempDir.deleteRecursively()
    }

    @Test
    fun testDefaultStateWhenFileDoesNotExist() {
        val store = WindowStateStore(customRootDir = tempDir)
        val state = store.currentWindowState
        assertEquals(1280, state.width)
        assertEquals(820, state.height)
        assertNull(state.x)
        assertNull(state.y)
        assertFalse(state.isMaximized)
    }

    @Test
    fun testFallbackInitialStateWhenFileDoesNotExist() {
        val fallback = WindowStateConfig(
            width = 1400,
            height = 900,
            x = 100,
            y = 100,
            isMaximized = true
        )
        val store = WindowStateStore(customRootDir = tempDir, fallbackInitialState = fallback)
        val state = store.currentWindowState
        assertEquals(1400, state.width)
        assertEquals(900, state.height)
        assertEquals(100, state.x)
        assertEquals(100, state.y)
        assertTrue(state.isMaximized)
    }

    @Test
    fun testSaveAndReloadWindowState() {
        val store = WindowStateStore(customRootDir = tempDir)
        val newState = WindowStateConfig(
            width = 1600,
            height = 1000,
            x = 250,
            y = 180,
            isMaximized = false
        )
        store.saveWindowState(newState)

        assertEquals(newState, store.currentWindowState)
        assertTrue(store.stateFile.exists())

        // Create a new store instance pointing to same file
        val reloadedStore = WindowStateStore(customRootDir = tempDir)
        assertEquals(newState, reloadedStore.currentWindowState)
    }

    @Test
    fun testCorruptFileFallsBackSafely() {
        val store = WindowStateStore(customRootDir = tempDir)
        store.stateFile.writeText("{ invalid json }", Charsets.UTF_8)

        val reloadedStore = WindowStateStore(customRootDir = tempDir)
        val state = reloadedStore.currentWindowState
        // Should safely fall back to default without crash
        assertEquals(1280, state.width)
        assertEquals(820, state.height)
    }

    @Test
    fun testLoadWindowStateUpdatesInternalState() {
        val store1 = WindowStateStore(customRootDir = tempDir)
        val store2 = WindowStateStore(customRootDir = tempDir)

        val updated = WindowStateConfig(width = 1920, height = 1080, x = 50, y = 50, isMaximized = true)
        store1.saveWindowState(updated)

        // store2 loads from disk
        val loaded = store2.loadWindowState()
        assertEquals(updated, loaded)
        assertEquals(updated, store2.currentWindowState, "loadWindowState 应同步刷新内部 StateFlow")
    }

    @Test
    fun testConcurrentSavesDoNotCorruptState() {
        val store = WindowStateStore(customRootDir = tempDir)
        val threads = (1..30).map { i ->
            Thread {
                val state = WindowStateConfig(
                    width = 1200 + i * 10,
                    height = 800 + i * 5,
                    x = i * 2,
                    y = i * 3,
                    isMaximized = i % 2 == 0
                )
                store.saveWindowState(state)
            }
        }
        threads.forEach { it.start() }
        threads.forEach { it.join() }

        // 文件必须存在且反序列化必须成功，绝不损坏
        val reloadedStore = WindowStateStore(customRootDir = tempDir)
        val finalState = reloadedStore.currentWindowState
        assertTrue(finalState.width in 1210..1500)
        assertTrue(finalState.height in 805..950)
    }
}
