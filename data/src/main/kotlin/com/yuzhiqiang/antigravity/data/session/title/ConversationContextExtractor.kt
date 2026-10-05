package com.yuzhiqiang.antigravity.data.session.title

import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.domain.model.session.SessionTitleRules
import kotlinx.serialization.json.*
import java.io.File
import java.sql.DriverManager

/**
 * 会话 SQLite 步骤数据提取器抽象接口（解耦 Domain 层与底层 JDBC 数据库驱动）
 */
fun interface SessionDbStepReader {
    fun readStepContents(dbFile: File, stepType: Int): List<String>
}

/**
 * 默认 SQLite 步骤读取器实现
 */
class DefaultSessionDbStepReader : SessionDbStepReader {
    companion object {
        private val SQLITE_PROPS = java.util.Properties().apply {
            setProperty("open_mode", "1") // SQLITE_OPEN_READONLY
            setProperty("busy_timeout", "3000")
            setProperty("query_only", "true")
        }
    }

    override fun readStepContents(dbFile: File, stepType: Int): List<String> {
        if (!dbFile.exists()) return emptyList()
        val results = mutableListOf<String>()
        try {
            DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}", SQLITE_PROPS).use { conn ->
                runCatching {
                    conn.createStatement().use { stmt ->
                        stmt.queryTimeout = 3
                        stmt.execute("PRAGMA busy_timeout = 3000; PRAGMA query_only = true;")
                    }
                }
                conn.createStatement().use { stmt ->
                    stmt.executeQuery("SELECT content FROM steps WHERE step_type = $stepType ORDER BY idx").use { rs ->
                        while (rs.next()) {
                            val c = rs.getString("content")
                            if (!c.isNullOrBlank()) {
                                results.add(c)
                            }
                        }
                    }
                }
            }
        } catch (e: Exception) {
            AppLog.d("ConversationContextExtractor") { "读取 SQLite 步骤失败: ${e.message}" }
        }
        return results
    }
}

/**
 * 专职提取会话历史上下文（初始 Prompt、最终指令、工具调用成果），支持 IDE 数据库、Transcript、Task.md 多源适配。
 */
class ConversationContextExtractor(
    private val sessionDbStepReader: SessionDbStepReader = DefaultSessionDbStepReader(),
    private val json: Json = Json {
        ignoreUnknownKeys = true
        isLenient = true
    }
) {
    companion object {
        private const val TAG = "ConversationContextExtractor"
        private val CODE_BLOCK_REGEX = Regex("""```[\s\S]*?```""")
        private val REQUEST_CLAUSE_REGEX = Regex("""(?<=[。！？])|[\r\n]+|(?<=[.!?])\s+""")
        private val INTENT_REGEX = Regex("""我想|我希望|需要|目标|改成|改为|不要|请|修复|实现|增加|合并|排查|分析|设计|instead|want|need|please|fix|implement|change|investigate|goal|build|add|support""", RegexOption.IGNORE_CASE)
        private val SYSTEM_MESSAGE_REGEX = Regex("""<SYSTEM_MESSAGE>[\s\S]*?</SYSTEM_MESSAGE>""", RegexOption.IGNORE_CASE)
        private val HTML_TAG_REGEX = Regex("""<[^>]+>""")
        private val GIT_COMMIT_MSG_REGEX = Regex("""commit\s+-m\s+["']([^"'\r\n]+)["']""")
        private val CODE_FILE_EXT_REGEX = Regex("""([A-Za-z0-9_]+\.(?:kt|java|xml|json|ts|tsx|py|rs|go))""")
    }

    fun extractConversationContext(
        transcriptFile: File?,
        taskFile: File?,
        dbFile: File?,
        cliHistoryFile: File?,
        sessionId: String,
        planFile: File? = null,
        walkthroughFile: File? = null,
        workspaceName: String? = null,
        isZh: Boolean = (java.util.Locale.getDefault().language == "zh")
    ): String {
        val userInputs = mutableListOf<String>()
        val assistantSummaries = mutableListOf<String>()
        val touchedFiles = linkedSetOf<String>()
        var latestGitCommit: String? = null

        fun addUserInput(content: String) {
            // 先剥离大段代码和系统通知，再分配预算，避免正文中间的目标被挤掉。
            val cleaned = SessionTitleRules.cleanPromptLines(
                content.replace(CODE_BLOCK_REGEX, "\n").replace(SYSTEM_MESSAGE_REGEX, "")
            ).filterNot { it.startsWith("The following is a <SYSTEM_MESSAGE>") ||
                it.startsWith("The following is a  not actually sent by the user") ||
                it.startsWith("Created At:") || it.startsWith("Completed At:")
            }.joinToString("\n")
            if (cleaned.length < 3 || SessionTitleRules.isTrivialPrompt(cleaned)) return
            // 重复请求只保留最后一次出现的位置，仍保留其最新时序。
            userInputs.remove(cleaned)
            userInputs.add(cleaned)
            if (userInputs.size > 256) userInputs.removeAt(0)
        }

        // 0. 优先提取工程规划或成果总结文档中的核心标题
        val docTitle = MarkdownTitleReader.extract(planFile, isZh)
            ?: MarkdownTitleReader.extract(walkthroughFile, isZh)
            ?: MarkdownTitleReader.extract(taskFile, isZh)

        // 1. 深度遍历 transcript.jsonl，同时提取用户诉求、AI落地分析与修改的核心代码文件
        if (transcriptFile != null && transcriptFile.exists() && transcriptFile.length() > 0L) {
            try {
                val transcriptRequests = mutableListOf<Pair<String?, String>>()
                transcriptFile.useLines { lines ->
                    for (line in lines) {
                        val cleaned = line.removePrefix("\uFEFF").trim()
                        if (cleaned.isBlank()) continue

                        if (cleaned.contains("\"USER_INPUT\"")) {
                            runCatching {
                                val jsonElement = json.parseToJsonElement(cleaned).jsonObject
                                val content = jsonElement["content"]?.jsonPrimitive?.contentOrNull.orEmpty()
                                val truncated = (jsonElement["truncated_fields"] as? JsonArray)
                                    ?.any { (it as? JsonPrimitive)?.contentOrNull == "content" } == true
                                val stepIndex = if (truncated) jsonElement["step_index"]?.jsonPrimitive?.contentOrNull else null
                                if (stepIndex != null || !SessionTitleRules.isTrivialPrompt(content)) {
                                    transcriptRequests.add(stepIndex to content)
                                    if (transcriptRequests.size > 256) transcriptRequests.removeAt(0)
                                }
                            }.onFailure { AppLog.d(TAG) { "读取用户步骤失败: ${it.message}" } }
                        } else if (cleaned.contains("\"PLANNER_RESPONSE\"") || cleaned.contains("\"MODEL\"")) {
                            runCatching {
                                val jsonElement = json.parseToJsonElement(cleaned).jsonObject

                                // A. 提取 AI 方案解释与成果总结
                                val content = jsonElement["content"]?.jsonPrimitive?.contentOrNull.orEmpty()
                                if (content.isNotBlank() && !content.startsWith("<")) {
                                    val sanitized = content
                                        .replace(CODE_BLOCK_REGEX, "")
                                        .replace(HTML_TAG_REGEX, "")
                                        .lines()
                                        .map { it.trim() }
                                        .filter {
                                            it.isNotBlank() &&
                                                    !it.startsWith("Created At:") &&
                                                    !it.startsWith("Completed At:") &&
                                                    !it.startsWith("Task:") &&
                                                    !it.startsWith("Log:") &&
                                                    !it.startsWith("The command exited with code")
                                        }
                                        .joinToString("\n")
                                        .trim()
                                    if (sanitized.length in 30..800) {
                                        if (assistantSummaries.size >= 10) assistantSummaries.removeAt(0)
                                        assistantSummaries.add(sanitized)
                                    } else if (sanitized.length > 800) {
                                        if (assistantSummaries.size >= 10) assistantSummaries.removeAt(0)
                                        assistantSummaries.add(sanitized.take(500))
                                    }
                                }

                                // B. 提取工具调用操作的核心业务文件与 Git 提交信息
                                val toolCalls = jsonElement["tool_calls"]?.jsonArray
                                if (toolCalls != null) {
                                    for (toolCall in toolCalls) {
                                        val toolObj = toolCall.jsonObject
                                        val args = toolObj["args"]?.jsonObject
                                        if (args != null) {
                                            val targetFile = args["TargetFile"]?.jsonPrimitive?.contentOrNull
                                                ?: args["AbsolutePath"]?.jsonPrimitive?.contentOrNull
                                                ?: args["targetFile"]?.jsonPrimitive?.contentOrNull
                                                ?: args["file"]?.jsonPrimitive?.contentOrNull
                                                ?: args["path"]?.jsonPrimitive?.contentOrNull
                                            if (!targetFile.isNullOrBlank()) {
                                                val cleanTarget = targetFile.trim('"', '\'', ' ', '`')
                                                val fileName = File(cleanTarget).name.trim('"', '\'', ' ', '`')
                                                if (touchedFiles.size < 20 && !fileName.endsWith(".log") && !fileName.endsWith(".jsonl") && fileName.isNotBlank()) {
                                                    touchedFiles.add(fileName)
                                                }
                                            }

                                            // 扫描 CommandLine 中的关键文件与 Git 提交信息
                                            val commandLine = args["CommandLine"]?.jsonPrimitive?.contentOrNull
                                            if (!commandLine.isNullOrBlank()) {
                                                val unescapedCmd = commandLine.replace("\\", "")
                                                val commitMsgMatch = GIT_COMMIT_MSG_REGEX.find(unescapedCmd)
                                                if (commitMsgMatch != null) {
                                                    val msg = commitMsgMatch.groupValues[1].trim()
                                                    if (msg.isNotBlank()) {
                                                        latestGitCommit = msg
                                                        if (!assistantSummaries.contains(msg)) {
                                                            if (assistantSummaries.size >= 10) assistantSummaries.removeAt(0)
                                                            assistantSummaries.add("Git提交: $msg")
                                                        }
                                                    }
                                                }
                                                CODE_FILE_EXT_REGEX.findAll(unescapedCmd).forEach { match ->
                                                    val fn = match.groupValues[1].trim('"', '\'', ' ', '`')
                                                    if (touchedFiles.size < 20 && !fn.endsWith(".log") && !fn.endsWith(".jsonl") && fn != "transcript.json" && fn.isNotBlank()) {
                                                        touchedFiles.add(fn)
                                                    }
                                                }
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
                val fullContents = readTruncatedRequests(transcriptFile, transcriptRequests.mapNotNull { it.first }.toSet())
                transcriptRequests.forEach { (stepIndex, content) -> addUserInput(fullContents[stepIndex] ?: content) }
            } catch (e: Exception) {
                AppLog.d(TAG) { "解析 transcript.jsonl 异常: ${e.message}" }
            }
        }

        // 2. 如果 transcript 没有提取到内容，从 SQLite .db 中的 steps 表兜底提取
        if (userInputs.isEmpty() && dbFile != null && dbFile.exists()) {
            val stepContents = sessionDbStepReader.readStepContents(dbFile, 14)
            for (c in stepContents) {
                addUserInput(c)
            }
        }

        // 3. CLI 也是用户来源，文档标题始终只作为辅助资料。
        // 必须按字段精确匹配，不能把正文或其他会话 ID 的子串误认成本会话。
        if (userInputs.isEmpty() && cliHistoryFile != null && cliHistoryFile.exists()) {
            try {
                cliHistoryFile.useLines { lines ->
                    for (line in lines) {
                        runCatching {
                            val obj = json.parseToJsonElement(line.removePrefix("\uFEFF").trim()).jsonObject
                            if (obj["sessionId"]?.jsonPrimitive?.contentOrNull == sessionId) {
                                addUserInput(obj["display"]?.jsonPrimitive?.contentOrNull.orEmpty())
                            }
                        }.onFailure { AppLog.d(TAG) { "读取 CLI 历史行失败: ${it.message}" } }
                    }
                }
            } catch (e: Exception) {
                AppLog.d(TAG) { "解析 cli history 异常: ${e.message}" }
            }
        }

        // 工程名、助手回复和工具文件不能独立构成用户任务。
        if (userInputs.isEmpty() && docTitle.isNullOrBlank()) return ""

        val resultBuilder = StringBuilder()
        if (userInputs.isNotEmpty()) {
            val recent = selectRequests(userInputs, 4000)
            val earlier = selectRequests(userInputs.take(userInputs.size - recent.size), 1500)
            resultBuilder.append(if (isZh) "【用户诉求脉络】：\n" else "[User Request Context]:\n")
            if (earlier.isNotEmpty()) {
                resultBuilder.append(if (isZh) "【较早背景】：\n" else "[Earlier Background]:\n")
                resultBuilder.append(earlier.joinToString("\n---\n")).append("\n")
            }
            resultBuilder.append(if (isZh) "【近期用户请求（由早到晚，最后一条最新）】：\n" else "[Recent User Requests (oldest to newest)]:\n")
            resultBuilder.append(recent.joinToString("\n---\n"))
        }

        val references = StringBuilder()

        if (!workspaceName.isNullOrBlank()) {
            references.append(if (isZh) "【所属工程/模块】：$workspaceName\n\n" else "[Project/Module]: $workspaceName\n\n")
        }

        if (touchedFiles.isNotEmpty()) {
            val fileList = touchedFiles.take(5).joinToString(", ")
            references.append(if (isZh) "【涉及核心文件】：$fileList\n\n" else "[Key Files Involved]: $fileList\n\n")
        }

        if (!latestGitCommit.isNullOrBlank()) {
            references.append(if (isZh) "【核心代码提交】：$latestGitCommit\n\n" else "[Core Git Commit]: $latestGitCommit\n\n")
        }

        if (!docTitle.isNullOrBlank()) {
            references.append(if (isZh) "【相关文档标题】：$docTitle\n\n" else "[Related Document Title]: $docTitle\n\n")
        }

        if (references.isNotEmpty() || assistantSummaries.isNotEmpty()) {
            resultBuilder.append(if (isZh) "\n\n【辅助参考】：\n" else "\n\n[Supporting Context]:\n")
            val assistantText = assistantSummaries.takeLast(2).joinToString("\n") { it.take(120) }
            if (assistantText.isNotBlank()) {
                references.append(if (isZh) "【助手回复摘录】：\n$assistantText" else "[Assistant Excerpts]:\n$assistantText")
            }
            resultBuilder.append(references.take(350))
        }

        return resultBuilder.toString().take(6000)
    }

    /** 流式匹配指定步骤，仅解析需要补读的用户行；不把完整 full 日志载入内存。 */
    private fun readTruncatedRequests(transcriptFile: File, stepIndices: Set<String>): Map<String, String> {
        val fullFile = File(transcriptFile.parentFile, "transcript_full.jsonl")
        if (stepIndices.isEmpty() || !fullFile.isFile || fullFile == transcriptFile) return emptyMap()
        val result = mutableMapOf<String, String>()
        val stepPattern = Regex("\"step_index\"\\s*:\\s*(\\d+)")
        try {
            fullFile.useLines { lines ->
                for (line in lines) {
                    val index = stepPattern.find(line)?.groupValues?.get(1) ?: continue
                    if (index !in stepIndices) continue
                    runCatching {
                        val obj = json.parseToJsonElement(line).jsonObject
                        if (obj["type"]?.jsonPrimitive?.contentOrNull == "USER_INPUT") {
                            obj["content"]?.jsonPrimitive?.contentOrNull?.let { result[index] = it }
                        }
                    }.onFailure { AppLog.d(TAG) { "补读完整用户步骤失败: ${it.message}" } }
                    if (result.size == stepIndices.size) break
                }
            }
        } catch (e: Exception) {
            AppLog.d(TAG) { "读取完整用户记录失败: ${e.message}" }
        }
        return result
    }

    private fun selectRequests(inputs: List<String>, budget: Int): List<String> {
        val selected = mutableListOf<String>()
        var remaining = budget
        for (input in inputs.asReversed()) {
            if (remaining < 100 && selected.isNotEmpty()) break
            val excerpt = summarizeRequest(input, remaining)
            selected.add(excerpt)
            remaining -= excerpt.length + 5
            if (remaining <= 0) break
        }
        return selected.asReversed()
    }

    /** 超长纯文本按完整句子挑选目标语句，避免机械首尾截断漏掉中间的真实诉求。 */
    private fun summarizeRequest(input: String, budget: Int): String {
        if (input.length <= budget) return input
        val clauses = input.split(REQUEST_CLAUSE_REGEX).map { it.trim() }.filter { it.isNotBlank() }
        val selected = sortedMapOf<Int, String>()
        var remaining = budget
        val ranked = clauses.indices.sortedWith(compareByDescending<Int> { INTENT_REGEX.containsMatchIn(clauses[it]) }.thenBy { it })
        for (index in ranked) {
            val clause = clauses[index]
            if (clause.length <= remaining) {
                selected[index] = clause
                remaining -= clause.length + 1
            }
        }
        return selected.values.joinToString("\n").ifBlank { input.take(budget) }
    }
}
