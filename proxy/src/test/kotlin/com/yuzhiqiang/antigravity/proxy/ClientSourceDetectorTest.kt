package com.yuzhiqiang.antigravity.proxy

import com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.runBlocking
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertFalse

class ClientSourceDetectorTest {

    @Test
    fun explicitClientTokenBoundariesAndPrioritiesRemainStable() {
        val cases = listOf(
            "Antigravity CLI" to ClientSourceDetector.CLIENT_CLI,
            "Antigravity Desktop" to ClientSourceDetector.CLIENT_APP,
            "IntelliJ IDEA" to ClientSourceDetector.CLIENT_JETBRAINS,
            "VS Code" to ClientSourceDetector.CLIENT_VSCODE,
            "my-vscode-client" to ClientSourceDetector.CLIENT_VSCODE,
            "customvscodeclient" to ClientSourceDetector.CLIENT_VSCODE,
            "visual_studio_code" to ClientSourceDetector.CLIENT_VSCODE,
            "  PYCHARM  " to ClientSourceDetector.CLIENT_JETBRAINS,
            "my-zed-client" to ClientSourceDetector.CLIENT_ZED,
            "Xcode extension" to ClientSourceDetector.CLIENT_XCODE,
            "plugin cli app ide" to ClientSourceDetector.CLIENT_PLUGIN,
            "jetbrains ide app cli" to ClientSourceDetector.CLIENT_JETBRAINS,
            "zed xcode ide app cli" to ClientSourceDetector.CLIENT_ZED,
            "xcode ide app cli" to ClientSourceDetector.CLIENT_XCODE,
            "ide app cli" to ClientSourceDetector.CLIENT_IDE,
            "app cli" to ClientSourceDetector.CLIENT_APP,
            "cli cockpit" to ClientSourceDetector.CLIENT_PLUGIN,
            "IDE vscode" to ClientSourceDetector.CLIENT_VSCODE,
            "my_ide/client" to ClientSourceDetector.CLIENT_IDE,
            "ide2" to "ide2",
            "ideal" to "ideal",
            "zedify" to "zedify",
            "terminally" to "terminally",
            "company-client/1.0" to "company-client/1.0",
            "客户端-IDE" to ClientSourceDetector.CLIENT_IDE,
            "中文客户端" to "中文客户端"
        )
        for ((client, expected) in cases) {
            assertEquals(expected, ClientSourceDetector.detect(client, "antigravity/cli/1.0"), client)
        }
    }

    @Test
    fun refreshingExistingSessionAtCapacityPreservesOtherKnownSources() {
        ClientSourceDetector.clearSessionCache()
        try {
            repeat(2048) { ClientSourceDetector.rememberSessionSource("session-$it", ClientSourceDetector.CLIENT_CLI) }
            ClientSourceDetector.rememberSessionSource(" SESSION-0 ", ClientSourceDetector.CLIENT_VSCODE)
            assertEquals(ClientSourceDetector.CLIENT_VSCODE, ClientSourceDetector.getSessionSource("session-0"))
            for (index in 1 until 2048) {
                assertEquals(ClientSourceDetector.CLIENT_CLI, ClientSourceDetector.getSessionSource("session-$index"))
                assertFalse(ClientSourceDetector.needsAsyncPortResolution(null, ClientSourceDetector.CLIENT_APP, "session-$index"))
            }
        } finally {
            ClientSourceDetector.clearSessionCache()
        }
    }

    @Test
    fun concurrentRefreshesAtCapacityKeepAllSessionsResolvable(): Unit = runBlocking {
        ClientSourceDetector.clearSessionCache()
        try {
            repeat(2048) { ClientSourceDetector.rememberSessionSource("session-$it", ClientSourceDetector.CLIENT_CLI) }
            (0 until 8).map { worker ->
                async(Dispatchers.Default) {
                    repeat(256) { index ->
                        ClientSourceDetector.rememberSessionSource("session-${worker * 256 + index}", ClientSourceDetector.CLIENT_VSCODE)
                    }
                }
            }.awaitAll()
            repeat(2048) {
                assertEquals(ClientSourceDetector.CLIENT_VSCODE, ClientSourceDetector.getSessionSource("session-$it"))
            }
        } finally {
            ClientSourceDetector.clearSessionCache()
        }
    }

    @Test
    fun newSessionsAtCapacityStillEvictAndUnknownSourcesNeverReplaceKnownOnes() {
        ClientSourceDetector.clearSessionCache()
        try {
            repeat(2048) { ClientSourceDetector.rememberSessionSource("session-$it", ClientSourceDetector.CLIENT_CLI) }
            ClientSourceDetector.rememberSessionSource("new-session", ClientSourceDetector.CLIENT_VSCODE)
            assertEquals(1792, (0 until 2048).count { ClientSourceDetector.getSessionSource("session-$it") != null })
            ClientSourceDetector.rememberSessionSource("NEW-SESSION", ClientSourceDetector.CLIENT_UNKNOWN)
            ClientSourceDetector.rememberSessionSource("new-session", "")
            assertEquals(ClientSourceDetector.CLIENT_VSCODE, ClientSourceDetector.getSessionSource("new-session"))
            assertNull(ClientSourceDetector.getSessionSource("missing-session"))
        } finally {
            ClientSourceDetector.clearSessionCache()
        }
    }

    @Test
    fun detectsCliFromActualAntigravityCliUserAgent() {
        val source = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "antigravity/cli/1.1.21 (aidev_client; os_type=darwin; arch=arm64)"
        )

        assertEquals(ClientSourceDetector.CLIENT_CLI, source)
    }

    @Test
    fun detectsAppFromHubSubclientUserAgent() {
        val source = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "antigravity/hub/2.11.0 (aidev_client; os_type=darwin; arch=arm64)"
        )

        assertEquals(ClientSourceDetector.CLIENT_APP, source)
    }

    @Test
    fun detectsIdeFromIdeSubclientUserAgent() {
        val source = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "antigravity/ide/1.107.0 (aidev_client; os_type=darwin; arch=arm64)"
        )

        assertEquals(ClientSourceDetector.CLIENT_IDE, source)
    }

    @Test
    fun explicitClientTakesPriorityOverUserAgent() {
        val source = ClientSourceDetector.detect(
            explicitClient = "Antigravity App",
            userAgent = "antigravity/ide/1.107.0"
        )

        assertEquals(ClientSourceDetector.CLIENT_APP, source)
    }

    @Test
    fun detectsIdeFromOfficialNodeJsClientUserAgent() {
        val source = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "antigravity/2.5.5 darwin/arm64 google-api-nodejs-client/10.3.0"
        )

        assertEquals(ClientSourceDetector.CLIENT_IDE, source)
    }

    @Test
    fun genericUnknownClientIsPreserved() {
        val source = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "antigravity/2.11.0 (unsupported_tool)"
        )

        assertEquals("antigravity/2.11.0", source)
    }




    @Test
    fun genericHttpClientIsNotMisclassifiedAsAntigravityCli() {
        val source = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "curl/8.7.1"
        )

        assertEquals("curl/8.7.1", source)
    }

    @Test
    fun missingEvidenceReturnsUnknownClient() {
        val source = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = null
        )

        assertEquals(ClientSourceDetector.CLIENT_UNKNOWN, source)
    }

    @Test
    fun customExplicitClientNameIsPreserved() {
        val source = ClientSourceDetector.detect(
            explicitClient = "My Integration",
            userAgent = "antigravity/ide/1.107.0"
        )

        assertEquals("My Integration", source)
    }

    @Test
    fun detectsPluginFromExplicitClientHeader() {
        val fromStandardKebab = ClientSourceDetector.detect(
            explicitClient = "cockpit-plugin",
            userAgent = "antigravity/ide/2.5.5 (aidev_client; os_type=darwin; arch=arm64)"
        )
        val fromCockpitPlugin = ClientSourceDetector.detect(
            explicitClient = "Cockpit Plugin",
            userAgent = "antigravity/ide/2.5.5 (aidev_client; os_type=darwin; arch=arm64)"
        )
        val fromCockpit = ClientSourceDetector.detect(
            explicitClient = "Cockpit",
            userAgent = "antigravity/ide/2.5.5 (aidev_client; os_type=darwin; arch=arm64)"
        )
        val fromPlugin = ClientSourceDetector.detect(
            explicitClient = "plugin",
            userAgent = null
        )

        assertEquals(ClientSourceDetector.CLIENT_PLUGIN, fromStandardKebab)
        assertEquals(ClientSourceDetector.CLIENT_PLUGIN, fromCockpitPlugin)
        assertEquals(ClientSourceDetector.CLIENT_PLUGIN, fromCockpit)
        assertEquals(ClientSourceDetector.CLIENT_PLUGIN, fromPlugin)
    }



    @Test
    fun detectsPluginFromCockpitUserAgent() {
        val source = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "antigravity/cockpit/1.3.11 (aidev_client; os_type=darwin; arch=arm64)"
        )

        assertEquals(ClientSourceDetector.CLIENT_PLUGIN, source)
    }

    @Test
    fun detectsVsCodeFromExplicitClientHeader() {
        val fromTitleCase = ClientSourceDetector.detect(
            explicitClient = "VS Code",
            userAgent = "antigravity/hub/2.11.0"
        )
        val fromLowerCase = ClientSourceDetector.detect(
            explicitClient = "vscode",
            userAgent = null
        )

        assertEquals(ClientSourceDetector.CLIENT_VSCODE, fromTitleCase)
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, fromLowerCase)
    }

    @Test
    fun detectsVsCodeFromUserAgent() {
        val source = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "antigravity/vscode/1.0.0 (darwin; arm64)"
        )

        assertEquals(ClientSourceDetector.CLIENT_VSCODE, source)
    }

    @Test
    fun portClassificationTakesPrecedenceOverVsCodeSessionHistory() {
        com.yuzhiqiang.antigravity.proxy.activity.PortHostTracker.registerPort(63679, ClientSourceDetector.CLIENT_APP)
        val source = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "antigravity/hub/2.15.0 (aidev_client; os_type=darwin; arch=arm64)",
            sessionId = "108e25e4-0847-4d65-afdc-eef890af033e",
            remotePort = 63679
        )
        assertEquals(ClientSourceDetector.CLIENT_APP, source)
    }

    @Test
    fun detectsVsCodeViaPortTrackingEvenWithHubUserAgent() {
        com.yuzhiqiang.antigravity.proxy.activity.PortHostTracker.registerPort(63722, ClientSourceDetector.CLIENT_VSCODE)
        val source = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "antigravity/hub/2.15.0 (aidev_client; os_type=darwin; arch=arm64)",
            sessionId = null,
            remotePort = 63722
        )
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, source)
    }

    @Test
    fun fallsBackToVsCodeWhenSessionBelongsToVsCodeWithoutPort() {
        val originalChecker = ClientSourceDetector.vsCodeSessionChecker
        try {
            ClientSourceDetector.vsCodeSessionChecker = { it == "108e25e4-0847-4d65-afdc-eef890af033e" }
            val source = ClientSourceDetector.detect(
                explicitClient = null,
                userAgent = "antigravity/hub/2.15.0 (aidev_client; os_type=darwin; arch=arm64)",
                sessionId = "108e25e4-0847-4d65-afdc-eef890af033e"
            )
            assertEquals(ClientSourceDetector.CLIENT_VSCODE, source)
        } finally {
            ClientSourceDetector.vsCodeSessionChecker = originalChecker
        }
    }

    @Test
    fun detectsAppFromHubUserAgentWhenNotVsCodeSession() {
        val source = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "antigravity/hub/2.15.0 (aidev_client; os_type=darwin; arch=arm64)",
            sessionId = "non-vscode-session-id"
        )
        assertEquals(ClientSourceDetector.CLIENT_APP, source)
    }

    @Test
    fun detectsMultiHostFromUserAgentOrExplicitHeader() {
        // JetBrains
        val jetbrainsUa = ClientSourceDetector.detect(null, "antigravity-jetbrains-plugin/1.0.0")
        val jetbrainsHeader = ClientSourceDetector.detect("IntelliJ IDEA", null)
        assertEquals(ClientSourceDetector.CLIENT_JETBRAINS, jetbrainsUa)
        assertEquals(ClientSourceDetector.CLIENT_JETBRAINS, jetbrainsHeader)

        // Zed
        val zedUa = ClientSourceDetector.detect(null, "zed-editor/0.150.0")
        val zedHeader = ClientSourceDetector.detect("zed", null)
        assertEquals(ClientSourceDetector.CLIENT_ZED, zedUa)
        assertEquals(ClientSourceDetector.CLIENT_ZED, zedHeader)

        // Xcode
        val xcodeUa = ClientSourceDetector.detect(null, "xcode-extension/16.0")
        val xcodeHeader = ClientSourceDetector.detect("xcode", null)
        assertEquals(ClientSourceDetector.CLIENT_XCODE, xcodeUa)
        assertEquals(ClientSourceDetector.CLIENT_XCODE, xcodeHeader)
    }

    @Test
    fun testSessionStickyCacheEnsuresConsistentSource() {
        ClientSourceDetector.clearSessionCache()
        val testSessionId = "sticky-session-12345"

        // 1. 初次请求：通过端口反查识别为 VS Code
        com.yuzhiqiang.antigravity.proxy.activity.PortHostTracker.registerPort(55667, ClientSourceDetector.CLIENT_VSCODE)
        val firstResult = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "antigravity/hub/2.15.0 (aidev_client; os_type=darwin; arch=arm64)",
            sessionId = testSessionId,
            remotePort = 55667
        )
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, firstResult)

        // 2. 后续请求：即使 remotePort 丢失（如传入 0 或 null，或者连接已关闭），凭借 session 粘性缓存必须依然稳固返回 VS Code，绝不能跳变！
        val subsequentResult = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "antigravity/hub/2.15.0 (aidev_client; os_type=darwin; arch=arm64)",
            sessionId = testSessionId,
            remotePort = 0
        )
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, subsequentResult, "同一会话后续请求即使无端口反查，也必须稳固保持 VS Code 宿主来源")
    }

    @Test
    fun ambiguousHubFallbackDoesNotPoisonSessionCacheBeforePortScan() {
        ClientSourceDetector.clearSessionCache()
        com.yuzhiqiang.antigravity.proxy.activity.PortHostTracker.clearCache()
        val testSessionId = "unresolved-session-888"

        // 初次请求：端口尚未反查（缓存中无端口信息），命中歧义 UA
        val initialResult = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "antigravity/hub/2.15.0 (aidev_client; os_type=darwin; arch=arm64)",
            sessionId = testSessionId,
            remotePort = 59999
        )
        // 兜底返回 CLIENT_APP，但不能污染 sessionSourceCache！
        assertEquals(ClientSourceDetector.CLIENT_APP, initialResult)
        assertNull(ClientSourceDetector.getSessionSource(testSessionId), "歧义 UA 兜底推断不应提前固化写入 session 缓存")

        // 端口反查完成后注册实际客户端
        com.yuzhiqiang.antigravity.proxy.activity.PortHostTracker.registerPort(59999, ClientSourceDetector.CLIENT_VSCODE)

        // 后续调用：端口命中，并且会写入 session 缓存
        val resolvedResult = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "antigravity/hub/2.15.0 (aidev_client; os_type=darwin; arch=arm64)",
            sessionId = testSessionId,
            remotePort = 59999
        )
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, resolvedResult)
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, ClientSourceDetector.getSessionSource(testSessionId))
    }

    @Test
    fun registerAsyncPortResolutionUpdatesLogAndSessionInPlace() {
        ClientSourceDetector.clearSessionCache()
        com.yuzhiqiang.antigravity.proxy.activity.PortHostTracker.clearCache()
        val testSessionId = "async-update-session-999"

        val logId = com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder.startActivity(
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            clientSource = ClientSourceDetector.CLIENT_APP,
            providerName = "test",
            isOfficialPassthrough = true,
            sessionId = testSessionId
        )

        // 注册待反查端口
        ClientSourceDetector.registerAsyncPortResolution(
            remotePort = 58888,
            sessionId = testSessionId,
            logId = logId
        )

        // 模拟后台反查出真实进程并登记
        com.yuzhiqiang.antigravity.proxy.activity.PortHostTracker.registerPort(58888, ClientSourceDetector.CLIENT_VSCODE)

        // 验证 session 缓存与 ActivityLog 均被原位更新为 VS Code
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, ClientSourceDetector.getSessionSource(testSessionId))
        val updatedLog = com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder.logs.value.first { it.id == logId }
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, updatedLog.clientSource)
    }

    @Test
    fun caseInsensitiveAmbiguousHubFallbackDoesNotPoisonSessionCache() {
        ClientSourceDetector.clearSessionCache()
        com.yuzhiqiang.antigravity.proxy.activity.PortHostTracker.clearCache()
        val testSessionId = "case-insensitive-session-123"

        // 大小写混合的 Hub UA
        val initialResult = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "Antigravity/Hub/2.15.0 (aidev_client; os_type=darwin; arch=arm64)",
            sessionId = testSessionId,
            remotePort = 59998
        )
        assertEquals(ClientSourceDetector.CLIENT_APP, initialResult)
        assertNull(ClientSourceDetector.getSessionSource(testSessionId), "大小写混合的 Hub UA 兜底推断绝不能提前污染 session 缓存")
    }

    @Test
    fun antigravityappUaDoesNotPoisonSessionCache() {
        ClientSourceDetector.clearSessionCache()
        com.yuzhiqiang.antigravity.proxy.activity.PortHostTracker.clearCache()
        val testSessionId = "antigravityapp-session-456"

        val initialResult = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "antigravityapp/2.0 (aidev_client)",
            sessionId = testSessionId,
            remotePort = 59997
        )
        assertEquals(ClientSourceDetector.CLIENT_APP, initialResult)
        assertNull(ClientSourceDetector.getSessionSource(testSessionId), "antigravityapp UA 兜底推断绝不能提前污染 session 缓存")
    }

    @Test
    fun needsAsyncPortResolutionSkipsUnambiguousAndCachedClients() {
        ClientSourceDetector.clearSessionCache()

        // 1. 明确身份的客户端无需触发后台 lsof 端口扫描
        kotlin.test.assertFalse(
            ClientSourceDetector.needsAsyncPortResolution(null, ClientSourceDetector.CLIENT_IDE, "sess-1")
        )
        kotlin.test.assertFalse(
            ClientSourceDetector.needsAsyncPortResolution(null, ClientSourceDetector.CLIENT_CLI, "sess-1")
        )
        kotlin.test.assertFalse(
            ClientSourceDetector.needsAsyncPortResolution(null, ClientSourceDetector.CLIENT_PLUGIN, "sess-1")
        )
        kotlin.test.assertFalse(
            ClientSourceDetector.needsAsyncPortResolution(null, ClientSourceDetector.CLIENT_VSCODE, "sess-1")
        )
        kotlin.test.assertFalse(
            ClientSourceDetector.needsAsyncPortResolution("Antigravity App", ClientSourceDetector.CLIENT_APP, "sess-1")
        )

        // 2. 歧义 Hub UA 初次兜底为 CLIENT_APP 且未命中会话缓存时，需要异步反查端口
        kotlin.test.assertTrue(
            ClientSourceDetector.needsAsyncPortResolution(null, ClientSourceDetector.CLIENT_APP, "sess-ambiguous")
        )

        // 3. 一旦会话缓存已确认真实来源，后续同会话请求不再触发端口扫描
        ClientSourceDetector.rememberSessionSource("sess-ambiguous", ClientSourceDetector.CLIENT_APP)
        kotlin.test.assertFalse(
            ClientSourceDetector.needsAsyncPortResolution(null, ClientSourceDetector.CLIENT_APP, "sess-ambiguous")
        )
    }
}


