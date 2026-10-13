package com.yuzhiqiang.antigravity.proxy.activity

import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.contracts.port.PortProcessProbe
import com.yuzhiqiang.antigravity.domain.model.host.ProcessCommandInfo
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.cancelChildren
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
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
    const val MIN_SCAN_INTERVAL_MS = 5_000L

    @Volatile
    internal var lastScanTime = 0L

    @Volatile
    var minScanIntervalMs = MIN_SCAN_INTERVAL_MS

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

    private val WORKSPACE_ARG_REGEX = Regex(
        """--(?:add-dir|add_dir|workspace|folder-uri)(?:=|\s+)\S+""",
        RegexOption.IGNORE_CASE
    )

    /** 由桌面组合根注入宿主采集端口；未装配时不执行任何平台 IO。 */
    @Volatile
    var processProbe: PortProcessProbe = PortProcessProbe.NO_OP

    private val scope = CoroutineScope(Dispatchers.IO + SupervisorJob())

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
        synchronous: Boolean = false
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
                        val elapsed = System.currentTimeMillis() - lastScanTime
                        if (elapsed < minScanIntervalMs) {
                            kotlinx.coroutines.delay(minScanIntervalMs - elapsed)
                        }
                        lastScanTime = System.currentTimeMillis()
                        scanAndRefreshPorts(proxyPort)
                    }
                } catch (e: Throwable) {
                    if (e is CancellationException) throw e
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
        lastScanTime = 0L
    }

    /**
     * 优雅停止后台扫描、取消活动协程并清空缓存与平台探针引用。
     */
    fun close() {
        isScanning.set(false)
        scanPending.set(false)
        clearCache()
        processProbe = PortProcessProbe.NO_OP
        scope.coroutineContext[Job]?.cancelChildren()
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
        val probe = processProbe
        val parsedEntries = probe.connections(proxyPort)

        if (parsedEntries.isEmpty()) {
            cleanupStaleListenersAndCaches(now)
            return
        }

        // 批量收集需要反查命令行的 PID
        val neededPids = parsedEntries.values.map { it.pid }.distinct().filter { pid ->
            val cached = pidInfoCache[pid]
            cached == null || (now - cached.second >= PID_CACHE_TTL_MS)
        }

        if (neededPids.isNotEmpty()) {
            resolvePidsBatch(neededPids, probe)
        }

        // 将解析结果组装并写入 portCache
        for ((clientPort, owner) in parsedEntries) {
            val (pid, comm) = owner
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
    private fun resolvePidsBatch(pids: List<String>, probe: PortProcessProbe) {
        if (pids.isEmpty()) return
        val now = System.currentTimeMillis()
        try {
            // 先利用不创建子进程的快照，只有未识别的 PID 才进入批量回退查询。
            val unresolvedPids = pids.filter { pid ->
                val resolvedClient = probe.processInfo(pid)?.let(::classifyProcessInfo)
                if (resolvedClient != null) pidInfoCache[pid] = resolvedClient to now
                resolvedClient == null
            }
            if (unresolvedPids.isEmpty()) return
            for ((pid, info) in probe.commandInfo(unresolvedPids)) {
                pidInfoCache[pid] = classifyProcess(
                    commandLine = info.commandLine.orEmpty(),
                    commandName = info.commandName.orEmpty(),
                    parentCommandName = info.parentCommandName.orEmpty()
                ) to now
            }
        } catch (e: Exception) {
            AppLog.d(TAG) { "批量读取进程命令信息失败: ${e.message}" }
        }
    }

    private fun classifyProcessInfo(info: ProcessCommandInfo): String? {
        val cmdLine = info.commandLine
        val cmd = info.commandName
        val args = info.arguments?.joinToString(" ")
        val parentCmd = info.parentCommandName.orEmpty()
        val fullCmd = when {
            !cmdLine.isNullOrBlank() -> cmdLine
            !cmd.isNullOrBlank() && !args.isNullOrBlank() -> "$cmd $args"
            !cmd.isNullOrBlank() -> cmd
            else -> return null
        }
        val lowerCmd = fullCmd.lowercase()
        val isAgyBinary = lowerCmd.endsWith("/agy") || lowerCmd.endsWith("\\agy.exe") || lowerCmd == "agy" || lowerCmd == "agy.exe"
        if (isAgyBinary && cmdLine.isNullOrBlank() && args.isNullOrBlank() && parentCmd.isBlank()) {
            return null
        }
        val clientName = classifyProcess(
            commandLine = fullCmd,
            commandName = cmd.orEmpty(),
            parentCommandName = parentCmd
        )
        return clientName.takeIf { it != ClientSourceDetector.CLIENT_UNKNOWN }
    }

    /**
     * 核心特征匹配器：基于进程启动命令行与进程名判定宿主身份（具备多宿主高扩展性）
     */
    fun classifyProcess(
        commandLine: String,
        commandName: String = "",
        parentCommandName: String = ""
    ): String {
        // 关键防护：移除命令行中携带的工作区/文件夹路径参数（如 --add-dir=...），防止用户打开的项目目录名污染宿主判断
        val sanitizedCmd = commandLine.replace(WORKSPACE_ARG_REGEX, " ")
        val lowerCmd = sanitizedCmd.lowercase()
        val lowerName = commandName.lowercase()
        val lowerParent = parentCommandName.lowercase()

        return when {
            // 1. VS Code 扩展 (通过 agy --hub 启动，带有 --hub-port 或在 Code 进程树下) - 专有特征优先短路
            lowerCmd.contains("--hub-port") ||
                    lowerCmd.contains("google.google-antigravity") ||
                    lowerName == "code.exe" ||
                    lowerName == "code helper" ||
                    lowerCmd.contains("code.exe") ||
                    lowerCmd.contains("code helper") ||
                    lowerCmd.contains("/visual studio code.app/") ||
                    lowerParent == "code.exe" ||
                    lowerParent.contains("code helper") ||
                    lowerParent.contains("visual studio code") ||
                    ((lowerName == "agy" || lowerName == "agy.exe") && (lowerCmd.contains("--hub") || lowerCmd.contains("vscode") || lowerParent.contains("code"))) -> ClientSourceDetector.CLIENT_VSCODE

            // 2. Antigravity IDE (基于 VS Code 魔改的独立官方 IDE，严格限定安装包路径或专有 app_data_dir 参数，或其父进程为 IDE)
            lowerCmd.contains("antigravity ide.app") ||
                    lowerCmd.contains("/antigravity ide/") ||
                    lowerCmd.contains("\\antigravity ide\\") ||
                    lowerCmd.contains("/antigravity-ide/") ||
                    lowerCmd.contains("\\antigravity-ide\\") ||
                    lowerCmd.contains("/antigravity-ide.app/") ||
                    lowerCmd.contains("--app_data_dir antigravity-ide") ||
                    lowerCmd.contains("--app_data_dir=antigravity-ide") ||
                    lowerCmd.contains("--subclient_type ide") ||
                    lowerParent.contains("antigravity ide") ||
                    lowerParent.contains("antigravity-ide") -> ClientSourceDetector.CLIENT_IDE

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

}
