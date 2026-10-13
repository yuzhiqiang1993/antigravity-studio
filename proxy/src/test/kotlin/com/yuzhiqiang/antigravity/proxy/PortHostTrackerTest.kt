package com.yuzhiqiang.antigravity.proxy

import com.yuzhiqiang.antigravity.contracts.port.PortProcessProbe
import com.yuzhiqiang.antigravity.domain.model.host.PortProcessOwner
import com.yuzhiqiang.antigravity.domain.model.host.ProcessCommandInfo
import com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector
import com.yuzhiqiang.antigravity.proxy.activity.PortHostTracker
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class PortHostTrackerTest {
    private lateinit var previousProbe: PortProcessProbe
    private lateinit var probe: FakePortProcessProbe

    private class FakePortProcessProbe : PortProcessProbe {
        var connectionReader: (Int) -> Map<Int, PortProcessOwner> = { emptyMap() }
        var processReader: (String) -> ProcessCommandInfo? = { null }
        var commandReader: (List<String>) -> Map<String, ProcessCommandInfo> = { emptyMap() }
        override fun connections(proxyPort: Int) = connectionReader(proxyPort)
        override fun processInfo(pid: String) = processReader(pid)
        override fun commandInfo(pids: List<String>) = commandReader(pids)
    }


    private var previousProxyPort: Int = 8321

    @BeforeTest
    fun setUp() {
        previousProxyPort = PortHostTracker.currentProxyPort
        PortHostTracker.currentProxyPort = 8321
        previousProbe = PortHostTracker.processProbe
        probe = FakePortProcessProbe()
        PortHostTracker.processProbe = probe
        PortHostTracker.clearCache()
    }

    @AfterTest
    fun tearDown() {
        PortHostTracker.clearCache()
        PortHostTracker.processProbe = previousProbe
        PortHostTracker.currentProxyPort = previousProxyPort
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
    fun classifiesWindowsProcessesAccuratelyWithParentCommand() {
        // Windows 下 tasklist 只能拿到映像名 "agy.exe"，但父进程为 "Code.exe" 时精准识别为 VS Code 扩展
        assertEquals(
            ClientSourceDetector.CLIENT_VSCODE,
            PortHostTracker.classifyProcess(
                commandLine = "agy.exe",
                commandName = "agy.exe",
                parentCommandName = "Code.exe"
            )
        )

        // 父进程为 "Antigravity IDE.exe" 时精准识别为 IDE
        assertEquals(
            ClientSourceDetector.CLIENT_IDE,
            PortHostTracker.classifyProcess(
                commandLine = "agy.exe",
                commandName = "agy.exe",
                parentCommandName = "Antigravity IDE.exe"
            )
        )

        // 父进程为终端 powershell / cmd 时识别为 CLI
        assertEquals(
            ClientSourceDetector.CLIENT_CLI,
            PortHostTracker.classifyProcess(
                commandLine = "agy.exe",
                commandName = "agy.exe",
                parentCommandName = "powershell.exe"
            )
        )
    }

    @Test
    fun resolvesClientFromRegisteredPortWithZeroLatency() {
        PortHostTracker.registerPort(port = 63722, clientName = ClientSourceDetector.CLIENT_VSCODE, pid = "96717")
        PortHostTracker.registerPort(port = 63679, clientName = ClientSourceDetector.CLIENT_APP, pid = "96130")

        assertEquals(ClientSourceDetector.CLIENT_VSCODE, PortHostTracker.resolveClient(63722))
        assertEquals(ClientSourceDetector.CLIENT_APP, PortHostTracker.resolveClient(63679))
        assertNull(PortHostTracker.resolveClient(12345, synchronous = true))
    }

    @Test
    fun resolvesClientViaInjectedProcessProbe() {
        probe.connectionReader = { mapOf(63722 to PortProcessOwner("96717", "agy")) }
        probe.commandReader = { pids ->
            assertEquals(listOf("96717"), pids)
            mapOf("96717" to ProcessCommandInfo(commandLine = "/Users/test/.gemini/bin/agy --hub --hub-port=53378 --app_data_dir=antigravity"))
        }
        val resolved = PortHostTracker.resolveClient(63722, proxyPort = 8331, synchronous = true)
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, resolved)
    }

    @Test
    fun resolvesVsCodeWithIdeCockpitWorkspaceDirectoryViaProbe() {
        probe.connectionReader = { mapOf(63722 to PortProcessOwner("96717", "agy")) }
        probe.commandReader = {
            mapOf("96717" to ProcessCommandInfo(commandLine = "/Users/test/.gemini/bin/agy --hub --hub-port=51830 --app_data_dir=antigravity --add-dir=/workspace/agy-cockpit/antigravity-ide-cockpit"))
        }
        val resolved = PortHostTracker.resolveClient(63722, proxyPort = 8331, synchronous = true)
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, resolved)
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
        var scanCount = 0
        probe.connectionReader = {
            scanCount++
            mapOf(44444 to PortProcessOwner("99999", "unknown_proc"))
        }

        // 第一次扫描记录未知结果，后续请求直接命中缓存。
        val first = PortHostTracker.resolveClient(44444, proxyPort = 8331, synchronous = true)
        assertEquals(ClientSourceDetector.CLIENT_UNKNOWN, first)
        assertEquals(1, scanCount)
        val second = PortHostTracker.resolveClient(44444, proxyPort = 8331, synchronous = true)
        assertEquals(ClientSourceDetector.CLIENT_UNKNOWN, second)
        assertEquals(1, scanCount, "命中 UNKNOWN 缓存后不应重复采集连接表")
    }

    @Test
    fun dynamicProxyPortDefaultsTo8321AndTracksRunningServer() {
        assertEquals(8321, PortHostTracker.currentProxyPort)
        var requestedPort = 0
        probe.connectionReader = {
            requestedPort = it
            emptyMap()
        }
        try {
            PortHostTracker.currentProxyPort = 24321
            PortHostTracker.resolveClient(51111, synchronous = true)
            assertEquals(24321, requestedPort, "PortHostTracker 应使用当前动态配置的代理端口")
        } finally {
            PortHostTracker.currentProxyPort = 8321
        }
    }

    @Test
    fun portListenersCleansUpOnUnknownToPreventMemoryLeak() {
        probe.connectionReader = { mapOf(45555 to PortProcessOwner("88888", "unknown_proc")) }
        var callbackInvoked = false
        PortHostTracker.registerPortListener(45555) { callbackInvoked = true }
        PortHostTracker.scanAndRefreshPorts(proxyPort = 8321)

        // 未知客户端不触发回调，但必须清除监听器，防止后续误触发。
        assertEquals(false, callbackInvoked)
        PortHostTracker.registerPort(45555, ClientSourceDetector.CLIENT_VSCODE)
        assertEquals(false, callbackInvoked, "未知客户端扫描后监听器必须已被清理移除")
    }

    @Test
    fun resolvesFromProcessInfoAndReusesPidCacheAcrossConnections() {
        var processReads = 0
        var fallbackReads = 0
        probe.connectionReader = {
            mapOf(63722 to PortProcessOwner("96717", "agy"), 63723 to PortProcessOwner("96717", "agy"))
        }
        probe.processReader = {
            processReads++
            ProcessCommandInfo(commandName = "/usr/bin/agy", arguments = listOf("--hub", "--hub-port=1234"))
        }
        probe.commandReader = { fallbackReads++; emptyMap() }
        PortHostTracker.scanAndRefreshPorts(8331)
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, PortHostTracker.getClientFast(63722))
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, PortHostTracker.getClientFast(63723))
        PortHostTracker.scanAndRefreshPorts(8331)
        assertEquals(1, processReads, "同 PID 的多连接与连续快照应复用进程缓存")
        assertEquals(0, fallbackReads, "已识别的进程不应触发命令行回退")
    }

    @Test
    fun incompleteAgyProcessInfoFallsBackBeforeCliClassification() {
        probe.connectionReader = { mapOf(63722 to PortProcessOwner("96717", "agy")) }
        probe.processReader = { ProcessCommandInfo(commandName = "/usr/bin/agy") }
        var fallbackReads = 0
        probe.commandReader = {
            fallbackReads++
            mapOf("96717" to ProcessCommandInfo(commandLine = "/usr/bin/agy --hub-port=1234"))
        }
        assertEquals(ClientSourceDetector.CLIENT_VSCODE, PortHostTracker.resolveClient(63722, synchronous = true))
        assertEquals(1, fallbackReads)
    }

    @Test
    fun unknownProcessResultIsCachedAcrossDifferentConnections() {
        var connectionPort = 63722
        var fallbackReads = 0
        probe.connectionReader = { mapOf(connectionPort to PortProcessOwner("96717", "netstat")) }
        probe.commandReader = {
            fallbackReads++
            mapOf("96717" to ProcessCommandInfo())
        }
        assertEquals(ClientSourceDetector.CLIENT_UNKNOWN, PortHostTracker.resolveClient(connectionPort, synchronous = true))
        connectionPort++
        assertEquals(ClientSourceDetector.CLIENT_UNKNOWN, PortHostTracker.resolveClient(connectionPort, synchronous = true))
        assertEquals(1, fallbackReads, "缺少进程信息也应缓存，防止同一 PID 持续回退查询")
    }

    @Test
    fun absentHostWiringUsesNoIoContractAndKeepsRegisteredValues() {
        PortHostTracker.processProbe = PortProcessProbe.NO_OP
        assertNull(PortHostTracker.resolveClient(63722, synchronous = true))
        PortHostTracker.registerPort(63723, ClientSourceDetector.CLIENT_APP)
        assertEquals(ClientSourceDetector.CLIENT_APP, PortHostTracker.resolveClient(63723, synchronous = true))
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

    @Test
    fun closeResetsCacheAndProbeAndCancelsJobs() {
        PortHostTracker.registerPort(port = 8080, clientName = "VS Code")
        assertEquals("VS Code", PortHostTracker.getClientFast(8080))

        PortHostTracker.close()

        assertNull(PortHostTracker.getClientFast(8080))
        assertEquals(PortProcessProbe.NO_OP, PortHostTracker.processProbe)
    }

    @Test
    fun concurrentRequestsThrottleProcessProbeInScanWindow() {
        var connectionScans = 0
        probe.connectionReader = {
            connectionScans++
            mapOf(60001 to PortProcessOwner("1111", "agy"))
        }

        // 模拟并发连续收到 20 个不同临时端口请求
        for (port in 60001..60020) {
            PortHostTracker.resolveClient(port, synchronous = false)
        }

        Thread.sleep(150)
        // 5秒窗口内无论并发多大，命令探针执行次数收敛到至多 1 次
        assertEquals(1, connectionScans, "5秒节流窗口内并发请求不应重复派生系统进程探针")
    }
}
