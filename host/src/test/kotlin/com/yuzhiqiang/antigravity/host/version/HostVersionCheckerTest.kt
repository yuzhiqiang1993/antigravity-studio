package com.yuzhiqiang.antigravity.host.version

import com.yuzhiqiang.antigravity.domain.model.update.SemVer
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import kotlin.test.*

class HostVersionCheckerTest {

    @BeforeTest
    fun setUp() {
        HostVersionChecker.clearCache()
        HostVersionChecker.httpFetcher = null
    }

    @AfterTest
    fun tearDown() {
        HostVersionChecker.clearCache()
        HostVersionChecker.httpFetcher = null
    }

    @Test
    fun testCheckCliFromManifestDetectsUpdate() = runBlocking {
        HostVersionChecker.httpFetcher = { url, _, _, _ ->
            when {
                url.contains("manifests/") -> """
                    {
                      "version": "1.2.9",
                      "url": "https://storage.googleapis.com/.../cli.tar.gz",
                      "sha512": "abc123"
                    }
                """.trimIndent()
                else -> throw IllegalStateException("Unexpected url: $url")
            }
        }

        val info = HostVersionChecker.checkSingle("cli", "1.2.7", force = true)
        assertEquals("cli", info.hostKey)
        assertEquals("1.2.7", info.currentVersion)
        assertEquals("1.2.9", info.latestVersion)
        assertTrue(info.hasUpdate)
        assertEquals("https://antigravity.google/download#antigravity-cli", info.releaseUrl)
    }

    @Test
    fun testCheckCliRootFallbackWhenManifestFails() = runBlocking {
        HostVersionChecker.httpFetcher = { url, _, _, _ ->
            when {
                url.contains("manifests/") -> throw IllegalStateException("Manifest 404")
                url.contains("antigravity-cli-auto-updater") -> "Antigravity CLI auto updater is running! Stable Version: 1.2.9. Rolled out to 100%"
                else -> throw IllegalStateException("Unexpected url: $url")
            }
        }

        val info = HostVersionChecker.checkSingle("cli", "1.2.9", force = true)
        assertEquals("cli", info.hostKey)
        assertEquals("1.2.9", info.currentVersion)
        assertEquals("1.2.9", info.latestVersion)
        assertFalse(info.hasUpdate)
    }

    @Test
    fun testCheckAppOfficialUpdaterDetectsGradualRolloutVersion() = runBlocking {
        HostVersionChecker.httpFetcher = { url, _, _, _ ->
            when {
                url.contains("antigravity-hub-auto-updater") -> "Antigravity Hub auto updater is running. Stable Version: 2.16.0. Rolled out to 10%"
                else -> throw IllegalStateException("Unexpected url: $url")
            }
        }

        val info = HostVersionChecker.checkSingle("app", "2.15.1", force = true)
        assertEquals("app", info.hostKey)
        assertEquals("2.15.1", info.currentVersion)
        assertEquals("2.16.0", info.latestVersion)
        assertTrue(info.hasUpdate)
        assertEquals(10, info.rolloutPercent)
        assertTrue(info.isStagedRollout)
        assertEquals("https://antigravity.google/download#antigravity-2", info.releaseUrl)
    }

    @Test
    fun testCheckIdeOfficialUpdaterUpToDate() = runBlocking {
        HostVersionChecker.httpFetcher = { url, _, _, _ ->
            when {
                url.contains("antigravity-ide-auto-updater") -> "Antigravity IDE Auto updater is running. Stable Version: 2.5.5. Rolled out to 100%"
                else -> throw IllegalStateException("Unexpected url: $url")
            }
        }

        val info = HostVersionChecker.checkSingle("ide", "2.5.5", force = true)
        assertEquals("ide", info.hostKey)
        assertEquals("2.5.5", info.currentVersion)
        assertEquals("2.5.5", info.latestVersion)
        assertEquals(100, info.rolloutPercent)
        assertFalse(info.isStagedRollout)
        assertFalse(info.hasUpdate)
    }

    @Test
    fun testCheckExtensionFromVsMarketplace() = runBlocking {
        HostVersionChecker.httpFetcher = { url, method, _, _ ->
            when {
                url.contains("marketplace.visualstudio.com") && method == "POST" -> """
                    {
                      "results": [
                        {
                          "extensions": [
                            {
                              "extensionName": "google-antigravity",
                              "versions": [
                                { "version": "1.4.0" }
                              ]
                            }
                          ]
                        }
                      ]
                    }
                """.trimIndent()
                else -> throw IllegalStateException("Unexpected url: $url")
            }
        }

        val info = HostVersionChecker.checkSingle("extension", "1.3.0", force = true)
        assertEquals("extension", info.hostKey)
        assertEquals("1.3.0", info.currentVersion)
        assertEquals("1.4.0", info.latestVersion)
        assertTrue(info.hasUpdate)
        assertTrue(info.releaseUrl?.contains("marketplace.visualstudio.com") == true)
    }

    @Test
    fun testFallbackToHomebrewWhenOfficialFails() = runBlocking {
        HostVersionChecker.httpFetcher = { url, _, _, _ ->
            when {
                url.contains("antigravity-hub-auto-updater") -> throw IllegalStateException("Network Timeout")
                url.contains("formulae.brew.sh/api/cask/antigravity.json") -> """
                    {
                      "token": "antigravity",
                      "version": "2.15.1,5880727900913664",
                      "homepage": "https://antigravity.google/product/antigravity-2"
                    }
                """.trimIndent()
                else -> throw IllegalStateException("Unexpected url: $url")
            }
        }

        val info = HostVersionChecker.checkSingle("app", "2.14.0", force = true)
        assertEquals("app", info.hostKey)
        assertEquals("2.14.0", info.currentVersion)
        assertEquals("2.15.1", info.latestVersion)
        assertTrue(info.hasUpdate)
    }

    @Test
    fun testNetworkErrorDoesNotPolluteLongCache() = runBlocking {
        var callCount = 0
        HostVersionChecker.httpFetcher = { _, _, _, _ ->
            callCount++
            throw IllegalStateException("Connection Refused")
        }

        // 第一次检测：发生异常，返回空 latestVersion
        val info1 = HostVersionChecker.checkVersion("ide", "2.5.5", force = false)
        assertNull(info1.latestVersion)
        assertTrue(callCount > 0)

        val recordedCallsAfterFirst = callCount

        // 第二次检测：由于没有有效版本，缓存未写入，即使 force=false 也应当再次发起请求
        val info2 = HostVersionChecker.checkVersion("ide", "2.5.5", force = false)
        assertNull(info2.latestVersion)
        assertTrue(callCount > recordedCallsAfterFirst, "失败请求不应当被缓存 6 小时，第二次非强制检测应重新尝试")
    }

    @Test
    fun testCheckAllAsyncParallelAndFlowUpdate() = runBlocking {
        HostVersionChecker.httpFetcher = { url, _, _, _ ->
            when {
                url.contains("antigravity-hub-auto-updater") -> "Antigravity Hub auto updater is running. Stable Version: 2.16.0. Rolled out to 10%"
                url.contains("antigravity-ide-auto-updater") -> "Antigravity IDE Auto updater is running. Stable Version: 2.5.5. Rolled out to 100%"
                url.contains("manifests/") -> """{"version": "1.2.9"}"""
                url.contains("marketplace.visualstudio.com") -> """{"results":[{"extensions":[{"versions":[{"version":"1.4.0"}]}]}]}"""
                else -> ""
            }
        }

        val versions = mapOf(
            "ide" to "2.5.5",
            "app" to "2.15.1",
            "cli" to "1.2.7",
            "extension" to "1.4.0"
        )

        val job = HostVersionChecker.checkAllAsync(CoroutineScope(Dispatchers.IO), versions, force = true)
        job.join()

        val state = HostVersionChecker.versionUpdates.value
        assertEquals(4, state.size)
        assertEquals("1.2.9", state["cli"]?.latestVersion)
        assertTrue(state["cli"]?.hasUpdate == true)
        assertEquals("2.16.0", state["app"]?.latestVersion)
        assertTrue(state["app"]?.hasUpdate == true)
        assertEquals("2.5.5", state["ide"]?.latestVersion)
        assertFalse(state["ide"]?.hasUpdate == true)
        assertEquals("1.4.0", state["extension"]?.latestVersion)
        assertFalse(state["extension"]?.hasUpdate == true)
    }

    @Test
    fun testLiveNetworkCheckDirectFromOfficial() = runBlocking {
        org.junit.Assume.assumeTrue("真实网络联调需手动启用", System.getProperty("studio.test.liveNetwork") == "true")
        HostVersionChecker.httpFetcher = null // 真实网络请求
        val versions = mapOf(
            "ide" to "2.5.5",
            "app" to "2.15.1",
            "cli" to "1.2.7",
            "extension" to "1.4.0"
        )
        val job = HostVersionChecker.checkAllAsync(CoroutineScope(Dispatchers.IO), versions, force = true)
        job.join()

        val state = HostVersionChecker.versionUpdates.value
        println("=== 实测官方最新版本检测结果 ===")
        state.forEach { (k, info) ->
            println("宿主: $k | 当前: ${info.currentVersion} | 官方最新: ${info.latestVersion} | 检测出更新: ${info.hasUpdate} | 官网链接: ${info.releaseUrl}")
        }
        assertNotNull(state["cli"]?.latestVersion)
        assertTrue(SemVer.isNewer(state["cli"]?.latestVersion ?: "", "1.2.7"))
        assertTrue(state["cli"]?.hasUpdate == true)

        assertNotNull(state["app"]?.latestVersion)
        assertTrue(SemVer.isNewer(state["app"]?.latestVersion ?: "", "2.15.1"))
        assertTrue(state["app"]?.hasUpdate == true)

        assertNotNull(state["ide"]?.latestVersion)
        assertNotNull(state["extension"]?.latestVersion)
        assertTrue(state["extension"]?.hasUpdate == true)
    }
}
