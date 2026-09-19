package com.yuzhiqiang.antigravity.session.data.sync

import com.yuzhiqiang.antigravity.host.model.HostType
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.cancelChildren
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch
import java.io.File
import java.net.HttpURLConnection
import java.net.Proxy
import java.net.URI
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit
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

    internal fun classifyProcessLine(processLine: String): HostType {
        val line = processLine.lowercase()
        return when {
            line.contains("antigravity ide") ||
                    line.contains("antigravity-ide") -> HostType.IDE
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
                readerThread.join(500)
                lines.toList()
            } else {
                process.destroyForcibly()
                emptyList()
            }
        } catch (_: Throwable) {
            emptyList()
        }
    }

    fun discoverRunningLanguageServers(): List<LsProcessCandidate> {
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
            } catch (e: Throwable) {
                AppLog.d(TAG) { "探测 LS 进程异常: ${e.message}" }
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
            } catch (e: Throwable) {
                AppLog.d(TAG) { "查询 PID $pid 端口异常: ${e.message}" }
            }
        }
        return ports
    }

    /**
     * 运行时热重载广播：遍历运行中的 Language Server，通过 ConnectRPC UpdateConversationAnnotations 触发内存与 UI 实时重绘。
     * 优先复用 30s 内已验证的活跃端点，未命中时优先广播 Global LS（负责 cascade 全局对话），并发竞速探活。
     */
    suspend fun broadcastHotReload(sessionId: String, newTitle: String) {
        val payload = """{"cascade_id":"$sessionId","annotations":{"title":"$newTitle"},"merge_annotations":true}"""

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

        for (cand in candidates) {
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
    }

    /**
     * 运行时删除广播：向运行中的 Language Server 发送 DeleteCascadeTrajectory 或重置注解，促使宿主释放内存会话
     */
    suspend fun broadcastDeleteEvent(sessionId: String) {
        val candidates = discoverRunningLanguageServers()
        if (candidates.isEmpty()) return

        val now = System.currentTimeMillis()
        for (cand in candidates) {
            val activeEndpoint = endpointCache[cand.pid]?.takeIf { now - it.timestamp < ENDPOINT_CACHE_TTL_MS }
                ?: findActiveRpcPort(cand)?.let { (port, proto, token) ->
                    ActiveLsEndpoint(cand.pid, port, proto, token, cand.appDataDir)
                }

            if (activeEndpoint != null) {
                val deletePayload = """{"cascade_id":"$sessionId"}"""
                val updatePayload = """{"cascade_id":"$sessionId","annotations":{"title":""},"merge_annotations":false}"""
                val success = trySendRpc(activeEndpoint.protocol, activeEndpoint.port, activeEndpoint.csrfToken, "DeleteCascadeTrajectory", deletePayload) ||
                        trySendRpc(activeEndpoint.protocol, activeEndpoint.port, activeEndpoint.csrfToken, "UpdateConversationAnnotations", updatePayload)
                if (success) {
                    endpointCache[cand.pid] = activeEndpoint
                    AppLog.i(TAG) { "成功向宿主 LS (pid=${cand.pid}, port=${activeEndpoint.port}) 推送会话删除事件: $sessionId" }
                }
            }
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
            }
        }

        // 2. 慢通道：探测运行中的所有候选 Language Server 进程
        val candidates = discoverRunningLanguageServers()
        for (cand in candidates) {
            if (targetHost != null && cand.hostType != targetHost) {
                continue
            }
            if (cachedList.any { it.pid == cand.pid }) {
                continue
            }
            val activeEndpoint = findActiveRpcPort(cand)?.let { (port, proto, token) ->
                ActiveLsEndpoint(cand.pid, port, proto, token, cand.appDataDir, hostType = cand.hostType)
            }
            if (activeEndpoint != null) {
                endpointCache[cand.pid] = activeEndpoint
                val ok = trySendRpc(activeEndpoint.protocol, activeEndpoint.port, activeEndpoint.csrfToken, "SetCloudCodeURL", payload)
                if (ok) {
                    successCount++
                    AppLog.i(TAG) { "成功向 LS (pid=${cand.pid}, port=${activeEndpoint.port}, host=${cand.hostType}) 注入 CloudCodeURL: $effectiveUrl" }
                }
            }
        }

        return successCount
    }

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
        } catch (_: Throwable) {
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

        // 优先排列 49970..60000 范围的典型 IDE (50xxx) 与 App (49980) 端口
        val sortedPorts = ports.sortedWith(
            compareBy(
                { it !in 50000..60000 && it !in 49970..49999 },
                { it }
            )
        )

        val channel = Channel<Triple<Int, String, String>?>(Channel.UNLIMITED)
        sortedPorts.forEach { port ->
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

        var remaining = sortedPorts.size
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
            connection.connectTimeout = 150
            connection.readTimeout = 200
            connection.setRequestProperty("Content-Type", "application/json")
            connection.setRequestProperty("Connect-Protocol-Version", "1")
            if (csrfToken.isNotBlank()) {
                connection.setRequestProperty("X-Codeium-Csrf-Token", csrfToken)
            }
            val code = connection.responseCode
            runCatching { connection.inputStream?.close() }
            runCatching { connection.errorStream?.close() }
            code in 200..499
        } catch (_: Throwable) {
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
            connection.connectTimeout = 300
            connection.readTimeout = 500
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
        } catch (_: Throwable) {
            false
        } finally {
            connection?.disconnect()
        }
    }
}
