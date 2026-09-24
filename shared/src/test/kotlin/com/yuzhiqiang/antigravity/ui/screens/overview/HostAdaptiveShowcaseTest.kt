package com.yuzhiqiang.antigravity.ui.screens.overview

import com.yuzhiqiang.antigravity.host.model.HostType
import com.yuzhiqiang.antigravity.ui.components.BadgeTone
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class HostAdaptiveShowcaseTest {

    private fun createDummyCard(
        title: String,
        hostType: HostType,
        isInstalled: Boolean,
        isRunning: Boolean = false,
        isProxyActive: Boolean = false,
        actionLabel: String? = null
    ): HostCardData {
        return HostCardData(
            title = title,
            hostType = hostType,
            statusLabel = if (isRunning) "Running" else if (isInstalled) "Installed" else "Not Detected",
            statusTone = if (isRunning) BadgeTone.SUCCESS else if (isInstalled) BadgeTone.INFO else BadgeTone.NEUTRAL,
            desc = "desc",
            isProxyActive = isProxyActive,
            isInstalled = isInstalled,
            integrationDetail = "integration detail",
            onToggle = {},
            actionLabel = actionLabel,
            onRefresh = {}
        )
    }

    @Test
    fun testSingleInstalledHostFocus() {
        val cards = listOf(
            createDummyCard("VS Code", HostType.EXTENSION, isInstalled = true, isRunning = true, isProxyActive = true),
            createDummyCard("App", HostType.APP, isInstalled = false),
            createDummyCard("IDE", HostType.IDE, isInstalled = false),
            createDummyCard("CLI", HostType.CLI, isInstalled = false)
        )

        val installedHosts = cards.filter { it.isInstalled }
        val availableHosts = cards.filter { !it.isInstalled }

        assertEquals(1, installedHosts.size, "Single-host user should have exactly 1 installed host")
        assertEquals("VS Code", installedHosts.first().title)
        assertEquals(3, availableHosts.size, "Uninstalled hosts should be collected for discovery")
    }

    @Test
    fun testMultiInstalledHostsClusteringAndSorting() {
        val cards = listOf(
            createDummyCard("IDE", HostType.IDE, isInstalled = true, isRunning = false, isProxyActive = false),
            createDummyCard("VS Code", HostType.EXTENSION, isInstalled = true, isRunning = true, isProxyActive = true, actionLabel = "Restart"),
            createDummyCard("App", HostType.APP, isInstalled = false),
            createDummyCard("CLI", HostType.CLI, isInstalled = false)
        )

        val installedHosts = cards.filter { it.isInstalled }.sortedWith(
            compareByDescending<HostCardData> { it.isProxyActive }
                .thenByDescending { it.actionLabel == "Restart" }
        )
        val availableHosts = cards.filter { !it.isInstalled }

        assertEquals(2, installedHosts.size)
        assertEquals("VS Code", installedHosts.first().title, "Active proxy host must be sorted first")
        assertEquals("IDE", installedHosts[1].title)
        assertEquals(2, availableHosts.size, "Remaining 2 hosts should be placed in collapsible discovery section")
    }

    @Test
    fun testZeroInstalledHostsFallback() {
        val cards = listOf(
            createDummyCard("VS Code", HostType.EXTENSION, isInstalled = false),
            createDummyCard("App", HostType.APP, isInstalled = false),
            createDummyCard("IDE", HostType.IDE, isInstalled = false),
            createDummyCard("CLI", HostType.CLI, isInstalled = false)
        )

        val installedHosts = cards.filter { it.isInstalled }
        val availableHosts = cards.filter { !it.isInstalled }

        assertTrue(installedHosts.isEmpty(), "Zero-host environment should have empty installedHosts")
        assertEquals(4, availableHosts.size)
    }

    @Test
    fun testFullInstalledHosts() {
        val cards = listOf(
            createDummyCard("IDE", HostType.IDE, isInstalled = true, isRunning = false, isProxyActive = false),
            createDummyCard("VS Code", HostType.EXTENSION, isInstalled = true, isRunning = true, isProxyActive = true, actionLabel = "Restart"),
            createDummyCard("App", HostType.APP, isInstalled = true, isRunning = true, isProxyActive = true),
            createDummyCard("CLI", HostType.CLI, isInstalled = true, isRunning = false, isProxyActive = false)
        )

        val installedHosts = cards.filter { it.isInstalled }.sortedWith(
            compareByDescending<HostCardData> { it.isProxyActive }
                .thenByDescending { it.actionLabel == "Restart" }
        )
        val availableHosts = cards.filter { !it.isInstalled }

        assertEquals(4, installedHosts.size)
        assertTrue(availableHosts.isEmpty())
        assertTrue(installedHosts[0].isProxyActive)
        assertTrue(installedHosts[1].isProxyActive)
    }

    @Test
    fun testHostOfficialUrls() {
        assertEquals("https://antigravity.google/product/antigravity-ide", HostType.IDE.officialUrl)
        assertEquals("https://antigravity.google/product/antigravity-2", HostType.APP.officialUrl)
        assertEquals("https://antigravity.google", HostType.CLI.officialUrl)
        assertEquals("https://marketplace.visualstudio.com/items?itemName=google.google-antigravity", HostType.EXTENSION.officialUrl)

        val cardWithCustomUrl = createDummyCard("Custom IDE", HostType.IDE, isInstalled = true).copy(
            officialUrl = "https://custom.ide.url"
        )
        val resolvedUrl = cardWithCustomUrl.officialUrl ?: cardWithCustomUrl.hostType?.officialUrl
        assertEquals("https://custom.ide.url", resolvedUrl)

        val cardDefault = createDummyCard("Default CLI", HostType.CLI, isInstalled = true)
        val defaultUrl = cardDefault.officialUrl ?: cardDefault.hostType?.officialUrl
        assertEquals("https://antigravity.google", defaultUrl)
    }
}
