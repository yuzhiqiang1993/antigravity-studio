package com.yuzhiqiang.antigravity.proxy

import com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector
import kotlin.test.Test
import kotlin.test.assertEquals

class ClientSourceDetectorTest {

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
        val source = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "antigravity/hub/2.15.0 (aidev_client; os_type=darwin; arch=arm64)",
            sessionId = "108e25e4-0847-4d65-afdc-eef890af033e"
        )
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, source)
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
}


