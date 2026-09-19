package com.yuzhiqiang.antigravity.proxy

import com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector
import com.yuzhiqiang.antigravity.proxy.activity.PortHostTracker
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class PortHostTrackerTest {

    @BeforeTest
    fun setUp() {
        PortHostTracker.clearCache()
    }

    @AfterTest
    fun tearDown() {
        PortHostTracker.clearCache()
        PortHostTracker.commandRunner = null
    }

    @Test
    fun classifiesProcessCommandLineAccurately() {
        // 1. VS Code 扩展 (agy --hub)
        val vsCodeCmd = "/Users/test/.gemini/bin/agy --hub --hub-port=53378 --app_data_dir=antigravity"
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, PortHostTracker.classifyProcess(vsCodeCmd, "agy"))

        // 2. Antigravity 2.0 (桌面端)
        val appCmd = "/Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone --subclient_type hub"
        assertEquals(ClientSourceDetector.CLIENT_APP, PortHostTracker.classifyProcess(appCmd, "language_server"))

        // 3. Antigravity IDE
        val ideCmd = "/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity"
        assertEquals(ClientSourceDetector.CLIENT_IDE, PortHostTracker.classifyProcess(ideCmd, "Antigravity"))

        // 4. JetBrains 系列
        val ideaCmd = "/Applications/IntelliJ IDEA.app/Contents/jbr/Contents/Home/bin/java -classpath ... com.intellij.idea.Main"
        assertEquals(ClientSourceDetector.CLIENT_JETBRAINS, PortHostTracker.classifyProcess(ideaCmd, "java"))
        val pycharmCmd = "/Users/test/Library/Application Support/JetBrains/PyCharm2026.1/acp-agents/antigravity-acp/server"
        assertEquals(ClientSourceDetector.CLIENT_JETBRAINS, PortHostTracker.classifyProcess(pycharmCmd, "server"))

        // 5. Zed
        val zedCmd = "/Applications/Zed.app/Contents/MacOS/zed"
        assertEquals(ClientSourceDetector.CLIENT_ZED, PortHostTracker.classifyProcess(zedCmd, "zed"))

        // 6. Xcode
        val xcodeCmd = "/Applications/Xcode.app/Contents/Developer/usr/bin/xcodebuild"
        assertEquals(ClientSourceDetector.CLIENT_XCODE, PortHostTracker.classifyProcess(xcodeCmd, "xcodebuild"))

        // 7. 独立 CLI
        val cliCmd = "/usr/local/bin/agy --help"
        assertEquals(ClientSourceDetector.CLIENT_CLI, PortHostTracker.classifyProcess(cliCmd, "agy"))
    }

    @Test
    fun parsesLsofOutputCorrectly() {
        val lsofLines = listOf(
            "COMMAND     PID       USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME",
            "language_ 96130 yuzhiqiang  197u  IPv4 0x1a86e5a332bea49d      0t0  TCP 127.0.0.1:63679->127.0.0.1:8331 (ESTABLISHED)",
            "agy       96717 yuzhiqiang  216u  IPv4  0x69f6f539f54ead7      0t0  TCP 127.0.0.1:63722->127.0.0.1:8331 (ESTABLISHED)",
            "java      98817 yuzhiqiang  140u  IPv6 0x9a965e2039de13e9      0t0  TCP 127.0.0.1:8331->127.0.0.1:63679 (ESTABLISHED)"
        )

        val parsed = PortHostTracker.parseLsofOutput(lsofLines, proxyPort = 8331)
        assertEquals(2, parsed.size)
        assertEquals("language_" to "96130", parsed[63679])
        assertEquals("agy" to "96717", parsed[63722])
    }

    @Test
    fun resolvesClientFromRegisteredPortWithZeroLatency() {
        PortHostTracker.registerPort(port = 63722, clientName = ClientSourceDetector.CLIENT_VSCODE, pid = "96717")
        PortHostTracker.registerPort(port = 63679, clientName = ClientSourceDetector.CLIENT_APP, pid = "96130")

        assertEquals(ClientSourceDetector.CLIENT_VSCODE, PortHostTracker.resolveClient(63722))
        assertEquals(ClientSourceDetector.CLIENT_APP, PortHostTracker.resolveClient(63679))
        assertNull(PortHostTracker.resolveClient(12345))
    }

    @Test
    fun resolvesClientViaMockedCommandRunner() {
        PortHostTracker.commandRunner = { cmd ->
            if (cmd.any { it.contains("-iTCP:8331") }) {
                listOf(
                    "COMMAND     PID       USER   FD   TYPE   DEVICE SIZE/OFF NODE NAME",
                    "agy       96717 yuzhiqiang  216u  IPv4  0x...  0t0  TCP 127.0.0.1:63722->127.0.0.1:8331 (ESTABLISHED)"
                )
            } else if (cmd.contains("ps")) {
                listOf(
                    "96717 /Users/fixture/.gemini/bin/agy --hub --hub-port=53378 --app_data_dir=antigravity"
                )
            } else emptyList()
        }

        val resolved = PortHostTracker.resolveClient(63722, proxyPort = 8331)
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, resolved)
    }
}

