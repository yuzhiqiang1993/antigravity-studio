package com.yuzhiqiang.antigravity.proxy.activity

import com.yuzhiqiang.antigravity.logging.AppLog
import java.io.File
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

/**
 * 本地 TCP Socket 临时端口与发起客户端（宿主）拓扑追踪器。
 * 针对本地回环代理（127.0.0.1:8331），利用操作系统 TCP 连接表反查发起端真实进程（PID / 可执行文件路径 / 父进程），
 * 彻底解决官方 User-Agent 均携带 "antigravity/hub/" 导致无法在 HTTP 报文层区分 VS Code 与 Antigravity 2.0 的物理限制，
 * 并前瞻性纳管 JetBrains 系列、Zed、Xcode 等多宿主生态。
 */
object PortHostTracker {

    private const val TAG = "Proxy/PortHostTracker"
    const val PORT_CACHE_TTL_MS = 30_000L
    const val PID_CACHE_TTL_MS = 60_000L

    data class HostClientInfo(
        val clientName: String,
        val pid: String? = null,
        val timestamp: Long = System.currentTimeMillis()
    )

    private val portCache = ConcurrentHashMap<Int, HostClientInfo>()
    private val pidInfoCache = ConcurrentHashMap<String, Pair<String, Long>>()
    private val scanLock = java.util.concurrent.locks.ReentrantLock()

    /** 允许单元测试注入模拟命令执行器 */
    @Volatile
    internal var commandRunner: ((List<String>) -> List<String>)? = null

    /**
     * 根据客户端临时端口反查所属宿主客户端名称。
     * @param remotePort 客户端发起请求时的 Socket 临时端口 (call.request.local.remotePort)
     * @param proxyPort 本地代理监听端口 (默认 8331)
     * @return 识别出的有效宿主标识 (如 "VS Code", "Antigravity 2.0", "JetBrains" 等)，未命中或反查失败时返回 null
     */
    fun resolveClient(remotePort: Int, proxyPort: Int = 8331): String? {
        if (remotePort <= 0) return null

        val now = System.currentTimeMillis()

        // 1. 优先内存快查询（0ms 稳态性能）
        portCache[remotePort]?.let { info ->
            if (now - info.timestamp < PORT_CACHE_TTL_MS) {
                return info.clientName
            } else {
                portCache.remove(remotePort, info)
            }
        }

        // 2. 未命中时触发并发快照扫描（允许并发请求短暂停留等待复用扫描结果）
        triggerPortScan(proxyPort, remotePort)

        // 3. 扫描后再次检查缓存
        return portCache[remotePort]?.takeIf { now - it.timestamp < PORT_CACHE_TTL_MS }?.clientName
    }

    /**
     * 显式注册已知端口映射（用于测试注入或连接事件感知）
     */
    fun registerPort(port: Int, clientName: String, pid: String? = null) {
        portCache[port] = HostClientInfo(clientName = clientName, pid = pid)
    }

    /**
     * 清理所有缓存（主要用于测试复位）
     */
    fun clearCache() {
        portCache.clear()
        pidInfoCache.clear()
    }

    /**
     * 触发端口反查扫描（利用带超时的锁协同，避免并发风暴并确保并发请求能够获取最新快照）
     */
    private fun triggerPortScan(proxyPort: Int, remotePort: Int) {
        val now = System.currentTimeMillis()
        if (portCache[remotePort]?.let { now - it.timestamp < PORT_CACHE_TTL_MS } == true) {
            return
        }

        val acquired = try {
            scanLock.tryLock(200, TimeUnit.MILLISECONDS)
        } catch (_: InterruptedException) {
            false
        }

        if (acquired) {
            try {
                // 获取锁后进行双重检查
                if (portCache[remotePort]?.let { System.currentTimeMillis() - it.timestamp < PORT_CACHE_TTL_MS } == true) {
                    return
                }
                scanAndRefreshPorts(proxyPort)
            } catch (e: Throwable) {
                AppLog.d(TAG) { "端口反查扫描异常: ${e.message}" }
            } finally {
                scanLock.unlock()
            }
        }
    }

    /**
     * 执行系统级快照扫描并刷新 portCache
     */
    internal fun scanAndRefreshPorts(proxyPort: Int) {
        val osName = System.getProperty("os.name", "").lowercase()
        val lines = when {
            osName.contains("mac") || osName.contains("linux") -> {
                val lsofBin = listOf("/usr/sbin/lsof", "/usr/bin/lsof", "lsof").firstOrNull { File(it).exists() } ?: "lsof"
                runCommand(listOf(lsofBin, "-nP", "-iTCP:$proxyPort", "-sTCP:ESTABLISHED"))
            }
            osName.contains("win") -> {
                runCommand(listOf("cmd.exe", "/c", "netstat -ano -p tcp | findstr :$proxyPort"))
            }
            else -> emptyList()
        }

        if (lines.isEmpty()) return

        val parsedEntries = if (osName.contains("win")) {
            parseWindowsNetstatOutput(lines, proxyPort)
        } else {
            parseLsofOutput(lines, proxyPort)
        }

        if (parsedEntries.isEmpty()) return

        // 批量收集需要反查命令行的 PID
        val now = System.currentTimeMillis()
        val neededPids = parsedEntries.values.map { it.second }.distinct().filter { pid ->
            val cached = pidInfoCache[pid]
            cached == null || (now - cached.second >= PID_CACHE_TTL_MS)
        }

        if (neededPids.isNotEmpty()) {
            resolvePidsBatch(neededPids)
        }

        // 将解析结果组装并写入 portCache
        for ((clientPort, commAndPid) in parsedEntries) {
            val (comm, pid) = commAndPid
            val cachedName = pidInfoCache[pid]?.first
            val clientName = cachedName ?: classifyProcess(commandLine = comm, commandName = comm)
            if (clientName != ClientSourceDetector.CLIENT_UNKNOWN) {
                portCache[clientPort] = HostClientInfo(
                    clientName = clientName,
                    pid = pid,
                    timestamp = now
                )
            }
        }
    }

    /**
     * 批量查询 PID 对应的启动命令行与可执行路径并更新 pidInfoCache
     */
    private fun resolvePidsBatch(pids: List<String>) {
        if (pids.isEmpty()) return
        try {
            val osName = System.getProperty("os.name", "").lowercase()
            if (osName.contains("mac") || osName.contains("linux")) {
                val lines = runCommand(listOf("ps", "-p", pids.joinToString(","), "-o", "pid=,command="))
                val now = System.currentTimeMillis()
                for (line in lines) {
                    val trimmed = line.trim()
                    val splitIdx = trimmed.indexOfFirst { it.isWhitespace() }
                    if (splitIdx > 0) {
                        val pid = trimmed.substring(0, splitIdx).trim()
                        val cmdLine = trimmed.substring(splitIdx).trim()
                        val clientName = classifyProcess(commandLine = cmdLine)
                        pidInfoCache[pid] = clientName to now
                    }
                }
            }
        } catch (_: Throwable) {}
    }

    /**
     * 解析 macOS / Linux lsof 输出，提取 (clientPort -> (commandName, pid))
     *
     * 典型格式：
     * agy       96717 yuzhiqiang  216u  IPv4  0x...  0t0  TCP 127.0.0.1:63722->127.0.0.1:8331 (ESTABLISHED)
     * language_ 96130 yuzhiqiang  197u  IPv4  0x...  0t0  TCP 127.0.0.1:63679->127.0.0.1:8331 (ESTABLISHED)
     */
    internal fun parseLsofOutput(lines: List<String>, proxyPort: Int): Map<Int, Pair<String, String>> {
        val result = mutableMapOf<Int, Pair<String, String>>()
        val destSuffix = ":$proxyPort"
        val regex = Regex("""^(\S+)\s+(\d+)\s+.*[:.](\d+)->.*$destSuffix\s+\(ESTABLISHED\)""", RegexOption.IGNORE_CASE)

        for (line in lines) {
            val match = regex.find(line.trim())
            if (match != null) {
                val comm = match.groupValues[1]
                val pid = match.groupValues[2]
                val clientPort = match.groupValues[3].toIntOrNull()
                if (clientPort != null && clientPort != proxyPort) {
                    result[clientPort] = comm to pid
                }
            }
        }
        return result
    }

    /**
     * 解析 Windows netstat 输出
     *
     * 典型格式：
     * TCP    127.0.0.1:63722        127.0.0.1:8331         ESTABLISHED     96717
     */
    internal fun parseWindowsNetstatOutput(lines: List<String>, proxyPort: Int): Map<Int, Pair<String, String>> {
        val result = mutableMapOf<Int, Pair<String, String>>()
        val destSuffix = ":$proxyPort"
        val regex = Regex("""^\s*TCP\s+\S+:(\d+)\s+\S+$destSuffix\s+ESTABLISHED\s+(\d+)""", RegexOption.IGNORE_CASE)

        for (line in lines) {
            val match = regex.find(line.trim())
            if (match != null) {
                val clientPort = match.groupValues[1].toIntOrNull()
                val pid = match.groupValues[2]
                if (clientPort != null && clientPort != proxyPort) {
                    result[clientPort] = "netstat" to pid
                }
            }
        }
        return result
    }

    /**
     * 核心特征匹配器：基于进程启动命令行与进程名判定宿主身份（具备多宿主高扩展性）
     */
    fun classifyProcess(commandLine: String, commandName: String = ""): String {
        val lowerCmd = commandLine.lowercase()
        val lowerName = commandName.lowercase()

        return when {
            // 1. Antigravity IDE (基于 VS Code 魔改的独立官方 IDE)
            lowerCmd.contains("antigravity ide") ||
                    lowerCmd.contains("antigravity-ide") -> ClientSourceDetector.CLIENT_IDE

            // 2. Antigravity 2.0 (独立桌面端应用)
            lowerCmd.contains("antigravity.app") ||
                    lowerCmd.contains("antigravity app") -> ClientSourceDetector.CLIENT_APP

            // 3. VS Code 扩展 (通过 agy --hub 启动，带有 --hub-port 或在 Code 进程树下)
            lowerCmd.contains("--hub-port") ||
                    lowerCmd.contains("google.google-antigravity") ||
                    (lowerName == "agy" && (lowerCmd.contains("--hub") || lowerCmd.contains("code helper") || lowerCmd.contains("vscode"))) -> ClientSourceDetector.CLIENT_VSCODE

            // 4. JetBrains 系列 (IntelliJ IDEA, PyCharm, WebStorm, Android Studio, CLion, Rider, GoLand, RustRover 等)
            lowerCmd.contains("intellij") ||
                    lowerCmd.contains("idea") ||
                    lowerCmd.contains("pycharm") ||
                    lowerCmd.contains("webstorm") ||
                    lowerCmd.contains("android studio") ||
                    lowerCmd.contains("clion") ||
                    lowerCmd.contains("rider") ||
                    lowerCmd.contains("goland") ||
                    lowerCmd.contains("rustrover") ||
                    lowerCmd.contains("acp-agents") ||
                    lowerName.contains("idea") ||
                    lowerName.contains("studio") -> ClientSourceDetector.CLIENT_JETBRAINS

            // 5. Zed 编辑器
            lowerCmd.contains("zed.app") ||
                    lowerCmd.contains("/zed") ||
                    lowerName == "zed" -> ClientSourceDetector.CLIENT_ZED

            // 6. Xcode
            lowerCmd.contains("xcode.app") ||
                    lowerCmd.contains("/xcode") ||
                    lowerName == "xcode" -> ClientSourceDetector.CLIENT_XCODE

            // 7. CLI (独立 agy 终端调用)
            lowerName == "agy" || lowerCmd.contains("/bin/agy") -> ClientSourceDetector.CLIENT_CLI

            // 8. 官方 language_server 默认保底为 2.0 桌面端
            lowerName.contains("language_server") || lowerCmd.contains("language_server") -> ClientSourceDetector.CLIENT_APP

            else -> ClientSourceDetector.CLIENT_UNKNOWN
        }
    }

    private fun runCommand(command: List<String>, timeoutMs: Long = 1500L): List<String> {
        commandRunner?.let { runner ->
            return runner.invoke(command)
        }
        return try {
            val process = ProcessBuilder(command)
                .redirectErrorStream(true)
                .start()
            val lines = java.util.Collections.synchronizedList(mutableListOf<String>())
            val readerThread = Thread {
                try {
                    process.inputStream.bufferedReader(Charsets.UTF_8).useLines { seq ->
                        seq.forEach { lines.add(it) }
                    }
                } catch (_: Throwable) {}
            }.apply {
                isDaemon = true
                start()
            }

            val completed = process.waitFor(timeoutMs, TimeUnit.MILLISECONDS)
            if (completed) {
                readerThread.join(300)
                lines.toList()
            } else {
                process.destroyForcibly()
                emptyList()
            }
        } catch (e: Throwable) {
            AppLog.d(TAG) { "执行系统命令失败 [${command.firstOrNull()}]: ${e.message}" }
            emptyList()
        }
    }
}

