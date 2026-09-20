package com.yuzhiqiang.antigravity.session.data.source

import com.yuzhiqiang.antigravity.data.usage.ProtobufLite
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.session.domain.model.MessageRole
import com.yuzhiqiang.antigravity.session.domain.model.SessionMessage
import com.yuzhiqiang.antigravity.session.domain.model.StepType
import java.io.ByteArrayOutputStream
import java.io.File
import java.sql.DriverManager

internal object IdeSessionStorageHelper {

    fun parseStepsFromDb(dbFile: File, offset: Int, limit: Int): List<SessionMessage> {
        val result = mutableListOf<SessionMessage>()
        try {
            DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}").use { conn ->
                conn.createStatement().use { stmt ->
                    stmt.queryTimeout = 3
                    stmt.execute("PRAGMA busy_timeout = 3000; PRAGMA query_only = true;")
                    val sql = "SELECT idx, step_type, status FROM steps ORDER BY idx LIMIT $limit OFFSET $offset"
                    stmt.executeQuery(sql).use { rs ->
                        while (rs.next()) {
                            val idx = rs.getInt("idx")
                            val rawStepType = rs.getInt("step_type")
                            val stepType = StepType.fromRawCode(rawStepType)
                            val role = if (stepType == StepType.USER_INPUT) MessageRole.USER else MessageRole.ASSISTANT
                            val isZh = I18nManager.currentLanguage == AppLanguage.ZH_CN
                            val stepWord = if (isZh) "步骤" else "Step"
                            result.add(
                                SessionMessage(
                                    id = "${dbFile.nameWithoutExtension}_$idx",
                                    stepIndex = idx,
                                    stepType = stepType,
                                    role = role,
                                    label = "$stepWord #$idx (${stepType.name})",
                                    content = if (isZh) "（步骤类型：${stepType.name}）" else "(Step Type: ${stepType.name})"
                                )
                            )
                        }
                    }
                }
            }
        } catch (_: Throwable) {}
        return result
    }

    fun readWorkspaceFromDb(dbFile: File): String {
        return try {
            DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}").use { conn ->
                conn.createStatement().use { stmt ->
                    stmt.queryTimeout = 3
                    stmt.execute("PRAGMA busy_timeout = 3000; PRAGMA query_only = true;")
                    stmt.executeQuery("SELECT data FROM trajectory_metadata_blob WHERE id = 'main'").use { rs ->
                        if (rs.next()) {
                            val blob = rs.getBytes("data")
                            if (blob != null && blob.isNotEmpty()) {
                                val fields = ProtobufLite.readFields(blob)
                                val rawUri = ProtobufLite.findField(fields, 7, 2)?.asString().orEmpty()
                                if (rawUri.isNotBlank()) {
                                    WorkspacePathUtils.sanitizeWorkspacePath(rawUri)
                                } else {
                                    val f1 = ProtobufLite.findField(fields, 1, 2)?.bytes
                                    if (f1 != null && f1.isNotEmpty()) {
                                        val f1Fields = ProtobufLite.readFields(f1)
                                        val subUri = ProtobufLite.findField(f1Fields, 1, 2)?.asString()
                                            ?: ProtobufLite.findField(f1Fields, 2, 2)?.asString().orEmpty()
                                        WorkspacePathUtils.sanitizeWorkspacePath(subUri)
                                    } else ""
                                }
                            } else ""
                        } else ""
                    }
                }
            }
        } catch (_: Throwable) {
            ""
        }
    }

    fun readStepCountFromDb(dbFile: File): Int {
        return try {
            DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}").use { conn ->
                conn.createStatement().use { stmt ->
                    stmt.queryTimeout = 3
                    stmt.execute("PRAGMA busy_timeout = 3000; PRAGMA query_only = true;")
                    stmt.executeQuery("SELECT COUNT(*) as cnt FROM steps WHERE step_type = 14").use { rs ->
                        if (rs.next()) rs.getInt("cnt") else 0
                    }
                }
            }
        } catch (_: Throwable) {
            0
        }
    }


    fun updateWorkspaceInDb(dbFile: File, newWorkspacePath: String) {
        try {
            DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}").use { conn ->
                conn.createStatement().use { stmt ->
                    stmt.queryTimeout = 3
                    stmt.execute("PRAGMA busy_timeout = 3000;")
                    var existingBlob: ByteArray? = null
                    stmt.executeQuery("SELECT data FROM trajectory_metadata_blob WHERE id = 'main'").use { rs ->
                        if (rs.next()) {
                            existingBlob = rs.getBytes("data")
                        }
                    }
                    val blob = existingBlob
                    if (blob != null && blob.isNotEmpty()) {
                        val cleanPath = WorkspacePathUtils.sanitizeWorkspacePath(newWorkspacePath)
                        val newUri = if (newWorkspacePath.startsWith("file://") || newWorkspacePath.startsWith("vscode-remote://") || newWorkspacePath.startsWith("ssh://")) {
                            newWorkspacePath
                        } else {
                            "file://$cleanPath"
                        }
                        val dir = File(cleanPath).takeIf { it.exists() && it.isDirectory }
                        val updatedBlob = com.yuzhiqiang.antigravity.session.data.sync.SessionHostSyncService.updateTrajectoryMetadataBlob(blob, newUri, dir)
                        conn.prepareStatement("UPDATE trajectory_metadata_blob SET data = ? WHERE id = 'main'").use { pstmt ->
                            pstmt.setBytes(1, updatedBlob)
                            pstmt.executeUpdate()
                        }
                    }
                }
            }
        } catch (e: Exception) {
            AppLog.d("Session/DataSource") { "更新 IDE DB 工作区失败: ${e.message}" }
        }
    }

    fun replaceField7InBlob(data: ByteArray, newUri: String): ByteArray? {
        return try {
            val out = java.io.ByteArrayOutputStream()
            val uriBytes = newUri.toByteArray(Charsets.UTF_8)
            var pos = 0
            var replaced = false

            while (pos < data.size) {
                val tagPos = pos
                val tagResult = ProtobufLite.decodeVarint(data, pos, data.size) ?: break
                val tag = tagResult.first
                pos = tagResult.second
                val fieldNumber = (tag ushr 3).toInt()
                val wireType = (tag and 0x7).toInt()

                if (fieldNumber == 7 && wireType == 2) {
                    val lenResult = ProtobufLite.decodeVarint(data, pos, data.size) ?: break
                    val len = lenResult.first.toInt()
                    pos = lenResult.second + len
                    out.write(58) // 0x3A = (7 shl 3) or 2
                    writeVarintToStream(out, uriBytes.size.toLong())
                    out.write(uriBytes)
                    replaced = true
                } else {
                    val len = when (wireType) {
                        0 -> {
                            val v = ProtobufLite.decodeVarint(data, pos, data.size) ?: break
                            v.second - pos
                        }
                        1 -> 8
                        2 -> {
                            val l = ProtobufLite.decodeVarint(data, pos, data.size) ?: break
                            (l.second - pos) + l.first.toInt()
                        }
                        5 -> 4
                        else -> break
                    }
                    val fieldRawEnd = pos + len
                    if (fieldRawEnd > data.size) break
                    out.write(data, tagPos, fieldRawEnd - tagPos)
                    pos = fieldRawEnd
                }
            }

            if (!replaced) {
                out.write(58)
                writeVarintToStream(out, uriBytes.size.toLong())
                out.write(uriBytes)
            }
            out.toByteArray()
        } catch (_: Throwable) {
            null
        }
    }

    fun writeVarintToStream(out: java.io.ByteArrayOutputStream, value: Long) {
        var v = value
        while (true) {
            if ((v and 0x7FL.inv()) == 0L) {
                out.write(v.toInt())
                break
            } else {
                out.write(((v.toInt() and 0x7F) or 0x80))
                v = v ushr 7
            }
        }
    }


    fun loadIdeStateDbSummaries(stateDb: File): Map<String, TrajectorySummaryItem> {
        val summaries = mutableMapOf<String, TrajectorySummaryItem>()
        try {
            DriverManager.getConnection("jdbc:sqlite:${stateDb.absolutePath}").use { conn ->
                conn.createStatement().use { stmt ->
                    stmt.queryTimeout = 3
                    stmt.execute("PRAGMA busy_timeout = 3000; PRAGMA query_only = true;")
                    // 优先读取 antigravityIdeUnifiedStateSync.trajectorySummaries，次选 antigravityUnifiedStateSync.trajectorySummaries
                    val sql = "SELECT key, value FROM ItemTable WHERE key LIKE '%trajectorySummaries%' ORDER BY CASE WHEN key LIKE '%Ide%' THEN 0 ELSE 1 END"
                    stmt.executeQuery(sql).use { rs ->
                        while (rs.next()) {
                            val rawBase64 = rs.getString("value")
                            if (!rawBase64.isNullOrBlank()) {
                                val cleaned = rawBase64.trim().removeSurrounding("\"").replace("\r", "").replace("\n", "")
                                val decoded = TrajectorySummariesDecoder.decode(cleaned)
                                for ((id, item) in decoded) {
                                    if (!summaries.containsKey(id)) {
                                        summaries[id] = item
                                    }
                                }
                            }
                        }
                    }
                }
            }
        } catch (_: Throwable) {}
        return summaries
    }

    fun getVsCodeStateDbFiles(): List<Pair<File, String>> {
        val userHome = System.getProperty("user.home")
        val os = System.getProperty("os.name").lowercase()
        val candidates = when {
            os.contains("mac") -> listOf(
                File(userHome, "Library/Application Support/Code/User/globalStorage/state.vscdb") to "VS Code",
                File(userHome, "Library/Application Support/Code - Insiders/User/globalStorage/state.vscdb") to "VS Code Insiders",
                File(userHome, "Library/Application Support/VSCodium/User/globalStorage/state.vscdb") to "VSCodium",
                File(userHome, "Library/Application Support/Cursor/User/globalStorage/state.vscdb") to "Cursor"
            )
            os.contains("win") -> {
                val appData = System.getenv("APPDATA") ?: "$userHome/AppData/Roaming"
                listOf(
                    File(appData, "Code/User/globalStorage/state.vscdb") to "VS Code",
                    File(appData, "Code - Insiders/User/globalStorage/state.vscdb") to "VS Code Insiders",
                    File(appData, "VSCodium/User/globalStorage/state.vscdb") to "VSCodium",
                    File(appData, "Cursor/User/globalStorage/state.vscdb") to "Cursor"
                )
            }
            else -> listOf(
                File(userHome, ".config/Code/User/globalStorage/state.vscdb") to "VS Code",
                File(userHome, ".config/Code - Insiders/User/globalStorage/state.vscdb") to "VS Code Insiders",
                File(userHome, ".config/VSCodium/User/globalStorage/state.vscdb") to "VSCodium",
                File(userHome, ".config/Cursor/User/globalStorage/state.vscdb") to "Cursor"
            )
        }
        return candidates.filter { it.first.exists() }
    }

    fun getVsCodeStateDbFile(): File? {
        return getVsCodeStateDbFiles().firstOrNull()?.first
    }

    @Volatile
    private var cachedVsCodeDbPath: String? = null
    @Volatile
    private var cachedVsCodeDbModified: Long = 0L
    @Volatile
    private var cachedVsCodeSessionIds: Set<String> = emptySet()

    @Volatile
    private var cachedVsCodeMap: Map<String, String> = emptyMap()
    @Volatile
    private var cachedVsCodeMtimes: Map<String, Long> = emptyMap()

    private val UUID_REGEX = Regex("""[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}""", RegexOption.IGNORE_CASE)

    fun loadVsCodeExtensionSessionIds(stateDbFile: File? = getVsCodeStateDbFile()): Set<String> {
        val dbFile = stateDbFile ?: return emptySet()
        if (!dbFile.exists()) return emptySet()
        val currentPath = dbFile.absolutePath
        val currentModified = dbFile.lastModified()
        if (currentPath == cachedVsCodeDbPath && currentModified != 0L && currentModified == cachedVsCodeDbModified && cachedVsCodeSessionIds.isNotEmpty()) {
            return cachedVsCodeSessionIds
        }
        val result = mutableSetOf<String>()
        try {
            DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}").use { conn ->
                conn.createStatement().use { stmt ->
                    stmt.queryTimeout = 3
                    stmt.execute("PRAGMA busy_timeout = 3000; PRAGMA query_only = true;")
                    stmt.executeQuery("SELECT value FROM ItemTable WHERE key = 'google.google-antigravity'").use { rs ->
                        if (rs.next()) {
                            val jsonVal = rs.getString("value")
                            if (!jsonVal.isNullOrBlank()) {
                                UUID_REGEX.findAll(jsonVal).forEach { match ->
                                    result.add(match.value.lowercase())
                                }
                            }
                        }
                    }
                }
            }
            cachedVsCodeDbPath = currentPath
            cachedVsCodeDbModified = currentModified
            cachedVsCodeSessionIds = result
        } catch (_: Throwable) {}
        return result
    }

    /**
     * 全量扫描所有 VS Code 家族（正式版、Insiders、VSCodium、Cursor）数据库，返回 sessionId -> hostDetail
     */
    fun loadVsCodeSessionMap(): Map<String, String> {
        val dbFiles = getVsCodeStateDbFiles()
        if (dbFiles.isEmpty()) return emptyMap()

        val currentMtimes = dbFiles.associate { it.first.absolutePath to it.first.lastModified() }
        if (cachedVsCodeMap.isNotEmpty() && currentMtimes == cachedVsCodeMtimes) {
            return cachedVsCodeMap
        }

        val result = mutableMapOf<String, String>()
        for ((dbFile, flavor) in dbFiles) {
            try {
                DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}").use { conn ->
                    conn.createStatement().use { stmt ->
                        stmt.queryTimeout = 3
                        stmt.execute("PRAGMA busy_timeout = 3000; PRAGMA query_only = true;")
                        stmt.executeQuery("SELECT value FROM ItemTable WHERE key = 'google.google-antigravity'").use { rs ->
                            if (rs.next()) {
                                val jsonVal = rs.getString("value")
                                if (!jsonVal.isNullOrBlank()) {
                                    UUID_REGEX.findAll(jsonVal).forEach { match ->
                                        val id = match.value.lowercase()
                                        if (!result.containsKey(id)) {
                                            result[id] = flavor
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            } catch (_: Throwable) {}
        }
        cachedVsCodeMtimes = currentMtimes
        cachedVsCodeMap = result
        return result
    }

    @Volatile
    private var cachedZedDbModified: Long = 0L
    @Volatile
    private var cachedZedMap: Map<String, String> = emptyMap()

    fun getZedDbFile(): File? {
        val userHome = System.getProperty("user.home")
        val os = System.getProperty("os.name").lowercase()
        val candidates = when {
            os.contains("mac") -> listOf(
                File(userHome, "Library/Application Support/Zed/db/0-stable/db.sqlite")
            )
            os.contains("win") -> {
                val appData = System.getenv("APPDATA") ?: "$userHome/AppData/Roaming"
                val localAppData = System.getenv("LOCALAPPDATA") ?: "$userHome/AppData/Local"
                listOf(
                    File(localAppData, "Zed/db/0-stable/db.sqlite"),
                    File(appData, "Zed/db/0-stable/db.sqlite")
                )
            }
            else -> listOf(
                File(userHome, ".local/share/zed/db/0-stable/db.sqlite"),
                File(userHome, ".config/zed/db/0-stable/db.sqlite")
            )
        }
        return candidates.firstOrNull { it.exists() }
    }

    /**
     * 读取 Zed 编辑器历史数据库，返回 sessionId -> "Zed"
     */
    fun loadZedSessionMap(customDbFile: File? = null): Map<String, String> {
        val dbFile = customDbFile ?: getZedDbFile() ?: return emptyMap()
        val mtime = dbFile.lastModified()
        if (customDbFile == null && cachedZedMap.isNotEmpty() && mtime == cachedZedDbModified) {
            return cachedZedMap
        }

        val result = mutableMapOf<String, String>()
        try {
            DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}").use { conn ->
                conn.createStatement().use { stmt ->
                    stmt.queryTimeout = 3
                    stmt.execute("PRAGMA busy_timeout = 3000; PRAGMA query_only = true;")
                    stmt.executeQuery("SELECT session_id, agent_id FROM sidebar_threads WHERE session_id IS NOT NULL AND session_id != ''").use { rs ->
                        while (rs.next()) {
                            val sessionId = rs.getString("session_id")?.trim()?.lowercase()
                            if (!sessionId.isNullOrBlank()) {
                                result[sessionId] = "Zed"
                            }
                        }
                    }
                }
            }
            if (customDbFile == null) {
                cachedZedDbModified = mtime
                cachedZedMap = result
            }
        } catch (_: Throwable) {}
        return result
    }

    @Volatile
    private var cachedJetBrainsMtimes: Map<String, Long> = emptyMap()
    @Volatile
    private var cachedJetBrainsMap: Map<String, String> = emptyMap()

    fun getJetBrainsHistoryDirs(): List<Pair<File, String>> {
        val userHome = System.getProperty("user.home")
        val os = System.getProperty("os.name").lowercase()
        val parentDirs = when {
            os.contains("mac") -> listOf(
                File(userHome, "Library/Application Support/JetBrains"),
                File(userHome, "Library/Application Support/Google")
            )
            os.contains("win") -> {
                val appData = System.getenv("APPDATA") ?: "$userHome/AppData/Roaming"
                listOf(
                    File(appData, "JetBrains"),
                    File(appData, "Google")
                )
            }
            else -> listOf(
                File(userHome, ".config/JetBrains"),
                File(userHome, ".config/Google")
            )
        }

        val results = mutableListOf<Pair<File, String>>()
        for (parent in parentDirs) {
            if (!parent.exists() || !parent.isDirectory) continue
            parent.listFiles()?.forEach { productDir ->
                if (productDir.isDirectory) {
                    val historyDir = File(productDir, "aia-task-history")
                    if (historyDir.exists() && historyDir.isDirectory) {
                        val name = productDir.name
                        val prettyName = formatJetBrainsProductName(name)
                        results.add(historyDir to prettyName)
                    }
                }
            }
        }
        return results
    }

    private fun formatJetBrainsProductName(rawName: String): String {
        return when {
            rawName.contains("WebStorm", ignoreCase = true) -> "WebStorm"
            rawName.contains("IntelliJIdea", ignoreCase = true) || rawName.contains("Idea", ignoreCase = true) -> "IntelliJ IDEA"
            rawName.contains("PyCharm", ignoreCase = true) -> "PyCharm"
            rawName.contains("AndroidStudio", ignoreCase = true) -> "Android Studio"
            rawName.contains("CLion", ignoreCase = true) -> "CLion"
            rawName.contains("Rider", ignoreCase = true) -> "Rider"
            rawName.contains("GoLand", ignoreCase = true) -> "GoLand"
            rawName.contains("RustRover", ignoreCase = true) -> "RustRover"
            else -> rawName
        }
    }

    /**
     * 扫描 JetBrains 系列 IDE 的 aia-task-history 目录，返回 sessionId -> 产品名称 (如 "WebStorm")
     */
    fun loadJetBrainsSessionMap(customDirs: List<Pair<File, String>>? = null): Map<String, String> {
        val dirs = customDirs ?: getJetBrainsHistoryDirs()
        if (dirs.isEmpty()) return emptyMap()

        val currentMtimes = dirs.associate { it.first.absolutePath to it.first.lastModified() }
        if (customDirs == null && cachedJetBrainsMap.isNotEmpty() && currentMtimes == cachedJetBrainsMtimes) {
            return cachedJetBrainsMap
        }

        val result = mutableMapOf<String, String>()
        for ((historyDir, productName) in dirs) {
            try {
                historyDir.listFiles()?.forEach { file ->
                    if (file.isFile && file.name.endsWith(".agentsession")) {
                        val content = file.readText()
                        UUID_REGEX.findAll(content).forEach { match ->
                            val id = match.value.lowercase()
                            if (!result.containsKey(id)) {
                                result[id] = productName
                            }
                        }
                    }
                }
            } catch (_: Throwable) {}
        }
        cachedJetBrainsMtimes = currentMtimes
        cachedJetBrainsMap = result
        return result
    }
}
