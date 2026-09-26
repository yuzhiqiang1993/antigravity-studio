package com.yuzhiqiang.antigravity.host

import com.yuzhiqiang.antigravity.host.app.AppHostManager
import com.yuzhiqiang.antigravity.host.cli.CliHostManager
import com.yuzhiqiang.antigravity.host.ide.IdeHostManager
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull

class HostInspectDesktopTest {

    @Test
    fun testHostInspectDoesNotCrash() = HostTestEnvironment().use { environment ->
        val missingInstallation = environment.root.resolve("missing-host").absolutePath
        val ideStatus = IdeHostManager.inspect(8080, customInstallation = environment.root.absolutePath)
        assertNotNull(ideStatus)

        val appStatus = AppHostManager.inspect(8080, customInstallation = missingInstallation)
        assertNotNull(appStatus)
        assertFalse(appStatus.isInstalled)

        val isWindows = System.getProperty("os.name", "").lowercase().contains("win")
        val cliExecutable = if (isWindows) {
            environment.root.resolve("agy.cmd").apply {
                writeText("@echo 1.0.0\r\n")
            }
        } else {
            environment.root.resolve("agy").apply {
                writeText("#!/bin/sh\nprintf '1.0.0\\n'\n")
                setExecutable(true)
            }
        }
        val cliStatus = CliHostManager.inspect(8080, customInstallation = cliExecutable.absolutePath)
        assertNotNull(cliStatus)
        assertEquals("1.0.0", cliStatus.version)
        assertEquals(0, environment.environmentWrites)
        assertEquals(0, environment.environmentClears)
    }
}
