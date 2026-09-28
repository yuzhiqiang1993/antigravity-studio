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

        // 1.1 VS Code 扩展打开包含 "antigravity-ide" 的工作区项目目录（坚决防范误判为 Antigravity IDE）
        val vsCodeWithIdeDirCmd = "/Users/fixture/.gemini/bin/agy --hub --hub-port=51830 --app_data_dir=antigravity --csrf_token=abc-123 --add-dir=/Users/fixture/workspace/personal/agy-cockpit/antigravity-ide-cockpit"
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, PortHostTracker.classifyProcess(vsCodeWithIdeDirCmd, "agy"))

        // 1.2 VS Code 扩展打开包含 "intellij" 或 "zed" 等其他宿主关键字的项目目录
        val vsCodeWithOtherHostsCmd = "/Users/test/.gemini/bin/agy --hub --hub-port=53378 --add-dir=/workspace/my-intellij-plugin --add-dir=/workspace/zed-extension"
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, PortHostTracker.classifyProcess(vsCodeWithOtherHostsCmd, "agy"))

        // 2. Antigravity 2.0 (桌面端)
        val appCmd = "/Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone --subclient_type hub"
        assertEquals(ClientSourceDetector.CLIENT_APP, PortHostTracker.classifyProcess(appCmd, "language_server"))

        // 3. Antigravity IDE
        val ideCmd = "/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity"
        assertEquals(ClientSourceDetector.CLIENT_IDE, PortHostTracker.classifyProcess(ideCmd, "Antigravity"))

        // 4. JetBrains 系列
        val ideaCmd = "/Applications/IntelliJ IDEA.app/Contents/jbr/Contents/Home/bin/java -classpath ... com.intellij.idea.Main"
        val pycharmCmd = "/Applications/PyCharm.app/Contents/MacOS/pycharm"
        assertEquals(ClientSourceDetector.CLIENT_JETBRAINS, PortHostTracker.classifyProcess(pycharmCmd, "pycharm"))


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

    @Test
    fun resolvesVsCodeWithIdeCockpitWorkspaceDirectoryViaCommandRunner() {
        PortHostTracker.commandRunner = { cmd ->
            if (cmd.any { it.contains("-iTCP:8331") }) {
                listOf(
                    "COMMAND     PID       USER   FD   TYPE   DEVICE SIZE/OFF NODE NAME",
                    "agy       96717 yuzhiqiang  216u  IPv4  0x...  0t0  TCP 127.0.0.1:63722->127.0.0.1:8331 (ESTABLISHED)"
                )
            } else if (cmd.contains("ps")) {
                listOf(
                    "96717 /Users/fixture/.gemini/bin/agy --hub --hub-port=51830 --app_data_dir=antigravity --add-dir=/Users/fixture/workspace/personal/agy-cockpit/antigravity-ide-cockpit"
                )
            } else emptyList()
        }

        val resolved = PortHostTracker.resolveClient(63722, proxyPort = 8331)
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, resolved)
    }

    @Test
    fun parsesWindowsNetstatOutputCorrectly() {
        val netstatLines = listOf(
            "Active Connections",
            "  Proto  Local Address          Foreign Address        State           PID",
            "  TCP    127.0.0.1:63722        127.0.0.1:8331         ESTABLISHED     96717",
            "  TCP    127.0.0.1:63679        127.0.0.1:8331         ESTABLISHED     96130",
            "  TCP    127.0.0.1:8331         127.0.0.1:63722        ESTABLISHED     8888"
        )
        val parsed = PortHostTracker.parseWindowsNetstatOutput(netstatLines, proxyPort = 8331)
        assertEquals(2, parsed.size)
        assertEquals("netstat" to "96717", parsed[63722])
        assertEquals("netstat" to "96130", parsed[63679])
    }

    @Test
    fun classifiesWindowsProcessNamesAccurately() {
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, PortHostTracker.classifyProcess("Code.exe", "Code.exe"))
        assertEquals(ClientSourceDetector.CLIENT_APP, PortHostTracker.classifyProcess("C:\\Users\\test\\AppData\\Local\\Programs\\Antigravity\\antigravity.exe", "antigravity.exe"))
        assertEquals(ClientSourceDetector.CLIENT_JETBRAINS, PortHostTracker.classifyProcess("idea64.exe", "idea64.exe"))
        assertEquals(ClientSourceDetector.CLIENT_ZED, PortHostTracker.classifyProcess("zed.exe", "zed.exe"))
        assertEquals(ClientSourceDetector.CLIENT_CLI, PortHostTracker.classifyProcess("agy.exe", "agy.exe"))
    }

    @Test
    fun notifiesPortListenerOnResolution() {
        var notifiedClient: String? = null
        PortHostTracker.registerPortListener(55555) { client ->
            notifiedClient = client
        }
        assertNull(notifiedClient)

        // 显式注册端口触发通知
        PortHostTracker.registerPort(55555, ClientSourceDetector.CLIENT_VSCODE, "12345")
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, notifiedClient)
    }

    @Test
    fun cachesUnknownPortToPreventScanStorm() {
        var lsofCount = 0
        PortHostTracker.commandRunner = { cmd ->
            if (cmd.any { it.contains("-iTCP:8331") || it.contains("netstat") }) {
                lsofCount++
                listOf(
                    "COMMAND     PID       USER   FD   TYPE   DEVICE SIZE/OFF NODE NAME",
                    "unknown_proc 99999 test  216u  IPv4  0x...  0t0  TCP 127.0.0.1:44444->127.0.0.1:8331 (ESTABLISHED)"
                )
            } else emptyList()
        }

        // 第一次扫描：未命中，执行系统端口查询命令
        val first = PortHostTracker.resolveClient(44444, proxyPort = 8331, synchronous = true)
        assertEquals(ClientSourceDetector.CLIENT_UNKNOWN, first)
        assertEquals(1, lsofCount)

        // 第二次请求：命中 UNKNOWN 缓存，不应重复触发扫描命令
        val second = PortHostTracker.resolveClient(44444, proxyPort = 8331, synchronous = true)
        assertEquals(ClientSourceDetector.CLIENT_UNKNOWN, second)
        assertEquals(1, lsofCount, "命中了 UNKNOWN 缓存后不应重复调用底层端口扫描命令")
    }

    @Test
    fun dynamicProxyPortDefaultsTo8321AndTracksRunningServer() {
        PortHostTracker.clearCache()
        assertEquals(8321, PortHostTracker.currentProxyPort)

        var requestedPort = 0
        PortHostTracker.commandRunner = { cmd ->
            val lsofPart = cmd.firstOrNull { it.startsWith("-iTCP:") }
            if (lsofPart != null) {
                requestedPort = lsofPart.removePrefix("-iTCP:").toInt()
            }
            emptyList()
        }

        try {
            PortHostTracker.currentProxyPort = 24321
            PortHostTracker.resolveClient(51111, synchronous = true)
            assertEquals(24321, requestedPort, "PortHostTracker 应使用当前动态配置的代理端口")
        } finally {
            PortHostTracker.currentProxyPort = 8321
            PortHostTracker.commandRunner = null
        }
    }

    @Test
    fun portListenersCleansUpOnUnknownToPreventMemoryLeak() {
        PortHostTracker.clearCache()
        PortHostTracker.commandRunner = { cmd ->
            if (cmd.any { it.contains("lsof") || it.contains("netstat") }) {
                listOf(
                    "COMMAND     PID       USER   FD   TYPE   DEVICE SIZE/OFF NODE NAME",
                    "unknown_proc 88888 test  216u  IPv4  0x...  0t0  TCP 127.0.0.1:45555->127.0.0.1:8321 (ESTABLISHED)"
                )
            } else emptyList()
        }

        var callbackInvoked = false
        PortHostTracker.registerPortListener(45555) {
            callbackInvoked = true
        }

        // 执行扫描
        PortHostTracker.scanAndRefreshPorts(proxyPort = 8321)

        // 未知客户端不触发回调，但必须从 portListeners 中被清除，防止内存泄漏
        assertEquals(false, callbackInvoked)
        // 验证 registerPort 时该端口对应的监听器已不存在
        PortHostTracker.registerPort(45555, ClientSourceDetector.CLIENT_VSCODE)
        assertEquals(false, callbackInvoked, "未知客户端扫描后监听器必须已被清理移除，不再残留触发")
    }

    @Test
    fun boundedCachePrunesExpiredAndLimitsSize() {
        val now = System.currentTimeMillis()
        // 注册 2500 个端口条目
        for (i in 1..2500) {
            PortHostTracker.registerPort(port = i, clientName = "TestClient_$i")
        }
        PortHostTracker.pruneCaches(now)
        // 验证条目数不会无限增长，被限制在 MAX_CACHE_ENTRIES
        var liveCount = 0
        for (i in 1..2500) {
            if (PortHostTracker.getClientFast(i) != null) {
                liveCount++
            }
        }
        assertEquals(PortHostTracker.MAX_CACHE_ENTRIES, liveCount)

        // 验证过期清理
        PortHostTracker.pruneCaches(now + PortHostTracker.PORT_CACHE_TTL_MS + 1000L)
        var remainingCount = 0
        for (i in 1..2500) {
            if (PortHostTracker.getClientFast(i) != null) {
                remainingCount++
            }
        }
        assertEquals(0, remainingCount)
    }
}


