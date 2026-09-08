package com.yuzhiqiang.antigravity.session.data.sync

import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.data.usage.ProtobufLite
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.session.domain.model.SessionSourceType
import io.ktor.client.HttpClient
import io.ktor.client.engine.okhttp.OkHttp
import io.ktor.client.plugins.HttpTimeout
import io.ktor.client.request.header
import io.ktor.client.request.post
import io.ktor.client.request.setBody
import io.ktor.http.ContentType
import io.ktor.http.HttpStatusCode
import io.ktor.http.contentType
import kotlinx.coroutines.*
import kotlinx.serialization.json.*
import java.io.File
import java.sql.DriverManager
import java.util.Base64
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit

/**
 * 跨宿主客户端（Antigravity App / IDE / CLI）会话标题全量物理同步与运行时热刷新服务。
 * 解决“在 Studio 中修改标题后，官方 App 和 IDE 无法感知和刷新”的核心断层问题。
 */
object SessionHostSyncService {

    private const val TAG = "SessionHostSyncService"

    val IDE_TRAJECTORY_SUMMARIES_KEYS = listOf(
        "antigravityIdeUnifiedStateSync.trajectorySummaries",
        "antigravityUnifiedStateSync.trajectorySummaries",
        "antigravity.trajectorySummaries",
        "jetsam.trajectorySummaries",
        "antigravity.prioritizedTrajectories"
    )

    data class ActiveLsEndpoint(
        val pid: String,
        val port: Int,
        val protocol: String,
        val csrfToken: String,
        val appDataDir: String = "",
        val timestamp: Long = System.currentTimeMillis()
    )

    // 对齐 Cockpit：维护 30 秒 LS 端点与端口内存缓存，杜绝重复执行耗时的 ps/lsof 系统调用
    private val endpointCache = ConcurrentHashMap<String, ActiveLsEndpoint>()
    private const val ENDPOINT_CACHE_TTL_MS = 30_000L

    private val CSRF_TOKEN_REGEX = Regex("""--csrf_token(?:=|\s+)([A-Za-z0-9\-_]+)""")
    private val APP_DATA_DIR_REGEX = Regex("""--app_data_dir(?:=|\s+)([A-Za-z0-9\-_]+)""")
    private val LISTEN_PORT_REGEX = Regex(""":(\d+)\s+\(LISTEN\)""")

    private val broadcastScope = CoroutineScope(Dispatchers.IO + SupervisorJob())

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

    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
    }

    /**
     * 统一入口：根据会话所属的来源类型，全量物理同步目标宿主的持久化索引，并尝试触发运行时热刷新
     */
    fun syncRename(
        sourceType: SessionSourceType,
        sessionId: String,
        newTitle: String,
        userHome: File,
        stateDbFile: File? = null
    ): Boolean {
        var overallSuccess = false

        when (sourceType) {
            SessionSourceType.STANDALONE_APP -> {
                val pbOk = syncAppPbTitle(sessionId, newTitle, userHome)
                val pbtxtOk = syncAppPbtxtTitle(sessionId, newTitle, userHome)
                overallSuccess = pbOk || pbtxtOk
            }
            SessionSourceType.IDE -> {
                val dbOk = syncIdeStateDbTitle(sessionId, newTitle, stateDbFile)
                val pbtxtOk = syncIdePbtxtTitle(sessionId, newTitle, userHome)
                overallSuccess = dbOk || pbtxtOk
            }
            SessionSourceType.CLI -> {
                overallSuccess = syncCliHistoryTitle(sessionId, newTitle, userHome)
            }
        }

        // 物理写盘完成后，异步解耦触发运行时热刷新广播（毫秒级直达宿主，不阻塞调用方主流程）
        broadcastScope.launch {
            runCatching {
                broadcastHotReload(sessionId, newTitle)
            }
        }

        return overallSuccess
    }

    /**
     * 统一入口：全宿主深度擦除（Deep Purge）。
     * 无论该会话来自何处，彻底从 App (agyhub_summaries_proto.pb)、IDE (state.vscdb)、CLI (history.jsonl)
     * 以及各端 annotations 注解中彻底剔除该会话索引，并向运行中的宿主广播删除事件。
     * 杜绝出现“Studio 或插件删除了会话，宿主侧边栏仍留有标题，点击加载不出内容”的幽灵会话。
     */
    fun purgeHostSession(
        sessionId: String,
        userHome: File,
        stateDbFile: File? = null
    ): Boolean {
        val appPbOk = deleteAppPbSummary(sessionId, userHome)
        val ideDbOk = deleteIdeStateDbSummary(sessionId, stateDbFile)
        val cliOk = deleteCliHistoryEntry(sessionId, userHome)
        val annoOk = deleteHostAnnotations(sessionId, userHome)

        // 异步向运行中的宿主发送运行时删除事件，促使宿主释放内存会话，不阻塞主流程
        broadcastScope.launch {
            runCatching {
                broadcastDeleteEvent(sessionId)
            }
        }

        return appPbOk || ideDbOk || cliOk || annoOk
    }

    // ──────────────────────────────────────────────────────────────────────────
    // 1. Antigravity App 物理真源同步 (agyhub_summaries_proto.pb + annotations)
    // ──────────────────────────────────────────────────────────────────────────

    fun syncAppPbTitle(sessionId: String, newTitle: String, userHome: File): Boolean {
        val summaryFile = File(userHome, ".gemini/antigravity/agyhub_summaries_proto.pb")
        if (!summaryFile.exists() || !summaryFile.isFile || summaryFile.length() <= 0L) return false

        return try {
            val rawBytes = summaryFile.readBytes()
            val topFields = ProtobufLite.readFields(rawBytes)
            var changed = false
            val newTopBytes = ArrayList<Byte>()

            for (field in topFields) {
                if (field.number != 1 || field.wireType != 2 || field.bytes == null) {
                    newTopBytes.addAll(field.rawBytes.asIterable())
                    continue
                }

                val entryFields = ProtobufLite.readFields(field.bytes)
                val id = ProtobufLite.findField(entryFields, 1, 2)?.asString().orEmpty()

                if (id == sessionId) {
                    val summaryBytes = ProtobufLite.findField(entryFields, 2, 2)?.bytes
                    if (summaryBytes != null) {
                        val sumFields = ProtobufLite.readFields(summaryBytes)
                        val newSummaryBytes = ArrayList<Byte>()
                        var titleReplaced = false

                        for (sf in sumFields) {
                            if (sf.number == 1 && sf.wireType == 2) {
                                if (!titleReplaced) {
                                    newSummaryBytes.addAll(ProtobufLite.encodeString(1, newTitle).asIterable())
                                    titleReplaced = true
                                }
                                continue
                            }
                            newSummaryBytes.addAll(sf.rawBytes.asIterable())
                        }
                        if (!titleReplaced) {
                            val encoded = ProtobufLite.encodeString(1, newTitle)
                            newSummaryBytes.addAll(0, encoded.toList())
                        }

                        // 重构 entry
                        val newEntryBytes = ArrayList<Byte>()
                        for (ef in entryFields) {
                            if (ef.number == 2 && ef.wireType == 2) {
                                val summaryChunk = ProtobufLite.encodeLengthDelimited(2, newSummaryBytes.toByteArray())
                                newEntryBytes.addAll(summaryChunk.asIterable())
                                continue
                            }
                            newEntryBytes.addAll(ef.rawBytes.asIterable())
                        }

                        val outerEntry = ProtobufLite.encodeLengthDelimited(1, newEntryBytes.toByteArray())
                        newTopBytes.addAll(outerEntry.asIterable())
                        changed = true
                        continue
                    }
                }

                newTopBytes.addAll(field.rawBytes.asIterable())
            }

            if (changed) {
                val success = AtomicFileWriter.writeBytes(summaryFile, newTopBytes.toByteArray()).isSuccess
                AppLog.i(TAG) { "已物理同步 Antigravity App 会话标题至 agyhub_summaries_proto.pb (id=$sessionId, success=$success)" }
                return success
            }
            false
        } catch (e: Throwable) {
            AppLog.w(TAG, e) { "同步 App pb 标题失败: ${e.message}" }
            false
        }
    }

    fun syncAppPbtxtTitle(sessionId: String, newTitle: String, userHome: File): Boolean {
        val annotationsDir = File(userHome, ".gemini/antigravity/annotations")
        val pbtxtFile = File(annotationsDir, "$sessionId.pbtxt")
        return updatePbtxtTitle(annotationsDir, pbtxtFile, newTitle)
    }

    /**
     * 物理从 agyhub_summaries_proto.pb 中剔除指定会话条目并原子写回
     */
    fun deleteAppPbSummary(sessionId: String, userHome: File): Boolean {
        val summaryFile = File(userHome, ".gemini/antigravity/agyhub_summaries_proto.pb")
        if (!summaryFile.exists() || !summaryFile.isFile || summaryFile.length() <= 0L) return false

        return try {
            val rawBytes = summaryFile.readBytes()
            val topFields = ProtobufLite.readFields(rawBytes)
            var changed = false
            val newTopBytes = ArrayList<Byte>()

            for (field in topFields) {
                if (field.number != 1 || field.wireType != 2 || field.bytes == null) {
                    newTopBytes.addAll(field.rawBytes.asIterable())
                    continue
                }

                try {
                    val entryFields = ProtobufLite.readFields(field.bytes)
                    val id = ProtobufLite.findField(entryFields, 1, 2)?.asString().orEmpty()
                    if (id == sessionId) {
                        changed = true
                        continue
                    }
                } catch (_: Throwable) {}

                newTopBytes.addAll(field.rawBytes.asIterable())
            }

            if (changed) {
                val success = AtomicFileWriter.writeBytes(summaryFile, newTopBytes.toByteArray()).isSuccess
                AppLog.i(TAG) { "已物理从 agyhub_summaries_proto.pb 彻底剔除会话条目 (id=$sessionId, success=$success)" }
                return success
            }
            false
        } catch (e: Throwable) {
            AppLog.w(TAG, e) { "从 App pb 剔除会话失败: ${e.message}" }
            false
        }
    }

    // ──────────────────────────────────────────────────────────────────────────
    // 2. Antigravity IDE 物理真源同步 (state.vscdb SQLite + annotations)
    // ──────────────────────────────────────────────────────────────────────────

    fun syncIdeStateDbTitle(sessionId: String, newTitle: String, stateDbFile: File?): Boolean {
        if (stateDbFile == null || !stateDbFile.exists() || !stateDbFile.isFile) return false

        return try {
            Class.forName("org.sqlite.JDBC")
            DriverManager.getConnection("jdbc:sqlite:${stateDbFile.absolutePath}").use { conn ->
                conn.createStatement().use { stmt ->
                    stmt.queryTimeout = 5
                    stmt.execute("PRAGMA busy_timeout = 3000;")
                }

                val keysToTry = IDE_TRAJECTORY_SUMMARIES_KEYS

                var anyUpdated = false

                for (targetKey in keysToTry) {
                    var rawBase64: String? = null
                    conn.prepareStatement("SELECT value FROM ItemTable WHERE key = ?").use { stmt ->
                        stmt.setString(1, targetKey)
                        stmt.executeQuery().use { rs ->
                            if (rs.next()) {
                                rawBase64 = rs.getString("value")
                            }
                        }
                    }

                    if (rawBase64.isNullOrBlank()) continue

                    val updatedBase64 = updateTrajectorySummariesBase64(rawBase64!!, sessionId, newTitle)
                    if (updatedBase64 != null && updatedBase64 != rawBase64) {
                        conn.prepareStatement("UPDATE ItemTable SET value = ? WHERE key = ?").use { stmt ->
                            stmt.setString(1, updatedBase64)
                            stmt.setString(2, targetKey)
                            stmt.executeUpdate()
                        }
                        anyUpdated = true
                        AppLog.i(TAG) { "已物理更新 IDE state.vscdb 中 key=$targetKey 的会话标题 (id=$sessionId)" }
                    }
                }

                anyUpdated
            }
        } catch (e: Throwable) {
            AppLog.w(TAG, e) { "同步 IDE state.vscdb 失败: ${e.message}" }
            false
        }
    }

    fun syncIdePbtxtTitle(sessionId: String, newTitle: String, userHome: File): Boolean {
        val annotationsDir = File(userHome, ".gemini/antigravity-ide/annotations")
        val pbtxtFile = File(annotationsDir, "$sessionId.pbtxt")
        return updatePbtxtTitle(annotationsDir, pbtxtFile, newTitle)
    }

    /**
     * 对 IDE state.vscdb 中的 Base64 Protobuf 进行无损重构并替换目标会话标题
     */
    internal fun updateTrajectorySummariesBase64(rawBase64: String, sessionId: String, newTitle: String): String? {
        val cleaned = rawBase64.trim().removeSurrounding("\"").replace("\r", "").replace("\n", "")
        val decodedBytes = try {
            Base64.getDecoder().decode(cleaned)
        } catch (_: Throwable) {
            try {
                Base64.getMimeDecoder().decode(cleaned)
            } catch (_: Throwable) {
                Base64.getUrlDecoder().decode(cleaned)
            }
        }

        val topFields = ProtobufLite.readFields(decodedBytes)
        var changed = false
        val newTopBytes = ArrayList<Byte>()

        for (field in topFields) {
            if (field.number != 1 || field.wireType != 2 || field.bytes == null) {
                newTopBytes.addAll(field.rawBytes.asIterable())
                continue
            }

            try {
                val entryFields = ProtobufLite.readFields(field.bytes)
                val id = ProtobufLite.findField(entryFields, 1, 2)?.asString().orEmpty()

                if (id == sessionId) {
                    val rowBlob = ProtobufLite.findField(entryFields, 2, 2)?.bytes
                    if (rowBlob != null) {
                        val rowFields = ProtobufLite.readFields(rowBlob)
                        val b64Field = ProtobufLite.findField(rowFields, 1, 2)
                        if (b64Field?.bytes != null) {
                            val innerB64Str = b64Field.asString().trim()
                            val innerBytes = Base64.getDecoder().decode(innerB64Str)
                            val innerFields = ProtobufLite.readFields(innerBytes)
                            val newInnerBytes = ArrayList<Byte>()
                            var titleReplaced = false

                            for (inf in innerFields) {
                                if (inf.number == 1 && inf.wireType == 2) {
                                    if (!titleReplaced) {
                                        newInnerBytes.addAll(ProtobufLite.encodeString(1, newTitle).asIterable())
                                        titleReplaced = true
                                    }
                                    continue
                                }
                                newInnerBytes.addAll(inf.rawBytes.asIterable())
                            }
                            if (!titleReplaced) {
                                val encoded = ProtobufLite.encodeString(1, newTitle)
                                newInnerBytes.addAll(0, encoded.toList())
                            }

                            val newInnerB64 = Base64.getEncoder().encodeToString(newInnerBytes.toByteArray())
                            val newRowBlob = ProtobufLite.encodeString(1, newInnerB64)

                            // 重构 entry
                            val newEntryBytes = ArrayList<Byte>()
                            for (ef in entryFields) {
                                if (ef.number == 2 && ef.wireType == 2) {
                                    val rowChunk = ProtobufLite.encodeLengthDelimited(2, newRowBlob)
                                    newEntryBytes.addAll(rowChunk.asIterable())
                                    continue
                                }
                                newEntryBytes.addAll(ef.rawBytes.asIterable())
                            }

                            val outerEntry = ProtobufLite.encodeLengthDelimited(1, newEntryBytes.toByteArray())
                            newTopBytes.addAll(outerEntry.asIterable())
                            changed = true
                            continue
                        }
                    }
                }
            } catch (_: Throwable) {}

            newTopBytes.addAll(field.rawBytes.asIterable())
        }

        if (!changed) return null
        return Base64.getEncoder().encodeToString(newTopBytes.toByteArray())
    }

    /**
     * 物理从 IDE state.vscdb 中彻底剔除指定会话的 Base64 Protobuf 索引
     */
    fun deleteIdeStateDbSummary(sessionId: String, stateDbFile: File?): Boolean {
        if (stateDbFile == null || !stateDbFile.exists() || !stateDbFile.isFile) return false

        return try {
            Class.forName("org.sqlite.JDBC")
            DriverManager.getConnection("jdbc:sqlite:${stateDbFile.absolutePath}").use { conn ->
                conn.createStatement().use { stmt ->
                    stmt.queryTimeout = 5
                    stmt.execute("PRAGMA busy_timeout = 3000;")
                }

                val keysToInspect = linkedSetOf<String>()
                keysToInspect.addAll(IDE_TRAJECTORY_SUMMARIES_KEYS)

                try {
                    conn.createStatement().use { stmt ->
                        stmt.executeQuery("SELECT key FROM ItemTable WHERE key LIKE '%trajectorySummaries%' OR key LIKE '%prioritizedTrajectories%'").use { rs ->
                            while (rs.next()) {
                                val k = rs.getString(1)
                                if (!k.isNullOrBlank()) {
                                    keysToInspect.add(k)
                                }
                            }
                        }
                    }
                } catch (_: Throwable) {}

                var anyUpdated = false

                for (targetKey in keysToInspect) {
                    var rawBase64: String? = null
                    conn.prepareStatement("SELECT value FROM ItemTable WHERE key = ?").use { stmt ->
                        stmt.setString(1, targetKey)
                        stmt.executeQuery().use { rs ->
                            if (rs.next()) {
                                rawBase64 = rs.getString("value")
                            }
                        }
                    }

                    if (rawBase64.isNullOrBlank()) continue

                    val updatedBase64 = deleteTrajectorySummaryFromBase64(rawBase64!!, sessionId)
                    if (updatedBase64 != null && updatedBase64 != rawBase64) {
                        conn.prepareStatement("UPDATE ItemTable SET value = ? WHERE key = ?").use { stmt ->
                            stmt.setString(1, updatedBase64)
                            stmt.setString(2, targetKey)
                            stmt.executeUpdate()
                        }
                        anyUpdated = true
                        AppLog.i(TAG) { "已物理从 IDE state.vscdb 中 key=$targetKey 彻底抹除会话索引 (id=$sessionId)" }
                    }
                }

                anyUpdated
            }
        } catch (e: Throwable) {
            AppLog.w(TAG, e) { "从 IDE state.vscdb 抹除会话索引失败: ${e.message}" }
            false
        }
    }

    /**
     * 对 IDE state.vscdb 中的 Base64 Protobuf 剔除指定 sessionId 的 entry
     */
    internal fun deleteTrajectorySummaryFromBase64(rawBase64: String, sessionId: String): String? {
        val cleaned = rawBase64.trim().removeSurrounding("\"").replace("\r", "").replace("\n", "")
        val decodedBytes = try {
            Base64.getDecoder().decode(cleaned)
        } catch (_: Throwable) {
            try {
                Base64.getMimeDecoder().decode(cleaned)
            } catch (_: Throwable) {
                Base64.getUrlDecoder().decode(cleaned)
            }
        }

        val topFields = ProtobufLite.readFields(decodedBytes)
        var changed = false
        val newTopBytes = ArrayList<Byte>()

        for (field in topFields) {
            if (field.number != 1 || field.wireType != 2 || field.bytes == null) {
                newTopBytes.addAll(field.rawBytes.asIterable())
                continue
            }

            try {
                val entryFields = ProtobufLite.readFields(field.bytes)
                val id = ProtobufLite.findField(entryFields, 1, 2)?.asString().orEmpty()
                if (id == sessionId) {
                    changed = true
                    continue // 剔除该条目
                }
            } catch (_: Throwable) {}

            newTopBytes.addAll(field.rawBytes.asIterable())
        }

        if (!changed) return null
        return Base64.getEncoder().encodeToString(newTopBytes.toByteArray())
    }

    // ──────────────────────────────────────────────────────────────────────────
    // 3. Antigravity CLI 物理真源同步 (history.jsonl)
    // ──────────────────────────────────────────────────────────────────────────

    fun syncCliHistoryTitle(sessionId: String, newTitle: String, userHome: File): Boolean {
        val historyFile = File(userHome, ".gemini/antigravity-cli/history.jsonl")
        if (!historyFile.exists() || !historyFile.isFile) return false

        return try {
            val lines = historyFile.readLines()
            var changed = false
            val updatedLines = lines.map { line ->
                val trimmed = line.trim()
                if (trimmed.isNotBlank() && trimmed.contains(sessionId)) {
                    runCatching {
                        val obj = json.parseToJsonElement(trimmed).jsonObject.toMutableMap()
                        if (obj["conversationId"]?.jsonPrimitive?.contentOrNull == sessionId) {
                            obj["display"] = JsonPrimitive(newTitle)
                            changed = true
                            return@map JsonObject(obj).toString()
                        }
                    }
                }
                line
            }

            if (changed) {
                val success = AtomicFileWriter.writeText(historyFile, updatedLines.joinToString("\n") + "\n").isSuccess
                AppLog.i(TAG) { "已物理同步 Antigravity CLI 会话标题至 history.jsonl (id=$sessionId, success=$success)" }
                return success
            }
            false
        } catch (e: Throwable) {
            AppLog.w(TAG, e) { "同步 CLI history.jsonl 失败: ${e.message}" }
            false
        }
    }

    /**
     * 物理从 CLI history.jsonl 中彻底移除指定会话行
     */
    fun deleteCliHistoryEntry(sessionId: String, userHome: File): Boolean {
        val historyFile = File(userHome, ".gemini/antigravity-cli/history.jsonl")
        if (!historyFile.exists() || !historyFile.isFile) return false

        return try {
            val lines = historyFile.readLines()
            var changed = false
            val remainingLines = lines.filterNot { line ->
                val trimmed = line.trim()
                if (trimmed.isNotBlank() && trimmed.contains(sessionId)) {
                    try {
                        val obj = json.parseToJsonElement(trimmed).jsonObject
                        if (obj["conversationId"]?.jsonPrimitive?.contentOrNull == sessionId) {
                            changed = true
                            return@filterNot true
                        }
                    } catch (_: Throwable) {}
                }
                false
            }

            if (changed) {
                val success = AtomicFileWriter.writeText(
                    historyFile,
                    remainingLines.joinToString("\n", postfix = if (remainingLines.isNotEmpty()) "\n" else "")
                ).isSuccess
                AppLog.i(TAG) { "已从 CLI history.jsonl 彻底移除会话记录 (id=$sessionId, success=$success)" }
                return success
            }
            false
        } catch (e: Throwable) {
            AppLog.w(TAG, e) { "从 CLI history.jsonl 移除会话失败: ${e.message}" }
            false
        }
    }

    // ──────────────────────────────────────────────────────────────────────────
    // 4. 单会话 ProtoText 注解辅助 (annotations/*.pbtxt)
    // ──────────────────────────────────────────────────────────────────────────

    fun deleteHostAnnotations(sessionId: String, userHome: File): Boolean {
        var anyDeleted = false
        val appAnno = File(userHome, ".gemini/antigravity/annotations/$sessionId.pbtxt")
        if (appAnno.exists()) {
            if (appAnno.delete()) anyDeleted = true
        }
        val ideAnno = File(userHome, ".gemini/antigravity-ide/annotations/$sessionId.pbtxt")
        if (ideAnno.exists()) {
            if (ideAnno.delete()) anyDeleted = true
        }
        return anyDeleted
    }

    private fun updatePbtxtTitle(annotationsDir: File, pbtxtFile: File, newTitle: String): Boolean {
        return try {
            if (!annotationsDir.exists()) annotationsDir.mkdirs()
            val existing = if (pbtxtFile.exists()) pbtxtFile.readText(Charsets.UTF_8) else ""
            val escapedTitle = newTitle.replace("\\", "\\\\").replace("\"", "\\\"").replace("\n", "\\n")
            val newTitleToken = "title: \"$escapedTitle\""

            val titleRegex = Regex("""title:\s*"(?:\\.|[^"\\])*"""")
            val newContent = if (titleRegex.containsMatchIn(existing)) {
                existing.replace(titleRegex, newTitleToken)
            } else {
                if (existing.trim().isEmpty()) newTitleToken + "\n" else "$newTitleToken\n" + existing.trim() + "\n"
            }

            val writeOk = AtomicFileWriter.writeText(pbtxtFile, newContent).isSuccess
            if (writeOk) {
                pbtxtFile.setLastModified(System.currentTimeMillis())
            }
            writeOk
        } catch (e: Throwable) {
            AppLog.w(TAG, e) { "更新 pbtxt 注解失败: ${e.message}" }
            false
        }
    }

    // ──────────────────────────────────────────────────────────────────────────
    // 5. 正在运行的宿主运行时即时热刷新 (ConnectRPC UpdateConversationAnnotations)
    // ──────────────────────────────────────────────────────────────────────────

    data class LsProcessCandidate(
        val pid: String,
        val csrfToken: String,
        val appDataDir: String = "",
        val isGlobal: Boolean = true
    )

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
                    if (line.contains("language_server") && line.contains("--csrf_token")) {
                        val pid = line.trim().substringBefore(' ').trim()
                        val csrf = CSRF_TOKEN_REGEX.find(line)?.groupValues?.get(1)
                        val appData = APP_DATA_DIR_REGEX.find(line)?.groupValues?.get(1).orEmpty()
                        val isGlobal = !line.contains("--workspace_id")
                        if (!csrf.isNullOrBlank() && pid.isNotBlank()) {
                            results.add(LsProcessCandidate(pid = pid, csrfToken = csrf, appDataDir = appData, isGlobal = isGlobal))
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
                ?: findActiveRpcPort(cand)?.let { (port, proto) ->
                    ActiveLsEndpoint(cand.pid, port, proto, cand.csrfToken, cand.appDataDir)
                }

            if (endpoint != null) {
                endpointCache[cand.pid] = endpoint
                val success = trySendRpc(endpoint.protocol, endpoint.port, cand.csrfToken, "UpdateConversationAnnotations", payload)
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
            val activePortInfo = endpointCache[cand.pid]?.takeIf { now - it.timestamp < ENDPOINT_CACHE_TTL_MS }?.let { Pair(it.port, it.protocol) }
                ?: findActiveRpcPort(cand)

            if (activePortInfo != null) {
                val (port, proto) = activePortInfo
                val deletePayload = """{"cascade_id":"$sessionId"}"""
                val updatePayload = """{"cascade_id":"$sessionId","annotations":{"title":""},"merge_annotations":false}"""
                val success = trySendRpc(proto, port, cand.csrfToken, "DeleteCascadeTrajectory", deletePayload) ||
                        trySendRpc(proto, port, cand.csrfToken, "UpdateConversationAnnotations", updatePayload)
                if (success) {
                    endpointCache[cand.pid] = ActiveLsEndpoint(
                        pid = cand.pid,
                        port = port,
                        protocol = proto,
                        csrfToken = cand.csrfToken,
                        appDataDir = cand.appDataDir,
                        timestamp = System.currentTimeMillis()
                    )
                    AppLog.i(TAG) { "成功向宿主 LS (pid=${cand.pid}, port=$port) 推送会话删除事件: $sessionId" }
                }
            }
        }
    }

    /**
     * 并发竞速探测候选端口，命中首个健康端点立即返回
     */
    private suspend fun findActiveRpcPort(cand: LsProcessCandidate): Pair<Int, String>? = kotlinx.coroutines.coroutineScope {
        val ports = getListeningPortsForPid(cand.pid)
        if (ports.isEmpty()) return@coroutineScope null

        // 优先排列 49970..60000 范围的典型 IDE (50xxx) 与 App (49980) 端口
        val sortedPorts = ports.sortedWith(
            compareBy(
                { it !in 50000..60000 && it !in 49970..49999 },
                { it }
            )
        )

        val deferreds = sortedPorts.map { port ->
            async(Dispatchers.IO) {
                if (probePort("https", port, cand.csrfToken)) {
                    Pair(port, "https")
                } else if (probePort("http", port, cand.csrfToken)) {
                    Pair(port, "http")
                } else {
                    null
                }
            }
        }
        deferreds.firstNotNullOfOrNull { it.await() }
    }

    private fun probePort(protocol: String, port: Int, csrfToken: String): Boolean {
        return try {
            val url = "$protocol://127.0.0.1:$port/exa.language_server_pb.LanguageServerService/GetHeartbeat"
            val connection = java.net.URI(url).toURL().openConnection() as java.net.HttpURLConnection
            if (connection is javax.net.ssl.HttpsURLConnection) {
                connection.sslSocketFactory = trustAllSslContext.socketFactory
                connection.hostnameVerifier = javax.net.ssl.HostnameVerifier { _, _ -> true }
            }
            connection.requestMethod = "POST"
            connection.connectTimeout = 150
            connection.readTimeout = 200
            connection.setRequestProperty("Content-Type", "application/json")
            connection.setRequestProperty("Connect-Protocol-Version", "1")
            connection.setRequestProperty("X-Codeium-Csrf-Token", csrfToken)
            connection.responseCode in 200..499
        } catch (_: Throwable) {
            false
        }
    }

    private fun trySendRpc(protocol: String, port: Int, csrfToken: String, method: String, payload: String): Boolean {
        return try {
            val url = "$protocol://127.0.0.1:$port/exa.language_server_pb.LanguageServerService/$method"
            val connection = java.net.URI(url).toURL().openConnection() as java.net.HttpURLConnection
            if (connection is javax.net.ssl.HttpsURLConnection) {
                connection.sslSocketFactory = trustAllSslContext.socketFactory
                connection.hostnameVerifier = javax.net.ssl.HostnameVerifier { _, _ -> true }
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

            connection.responseCode == 200
        } catch (_: Throwable) {
            false
        }
    }
}


