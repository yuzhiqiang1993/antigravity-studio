package com.yuzhiqiang.antigravity.core.platform

import org.junit.Test
import java.io.File
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class AppDataPathsTest {

    @Test
    fun testRootDirContainsCorrectAppName() {
        val root = AppDataPaths.rootDir()
        assertTrue(root.absolutePath.contains("Antigravity Studio"), "根目录必须为统一的 Antigravity Studio：${root.absolutePath}")
    }

    @Test
    fun testResolveReturnsChildFile() {
        val file = AppDataPaths.resolve(AppDataPaths.CONFIG_FILE_NAME)
        assertEquals(File(AppDataPaths.rootDir(), AppDataPaths.CONFIG_FILE_NAME), file)
    }

    @Test
    fun testCustomRootDirTakesPrecedence() {
        val customDir = File("/tmp/custom-test-dir")
        val configFile = AppDataPaths.configFile(customDir)
        assertEquals(File(customDir, AppDataPaths.CONFIG_FILE_NAME), configFile)

        val windowStateFile = AppDataPaths.windowStateFile(customDir)
        assertEquals(File(customDir, AppDataPaths.WINDOW_STATE_FILE_NAME), windowStateFile)
    }
}
