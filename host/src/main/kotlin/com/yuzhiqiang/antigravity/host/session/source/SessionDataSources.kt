package com.yuzhiqiang.antigravity.host.session.source

import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.host.session.sync.SessionHostSyncService
import com.yuzhiqiang.antigravity.domain.model.session.*
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.serialization.json.*
import java.io.File

/**
 * 会话物理存储数据源抽象层。
 * 单个客户端来源（IDE、App、CLI、VS Code）的底层会话探测器与数据适配器
 */
class SessionDataSource(
    val sourceType: SessionSourceType,
    val rootDir: File,
    private val stateDbFile: File? = null,
    private val proxySessionSourceDetector: ((String) -> String?)? = null,
    private val scope: CoroutineScope = CoroutineScope(Dispatchers.IO + SupervisorJob())
) {
    companion object {
        var globalProxySessionSourceDetector: ((String) -> String?)? = null
        const val CLIENT_UNKNOWN = "Unknown"
        private val customMetaLock = Any()
        private val tombstoneLock = Any()
        private val XML_TAG_STRIP_REGEX = Regex("""<[^>]+>""")

        fun isValidSessionId(id: String): Boolean {
            return id.length in 1..64 && id.all { (it in 'a'..'z') || (it in 'A'..'Z') || (it in '0'..'9') || it == '-' || it == '_' }
        }
    }

    val conversationsDir: File get() = File(rootDir, "conversations")
    val brainDir: File get() = File(rootDir, "brain")

    fun isAvailable(): Boolean = rootDir.exists() && rootDir.isDirectory

    private fun ensureWithinRoot(target: File, root: File = rootDir): File {
        val targetPath = target.toPath().toAbsolutePath().normalize()
        val rootPath = root.toPath().toAbsolutePath().normalize()
        check(targetPath.startsWith(rootPath)) {
            "目标路径越界脱离数据源根目录: target=$target, root=$root"
        }
        return target
    }

    /**
     * 原子互斥更新 custom-meta.json，杜绝多协程并发 Read-Modify-Write 覆盖丢失数据
     */
    private inline fun updateCustomMeta(
        sessionId: String,
        crossinline transform: (MutableMap<String, JsonElement>) -> Unit
    ): Boolean = synchronized(customMetaLock) {
        if (!isValidSessionId(sessionId)) return false
        val sessionBrainDir = ensureWithinRoot(File(brainDir, sessionId))
        if (!sessionBrainDir.exists()) sessionBrainDir.mkdirs()
        val customMetaFile = ensureWithinRoot(File(sessionBrainDir, "custom-meta.json"))
        try {
            val existing = if (customMetaFile.exists()) {
                val cleaned = customMetaFile.readText().removePrefix("\uFEFF").trim()
                (Json.parseToJsonElement(cleaned) as? JsonObject)?.toMutableMap() ?: mutableMapOf()
            } else mutableMapOf()

            transform(existing)
            existing["updatedAt"] = JsonPrimitive(System.currentTimeMillis())

            AtomicFileWriter.writeText(customMetaFile, JsonObject(existing).toString()).isSuccess
        } catch (e: CancellationException) {
            throw e
        } catch (_: Throwable) {
            false
        }
    }

    /**
     * 扫描发现当前来源下的所有有效会话，融合各端专属的索引数据
     */
    fun scanSessions(): List<SessionSummary> {
        if (!isAvailable()) return emptyList()

        // 1. 加载端专属真实元数据快照
        val ideSummaries = if (sourceType == SessionSourceType.IDE && stateDbFile != null && stateDbFile.exists()) {
            IdeSessionStorageHelper.loadIdeStateDbSummaries(stateDbFile)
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
        sessionIds.addAll(ideSummaries.keys.filter { isValidSessionId(it) })
        sessionIds.addAll(appSummaries.keys.filter { isValidSessionId(it) })
        sessionIds.addAll(cliHistories.keys.filter { isValidSessionId(it) })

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

        val vsCodeMap = if (sourceType == SessionSourceType.STANDALONE_APP) {
            IdeSessionStorageHelper.loadVsCodeSessionMap()
        } else emptyMap()

        val vsCodeSessionIds = if (sourceType == SessionSourceType.STANDALONE_APP) {
            vsCodeMap.keys.ifEmpty { IdeSessionStorageHelper.loadVsCodeExtensionSessionIds() }
        } else emptySet()

        // 3. 逐个解析聚合为真实 SessionSummary，并彻底过滤掉所有子代理会话（只保留顶级主会话）
        val allSummaries = sessionIds.mapNotNull { id ->
            resolveSessionSummary(
                sessionId = id,
                ideFallback = ideSummaries[id],
                appFallback = appSummaries[id],
                cliFallback = cliHistories[id],
                deletedSessionIds = deletedSessionIds,
                vsCodeSessionIds = vsCodeSessionIds,
                vsCodeMap = vsCodeMap
            )
        }
        return allSummaries
    }

    private fun resolveSessionSummary(
        sessionId: String,
        ideFallback: TrajectorySummaryItem?,
        appFallback: AgyHubSummaryItem?,
        cliFallback: CliConversationHistory?,
        deletedSessionIds: Set<String> = emptySet(),
        vsCodeSessionIds: Set<String> = emptySet(),
        vsCodeMap: Map<String, String> = emptyMap()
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

        val isSubagent = isSubagentSession(sessionId, appFallback, effectiveTranscriptFile, sessionBrainDir)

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
        var customHostClient: String? = null
        var customHostDetail: String? = null
        if (customMetaFile.exists()) {
            try {
                val cleaned = customMetaFile.readText().removePrefix("\uFEFF").trim()
                val json = (Json.parseToJsonElement(cleaned) as? JsonObject) ?: JsonObject(emptyMap())
                customTitle = json["customTitle"]?.jsonPrimitive?.contentOrNull
                    ?: json["title"]?.jsonPrimitive?.contentOrNull
                customWorkspace = json["workspacePath"]?.jsonPrimitive?.contentOrNull
                isPinned = json["isPinned"]?.jsonPrimitive?.booleanOrNull ?: false
                customHostClient = json["hostClient"]?.jsonPrimitive?.contentOrNull
                customHostDetail = json["hostDetail"]?.jsonPrimitive?.contentOrNull
            } catch (e: CancellationException) {
                throw e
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
                stepCount = IdeSessionStorageHelper.readStepCountFromDb(dbFile)
            }
        }

        val isZh = java.util.Locale.getDefault().language == "zh"
        val defaultSessionTitle = when {
            isSubagent -> if (isZh) "子代理任务 ${sessionId.take(8)}" else "Subagent ${sessionId.take(8)}"
            else -> if (isZh) "会话 ${sessionId.take(8)}" else "Session ${sessionId.take(8)}"
        }

        // 最终防御性清洗：绝不允许裸 XML 标签作为标题输出
        if (resolvedTitle?.contains("<") == true || resolvedTitle?.contains(">") == true) {
            val nonNullTitle = resolvedTitle ?: ""
            val cleaned = SessionTitleGenerator.cleanRawPrompt(nonNullTitle).ifBlank {
                nonNullTitle.replace(XML_TAG_STRIP_REGEX, "").trim()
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
            workspacePath = IdeSessionStorageHelper.readWorkspaceFromDb(dbFile)
        }

        workspacePath = WorkspacePathUtils.sanitizeWorkspacePath(workspacePath)

        // 汇总会话涉及的所有工作区路径（支持多工程关联）
        val allWorkspaces = mutableListOf<String>()
        if (!customWorkspace.isNullOrBlank()) {
            allWorkspaces.add(WorkspacePathUtils.sanitizeWorkspacePath(customWorkspace))
        } else {
            appFallback?.workspacePaths?.forEach { ws ->
                if (ws.isNotBlank()) allWorkspaces.add(WorkspacePathUtils.sanitizeWorkspacePath(ws))
            }
            if (workspacePath.isNotBlank()) {
                allWorkspaces.add(workspacePath)
            }
        }
        val distinctWorkspaces = allWorkspaces.distinct()

        // 计算真实物理文件总大小 (.db + .db-wal + brain目录)
        var sizeBytes = 0L
        if (dbFile.exists()) sizeBytes += dbFile.length()
        val walFile = File(conversationsDir, "$sessionId.db-wal")
        if (walFile.exists()) sizeBytes += walFile.length()
        if (pbFile.exists()) sizeBytes += pbFile.length()
        effectiveTranscriptFile?.let { sizeBytes += it.length() }

        val workspaceName = if (workspacePath.isNotBlank()) {
            val cleaned = WorkspacePathUtils.sanitizeWorkspacePath(workspacePath)
            File(cleaned).name.ifBlank { cleaned }
        } else {
            ""
        }

        // 四级梯次识别流水线 (The 4-Tier Resolution Pipeline)
        val cleanSessionId = sessionId.lowercase()
        val vsCodeDetail = vsCodeMap[cleanSessionId]
        val proxyDetected = proxySessionSourceDetector?.invoke(sessionId) ?: globalProxySessionSourceDetector?.invoke(sessionId)

        var effectiveSourceType = sourceType
        var resolvedHostDetail: String? = null

        when {
            // Tier 1: custom-meta.json 粘性固化
            !customHostClient.isNullOrBlank() -> {
                val parsed = runCatching { SessionSourceType.fromStringOrNull(customHostClient) }.getOrNull()
                if (parsed != null && parsed.isCompatibleWith(sourceType)) {
                    effectiveSourceType = parsed
                    resolvedHostDetail = customHostDetail?.ifBlank { null }
                        ?: parsed.displayName()
                } else {
                    // 物理冲突自愈防线：custom-meta 声明与当前物理存储相悖或非法时，坚决回退到物理数据源类型
                    effectiveSourceType = sourceType
                    resolvedHostDetail = if (parsed != null) {
                        // 逻辑类型与物理严重冲突（如在 App 目录中声明了 IDE），丢弃冲突标签，重置为物理规范展示名
                        sourceType.displayName()
                    } else {
                        // 无法识别的元数据客户端，保留自定义 detail（若有）或物理规范展示名
                        customHostDetail?.ifBlank { null } ?: sourceType.displayName()
                    }
                }
            }
            // Tier 2: 活跃代理端口反查
            !proxyDetected.isNullOrBlank() -> {
                val detectedType = runCatching { SessionSourceType.fromStringOrNull(proxyDetected) }.getOrNull()
                if (detectedType != null && detectedType.isCompatibleWith(sourceType)) {
                    effectiveSourceType = detectedType
                    resolvedHostDetail = proxyDetected
                } else if (detectedType == null) {
                    // 未识别的外部请求客户端（如 curl/8.7 等独立工具），保留物理来源类型并将请求特征作为 hostDetail 呈现
                    effectiveSourceType = sourceType
                    resolvedHostDetail = if (proxyDetected != CLIENT_UNKNOWN) {
                        proxyDetected
                    } else {
                        sourceType.displayName()
                    }
                } else {
                    // 代理层侦测出的宿主与物理存储严重冲突（例如在 CLI/App 目录中侦测到 IDE 请求），坚决捍卫物理隔离防线
                    effectiveSourceType = sourceType
                    resolvedHostDetail = sourceType.displayName()
                }
            }
            // Tier 3: 宿主本地静态指纹
            sourceType == SessionSourceType.STANDALONE_APP && vsCodeDetail != null -> {
                effectiveSourceType = SessionSourceType.VSCODE
                resolvedHostDetail = vsCodeDetail
                persistHostToCustomMetaAsync(sessionId, "VSCODE", vsCodeDetail)
            }
            sourceType == SessionSourceType.STANDALONE_APP && vsCodeSessionIds.contains(cleanSessionId) -> {
                effectiveSourceType = SessionSourceType.VSCODE
                resolvedHostDetail = "VS Code"
                persistHostToCustomMetaAsync(sessionId, "VSCODE", "VS Code")
            }
            // Tier 4: 物理存储目录隔离兜底
            sourceType == SessionSourceType.STANDALONE_APP -> {
                effectiveSourceType = SessionSourceType.STANDALONE_APP
                resolvedHostDetail = "Antigravity 2.0"
            }
            sourceType == SessionSourceType.IDE -> {
                effectiveSourceType = SessionSourceType.IDE
                resolvedHostDetail = "Antigravity IDE"
            }
            sourceType == SessionSourceType.CLI -> {
                effectiveSourceType = SessionSourceType.CLI
                resolvedHostDetail = "Antigravity CLI"
            }
            else -> {
                effectiveSourceType = sourceType
                resolvedHostDetail = sourceType.displayName()
            }
        }

        // 接力判断：如果物理位于 STANDALONE_APP (2.0) 库，并且被 VS Code 访问过或来源判定为 VS Code
        val isRelay = (sourceType == SessionSourceType.STANDALONE_APP &&
                (vsCodeDetail != null || effectiveSourceType == SessionSourceType.VSCODE || vsCodeSessionIds.contains(cleanSessionId) || customHostClient?.uppercase() == "VSCODE"))

        return SessionSummary(
            id = sessionId,
            title = resolvedTitle,
            sourceType = effectiveSourceType,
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
            workspacePaths = distinctWorkspaces,
            brainPath = sessionBrainDir.absolutePath,
            hostDetail = resolvedHostDetail,
            isRelay = isRelay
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
            } catch (e: CancellationException) {
                throw e
            } catch (_: Throwable) {}
        }

        // 3. 检查 custom-meta.json 是否显式标记了 isSubagent
        val customMetaFile = File(sessionBrainDir, "custom-meta.json")
        if (customMetaFile.exists()) {
            try {
                val cleaned = customMetaFile.readText().removePrefix("\uFEFF").trim()
                val json = (Json.parseToJsonElement(cleaned) as? JsonObject) ?: JsonObject(emptyMap())
                if (json["isSubagent"]?.jsonPrimitive?.booleanOrNull == true) return true
            } catch (e: CancellationException) {
                throw e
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
            return IdeSessionStorageHelper.parseStepsFromDb(dbFile, offset, limit)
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

                            val isZh = java.util.Locale.getDefault().language == "zh"
                            val thinkingHeader = if (isZh) "\uD83D\uDCAD [思考过程]" else "\uD83D\uDCAD [Thinking Process]"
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
                                StepType.USER_INPUT -> if (isZh) "\uD83D\uDCAC 提问" else "\uD83D\uDCAC Question"
                                StepType.PLANNER_RESPONSE -> if (isZh) "\uD83E\uDD16 助手回答" else "\uD83E\uDD16 Response"
                                StepType.RUN_COMMAND -> if (isZh) "\u25B6 终端命令" else "\u25B6 Command"
                                StepType.CODE_ACTION -> if (isZh) "\u270F\uFE0F 代码修改" else "\u270F\uFE0F Code Edit"
                                StepType.VIEW_FILE -> if (isZh) "\uD83D\uDCC4 查看文件" else "\uD83D\uDCC4 View File"
                                StepType.GREP_SEARCH -> if (isZh) "\uD83D\uDD0D 检索代码" else "\uD83D\uDD0D Search Code"
                                StepType.CHECKPOINT -> if (isZh) "\uD83D\uDCCC 检查点" else "\uD83D\uDCCC Checkpoint"
                                StepType.ERROR_MESSAGE -> if (isZh) "\u26A0\uFE0F 异常" else "\u26A0\uFE0F Error"
                                else -> "\uD83D\uDCCB ${stepType.name}"
                            }

                            val timestamp = json["created_at"]?.jsonPrimitive?.contentOrNull?.let {
                                try {
                                    java.time.Instant.parse(it).toEpochMilli()
                                } catch (e: CancellationException) {
                                    throw e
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
                        } catch (e: CancellationException) {
                            throw e
                        } catch (_: Throwable) {}
                    }
                    currentIdx++
                    if (result.size >= limit) break
                }
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Throwable) {}
        return result
    }


    private fun persistHostToCustomMetaAsync(sessionId: String, hostClient: String, hostDetail: String) {
        scope.launch {
            com.yuzhiqiang.antigravity.core.concurrency.runCatchingCancellable {
                updateCustomMeta(sessionId) { existing ->
                    if (!existing.containsKey("hostClient")) {
                        existing["hostClient"] = JsonPrimitive(hostClient)
                        existing["hostDetail"] = JsonPrimitive(hostDetail)
                    }
                }
            }
        }
    }

    fun renameSession(sessionId: String, newTitle: String, targetSourceType: SessionSourceType = sourceType): Boolean {
        require(isValidSessionId(sessionId)) { "非法会话 ID: $sessionId" }
        val metaOk = updateCustomMeta(sessionId) { existing ->
            existing["customTitle"] = JsonPrimitive(newTitle)
            existing["title"] = JsonPrimitive(newTitle)
        }

        // 同步物理持久化至目标宿主环境（App pb / IDE state.vscdb / CLI history）
        val hostOk = com.yuzhiqiang.antigravity.core.concurrency.runCatchingCancellable {
            val home = rootDir.parentFile?.parentFile ?: File(System.getProperty("user.home") ?: "")
            com.yuzhiqiang.antigravity.host.session.sync.SessionHostSyncService.syncRename(
                sourceType = targetSourceType,
                sessionId = sessionId,
                newTitle = newTitle,
                userHome = home,
                stateDbFile = stateDbFile
            )
        }.getOrDefault(false)

        return metaOk || hostOk
    }

    fun moveSessionWorkspace(sessionId: String, newWorkspacePath: String): Boolean {
        require(isValidSessionId(sessionId)) { "非法会话 ID: $sessionId" }
        val cleanPath = WorkspacePathUtils.sanitizeWorkspacePath(newWorkspacePath)
        val metaSuccess = updateCustomMeta(sessionId) { existing ->
            existing["workspacePath"] = JsonPrimitive(cleanPath)
        }

        // 同步原位更新物理 SQLite 库中的 trajectory_metadata_blob (Field 1 与 Field 7)
        val dbFile = ensureWithinRoot(File(conversationsDir, "$sessionId.db"))
        if (dbFile.exists()) {
            IdeSessionStorageHelper.updateWorkspaceInDb(dbFile, cleanPath)
        }


        // 全宿主物理同步（App pb / IDE state.vscdb / CLI history）
        val hostOk = com.yuzhiqiang.antigravity.core.concurrency.runCatchingCancellable {
            val home = rootDir.parentFile?.parentFile ?: File(System.getProperty("user.home") ?: "")
            SessionHostSyncService.syncWorkspace(
                sourceType = sourceType,
                sessionId = sessionId,
                newWorkspacePath = cleanPath,
                userHome = home,
                stateDbFile = stateDbFile
            )
        }.getOrDefault(false)

        return metaSuccess || hostOk
    }


    fun togglePin(sessionId: String): Boolean {
        require(isValidSessionId(sessionId)) { "非法会话 ID: $sessionId" }
        return updateCustomMeta(sessionId) { existing ->
            val currentPin = existing["isPinned"]?.jsonPrimitive?.booleanOrNull ?: false
            existing["isPinned"] = JsonPrimitive(!currentPin)
        }
    }

    fun deleteSession(sessionId: String): Boolean {
        require(isValidSessionId(sessionId)) { "非法会话 ID: $sessionId" }
        val dbFile = ensureWithinRoot(File(conversationsDir, "$sessionId.db"))
        val walFile = ensureWithinRoot(File(conversationsDir, "$sessionId.db-wal"))
        val shmFile = ensureWithinRoot(File(conversationsDir, "$sessionId.db-shm"))
        val pbFile = ensureWithinRoot(File(conversationsDir, "$sessionId.pb"))
        val metaFile = ensureWithinRoot(File(conversationsDir, "$sessionId.meta"))
        val sessionBrainDir = ensureWithinRoot(File(brainDir, sessionId))
        val annotationsFile = ensureWithinRoot(File(rootDir, "annotations/$sessionId.pbtxt"))

        val trashDir = ensureWithinRoot(File(rootDir, ".trash/$sessionId"))
        try {
            trashDir.mkdirs()
            if (dbFile.exists()) dbFile.renameTo(ensureWithinRoot(File(trashDir, dbFile.name)))
            if (walFile.exists()) walFile.renameTo(ensureWithinRoot(File(trashDir, walFile.name)))
            if (shmFile.exists()) shmFile.renameTo(ensureWithinRoot(File(trashDir, shmFile.name)))
            if (pbFile.exists()) pbFile.renameTo(ensureWithinRoot(File(trashDir, pbFile.name)))
            if (metaFile.exists()) metaFile.renameTo(ensureWithinRoot(File(trashDir, metaFile.name)))
            if (sessionBrainDir.exists()) sessionBrainDir.renameTo(ensureWithinRoot(File(trashDir, "brain")))
            ensureWithinRoot(trashDir).deleteRecursively()

            // 物理兜底清理当前目录
            var physicalCleaned = true
            if (dbFile.exists() && !ensureWithinRoot(dbFile).delete()) physicalCleaned = false
            if (walFile.exists() && !ensureWithinRoot(walFile).delete()) physicalCleaned = false
            if (shmFile.exists() && !ensureWithinRoot(shmFile).delete()) physicalCleaned = false
            if (pbFile.exists() && !ensureWithinRoot(pbFile).delete()) physicalCleaned = false
            if (metaFile.exists() && !ensureWithinRoot(metaFile).delete()) physicalCleaned = false
            if (sessionBrainDir.exists() && !ensureWithinRoot(sessionBrainDir).deleteRecursively()) physicalCleaned = false
            if (annotationsFile.exists() && !ensureWithinRoot(annotationsFile).delete()) physicalCleaned = false

            // 防御检测：如果核心文件仍存在（例如被外部进程独占锁定），坚决放弃写墓碑
            if (!physicalCleaned || dbFile.exists() || pbFile.exists() || sessionBrainDir.exists()) {
                AppLog.w("SessionDataSource") { "会话 $sessionId 物理文件仍存在（可能被外部进程独占锁定），放弃写入墓碑" }
                return false
            }

            // 全生态清理：解析 userHome 并向所有已知宿主（App pb / IDE state.vscdb / CLI history / annotations）实施深度索引擦除
            val userHome = com.yuzhiqiang.antigravity.core.concurrency.runCatchingCancellable {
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
                    ensureWithinRoot(File(gRoot, "conversations/$sessionId.db"), gRoot).takeIf { it.exists() }?.delete()
                    ensureWithinRoot(File(gRoot, "conversations/$sessionId.db-wal"), gRoot).takeIf { it.exists() }?.delete()
                    ensureWithinRoot(File(gRoot, "conversations/$sessionId.db-shm"), gRoot).takeIf { it.exists() }?.delete()
                    ensureWithinRoot(File(gRoot, "conversations/$sessionId.pb"), gRoot).takeIf { it.exists() }?.delete()
                    ensureWithinRoot(File(gRoot, "conversations/$sessionId.meta"), gRoot).takeIf { it.exists() }?.delete()
                    ensureWithinRoot(File(gRoot, "brain/$sessionId"), gRoot).takeIf { it.exists() }?.deleteRecursively()
                    ensureWithinRoot(File(gRoot, "annotations/$sessionId.pbtxt"), gRoot).takeIf { it.exists() }?.delete()
                }
            }

            // 全宿主索引彻底擦除（彻底剔除 IDE state.vscdb 与 App pb 中的标题条目）
            SessionHostSyncService.purgeHostSession(sessionId, userHome, stateDbFile)

            // 只有在物理删除真正成功后，才写入墓碑标记
            markSessionAsDeleted(sessionId, allGeminiRoots)
            return true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Throwable) {
            AppLog.e("SessionDataSource", e) { "删除会话 $sessionId 发生异常: ${e.message}" }
            return false
        }
    }

    fun markSessionAsDeleted(sessionId: String, roots: List<File>? = null) {
        markSessionsAsDeleted(listOf(sessionId), roots)
    }

    fun markSessionsAsDeleted(sessionIds: Collection<String>, roots: List<File>? = null) = synchronized(tombstoneLock) {
        val validIds = sessionIds.filter { isValidSessionId(it) }
        if (validIds.isEmpty()) return@synchronized
        val targetRoots = roots ?: listOf(rootDir)
        for (root in targetRoots) {
            try {
                val trashRoot = File(root, ".trash")
                if (!trashRoot.exists()) trashRoot.mkdirs()
                val marker = File(trashRoot, "deleted_sessions.txt")
                val current = if (marker.exists()) {
                    marker.useLines { lines ->
                        lines.map { it.trim() }.filter { it.isNotBlank() }.toMutableSet()
                    }
                } else mutableSetOf()
                current.addAll(validIds)
                AtomicFileWriter.writeText(marker, current.joinToString("\n", postfix = "\n"))
            } catch (e: CancellationException) {
                throw e
            } catch (_: Throwable) {}
        }
    }

    private fun loadDeletedSessionIds(): Set<String> = synchronized(tombstoneLock) {
        val marker = File(rootDir, ".trash/deleted_sessions.txt")
        if (!marker.exists() || !marker.isFile) return emptySet()
        return try {
            marker.useLines { lines ->
                lines.map { it.trim() }.filter { it.isNotBlank() }.toSet()
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Throwable) {
            emptySet()
        }
    }


}

fun isValidSessionId(id: String): Boolean = SessionDataSource.isValidSessionId(id)
