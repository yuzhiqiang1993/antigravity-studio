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

        // 0. 优先提取工程规划或成果总结文档中的核心标题
        val docTitle = MarkdownTitleReader.extract(planFile, isZh)
            ?: MarkdownTitleReader.extract(walkthroughFile, isZh)
            ?: MarkdownTitleReader.extract(taskFile, isZh)

        // 1. 深度遍历 transcript.jsonl，同时提取用户诉求、AI落地分析与修改的核心代码文件
        if (transcriptFile != null && transcriptFile.exists() && transcriptFile.length() > 0L) {
            try {
                transcriptFile.useLines { lines ->
                    for (line in lines) {
                        val cleaned = line.removePrefix("\uFEFF").trim()
                        if (cleaned.isBlank()) continue

                        if (cleaned.contains("\"USER_INPUT\"")) {
                            runCatching {
                                val jsonElement = json.parseToJsonElement(cleaned).jsonObject
                                val content = jsonElement["content"]?.jsonPrimitive?.contentOrNull.orEmpty()
                                val cleanedPrompt = SessionTitleRules.cleanRawPrompt(content)
                                if (cleanedPrompt.isNotBlank() && !cleanedPrompt.startsWith("<")) {
                                    if (userInputs.size >= 20) {
                                        userInputs.removeAt(5)
                                    }
                                    userInputs.add(cleanedPrompt)
                                }
                            }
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
            } catch (e: Exception) {
                AppLog.d(TAG) { "解析 transcript.jsonl 异常: ${e.message}" }
            }
        }

        // 2. 如果 transcript 没有提取到内容，从 SQLite .db 中的 steps 表兜底提取
        if (userInputs.isEmpty() && dbFile != null && dbFile.exists()) {
            val stepContents = sessionDbStepReader.readStepContents(dbFile, 14)
            for (c in stepContents) {
                val cleaned = SessionTitleRules.cleanRawPrompt(c)
                if (cleaned.isNotBlank()) userInputs.add(cleaned)
            }
        }

        // 3. 尝试从 task.md 提取
        if (userInputs.isEmpty() && taskFile != null && taskFile.exists()) {
            MarkdownTitleReader.extract(taskFile, isZh)?.let { userInputs.add(it) }
        }

        // 4. 尝试从 cli history 提取
        if (userInputs.isEmpty() && cliHistoryFile != null && cliHistoryFile.exists()) {
            try {
                cliHistoryFile.useLines { lines ->
                    for (line in lines) {
                        if (line.contains(sessionId)) {
                            val obj = json.parseToJsonElement(line.removePrefix("\uFEFF").trim()).jsonObject
                            val display = obj["display"]?.jsonPrimitive?.contentOrNull.orEmpty()
                            val cleaned = SessionTitleRules.cleanRawPrompt(display)
                            if (cleaned.isNotBlank()) {
                                userInputs.add(cleaned)
                                break
                            }
                        }
                    }
                }
            } catch (e: Exception) {
                AppLog.d(TAG) { "解析 cli history 异常: ${e.message}" }
            }
        }

        // 过滤掉纯闲聊或纯确认的无意义词
        val meaningfulInputs = userInputs.filter { input ->
            !SessionTitleRules.isTrivialPrompt(input) && input.length >= 3
        }
        val effectiveInputs = (if (meaningfulInputs.isNotEmpty()) meaningfulInputs else userInputs)
            .map { input ->
                val cleaned = input.replace(Regex("""(?:\s+/[a-zA-Z0-9_\-]+)+$"""), "").trim()
                if (cleaned.length > 900) "${cleaned.take(600)} … ${cleaned.takeLast(300)}" else cleaned
            }

        val resultBuilder = StringBuilder()

        if (!workspaceName.isNullOrBlank()) {
            resultBuilder.append(if (isZh) "【所属工程/模块】：$workspaceName\n\n" else "[Project/Module]: $workspaceName\n\n")
        }

        if (touchedFiles.isNotEmpty()) {
            val fileList = touchedFiles.take(5).joinToString(", ")
            resultBuilder.append(if (isZh) "【涉及核心文件】：$fileList\n\n" else "[Key Files Involved]: $fileList\n\n")
        }

        if (!latestGitCommit.isNullOrBlank()) {
            resultBuilder.append(if (isZh) "【核心代码提交】：$latestGitCommit\n\n" else "[Core Git Commit]: $latestGitCommit\n\n")
        }

        if (!docTitle.isNullOrBlank()) {
            resultBuilder.append(if (isZh) "【工程核心目标】：$docTitle\n\n" else "[Project Core Goal]: $docTitle\n\n")
        }

        if (effectiveInputs.isNotEmpty()) {
            if (effectiveInputs.size <= 4) {
                resultBuilder.append(if (isZh) "【用户诉求脉络】：\n" else "[User Request Context]:\n")
                resultBuilder.append(effectiveInputs.joinToString("\n---\n"))
            } else {
                resultBuilder.append(if (isZh) "【初始诉求】：\n" else "[Initial Request]:\n")
                resultBuilder.append(effectiveInputs.take(2).joinToString("\n---\n"))
                resultBuilder.append(if (isZh) "\n\n【最新推进指令】：\n" else "\n\n[Latest Instruction]:\n")
                resultBuilder.append(effectiveInputs.takeLast(2).joinToString("\n---\n"))
            }
        }

        if (assistantSummaries.isNotEmpty()) {
            val summaryText = assistantSummaries.takeLast(3).joinToString("\n")
            resultBuilder.append(if (isZh) "\n\n【关键解决成果】：\n$summaryText" else "\n\n[Key Outcome]:\n$summaryText")
        }

        return resultBuilder.toString().take(4000)
    }
}
