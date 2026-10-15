package com.yuzhiqiang.antigravity.host.ipc

import com.yuzhiqiang.antigravity.domain.model.host.HostType
import com.yuzhiqiang.antigravity.core.platform.ProcessCommand
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.cancelChildren
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch
import java.io.File
import java.net.HttpURLConnection
import java.net.Proxy
import java.net.URI
import java.util.concurrent.ConcurrentHashMap
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonObject
import javax.net.ssl.HostnameVerifier
import javax.net.ssl.HttpsURLConnection

data class ActiveLsEndpoint(
    val pid: String,
    val port: Int,
    val protocol: String,
    val csrfToken: String,
    val appDataDir: String = "",
    val timestamp: Long = System.currentTimeMillis(),
    val hostType: HostType = HostType.APP
)

data class LsProcessCandidate(
    val pid: String,
    val csrfToken: String,
    val appDataDir: String = "",
    val isGlobal: Boolean = true,
    val hostType: HostType = HostType.APP
)

object LanguageServerRpcNotifier {

    private const val TAG = "LanguageServerRpcNotifier"

    private val endpointCache = ConcurrentHashMap<String, ActiveLsEndpoint>()
    private const val ENDPOINT_CACHE_TTL_MS = 30_000L

    private val CSRF_TOKEN_REGEX = Regex("""--csrf_token(?:=|\s+)([A-Za-z0-9\-_]+)""")
    private val APP_DATA_DIR_REGEX = Regex("""--app_data_dir(?:=|\s+)([A-Za-z0-9\-_]+)""")
    private val LISTEN_PORT_REGEX = Regex(""":(\d+)\s+\(LISTEN\)""")
    private val HTML_CSRF_TOKEN_REGEX = Regex("""["']csrfToken["']\s*:\s*["']([A-Za-z0-9\-_]+)["']""")
    private val AGY_PROCESS_REGEX = Regex("""(?:^|[\s/\\])agy(?:\.exe)?(?:[\s]|$)""")
    private val WIN_NETSTAT_LISTEN_REGEX = Regex("""^\s*TCP\s+\S+:(\d+)\s+\S+\s+LISTENING\s+(\d+)\s*$""", RegexOption.IGNORE_CASE)

    /**
     * 同一进程两次重注入之间的最小间隔。
     *
     * 每次重注入都会让客户端重新拉取一次模型目录（回源到官方接口），因此必须节流，
     * 否则每轮巡检都会产生一次目录请求。
     */
    private const val REINJECT_INTERVAL_MILLIS = 60_000L
    private val lastInjectedAtByPid = ConcurrentHashMap<String, Long>()

    internal fun classifyProcessLine(processLine: String): HostType {
        val line = processLine.lowercase()
        return when {
            line.contains("antigravity ide") ||
                    line.contains("antigravity-ide") ||
                    line.contains("extensions/antigravity/bin") ||
                    line.contains("extensions\\antigravity\\bin") ||
                    line.contains("--app_data_dir=antigravity-ide") ||
                    line.contains("--app_data_dir antigravity-ide") ||
                    line.contains("--subclient_type=ide") ||
                    line.contains("--subclient_type ide") -> HostType.IDE
            line.contains("antigravity.app") ||
                    line.contains("antigravity app") -> HostType.APP
            AGY_PROCESS_REGEX.containsMatchIn(line) ||
                    line.contains("--hub-port") ||
                    line.contains("google.google-antigravity") -> HostType.EXTENSION
            else -> HostType.APP
        }
    }

    private val trustAllSslContext: javax.net.ssl.SSLContext by lazy {
        val trustAllCerts = arrayOf<javax.net.ssl.TrustManager>(object : javax.net.ssl.X509TrustManager {
            override fun checkClientTrusted(chain: Array<java.security.cert.X509Certificate>?, authType: String?) {}
            override fun checkServerTrusted(chain: Array<java.security.cert.X509Certificate>?, authType: String?) {}
            override fun getAcceptedIssuers(): Array<java.security.cert.X509Certificate> = arrayOf()
        })
        javax.net.ssl.SSLContext.getInstance("SSL").apply {
            init(null, trustAllCerts, java.security.SecureRandom())
        }
    }

    private fun runProcessWithTimeout(
        command: List<String>,
        timeoutMs: Long = 3000L
    ): List<String> {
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
        } catch (_: Exception) {
            emptyList()
        }
    }

    private const val LS_DISCOVERY_CACHE_TTL_MS = 3_000L
    @Volatile
    private var lastDiscoveryTimestamp = 0L
    @Volatile
    private var cachedDiscoveryCandidates: List<LsProcessCandidate> = emptyList()
    private val discoveryLock = Any()

    internal fun invalidateDiscoveryCache() {
        synchronized(discoveryLock) {
            lastDiscoveryTimestamp = 0L
            cachedDiscoveryCandidates = emptyList()
        }
    }

    fun discoverRunningLanguageServers(forceRefresh: Boolean = false): List<LsProcessCandidate> {
        val now = System.currentTimeMillis()
        if (!forceRefresh && (now - lastDiscoveryTimestamp < LS_DISCOVERY_CACHE_TTL_MS) && lastDiscoveryTimestamp > 0L) {
            return cachedDiscoveryCandidates
        }
        return synchronized(discoveryLock) {
            val currentNow = System.currentTimeMillis()
            if (!forceRefresh && (currentNow - lastDiscoveryTimestamp < LS_DISCOVERY_CACHE_TTL_MS) && lastDiscoveryTimestamp > 0L) {
                cachedDiscoveryCandidates
            } else {
                val results = doDiscoverRunningLanguageServers()
                cachedDiscoveryCandidates = results
                lastDiscoveryTimestamp = currentNow
                results
            }
        }
    }

    private fun doDiscoverRunningLanguageServers(): List<LsProcessCandidate> {
        val results = mutableListOf<LsProcessCandidate>()
        val osName = System.getProperty("os.name", "").lowercase()
        if (osName.contains("mac") || osName.contains("linux")) {
            try {
                val lines = runProcessWithTimeout(listOf("ps", "-A", "-ww", "-o", "pid=,args="), timeoutMs = 3000L)
                for (line in lines) {
                    val isLs = (line.contains("language_server") && line.contains("--csrf_token")) ||
                            (line.contains("agy") && (line.contains("--hub") || line.contains("--app_data_dir")))
                    if (isLs && !line.contains("grep") && !line.contains("LanguageServerRpcNotifier")) {
                        val pid = line.trim().substringBefore(' ').trim()
                        val csrf = CSRF_TOKEN_REGEX.find(line)?.groupValues?.get(1).orEmpty()
                        val appData = APP_DATA_DIR_REGEX.find(line)?.groupValues?.get(1).orEmpty()
                        val isGlobal = !line.contains("--workspace_id")
                        val hostType = classifyProcessLine(line)
                        if (pid.isNotBlank()) {
                            results.add(
                                LsProcessCandidate(
                                    pid = pid,
                                    csrfToken = csrf,
                                    appDataDir = appData,
                                    isGlobal = isGlobal,
                                    hostType = hostType
                                )
                            )
                        }
                    }
                }
            } catch (e: Exception) {
                AppLog.d(TAG) { "探测 LS 进程异常: ${e.message}" }
            }
        } else if (osName.contains("win")) {
            try {
                // 1. 优先使用 Java 9+ ProcessHandle 快速探测
                ProcessHandle.allProcesses().forEach { handle ->
                    val info = handle.info()
                    val cmdLine = info.commandLine().orElse(null)
                    val cmd = info.command().orElse(null)
                    val fullLine = "${cmdLine.orEmpty()} ${cmd.orEmpty()}".trim()
                    val isLs = (fullLine.contains("language_server") && fullLine.contains("--csrf_token")) ||
                            (fullLine.contains("agy") && (fullLine.contains("--hub") || fullLine.contains("--app_data_dir")))
                    if (isLs && !fullLine.contains("LanguageServerRpcNotifier")) {
                        val pid = handle.pid().toString()
                        val csrf = CSRF_TOKEN_REGEX.find(fullLine)?.groupValues?.get(1).orEmpty()
                        val appData = APP_DATA_DIR_REGEX.find(fullLine)?.groupValues?.get(1).orEmpty()
                        val isGlobal = !fullLine.contains("--workspace_id")
                        val hostType = classifyProcessLine(fullLine)
                        if (pid.isNotBlank() && results.none { it.pid == pid }) {
                            results.add(
                                LsProcessCandidate(
                                    pid = pid,
                                    csrfToken = csrf,
                                    appDataDir = appData,
                                    isGlobal = isGlobal,
                                    hostType = hostType
                                )
                            )
                        }
                    }
                }
            } catch (_: Exception) {}

            // 2. 如果 ProcessHandle 权限受限，回退到 PowerShell Get-CimInstance（兼容 Win10/11，免除 wmic 依赖）
            if (results.isEmpty()) {
                try {
                    val script = "\$ProgressPreference = 'SilentlyContinue'; " +
                            "Get-CimInstance Win32_Process -Filter \"Name LIKE '%language_server%' OR Name LIKE '%agy%'\" | " +
                            "ForEach-Object { \"\$(\$_.ProcessId)`t\$(\$_.CommandLine)\" }"
                    val encodedScript = java.util.Base64.getEncoder().encodeToString(script.toByteArray(Charsets.UTF_16LE))
                    val lines = runProcessWithTimeout(
                        listOf(
                            "powershell.exe",
                            "-NoProfile",
                            "-NonInteractive",
                            "-ExecutionPolicy",
                            "Bypass",
                            "-EncodedCommand",
                            encodedScript
                        ),
                        timeoutMs = 4000L
                    )
                    for (line in lines) {
                        val trimmed = line.trim()
                        if (trimmed.isBlank() || trimmed.contains("LanguageServerRpcNotifier")) continue
                        val tabIndex = trimmed.indexOf('\t')
                        if (tabIndex <= 0) continue
                        val pid = trimmed.substring(0, tabIndex).trim()
                        val cmdLine = trimmed.substring(tabIndex + 1).trim()
                        val isLs = (cmdLine.contains("language_server") && cmdLine.contains("--csrf_token")) ||
                                (cmdLine.contains("agy") && (cmdLine.contains("--hub") || cmdLine.contains("--app_data_dir")))
                        if (isLs && pid.isNotBlank() && results.none { it.pid == pid }) {
                            val csrf = CSRF_TOKEN_REGEX.find(cmdLine)?.groupValues?.get(1).orEmpty()
                            val appData = APP_DATA_DIR_REGEX.find(cmdLine)?.groupValues?.get(1).orEmpty()
                            val isGlobal = !cmdLine.contains("--workspace_id")
                            val hostType = classifyProcessLine(cmdLine)
                            results.add(
                                LsProcessCandidate(
                                    pid = pid,
                                    csrfToken = csrf,
                                    appDataDir = appData,
                                    isGlobal = isGlobal,
                                    hostType = hostType
                                )
                            )
                        }
                    }
                } catch (e: Exception) {
                    AppLog.d(TAG) { "探测 Windows LS 进程异常: ${e.message}" }
                }
            }
        }
        return results
    }

    fun getListeningPortsForPid(pid: String): List<Int> {
        val ports = mutableListOf<Int>()
        val osName = System.getProperty("os.name", "").lowercase()
        if (osName.contains("mac") || osName.contains("linux")) {
            try {
                val lsofBin = listOf("/usr/sbin/lsof", "/usr/bin/lsof", "lsof").firstOrNull { File(it).exists() } ?: "lsof"
                val lines = runProcessWithTimeout(listOf(lsofBin, "-nP", "-a", "-iTCP", "-sTCP:LISTEN", "-p", pid), timeoutMs = 3000L)
                for (line in lines) {
                    val match = LISTEN_PORT_REGEX.find(line)
                    if (match != null) {
                        val p = match.groupValues[1].toIntOrNull()
                        if (p != null && p !in ports) {
                            ports.add(p)
                        }
                    }
                }
            } catch (e: Exception) {
                AppLog.d(TAG) { "查询 PID $pid 端口异常: ${e.message}" }
            }
        } else if (osName.contains("win")) {
            try {
                val lines = runProcessWithTimeout(
                    listOf("cmd.exe", "/c", "netstat -ano -p tcp | findstr $pid"),
                    timeoutMs = 3000L
                )
                for (line in lines) {
                    val match = WIN_NETSTAT_LISTEN_REGEX.find(line.trim())
                    if (match != null && match.groupValues[2] == pid) {
                        val p = match.groupValues[1].toIntOrNull()
                        if (p != null && p !in ports) {
                            ports.add(p)
                        }
                    }
                }
            } catch (e: Exception) {
                AppLog.d(TAG) { "查询 Windows PID $pid 端口异常: ${e.message}" }
            }
        }
        return ports
    }

    /**
     * 运行时热重载广播：遍历运行中的 Language Server，通过 ConnectRPC UpdateConversationAnnotations 触发内存与 UI 实时重绘。
     * 优先复用 30s 内已验证的活跃端点，未命中时优先广播 Global LS（负责 cascade 全局对话），并发竞速探活。
     */
    suspend fun broadcastHotReload(sessionId: String, newTitle: String) {
        val payload = buildJsonObject {
            put("cascade_id", sessionId)
            putJsonObject("annotations") {
                put("title", newTitle)
            }
            put("merge_annotations", true)
        }.toString()

        // 1. 优先快通道：若缓存中存在有效端点，直接推送并物理剔除已过期的死进程端点
        val now = System.currentTimeMillis()
        endpointCache.entries.removeIf { now - it.value.timestamp >= ENDPOINT_CACHE_TTL_MS }
        val cachedList = endpointCache.values.toList()
        for (ep in cachedList) {
            val ok = trySendRpc(ep.protocol, ep.port, ep.csrfToken, "UpdateConversationAnnotations", payload)
            if (ok) {
                AppLog.d(TAG) { "通过缓存的 LS 端点 (port=${ep.port}) 成功推送会话标题热刷新: $newTitle" }
            }
        }

        // 2. 慢通道：当未命中缓存或有端点失效时，触发并发端点探测，优先排序 Global LS
        val candidates = discoverRunningLanguageServers().sortedWith(
            compareBy(
                { !it.isGlobal }, // Global LS (无 workspace_id) 优先级最高，负责 cascade 对话
                { it.appDataDir.isEmpty() }
            )
        )
        if (candidates.isEmpty()) return

        coroutineScope {
            candidates.map { cand ->
                async {
                    val endpoint = endpointCache[cand.pid]?.takeIf { now - it.timestamp < ENDPOINT_CACHE_TTL_MS }
                        ?: findActiveRpcPort(cand)?.let { (port, proto, token) ->
                            ActiveLsEndpoint(cand.pid, port, proto, token, cand.appDataDir)
                        }

                    if (endpoint != null) {
                        endpointCache[cand.pid] = endpoint
                        val success = trySendRpc(endpoint.protocol, endpoint.port, endpoint.csrfToken, "UpdateConversationAnnotations", payload)
                        if (success) {
                            AppLog.i(TAG) { "成功向宿主 LS (pid=${cand.pid}, port=${endpoint.port}, global=${cand.isGlobal}) 推送会话标题热刷新: $newTitle" }
                        }
                    }
                }
            }.awaitAll()
        }
    }

    /**
     * 运行时删除广播：向运行中的 Language Server 发送 DeleteCascadeTrajectory 或重置注解，促使宿主释放内存会话
     */
    suspend fun broadcastDeleteEvent(sessionId: String) {
        val candidates = discoverRunningLanguageServers()
        if (candidates.isEmpty()) return

        val now = System.currentTimeMillis()
        coroutineScope {
            candidates.map { cand ->
                async {
                    val activeEndpoint = endpointCache[cand.pid]?.takeIf { now - it.timestamp < ENDPOINT_CACHE_TTL_MS }
                        ?: findActiveRpcPort(cand)?.let { (port, proto, token) ->
                            ActiveLsEndpoint(cand.pid, port, proto, token, cand.appDataDir)
                        }

                    if (activeEndpoint != null) {
                        val deletePayload = buildJsonObject { put("cascade_id", sessionId) }.toString()
                        val updatePayload = buildJsonObject {
                            put("cascade_id", sessionId)
                            putJsonObject("annotations") { put("title", "") }
                            put("merge_annotations", false)
                        }.toString()
                        val success = trySendRpc(activeEndpoint.protocol, activeEndpoint.port, activeEndpoint.csrfToken, "DeleteCascadeTrajectory", deletePayload) ||
                                trySendRpc(activeEndpoint.protocol, activeEndpoint.port, activeEndpoint.csrfToken, "UpdateConversationAnnotations", updatePayload)
                        if (success) {
                            endpointCache[cand.pid] = activeEndpoint
                            AppLog.i(TAG) { "成功向宿主 LS (pid=${cand.pid}, port=${activeEndpoint.port}) 推送会话删除事件: $sessionId" }
                        }
                    }
                }
            }.awaitAll()
        }
    }

    const val OFFICIAL_CLOUD_CODE_ENDPOINT = "https://daily-cloudcode-pa.googleapis.com"

    /**
     * 运行时端点重定向广播：向所有运行中的 Language Server 发送 SetCloudCodeURL，
     * 动态将客户端发往 Google 云端的 API 请求重定向至 Studio 本地代理（或恢复官方默认直连）。
     *
     * @param endpoint 目标代理地址，例如 "http://127.0.0.1:8332"，传入空字符串表示重置为官方默认
     * @return 成功更新的 Language Server 实例数量
     */
    suspend fun broadcastCloudCodeUrl(endpoint: String, targetHost: HostType? = null): Int {
        val effectiveUrl = if (endpoint.isBlank()) OFFICIAL_CLOUD_CODE_ENDPOINT else endpoint
        val payload = """{"url":"$effectiveUrl"}"""
        var successCount = 0

        // 1. 优先快通道：已缓存的活跃端点
        val now = System.currentTimeMillis()
        endpointCache.entries.removeIf { now - it.value.timestamp >= ENDPOINT_CACHE_TTL_MS }
        val cachedList = endpointCache.values.toList()
        for (ep in cachedList) {
            if (targetHost != null && ep.hostType != targetHost) {
                continue
            }
            val ok = trySendRpc(ep.protocol, ep.port, ep.csrfToken, "SetCloudCodeURL", payload)
            if (ok) {
                successCount++
                AppLog.d(TAG) { "通过缓存的 LS 端点 (port=${ep.port}, host=${ep.hostType}) 成功注入 CloudCodeURL: $effectiveUrl" }
            } else {
                endpointCache.remove(ep.pid)
            }
        }

        // 2. 慢通道：并发探测运行中的所有候选 Language Server 进程
        val candidates = discoverRunningLanguageServers()
        val slowSuccess = coroutineScope {
            candidates.map { cand ->
                async {
                    if (targetHost != null && cand.hostType != targetHost) {
                        return@async 0
                    }
                    if (endpointCache.containsKey(cand.pid)) {
                        return@async 0
                    }
                    val activeEndpoint = findActiveRpcPort(cand)?.let { (port, proto, token) ->
                        ActiveLsEndpoint(cand.pid, port, proto, token, cand.appDataDir, hostType = cand.hostType)
                    }
                    if (activeEndpoint != null) {
                        endpointCache[cand.pid] = activeEndpoint
                        val ok = trySendRpc(activeEndpoint.protocol, activeEndpoint.port, activeEndpoint.csrfToken, "SetCloudCodeURL", payload)
                        if (ok) {
                            AppLog.i(TAG) { "成功向 LS (pid=${cand.pid}, port=${activeEndpoint.port}, host=${cand.hostType}) 注入 CloudCodeURL: $effectiveUrl" }
                            return@async 1
                        }
                    }
                    0
                }
            }.awaitAll().sum()
        }

        return successCount + slowSuccess
    }

    /**
     * 自动向当前被接管（MANAGED）且未对齐注入 endpoint 的 Language Server 进程补齐注入。
     *
     * 每轮巡检都重新下发，不做「已注入」跳过判断。原因是进程环境变量只是启动时的静态快照，
     * 不会随运行时重定向更新：宿主可能在运行中自行切走端点（例如连不上代理后回退直连），
     * 此时环境变量仍显示原值，任何基于它的跳过判断都会漏掉这种漂移。注入本身幂等，代价是一次本地 RPC。
     */
    suspend fun ensureInjectedIfManaged(targetHost: HostType, endpoint: String): Int {
        if (endpoint.isBlank()) return 0
        val candidates = discoverRunningLanguageServers().filter { it.hostType == targetHost }
        if (candidates.isEmpty()) return 0
        pruneReinjectionTimestamps(candidates.map { it.pid })
        val now = System.currentTimeMillis()
        var injected = 0
        for (cand in candidates) {
            if (isWithinReinjectionThrottle(lastInjectedAtByPid[cand.pid], now)) continue
            val activeEndpoint = endpointCache[cand.pid] ?: findActiveRpcPort(cand)?.let { (port, proto, token) ->
                ActiveLsEndpoint(cand.pid, port, proto, token, cand.appDataDir, hostType = cand.hostType)
            } ?: continue
            endpointCache[cand.pid] = activeEndpoint
            val payload = """{"url":"$endpoint"}"""
            val ok = trySendRpc(activeEndpoint.protocol, activeEndpoint.port, activeEndpoint.csrfToken, "SetCloudCodeURL", payload)
            if (ok) {
                lastInjectedAtByPid[cand.pid] = now
                injected++
                AppLog.d(TAG) { "已为 LS 进程 (pid=${cand.pid}, host=$targetHost) 对齐 CloudCodeURL: $endpoint" }
            }
        }
        return injected
    }

    /** 清理已退出进程的节流记录，避免 PID 复用后误判为「刚注入过」。 */
    internal fun pruneReinjectionTimestamps(alivePids: Collection<String>) {
        pruneReinjectionTimestamps(lastInjectedAtByPid, alivePids)
    }

    /** 清理逻辑对任意记录表生效，便于在不触碰全局状态的前提下验证。 */
    internal fun pruneReinjectionTimestamps(cache: MutableMap<String, Long>, alivePids: Collection<String>) {
        if (cache.isEmpty()) return
        val alive = alivePids.toSet()
        cache.keys.removeIf { it !in alive }
    }

    /** 距上次注入不足节流间隔时应跳过本轮，避免每轮巡检都触发一次目录回源。 */
    internal fun isWithinReinjectionThrottle(lastInjectedAt: Long?, now: Long): Boolean =
        lastInjectedAt != null && now - lastInjectedAt < REINJECT_INTERVAL_MILLIS

    /**
     * 从 Hub 根页面内嵌 HTML 中解析提取 window.__APP_CONFIG__.csrfToken
     */
    fun extractCsrfFromHubHtml(protocol: String, port: Int): String? {
        var connection: HttpURLConnection? = null
        return try {
            val url = "$protocol://127.0.0.1:$port/"
            connection = URI(url).toURL().openConnection(Proxy.NO_PROXY) as HttpURLConnection
            connection.useCaches = false
            if (connection is HttpsURLConnection) {
                connection.sslSocketFactory = trustAllSslContext.socketFactory
                connection.hostnameVerifier = HostnameVerifier { _, _ -> true }
            }
            connection.requestMethod = "GET"
            connection.connectTimeout = 200
            connection.readTimeout = 300
            val code = connection.responseCode
            if (code == 200) {
                val body = connection.inputStream.bufferedReader(Charsets.UTF_8).use { it.readText() }
                HTML_CSRF_TOKEN_REGEX.find(body)?.groupValues?.get(1)
            } else null
        } catch (_: Exception) {
            null
        } finally {
            connection?.disconnect()
        }
    }

    /**
     * 并发竞速探测候选端口，命中首个健康端点立即返回 (port, protocol, effectiveCsrfToken)
     */
    private suspend fun findActiveRpcPort(cand: LsProcessCandidate): Triple<Int, String, String>? = coroutineScope {
        val ports = getListeningPortsForPid(cand.pid)
        if (ports.isEmpty()) return@coroutineScope null

        val channel = Channel<Triple<Int, String, String>?>(Channel.UNLIMITED)
        ports.forEach { port ->
            launch(Dispatchers.IO) {
                var token = cand.csrfToken
                if (token.isBlank()) {
                    token = extractCsrfFromHubHtml("http", port)
                        ?: extractCsrfFromHubHtml("https", port).orEmpty()
                }
                val hit = when {
                    probePort("https", port, token) -> Triple(port, "https", token)
                    probePort("http", port, token) -> Triple(port, "http", token)
                    else -> null
                }
                channel.send(hit)
            }
        }

        var remaining = ports.size
        while (remaining > 0) {
            val res = channel.receive()
            remaining--
            if (res != null) {
                coroutineContext.cancelChildren()
                return@coroutineScope res
            }
        }
        null
    }

    private fun probePort(protocol: String, port: Int, csrfToken: String): Boolean {
        return probeEndpoint(protocol, port, csrfToken, "Heartbeat") ||
                probeEndpoint(protocol, port, csrfToken, "GetHeartbeat")
    }

    private fun probeEndpoint(protocol: String, port: Int, csrfToken: String, method: String): Boolean {
        var connection: HttpURLConnection? = null
        return try {
            val url = "$protocol://127.0.0.1:$port/exa.language_server_pb.LanguageServerService/$method"
            connection = URI(url).toURL().openConnection(Proxy.NO_PROXY) as HttpURLConnection
            connection.useCaches = false
            if (connection is HttpsURLConnection) {
                connection.sslSocketFactory = trustAllSslContext.socketFactory
                connection.hostnameVerifier = HostnameVerifier { _, _ -> true }
            }
            connection.requestMethod = "POST"
            connection.connectTimeout = 800
            connection.readTimeout = 1000
            connection.setRequestProperty("Content-Type", "application/json")
            connection.setRequestProperty("Connect-Protocol-Version", "1")
            if (csrfToken.isNotBlank()) {
                connection.setRequestProperty("X-Codeium-Csrf-Token", csrfToken)
            }
            val code = connection.responseCode
            runCatching { connection.inputStream?.close() }
            runCatching { connection.errorStream?.close() }
            code in 200..499
        } catch (_: Exception) {
            false
        } finally {
            connection?.disconnect()
        }
    }

    private fun trySendRpc(protocol: String, port: Int, csrfToken: String, method: String, payload: String): Boolean {
        var connection: HttpURLConnection? = null
        return try {
            val url = "$protocol://127.0.0.1:$port/exa.language_server_pb.LanguageServerService/$method"
            connection = URI(url).toURL().openConnection(Proxy.NO_PROXY) as HttpURLConnection
            connection.useCaches = false
            if (connection is HttpsURLConnection) {
                connection.sslSocketFactory = trustAllSslContext.socketFactory
                connection.hostnameVerifier = HostnameVerifier { _, _ -> true }
            }

            connection.requestMethod = "POST"
            connection.connectTimeout = 1000
            connection.readTimeout = 1500
            connection.doOutput = true
            connection.setRequestProperty("Content-Type", "application/json")
            connection.setRequestProperty("Connect-Protocol-Version", "1")
            connection.setRequestProperty("X-Codeium-Csrf-Token", csrfToken)

            connection.outputStream.use { os ->
                os.write(payload.toByteArray(Charsets.UTF_8))
                os.flush()
            }

            val code = connection.responseCode
            runCatching { connection.inputStream?.close() }
            runCatching { connection.errorStream?.close() }
            code == 200
        } catch (_: Exception) {
            false
        } finally {
            connection?.disconnect()
        }
    }
}
