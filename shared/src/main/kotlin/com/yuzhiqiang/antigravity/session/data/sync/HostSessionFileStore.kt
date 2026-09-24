package com.yuzhiqiang.antigravity.session.data.sync

import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.data.usage.ProtobufLite
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.session.data.source.WorkspacePathUtils
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import java.io.File
import java.sql.DriverManager

/**
 * 宿主客户端会话文件持久化存储读写器。
 * 负责各宿主物理文件（App pb/pbtxt、IDE state.vscdb SQLite、CLI history.jsonl）的读写、修改与原子落盘。
 */
object HostSessionFileStore {

    private const val TAG = "HostSessionFileStore"

    val IDE_TRAJECTORY_SUMMARIES_KEYS = listOf(
        "antigravityIdeUnifiedStateSync.trajectorySummaries",
        "antigravityUnifiedStateSync.trajectorySummaries",
        "antigravity.trajectorySummaries",
        "jetsam.trajectorySummaries",
        "antigravity.prioritizedTrajectories"
    )

    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
    }

    // ──────────────────────────────────────────────────────────────────────────
    // 1. Antigravity App 物理存储 (agyhub_summaries_proto.pb + annotations)
    // ──────────────────────────────────────────────────────────────────────────

    fun syncAppPbTitle(sessionId: String, newTitle: String, userHome: File): Boolean {
        val summaryFile = File(userHome, ".gemini/antigravity/agyhub_summaries_proto.pb")
        if (!summaryFile.exists() || !summaryFile.isFile || summaryFile.length() <= 0L) return false

        return try {
            val rawBytes = summaryFile.readBytes()
            val rewritten = TrajectoryMetadataCodec.rewriteTopEntries(rawBytes, sessionId) { entryFields ->
                val summaryBytes = ProtobufLite.findField(entryFields, 2, 2)?.bytes
                    ?: return@rewriteTopEntries TrajectoryMetadataCodec.EntryRewriteAction.Keep
                val sumFields = ProtobufLite.readFields(summaryBytes)
                val newSummaryBytes = TrajectoryMetadataCodec.replaceTitleInFields(sumFields, newTitle)
                TrajectoryMetadataCodec.EntryRewriteAction.Replace(
                    TrajectoryMetadataCodec.replaceField2(entryFields, newSummaryBytes)
                )
            }

            if (rewritten != null) {
                val success = AtomicFileWriter.writeBytes(summaryFile, rewritten).isSuccess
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

    fun deleteAppPbSummary(sessionId: String, userHome: File): Boolean {
        val summaryFile = File(userHome, ".gemini/antigravity/agyhub_summaries_proto.pb")
        if (!summaryFile.exists() || !summaryFile.isFile || summaryFile.length() <= 0L) return false

        return try {
            val rawBytes = summaryFile.readBytes()
            val rewritten = TrajectoryMetadataCodec.rewriteTopEntries(rawBytes, sessionId) {
                TrajectoryMetadataCodec.EntryRewriteAction.Delete
            }

            if (rewritten != null) {
                val success = AtomicFileWriter.writeBytes(summaryFile, rewritten).isSuccess
                AppLog.i(TAG) { "已物理从 agyhub_summaries_proto.pb 彻底剔除会话条目 (id=$sessionId, success=$success)" }
                return success
            }
            false
        } catch (e: Throwable) {
            AppLog.w(TAG, e) { "从 App pb 剔除会话失败: ${e.message}" }
            false
        }
    }

    fun syncAppPbWorkspace(sessionId: String, newWorkspacePath: String, userHome: File): Boolean {
        val summaryFile = File(userHome, ".gemini/antigravity/agyhub_summaries_proto.pb")
        if (!summaryFile.exists() || !summaryFile.isFile || summaryFile.length() <= 0L) return false

        val cleanPath = WorkspacePathUtils.sanitizeWorkspacePath(newWorkspacePath)
        val newUri = if (newWorkspacePath.startsWith("file://") || newWorkspacePath.startsWith("vscode-remote://") || newWorkspacePath.startsWith("ssh://")) {
            newWorkspacePath
        } else {
            "file://$cleanPath"
        }
        val dir = File(cleanPath).takeIf { it.exists() && it.isDirectory }

        return try {
            val rawBytes = summaryFile.readBytes()
            val rewritten = TrajectoryMetadataCodec.rewriteTopEntries(rawBytes, sessionId) { entryFields ->
                val summaryBytes = ProtobufLite.findField(entryFields, 2, 2)?.bytes
                    ?: return@rewriteTopEntries TrajectoryMetadataCodec.EntryRewriteAction.Keep
                val sumFields = ProtobufLite.readFields(summaryBytes)
                val newSummaryBytes = TrajectoryMetadataCodec.replaceWorkspaceInFields(sumFields, newUri, dir)
                TrajectoryMetadataCodec.EntryRewriteAction.Replace(
                    TrajectoryMetadataCodec.replaceField2(entryFields, newSummaryBytes)
                )
            }

            if (rewritten != null) {
                val success = AtomicFileWriter.writeBytes(summaryFile, rewritten).isSuccess
                AppLog.i(TAG) { "已物理同步 Antigravity App 会话工作区至 agyhub_summaries_proto.pb (id=$sessionId, ws=$newUri, success=$success)" }
                return success
            }
            false
        } catch (e: Throwable) {
            AppLog.w(TAG, e) { "同步 App pb 工作区失败: ${e.message}" }
            false
        }
    }

    // ──────────────────────────────────────────────────────────────────────────
    // 2. Antigravity IDE 物理存储 (state.vscdb SQLite + annotations)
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

                    val currentRawBase64 = rawBase64 ?: continue
                    if (currentRawBase64.isBlank()) continue

                    val updatedBase64 = TrajectoryMetadataCodec.updateTrajectorySummariesBase64(currentRawBase64, sessionId, newTitle)
                    if (updatedBase64 != null && updatedBase64 != currentRawBase64) {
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

                    val currentRawBase64 = rawBase64 ?: continue
                    if (currentRawBase64.isBlank()) continue

                    val updatedBase64 = TrajectoryMetadataCodec.deleteTrajectorySummaryFromBase64(currentRawBase64, sessionId)
                    if (updatedBase64 != null && updatedBase64 != currentRawBase64) {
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

    fun syncIdeStateDbWorkspace(sessionId: String, newWorkspacePath: String, stateDbFile: File?): Boolean {
        if (stateDbFile == null || !stateDbFile.exists() || !stateDbFile.isFile) return false

        val cleanPath = WorkspacePathUtils.sanitizeWorkspacePath(newWorkspacePath)
        val newUri = if (newWorkspacePath.startsWith("file://") || newWorkspacePath.startsWith("vscode-remote://") || newWorkspacePath.startsWith("ssh://")) {
            newWorkspacePath
        } else {
            "file://$cleanPath"
        }
        val dir = File(cleanPath).takeIf { it.exists() && it.isDirectory }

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

                    val currentRawBase64 = rawBase64 ?: continue
                    if (currentRawBase64.isBlank()) continue

                    val updatedBase64 = TrajectoryMetadataCodec.updateTrajectorySummariesWorkspaceBase64(currentRawBase64, sessionId, newUri, dir)
                    if (updatedBase64 != null && updatedBase64 != currentRawBase64) {
                        conn.prepareStatement("UPDATE ItemTable SET value = ? WHERE key = ?").use { stmt ->
                            stmt.setString(1, updatedBase64)
                            stmt.setString(2, targetKey)
                            stmt.executeUpdate()
                        }
                        anyUpdated = true
                        AppLog.i(TAG) { "已物理更新 IDE state.vscdb 中 key=$targetKey 的会话工作区 (id=$sessionId, ws=$newUri)" }
                    }
                }

                anyUpdated
            }
        } catch (e: Throwable) {
            AppLog.w(TAG, e) { "同步 IDE state.vscdb 工作区失败: ${e.message}" }
            false
        }
    }

    // ──────────────────────────────────────────────────────────────────────────
    // 3. Antigravity CLI 物理存储 (history.jsonl)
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

    fun syncCliHistoryWorkspace(sessionId: String, newWorkspacePath: String, userHome: File): Boolean {
        val historyFile = File(userHome, ".gemini/antigravity-cli/history.jsonl")
        if (!historyFile.exists() || !historyFile.isFile) return false

        val cleanPath = WorkspacePathUtils.sanitizeWorkspacePath(newWorkspacePath)

        return try {
            val lines = historyFile.readLines()
            var changed = false
            val updatedLines = lines.map { line ->
                val trimmed = line.trim()
                if (trimmed.isNotBlank() && trimmed.contains(sessionId)) {
                    runCatching {
                        val obj = json.parseToJsonElement(trimmed).jsonObject.toMutableMap()
                        if (obj["conversationId"]?.jsonPrimitive?.contentOrNull == sessionId) {
                            obj["workspace"] = JsonPrimitive(cleanPath)
                            changed = true
                            return@map JsonObject(obj).toString()
                        }
                    }
                }
                line
            }

            if (changed) {
                val success = AtomicFileWriter.writeText(historyFile, updatedLines.joinToString("\n") + "\n").isSuccess
                AppLog.i(TAG) { "已物理同步 Antigravity CLI 会话工作区至 history.jsonl (id=$sessionId, ws=$cleanPath, success=$success)" }
                return success
            }
            false
        } catch (e: Throwable) {
            AppLog.w(TAG, e) { "同步 CLI history.jsonl 工作区失败: ${e.message}" }
            false
        }
    }

    // ──────────────────────────────────────────────────────────────────────────
    // 4. 单会话 ProtoText 注解与辅助 (annotations/*.pbtxt)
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

    fun updatePbtxtTitle(annotationsDir: File, pbtxtFile: File, newTitle: String): Boolean {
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
}
