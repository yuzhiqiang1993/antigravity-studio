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
    fun appUserAgentTakesPrecedenceOverVsCodeSessionHistory() {
        // 当客户端明确使用 Antigravity 2.0 (hub/app) 发起请求时，即便会话曾在 VS Code 创建，也必须识别为 Antigravity 2.0
        val source = ClientSourceDetector.detect(
            explicitClient = null,
            userAgent = "antigravity/hub/2.15.0 (aidev_client; os_type=darwin; arch=arm64)",
            sessionId = "108e25e4-0847-4d65-afdc-eef890af033e"
        )

        assertEquals(ClientSourceDetector.CLIENT_APP, source)
    }
}


