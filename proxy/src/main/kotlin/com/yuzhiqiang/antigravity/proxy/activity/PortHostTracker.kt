package com.yuzhiqiang.antigravity.proxy.activity

import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.core.platform.ProcessCommand
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import java.io.File
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CopyOnWriteArrayList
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
    const val PORT_CACHE_TTL_MS = 120_000L
    const val PID_CACHE_TTL_MS = 300_000L
    const val MAX_CACHE_ENTRIES = 2048

    @Volatile
    var currentProxyPort: Int = 8321

    data class HostClientInfo(
        val clientName: String,
        val pid: String? = null,
        val timestamp: Long = System.currentTimeMillis()
    )

    data class PendingPortListener(
        val timestamp: Long = System.currentTimeMillis(),
        val callback: (String) -> Unit
    )

    private val portCache = ConcurrentHashMap<Int, HostClientInfo>()
    private val pidInfoCache = ConcurrentHashMap<String, Pair<String, Long>>()
    private val scanLock = java.util.concurrent.locks.ReentrantLock()
    private val isScanning = AtomicBoolean(false)
    private val scanPending = AtomicBoolean(false)
    private val portListeners = ConcurrentHashMap<Int, CopyOnWriteArrayList<PendingPortListener>>()

    // 静态预编译正则，避免热路径重复编译
    private val LSOF_TCP_ESTABLISHED_REGEX = Regex(
        """^(\S+)\s+(\d+)\s+.*[:.](\d+)->.*[:.](\d+)\s+\(ESTABLISHED\)""",
        RegexOption.IGNORE_CASE
    )
    private val NETSTAT_TCP_ESTABLISHED_REGEX = Regex(
        """^\s*TCP\s+\S+:(\d+)\s+\S+:(\d+)\s+ESTABLISHED\s+(\d+)""",
        RegexOption.IGNORE_CASE
    )
    private val WORKSPACE_ARG_REGEX = Regex(
        """--(?:add-dir|add_dir|workspace|folder-uri)(?:=|\s+)\S+""",
        RegexOption.IGNORE_CASE
    )

    /** 允许单元测试注入模拟命令执行器 */
    @Volatile
    internal var commandRunner: ((List<String>) -> List<String>)? = null

    private val scope = kotlinx.coroutines.CoroutineScope(kotlinx.coroutines.Dispatchers.IO + kotlinx.coroutines.SupervisorJob())

    /**
     * 极速内存快查（0ms），只读有效缓存，不触发任何形式的阻塞或系统进程调用。
     */
    fun getClientFast(remotePort: Int): String? {
        if (remotePort <= 0) return null
        val now = System.currentTimeMillis()
        return portCache[remotePort]?.takeIf { now - it.timestamp < PORT_CACHE_TTL_MS }?.clientName
    }

    /**
     * 根据客户端临时端口反查所属宿主客户端名称。
     * @param remotePort 客户端发起请求时的 Socket 临时端口 (call.request.local.remotePort)
     * @param proxyPort 本地代理监听端口 (默认 currentProxyPort)
     * @param synchronous 是否同步扫描（仅测试或离线诊断时为 true；在 HTTP 转发热路径默认使用非阻塞异步扫描）
     * @return 识别出的有效宿主标识 (如 "VS Code", "Antigravity 2.0", "JetBrains" 等)，未命中或反查失败时返回 null
     */
    fun resolveClient(
        remotePort: Int,
        proxyPort: Int = currentProxyPort,
        synchronous: Boolean = commandRunner != null
    ): String? {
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

        // 2. 若强制同步（单元测试环境）
        if (synchronous) {
            triggerPortScan(proxyPort, remotePort)
            return portCache[remotePort]?.takeIf { now - it.timestamp < PORT_CACHE_TTL_MS }?.clientName
        }

        // 3. 生产热路径：异步后台触发快照扫描，不阻塞当前请求转发链路
        scheduleAsyncPortScan(proxyPort)
        return null
    }

    /**
     * 注册端口解析结果监听器。若已存在有效结果立即触发，否则在后台异步扫描完成后触发。
     */
    fun registerPortListener(remotePort: Int, listener: (String) -> Unit) {
        if (remotePort <= 0) return
        val existing = getClientFast(remotePort)
        if (existing != null && existing != ClientSourceDetector.CLIENT_UNKNOWN) {
            listener(existing)
            return
        }
        portListeners.compute(remotePort) { _, list ->
            val l = list ?: CopyOnWriteArrayList()
            l.add(PendingPortListener(callback = listener))
            l
        }
    }

    /**
     * 后台异步触发端口反查扫描，完全解耦代理主请求链路。
     * 采用 scanPending 状态标记循环机制，杜绝扫描并发中新到达请求被静默丢弃的问题。
     */
    fun scheduleAsyncPortScan(proxyPort: Int = currentProxyPort) {
        scanPending.set(true)
        if (isScanning.compareAndSet(false, true)) {
            scope.launch {
                try {
                    while (scanPending.compareAndSet(true, false)) {
                        scanAndRefreshPorts(proxyPort)
                    }
                } catch (e: Throwable) {
                    AppLog.d(TAG) { "异步端口反查扫描异常: ${e.message}" }
                } finally {
                    isScanning.set(false)
                    if (scanPending.get()) {
                        scheduleAsyncPortScan(proxyPort)
                    }
                }
            }
        }
    }

    /**
     * 显式注册已知端口映射（用于测试注入或连接事件感知）
     */
    fun registerPort(port: Int, clientName: String, pid: String? = null) {
        portCache[port] = HostClientInfo(clientName = clientName, pid = pid)
        val listeners = portListeners.remove(port)
        if (clientName != ClientSourceDetector.CLIENT_UNKNOWN && listeners != null) {
            listeners.forEach { runCatching { it.callback(clientName) } }
        }
        if (portCache.size > MAX_CACHE_ENTRIES * 2) {
            pruneCaches()
        }
    }

    /**
     * 淘汰过期与超限的端口与 PID 缓存条目，保障长时间运行下内存有界。
     */
    internal fun pruneCaches(now: Long = System.currentTimeMillis()) {
        val stalePortCutoff = now - PORT_CACHE_TTL_MS
        val portIterator = portCache.entries.iterator()
        while (portIterator.hasNext()) {
            if (portIterator.next().value.timestamp < stalePortCutoff) {
                portIterator.remove()
            }
        }
        if (portCache.size > MAX_CACHE_ENTRIES) {
            val toRemove = portCache.entries
                .sortedBy { it.value.timestamp }
                .take(portCache.size - MAX_CACHE_ENTRIES)
            for (entry in toRemove) {
                portCache.remove(entry.key)
            }
        }

        val stalePidCutoff = now - PID_CACHE_TTL_MS
        val pidIterator = pidInfoCache.entries.iterator()
        while (pidIterator.hasNext()) {
            if (pidIterator.next().value.second < stalePidCutoff) {
                pidIterator.remove()
            }
        }
        if (pidInfoCache.size > MAX_CACHE_ENTRIES) {
            val toRemove = pidInfoCache.entries
                .sortedBy { it.value.second }
                .take(pidInfoCache.size - MAX_CACHE_ENTRIES)
            for (entry in toRemove) {
                pidInfoCache.remove(entry.key)
            }
        }
    }

    /**
     * 清理所有缓存（主要用于测试复位）
     */
    fun clearCache() {
        portCache.clear()
        pidInfoCache.clear()
        portListeners.clear()
    }

    /**
     * 同步触发端口反查扫描（利用带超时的锁协同，避免并发风暴）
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

    private fun cleanupStaleListenersAndCaches(now: Long = System.currentTimeMillis()) {
        val staleCutoff = now - 15_000L
        val iterator = portListeners.entries.iterator()
        while (iterator.hasNext()) {
            val entry = iterator.next()
            entry.value.removeIf { it.timestamp < staleCutoff }
            if (entry.value.isEmpty()) {
                iterator.remove()
            }
        }
        pruneCaches(now)
    }

    /**
     * 执行系统级快照扫描并刷新 portCache
     */
    internal fun scanAndRefreshPorts(proxyPort: Int) {
        val now = System.currentTimeMillis()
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

        if (lines.isEmpty()) {
            cleanupStaleListenersAndCaches(now)
            return
        }

        val parsedEntries = if (osName.contains("win")) {
            parseWindowsNetstatOutput(lines, proxyPort)
        } else {
            parseLsofOutput(lines, proxyPort)
        }

        if (parsedEntries.isEmpty()) {
            cleanupStaleListenersAndCaches(now)
            return
        }

        // 批量收集需要反查命令行的 PID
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

            // 无论已知还是未知，都必须写入 portCache 并刷新时间戳，彻底消除 Windows 等平台上因未知端口未缓存引发的每请求循环 netstat 风暴
            portCache[clientPort] = HostClientInfo(
                clientName = clientName,
                pid = pid,
                timestamp = now
            )

            val listeners = portListeners.remove(clientPort)
            if (clientName != ClientSourceDetector.CLIENT_UNKNOWN && listeners != null) {
                listeners.forEach { listener ->
                    runCatching { listener.callback(clientName) }
                }
            }
        }

        cleanupStaleListenersAndCaches(now)
    }

    /**
     * 批量查询 PID 对应的启动命令行与可执行路径并更新 pidInfoCache
     */
    private fun resolvePidsBatch(pids: List<String>) {
        if (pids.isEmpty()) return
        val now = System.currentTimeMillis()
        try {
            // 1. 生产运行态（commandRunner == null）全平台优先通过 Java 9+ ProcessHandle 零子进程内存态解析
            val unresolvedPids = if (commandRunner == null) {
                val remaining = mutableListOf<String>()
                for (pid in pids) {
                    val resolvedClient = tryResolvePidViaProcessHandle(pid)
                    if (resolvedClient != null) {
                        pidInfoCache[pid] = resolvedClient to now
                    } else {
                        remaining.add(pid)
                    }
                }
                remaining
            } else {
                pids
            }
            if (unresolvedPids.isEmpty()) return

            val osName = System.getProperty("os.name", "").lowercase()
            if (osName.contains("mac") || osName.contains("linux")) {
                val lines = runCommand(listOf("ps", "-p", unresolvedPids.joinToString(","), "-o", "pid=,command="))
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
            } else if (osName.contains("win")) {
                // 2. 对于权限受限无法直接读取命令行的 Windows 进程，调用 tasklist 获取映像名称 (如 Code.exe, Antigravity.exe)
                val pidSet = unresolvedPids.toSet()
                val lines = if (unresolvedPids.size == 1) {
                    runCommand(listOf("tasklist", "/FO", "CSV", "/NH", "/FI", "PID eq ${unresolvedPids.first()}"))
                } else {
                    runCommand(listOf("tasklist", "/FO", "CSV", "/NH"))
                }
                val resolvedFromTasklist = mutableSetOf<String>()
                for (line in lines) {
                    // 典型输出："Code.exe","96717","Console","1","100,000 K"
                    val parts = line.split(",")
                    if (parts.size >= 2) {
                        val imageName = parts[0].trim().trim('"')
                        val pid = parts[1].trim().trim('"')
                        if (pid in pidSet) {
                            val clientName = classifyProcess(commandLine = imageName, commandName = imageName)
                            pidInfoCache[pid] = clientName to now
                            resolvedFromTasklist.add(pid)
                        }
                    }
                }
                for (pid in unresolvedPids) {
                    if (pid !in resolvedFromTasklist) {
                        // 缓存为 UNKNOWN，防止同一未识别进程反复触发 tasklist
                        pidInfoCache[pid] = ClientSourceDetector.CLIENT_UNKNOWN to now
                    }
                }
            }
        } catch (_: Exception) {}
    }

    private fun tryResolvePidViaProcessHandle(pid: String): String? {
        val pidLong = pid.toLongOrNull() ?: return null
        val handleOpt = runCatching { ProcessHandle.of(pidLong) }.getOrNull() ?: return null
        if (!handleOpt.isPresent) return null
        val info = handleOpt.get().info()
        val cmdLine = info.commandLine().orElse(null)
        val cmd = info.command().orElse(null)
        val args = info.arguments().orElse(null)?.joinToString(" ")
        val fullCmd = when {
            !cmdLine.isNullOrBlank() -> cmdLine
            !cmd.isNullOrBlank() && !args.isNullOrBlank() -> "$cmd $args"
            !cmd.isNullOrBlank() -> cmd
            else -> return null
        }
        val lowerCmd = fullCmd.lowercase()
        val isAgyBinary = lowerCmd.endsWith("/agy") || lowerCmd.endsWith("\\agy.exe") || lowerCmd == "agy" || lowerCmd == "agy.exe"
        if (isAgyBinary && cmdLine.isNullOrBlank() && args.isNullOrBlank()) {
            return null
        }
        val clientName = classifyProcess(commandLine = fullCmd, commandName = cmd ?: "")
        return clientName.takeIf { it != ClientSourceDetector.CLIENT_UNKNOWN }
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
        for (line in lines) {
            val match = LSOF_TCP_ESTABLISHED_REGEX.find(line.trim())
            if (match != null) {
                val comm = match.groupValues[1]
                val pid = match.groupValues[2]
                val clientPort = match.groupValues[3].toIntOrNull()
                val destPort = match.groupValues[4].toIntOrNull()
                if (destPort == proxyPort && clientPort != null && clientPort != proxyPort) {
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
        for (line in lines) {
            val match = NETSTAT_TCP_ESTABLISHED_REGEX.find(line.trim())
            if (match != null) {
                val clientPort = match.groupValues[1].toIntOrNull()
                val destPort = match.groupValues[2].toIntOrNull()
                val pid = match.groupValues[3]
                if (destPort == proxyPort && clientPort != null && clientPort != proxyPort) {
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
        // 关键防护：移除命令行中携带的工作区/文件夹路径参数（如 --add-dir=...），防止用户打开的项目目录名污染宿主判断
        val sanitizedCmd = commandLine.replace(WORKSPACE_ARG_REGEX, " ")
        val lowerCmd = sanitizedCmd.lowercase()
        val lowerName = commandName.lowercase()

        return when {
            // 1. VS Code 扩展 (通过 agy --hub 启动，带有 --hub-port 或在 Code 进程树下) - 专有特征优先短路
            lowerCmd.contains("--hub-port") ||
                    lowerCmd.contains("google.google-antigravity") ||
                    lowerName == "code.exe" ||
                    lowerName == "code helper" ||
                    lowerCmd.contains("code.exe") ||
                    lowerCmd.contains("code helper") ||
                    lowerCmd.contains("/visual studio code.app/") ||
                    ((lowerName == "agy" || lowerName == "agy.exe") && (lowerCmd.contains("--hub") || lowerCmd.contains("vscode"))) -> ClientSourceDetector.CLIENT_VSCODE

            // 2. Antigravity IDE (基于 VS Code 魔改的独立官方 IDE，严格限定安装包路径或专有 app_data_dir 参数)
            lowerCmd.contains("antigravity ide.app") ||
                    lowerCmd.contains("/antigravity ide/") ||
                    lowerCmd.contains("\\antigravity ide\\") ||
                    lowerCmd.contains("/antigravity-ide/") ||
                    lowerCmd.contains("\\antigravity-ide\\") ||
                    lowerCmd.contains("/antigravity-ide.app/") ||
                    lowerCmd.contains("--app_data_dir antigravity-ide") ||
                    lowerCmd.contains("--app_data_dir=antigravity-ide") ||
                    lowerCmd.contains("--subclient_type ide") -> ClientSourceDetector.CLIENT_IDE

            // 3. Antigravity 2.0 (独立桌面端应用)
            lowerCmd.contains("antigravity.app") ||
                    lowerCmd.contains("antigravity app") ||
                    lowerName == "antigravity.exe" ||
                    lowerCmd.endsWith("antigravity.exe") -> ClientSourceDetector.CLIENT_APP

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
                    lowerName.contains("idea") ||
                    lowerName.contains("pycharm") ||
                    lowerName.contains("studio") -> ClientSourceDetector.CLIENT_JETBRAINS

            // 5. Zed 编辑器
            lowerCmd.contains("zed.app") ||
                    lowerCmd.contains("/zed") ||
                    lowerName == "zed" ||
                    lowerName == "zed.exe" -> ClientSourceDetector.CLIENT_ZED

            // 6. Xcode
            lowerCmd.contains("xcode.app") ||
                    lowerCmd.contains("/xcode") ||
                    lowerName == "xcode" -> ClientSourceDetector.CLIENT_XCODE

            // 7. CLI (独立 agy 终端调用)
            lowerName == "agy" || lowerName == "agy.exe" || lowerCmd.contains("/bin/agy") || lowerCmd.contains("\\bin\\agy") -> ClientSourceDetector.CLIENT_CLI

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
            val timeoutSeconds = ((timeoutMs + 999) / 1000).coerceAtLeast(1L)
            val result = ProcessCommand.runCommand(
                *command.toTypedArray(),
                timeoutSeconds = timeoutSeconds,
                mergeStderr = true
            )
            if (result.isSuccess || result.output.isNotBlank()) {
                result.output.lineSequence().filter { it.isNotBlank() }.toList()
            } else {
                emptyList()
            }
        } catch (e: Throwable) {
            AppLog.d(TAG) { "执行系统命令失败 [${command.firstOrNull()}]: ${e.message}" }
            emptyList()
        }
    }
}
