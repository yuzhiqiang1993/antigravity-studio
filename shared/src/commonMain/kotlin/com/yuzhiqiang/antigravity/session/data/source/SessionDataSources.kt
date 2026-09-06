package com.yuzhiqiang.antigravity.session.data.source

import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.data.usage.ProtobufLite
import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.I18nManager
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.session.data.sync.SessionHostSyncService
import com.yuzhiqiang.antigravity.session.domain.model.*
import kotlinx.serialization.json.*
import java.io.File
import java.sql.DriverManager

/**
 * 单个客户端来源（IDE、App、CLI）的底层会话探测器与数据适配器
 */
class SessionDataSource(
    val sourceType: SessionSourceType,
    val rootDir: File,
    private val stateDbFile: File? = null
) {
    val conversationsDir: File get() = File(rootDir, "conversations")
    val brainDir: File get() = File(rootDir, "brain")

    fun isAvailable(): Boolean = rootDir.exists() && rootDir.isDirectory

    /**
     * 扫描发现当前来源下的所有有效会话，融合各端专属的索引数据
     */
    fun scanSessions(): List<SessionSummary> {
        if (!isAvailable()) return emptyList()

        // 1. 加载端专属真实元数据快照
        val ideSummaries = if (sourceType == SessionSourceType.IDE && stateDbFile != null && stateDbFile.exists()) {
            loadIdeStateDbSummaries(stateDbFile)
        } else emptyMap()

        val appSummaries = if (sourceType == SessionSourceType.STANDALONE_APP) {
            val appProtoFile = File(rootDir, "agyhub_summaries_proto.pb")
            AgyHubSummariesDecoder.decodeFile(appProtoFile)
        } else emptyMap()

        val cliHistories = if (sourceType == SessionSourceType.CLI) {
            val historyFile = File(rootDir, "history.jsonl")
            CliHistoryReader.readHistory(historyFile)
        } else emptyMap()

        // 2. 严格按物理文件与索引收集会话 ID 集合（对齐 Cockpit: 仅扫描 conversations 目录与索引回退，不扫描 brain 目录）
        val deletedSessionIds = loadDeletedSessionIds()
        val sessionIds = linkedSetOf<String>()

        // 来自索引的所有 ID
        sessionIds.addAll(ideSummaries.keys)
        sessionIds.addAll(appSummaries.keys)
        sessionIds.addAll(cliHistories.keys)

        // 扫描 conversations 目录中的 .db / .pb 文件
        if (conversationsDir.exists() && conversationsDir.isDirectory) {
            conversationsDir.listFiles()?.forEach { file ->
                if (file.isFile && (file.name.endsWith(".db") || file.name.endsWith(".pb"))
                    && !file.name.endsWith("-wal") && !file.name.endsWith("-shm")
                ) {
                    val id = file.name.substringBeforeLast(".")
                    if (isValidSessionId(id)) {
                        sessionIds.add(id)
                    }
                }
            }
        }

        // 排除已删除的会话 ID
        sessionIds.removeAll(deletedSessionIds)

        // 3. 逐个解析聚合为真实 SessionSummary，并彻底过滤掉所有子代理会话（只保留顶级主会话）
        val allSummaries = sessionIds.mapNotNull { id ->
            resolveSessionSummary(
                sessionId = id,
                ideFallback = ideSummaries[id],
                appFallback = appSummaries[id],
                cliFallback = cliHistories[id],
                deletedSessionIds = deletedSessionIds
            )
        }
        return allSummaries.filterNot { it.isSubagent }
    }

    private fun resolveSessionSummary(
        sessionId: String,
        ideFallback: TrajectorySummaryItem?,
        appFallback: AgyHubSummaryItem?,
        cliFallback: CliConversationHistory?,
        deletedSessionIds: Set<String> = emptySet()
    ): SessionSummary? {
        // 若已被标记删除，直接过滤
        if (sessionId in deletedSessionIds) {
            return null
        }

        val dbFile = File(conversationsDir, "$sessionId.db")
        val pbFile = File(conversationsDir, "$sessionId.pb")
        val sessionBrainDir = File(brainDir, sessionId)
        val transcriptFile = File(sessionBrainDir, ".system_generated/logs/transcript.jsonl")
        val transcriptFullFile = File(sessionBrainDir, ".system_generated/logs/transcript_full.jsonl")

        val hasPhysicalDb = dbFile.exists() || pbFile.exists()
        val effectiveTranscriptFile = when {
            transcriptFile.exists() && transcriptFile.length() > 0L -> transcriptFile
            transcriptFullFile.exists() && transcriptFullFile.length() > 0L -> transcriptFullFile
            else -> null
        }

        val inIndex = ideFallback != null || appFallback != null || cliFallback != null

        // 若既无物理文件，又无转录，且不在全局索引中，坚决丢弃（防空目录污染）
        if (!hasPhysicalDb && effectiveTranscriptFile == null && !inIndex) {
            return null
        }

        // 僵尸会话防复活：对于 IDE/App 来源，若既无物理文件又无转录且 brain 目录不存在（已被删除清理），绝不作为 abnormal 会话死灰复燃
        if (sourceType != SessionSourceType.CLI && !hasPhysicalDb && effectiveTranscriptFile == null && !sessionBrainDir.exists()) {
            return null
        }

        val isAbnormal = if (sourceType == SessionSourceType.CLI) {
            cliFallback == null
        } else {
            !hasPhysicalDb && effectiveTranscriptFile == null
        }

        // 获取最后修改时间 (优先使用官方权威索引中的业务时间戳，无索引时才回退到物理文件时间；绝对不可读 .db-wal 防止 SQLite 连接污染时间)
        var mtime = 0L
        appFallback?.timestampMillis?.takeIf { it > 0L }?.let { mtime = it }
        if (mtime == 0L) {
            cliFallback?.timestampMillis?.takeIf { it > 0L }?.let { mtime = it }
        }
        if (mtime == 0L) {
            effectiveTranscriptFile?.let {
                mtime = it.lastModified()
            }
        }
        if (mtime == 0L && dbFile.exists()) {
            mtime = dbFile.lastModified()
        }
        if (mtime == 0L && pbFile.exists()) {
            mtime = pbFile.lastModified()
        }

        // 优先读取 custom-meta.json（人工重命名、置顶或改绑，双向兼容 customTitle 与 title）
        val customMetaFile = File(sessionBrainDir, "custom-meta.json")
        var customTitle: String? = null
        var customWorkspace: String? = null
        var isPinned = false
        if (customMetaFile.exists()) {
            try {
                val cleaned = customMetaFile.readText().removePrefix("\uFEFF").trim()
                val json = (Json.parseToJsonElement(cleaned) as? JsonObject) ?: JsonObject(emptyMap())
                customTitle = json["customTitle"]?.jsonPrimitive?.contentOrNull
                    ?: json["title"]?.jsonPrimitive?.contentOrNull
                customWorkspace = json["workspacePath"]?.jsonPrimitive?.contentOrNull
                isPinned = json["isPinned"]?.jsonPrimitive?.booleanOrNull ?: false
            } catch (_: Throwable) {}
        }

        // 解析标题优先级: customTitle > 索引标题
        var resolvedTitle = customTitle
            ?: ideFallback?.title?.takeIf { it.isNotBlank() }
            ?: appFallback?.title?.takeIf { it.isNotBlank() }
            ?: cliFallback?.title?.takeIf { it.isNotBlank() }

        // 真实步数与 token 统计
        var stepCount = ideFallback?.stepCount
            ?: appFallback?.stepCount
            ?: cliFallback?.stepCount
            ?: 0
        var totalTokens = 0L

        // 如果仍无有效标题或属于默认占位符/裸 XML 标签，调用增强型智能标题生成器深度提炼
        val needsSmartTitle = resolvedTitle.isNullOrBlank() ||
                resolvedTitle.startsWith("<") ||
                resolvedTitle.contains("<USER_REQUEST", ignoreCase = true) ||
                resolvedTitle.contains("</USER_REQUEST", ignoreCase = true) ||
                resolvedTitle.startsWith("Chat (") ||
                resolvedTitle.startsWith("会话 ") ||
                resolvedTitle.startsWith("Session ") ||
                resolvedTitle.startsWith("git@")

        if (needsSmartTitle || stepCount == 0) {
            val generated = SessionTitleGenerator.generateTitle(
                transcriptFile = effectiveTranscriptFile,
                taskFile = if (sessionBrainDir.exists()) File(sessionBrainDir, "task.md") else null,
                cliHistoryFile = if (sourceType == SessionSourceType.CLI) File(rootDir, "history.jsonl") else null,
                sessionId = sessionId,
                currentTitle = resolvedTitle
            )
            if (needsSmartTitle && generated.isNotBlank()) {
                resolvedTitle = generated
            }

            if (stepCount == 0 && effectiveTranscriptFile != null) {
                val transcriptInfo = TranscriptMetadataReader.readTranscript(effectiveTranscriptFile)
                if (transcriptInfo != null) {
                    if (transcriptInfo.stepCount > 0) stepCount = transcriptInfo.stepCount
                    if (transcriptInfo.totalTokens > 0L) totalTokens = transcriptInfo.totalTokens
                }
            }

            // SQLite 步数回退兜底 (SELECT COUNT(*) FROM steps WHERE step_type = 14)
            if (stepCount == 0 && dbFile.exists()) {
                stepCount = readStepCountFromDb(dbFile)
            }
        }

        val isZh = I18nManager.currentLanguage == AppLanguage.ZH_CN
        val defaultSessionTitle = if (isZh) "会话 ${sessionId.take(8)}" else "Session ${sessionId.take(8)}"

        // 最终防御性清洗：绝不允许裸 XML 标签作为标题输出
        if (resolvedTitle?.contains("<") == true || resolvedTitle?.contains(">") == true) {
            val nonNullTitle = resolvedTitle ?: ""
            val cleaned = SessionTitleGenerator.cleanRawPrompt(nonNullTitle).ifBlank {
                nonNullTitle.replace(Regex("""<[^>]+>"""), "").trim()
            }
            resolvedTitle = if (cleaned.isNotBlank() && !cleaned.startsWith("<")) {
                SessionTitleGenerator.formatCleanTitle(cleaned)
            } else {
                defaultSessionTitle
            }
        }

        // 过滤 CLI 来源下的空会话（0 步会话）
        if (sourceType == SessionSourceType.CLI && stepCount <= 0) {
            return null
        }

        if (resolvedTitle.isNullOrBlank()) {
            resolvedTitle = defaultSessionTitle
        }

        // 解析真实工作区路径
        var workspacePath = customWorkspace
            ?: ideFallback?.workspacePath?.takeIf { it.isNotBlank() }
            ?: appFallback?.workspacePath?.takeIf { it.isNotBlank() }
            ?: cliFallback?.workspacePath?.takeIf { it.isNotBlank() }
            ?: ""

        // 如果工作区路径为空且存在 SQLite 库，尝试从 trajectory_metadata_blob 提取
        if (workspacePath.isBlank() && dbFile.exists()) {
            workspacePath = readWorkspaceFromDb(dbFile)
        }
        workspacePath = WorkspacePathUtils.sanitizeWorkspacePath(workspacePath)

        // 汇总会话涉及的所有工作区路径（支持多工程关联）
        val allWorkspaces = mutableListOf<String>()
        if (customWorkspace != null && customWorkspace.isNotBlank()) {
            allWorkspaces.add(WorkspacePathUtils.sanitizeWorkspacePath(customWorkspace))
        }
        appFallback?.workspacePaths?.forEach { ws ->
            if (ws.isNotBlank()) allWorkspaces.add(WorkspacePathUtils.sanitizeWorkspacePath(ws))
        }
        if (workspacePath.isNotBlank()) {
            allWorkspaces.add(workspacePath)
        }
        val distinctWorkspaces = allWorkspaces.distinct()

        // 计算真实物理文件总大小 (.db + .db-wal + brain目录)
        var sizeBytes = 0L
        if (dbFile.exists()) sizeBytes += dbFile.length()
        val walFile = File(conversationsDir, "$sessionId.db-wal")
        if (walFile.exists()) sizeBytes += walFile.length()
        if (pbFile.exists()) sizeBytes += pbFile.length()
        if (sessionBrainDir.exists()) sizeBytes += calculateDirectorySize(sessionBrainDir)

        val workspaceName = if (workspacePath.isNotBlank()) {
            val cleaned = WorkspacePathUtils.sanitizeWorkspacePath(workspacePath)
            File(cleaned).name.ifBlank { cleaned }
        } else {
            ""
        }

        val isSubagent = isSubagentSession(sessionId, appFallback, effectiveTranscriptFile, sessionBrainDir)

        return SessionSummary(
            id = sessionId,
            title = resolvedTitle,
            sourceType = sourceType,
            workspacePath = workspacePath,
            workspaceName = workspaceName,
            stepCount = stepCount,
            totalTokens = totalTokens,
            updatedAtEpochMillis = mtime,
            createdAtEpochMillis = mtime,
            sizeBytes = sizeBytes,
            isAbnormal = isAbnormal,
            isPinned = isPinned,
            isSubagent = isSubagent,
            workspacePaths = distinctWorkspaces
        )
    }

    private fun isSubagentSession(
        sessionId: String,
        appFallback: AgyHubSummaryItem?,
        transcriptFile: File?,
        sessionBrainDir: File
    ): Boolean {
        // 1. 官方 App pb 汇总索引中的显式标记 (Field 23: is_subagent = true)
        if (appFallback?.isSubagent == true) return true

        // 2. 检查 transcript 日志前 5 行是否具有子代理专用特征或父级指令
        if (transcriptFile != null && transcriptFile.exists() && transcriptFile.length() > 0L) {
            try {
                transcriptFile.useLines { lines ->
                    var count = 0
                    for (line in lines) {
                        if (line.contains("reply to your parent") ||
                            line.contains("You are a specialized") ||
                            line.contains("You are an agent") ||
                            line.contains("pipeline coordinator") ||
                            (line.contains("**Task**:") && line.contains("**Additional Context**:"))
                        ) {
                            return true
                        }
                        count++
                        if (count >= 5) break
                    }
                }
            } catch (_: Throwable) {}
        }

        // 3. 检查 custom-meta.json 是否显式标记了 isSubagent
        val customMetaFile = File(sessionBrainDir, "custom-meta.json")
        if (customMetaFile.exists()) {
            try {
                val cleaned = customMetaFile.readText().removePrefix("\uFEFF").trim()
                val json = (Json.parseToJsonElement(cleaned) as? JsonObject) ?: JsonObject(emptyMap())
                if (json["isSubagent"]?.jsonPrimitive?.booleanOrNull == true) return true
            } catch (_: Throwable) {}
        }

        return false
    }

    fun loadSessionDetail(summary: SessionSummary, limit: Int = 50, offset: Int = 0): SessionDetail {
        val messages = loadMessagesPaged(summary.id, offset = offset, limit = limit)
        return SessionDetail(
            summary = summary,
            messages = messages,
            hasMoreSteps = messages.size >= limit
        )
    }

    fun loadMessagesPaged(sessionId: String, offset: Int, limit: Int): List<SessionMessage> {
        val sessionBrainDir = File(brainDir, sessionId)
        val transcriptFile = File(sessionBrainDir, ".system_generated/logs/transcript.jsonl")
        val transcriptFullFile = File(sessionBrainDir, ".system_generated/logs/transcript_full.jsonl")

        val targetTranscript = when {
            transcriptFile.exists() && transcriptFile.length() > 0L -> transcriptFile
            transcriptFullFile.exists() && transcriptFullFile.length() > 0L -> transcriptFullFile
            else -> null
        }

        if (targetTranscript != null) {
            val parsed = parseTranscriptLines(targetTranscript, offset, limit)
            if (parsed.isNotEmpty()) return parsed
        }

        val dbFile = File(conversationsDir, "$sessionId.db")
        if (dbFile.exists()) {
            return parseStepsFromDb(dbFile, offset, limit)
        }

        return emptyList()
    }

    private fun parseTranscriptLines(file: File, offset: Int, limit: Int): List<SessionMessage> {
        val result = mutableListOf<SessionMessage>()
        try {
            var currentIdx = 0
            file.useLines { lines ->
                for (line in lines) {
                    val cleanedLine = line.removePrefix("\uFEFF").trim()
                    if (cleanedLine.isBlank()) continue
                    if (currentIdx >= offset && result.size < limit) {
                        try {
                            val json = (Json.parseToJsonElement(cleanedLine) as? JsonObject) ?: continue
                            val stepTypeStr = json["type"]?.jsonPrimitive?.contentOrNull ?: ""
                            val stepType = StepType.fromRaw(stepTypeStr)

                            val contentText = json["content"]?.jsonPrimitive?.contentOrNull.orEmpty()
                            val thinkingText = json["thinking"]?.jsonPrimitive?.contentOrNull

                            val isZh = I18nManager.currentLanguage == AppLanguage.ZH_CN
                            val thinkingHeader = if (isZh) "💭 [思考过程]" else "💭 [Thinking Process]"
                            val fullContent = when {
                                !thinkingText.isNullOrBlank() && contentText.isNotBlank() ->
                                    "$thinkingHeader\n$thinkingText\n\n$contentText"
                                !thinkingText.isNullOrBlank() ->
                                    "$thinkingHeader\n$thinkingText"
                                else -> contentText
                            }

                            val role = when (stepType) {
                                StepType.USER_INPUT -> MessageRole.USER
                                StepType.PLANNER_RESPONSE -> MessageRole.ASSISTANT
                                StepType.RUN_COMMAND, StepType.CODE_ACTION, StepType.VIEW_FILE,
                                StepType.GREP_SEARCH, StepType.LIST_DIRECTORY -> MessageRole.TOOL_EXECUTION
                                else -> MessageRole.SYSTEM
                            }

                            val label = when (stepType) {
                                StepType.USER_INPUT -> if (isZh) "💬 提问" else "💬 Question"
                                StepType.PLANNER_RESPONSE -> if (isZh) "🤖 助手回答" else "🤖 Response"
                                StepType.RUN_COMMAND -> if (isZh) "▶ 终端命令" else "▶ Command"
                                StepType.CODE_ACTION -> if (isZh) "✏️ 代码修改" else "✏️ Code Edit"
                                StepType.VIEW_FILE -> if (isZh) "📄 查看文件" else "📄 View File"
                                StepType.GREP_SEARCH -> if (isZh) "🔍 检索代码" else "🔍 Search Code"
                                StepType.CHECKPOINT -> if (isZh) "📌 检查点" else "📌 Checkpoint"
                                StepType.ERROR_MESSAGE -> if (isZh) "⚠️ 异常" else "⚠️ Error"
                                else -> "📋 ${stepType.name}"
                            }

                            val timestamp = json["created_at"]?.jsonPrimitive?.contentOrNull?.let {
                                try {
                                    kotlinx.datetime.Instant.parse(it).toEpochMilliseconds()
                                } catch (_: Throwable) {
                                    0L
                                }
                            } ?: 0L

                            result.add(
                                SessionMessage(
                                    id = "${file.nameWithoutExtension}_$currentIdx",
                                    stepIndex = currentIdx,
                                    stepType = stepType,
                                    role = role,
                                    label = label,
                                    content = fullContent.ifBlank { if (isZh) "（无文本内容）" else "(No text content)" },
                                    timestampEpochMillis = timestamp
                                )
                            )
                        } catch (_: Throwable) {}
                    }
                    currentIdx++
                    if (result.size >= limit) break
                }
            }
        } catch (_: Throwable) {}
        return result
    }

    private fun parseStepsFromDb(dbFile: File, offset: Int, limit: Int): List<SessionMessage> {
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

    private fun readWorkspaceFromDb(dbFile: File): String {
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
                                WorkspacePathUtils.sanitizeWorkspacePath(rawUri)
                            } else ""
                        } else ""
                    }
                }
            }
        } catch (_: Throwable) {
            ""
        }
    }

    private fun readStepCountFromDb(dbFile: File): Int {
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

    fun renameSession(sessionId: String, newTitle: String): Boolean {
        val sessionBrainDir = File(brainDir, sessionId)
        if (!sessionBrainDir.exists()) sessionBrainDir.mkdirs()
        val customMetaFile = File(sessionBrainDir, "custom-meta.json")
        val metaOk = try {
            val existing = if (customMetaFile.exists()) {
                val cleaned = customMetaFile.readText().removePrefix("\uFEFF").trim()
                (Json.parseToJsonElement(cleaned) as? JsonObject)?.toMutableMap() ?: mutableMapOf()
            } else mutableMapOf()

            existing["customTitle"] = JsonPrimitive(newTitle)
            existing["title"] = JsonPrimitive(newTitle)
            existing["updatedAt"] = JsonPrimitive(System.currentTimeMillis())

            AtomicFileWriter.writeText(customMetaFile, JsonObject(existing).toString()).isSuccess
        } catch (_: Throwable) {
            false
        }

        // 同步物理持久化至目标宿主环境（App pb / IDE state.vscdb / CLI history）
        val hostOk = runCatching {
            val home = rootDir.parentFile?.parentFile ?: File(System.getProperty("user.home") ?: "")
            com.yuzhiqiang.antigravity.session.data.sync.SessionHostSyncService.syncRename(
                sourceType = sourceType,
                sessionId = sessionId,
                newTitle = newTitle,
                userHome = home,
                stateDbFile = stateDbFile
            )
        }.getOrDefault(false)

        return metaOk || hostOk
    }

    fun moveSessionWorkspace(sessionId: String, newWorkspacePath: String): Boolean {
        val cleanPath = WorkspacePathUtils.sanitizeWorkspacePath(newWorkspacePath)
        val sessionBrainDir = File(brainDir, sessionId)
        if (!sessionBrainDir.exists()) sessionBrainDir.mkdirs()
        val customMetaFile = File(sessionBrainDir, "custom-meta.json")
        return try {
            val existing = if (customMetaFile.exists()) {
                val cleaned = customMetaFile.readText().removePrefix("\uFEFF").trim()
                (Json.parseToJsonElement(cleaned) as? JsonObject)?.toMutableMap() ?: mutableMapOf()
            } else mutableMapOf()

            existing["workspacePath"] = JsonPrimitive(cleanPath)
            existing["updatedAt"] = JsonPrimitive(System.currentTimeMillis())

            val metaSuccess = AtomicFileWriter.writeText(customMetaFile, JsonObject(existing).toString()).isSuccess

            // 对齐 Cockpit：若存在物理 SQLite 库，同步原位更新 trajectory_metadata_blob (field 7)，确保外部 VS Code 无缝感知
            val dbFile = File(conversationsDir, "$sessionId.db")
            if (dbFile.exists()) {
                updateWorkspaceInDb(dbFile, cleanPath)
            }

            metaSuccess
        } catch (_: Throwable) {
            false
        }
    }

    private fun updateWorkspaceInDb(dbFile: File, newWorkspacePath: String) {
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
                    if (existingBlob != null && existingBlob!!.isNotEmpty()) {
                        val newUri = if (newWorkspacePath.startsWith("file://") || newWorkspacePath.startsWith("vscode-remote://") || newWorkspacePath.startsWith("ssh://")) {
                            newWorkspacePath
                        } else {
                            "file://$newWorkspacePath"
                        }
                        val updatedBlob = replaceField7InBlob(existingBlob!!, newUri)
                        if (updatedBlob != null) {
                            conn.prepareStatement("UPDATE trajectory_metadata_blob SET data = ? WHERE id = 'main'").use { pstmt ->
                                pstmt.setBytes(1, updatedBlob)
                                pstmt.executeUpdate()
                            }
                        }
                    }
                }
            }
        } catch (_: Throwable) {}
    }

    private fun replaceField7InBlob(data: ByteArray, newUri: String): ByteArray? {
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

    private fun writeVarintToStream(out: java.io.ByteArrayOutputStream, value: Long) {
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

    fun togglePin(sessionId: String): Boolean {
        val sessionBrainDir = File(brainDir, sessionId)
        if (!sessionBrainDir.exists()) sessionBrainDir.mkdirs()
        val customMetaFile = File(sessionBrainDir, "custom-meta.json")
        return try {
            val existing = if (customMetaFile.exists()) {
                val cleaned = customMetaFile.readText().removePrefix("\uFEFF").trim()
                (Json.parseToJsonElement(cleaned) as? JsonObject)?.toMutableMap() ?: mutableMapOf()
            } else mutableMapOf()

            val currentPin = existing["isPinned"]?.jsonPrimitive?.booleanOrNull ?: false
            existing["isPinned"] = JsonPrimitive(!currentPin)
            existing["updatedAt"] = JsonPrimitive(System.currentTimeMillis())

            AtomicFileWriter.writeText(customMetaFile, JsonObject(existing).toString()).isSuccess
        } catch (_: Throwable) {
            false
        }
    }

    fun deleteSession(sessionId: String): Boolean {
        val dbFile = File(conversationsDir, "$sessionId.db")
        val walFile = File(conversationsDir, "$sessionId.db-wal")
        val shmFile = File(conversationsDir, "$sessionId.db-shm")
        val pbFile = File(conversationsDir, "$sessionId.pb")
        val sessionBrainDir = File(brainDir, sessionId)
        val annotationsFile = File(rootDir, "annotations/$sessionId.pbtxt")

        val trashDir = File(rootDir, ".trash/$sessionId")
        try {
            trashDir.mkdirs()
            if (dbFile.exists()) dbFile.renameTo(File(trashDir, dbFile.name))
            if (walFile.exists()) walFile.renameTo(File(trashDir, walFile.name))
            if (shmFile.exists()) shmFile.renameTo(File(trashDir, shmFile.name))
            if (pbFile.exists()) pbFile.renameTo(File(trashDir, pbFile.name))
            if (sessionBrainDir.exists()) sessionBrainDir.renameTo(File(trashDir, "brain"))
            trashDir.deleteRecursively()

            // 物理兜底清理当前目录
            var physicalCleaned = true
            if (dbFile.exists() && !dbFile.delete()) physicalCleaned = false
            if (walFile.exists() && !walFile.delete()) physicalCleaned = false
            if (shmFile.exists() && !shmFile.delete()) physicalCleaned = false
            if (pbFile.exists() && !pbFile.delete()) physicalCleaned = false
            if (sessionBrainDir.exists() && !sessionBrainDir.deleteRecursively()) physicalCleaned = false
            if (annotationsFile.exists() && !annotationsFile.delete()) physicalCleaned = false

            // 防御检测：如果核心文件仍存在（例如被外部进程独占锁定），坚决放弃写墓碑
            if (!physicalCleaned || dbFile.exists() || pbFile.exists() || sessionBrainDir.exists()) {
                AppLog.w("SessionDataSource") { "会话 $sessionId 物理文件仍存在（可能被外部进程独占锁定），放弃写入墓碑" }
                return false
            }

            // 全生态清理：解析 userHome 并向所有已知宿主（App pb / IDE state.vscdb / CLI history / annotations）实施深度索引擦除
            val userHome = runCatching {
                val candidate = rootDir.parentFile?.parentFile
                if (candidate != null && candidate.exists()) candidate else File(System.getProperty("user.home") ?: "")
            }.getOrDefault(File(System.getProperty("user.home") ?: ""))

            // 跨端物理残留兜底清理（防止同 ID 会话在其他端目录残留导致再次扫出）
            val allGeminiRoots = listOf(
                File(userHome, ".gemini/antigravity"),
                File(userHome, ".gemini/antigravity-ide"),
                File(userHome, ".gemini/antigravity-cli")
            )
            for (gRoot in allGeminiRoots) {
                if (gRoot.exists() && gRoot != rootDir) {
                    File(gRoot, "conversations/$sessionId.db").takeIf { it.exists() }?.delete()
                    File(gRoot, "conversations/$sessionId.db-wal").takeIf { it.exists() }?.delete()
                    File(gRoot, "conversations/$sessionId.db-shm").takeIf { it.exists() }?.delete()
                    File(gRoot, "conversations/$sessionId.pb").takeIf { it.exists() }?.delete()
                    File(gRoot, "brain/$sessionId").takeIf { it.exists() }?.deleteRecursively()
                    File(gRoot, "annotations/$sessionId.pbtxt").takeIf { it.exists() }?.delete()
                }
            }

            // 全宿主索引彻底擦除（彻底剔除 IDE state.vscdb 与 App pb 中的标题条目）
            SessionHostSyncService.purgeHostSession(sessionId, userHome, stateDbFile)

            // 只有在物理删除真正成功后，才写入墓碑标记
            markSessionAsDeleted(sessionId, allGeminiRoots)
            return true
        } catch (e: Throwable) {
            AppLog.e("SessionDataSource", e) { "删除会话 $sessionId 发生异常: ${e.message}" }
            return false
        }
    }

    private fun markSessionAsDeleted(sessionId: String, roots: List<File>? = null) {
        val targetRoots = roots ?: listOf(rootDir)
        for (root in targetRoots) {
            try {
                val trashRoot = File(root, ".trash")
                if (!trashRoot.exists()) trashRoot.mkdirs()
                val marker = File(trashRoot, "deleted_sessions.txt")
                val current = if (marker.exists()) marker.readLines().map { it.trim() }.filter { it.isNotBlank() }.toMutableSet() else mutableSetOf()
                current.add(sessionId)
                AtomicFileWriter.writeText(marker, current.joinToString("\n", postfix = "\n"))
            } catch (_: Throwable) {}
        }
    }

    private fun loadDeletedSessionIds(): Set<String> {
        val marker = File(rootDir, ".trash/deleted_sessions.txt")
        if (!marker.exists() || !marker.isFile) return emptySet()
        return try {
            marker.readLines().map { it.trim() }.filter { it.isNotBlank() }.toSet()
        } catch (_: Throwable) {
            emptySet()
        }
    }

    private fun loadIdeStateDbSummaries(stateDb: File): Map<String, TrajectorySummaryItem> {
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

    private fun calculateDirectorySize(dir: File): Long {
        var size = 0L
        try {
            dir.walkTopDown().maxDepth(4).forEach { file ->
                if (file.isFile) size += file.length()
            }
        } catch (_: Throwable) {}
        return size
    }

    private fun isValidSessionId(id: String): Boolean {
        return id.length in 8..64 && id.all { it.isLetterOrDigit() || it == '-' || it == '_' }
    }
}
