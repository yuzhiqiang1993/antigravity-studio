package com.yuzhiqiang.antigravity.session.data.source

import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.I18nManager
import kotlinx.coroutines.CancellationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive
import java.io.File

/**
 * 智能会话标题生成器与提炼引擎。
 *
 * 针对桌面端无感知上下文的痛点：
 * 1. 深度遍历历史提问，过滤“开始/继续/好的/启动”等无意义短语，定位实质性研发目标；
 * 2. 剥离 <USER_REQUEST>、元数据标签与 /boost, /teamwork-preview 等指令前缀；
 * 3. 智能标点断句，生成 10~35 字符的专业工程标题。
 */
object SessionTitleGenerator {

    val TRIVIAL_WORDS = setOf(
        "开始", "继续", "好的", "确认", "启动", "确定", "运行", "好的收到", "收到", "同意",
        "执行", "push", "commit", "提交", "开始吧", "可以", "行", "没问题",
        "你好", "hi", "hello", "在吗", "你是什么模型", "你是谁", "测试",
        "go", "yes", "ok", "run", "start", "continue", "proceed", "done"
    )

    private val TRIVIAL_PATTERNS = listOf(
        // 问候 + 询问模型/身份，例如 "hi, 你是什么模型", "你好，你是谁", "hello who are you"
        Regex("""^(?:hi|hello|hey|你好|您好|哈喽|在吗)[\s,，!！?？~～]*(?:你是谁|你是什么模型|你能做什么|你是哪个模型|你是gemini吗|你是gpt吗|介绍一下自己|who are you|what model are you)?[\s,，!！?？~～]*$""", RegexOption.IGNORE_CASE),
        // 纯询问身份/模型，例如 "你是什么模型", "你是谁", "who are you"
        Regex("""^(?:你是谁|你是什么模型|你能做什么|你是哪个模型|你是gemini吗|你是gpt吗|介绍一下自己|who are you|what model are you|what can you do)[\s,，!！?？~～]*$""", RegexOption.IGNORE_CASE),
        // 纯确认/操作单字词，例如 "好的", "收到", "push", "commit", "继续", "开始", "ok"
        Regex("""^(?:好|好的|收到|行|可以|确定|确认|开始|继续|运行|执行|提交|push|commit|ok|okay|yes|yeah|sure|go|run|start|continue|proceed|done|next)[\s,，!！?？~～]*$""", RegexOption.IGNORE_CASE)
    )

    fun isTrivialPrompt(text: String): Boolean {
        val trimmed = text.trim()
        if (trimmed.isBlank()) return true
        val normalized = trimmed
            .replace(Regex("""[，,。！？!?\s~～、:：]+"""), "")
            .lowercase()
        if (normalized.isBlank()) return true
        if (normalized in TRIVIAL_WORDS) return true
        for (pattern in TRIVIAL_PATTERNS) {
            if (pattern.matches(trimmed)) return true
        }
        return false
    }

    fun extractTitleFromMarkdown(file: File?): String? {
        if (file == null || !file.exists() || file.length() <= 0L) return null
        return try {
            file.useLines { lines ->
                for (line in lines) {
                    val trimmed = line.removePrefix("\uFEFF").trim()
                    if (trimmed.startsWith("#") && !trimmed.startsWith("##")) {
                        val title = trimmed.removePrefix("#").trim()
                        if (title.isNotBlank() && !isTrivialPrompt(title) && !title.startsWith("[")) {
                            return@useLines formatCleanTitle(title)
                        }
                    }
                }
                null
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Throwable) {
            null
        }
    }

    private val SLASH_COMMAND_REGEX = Regex(
        """^/(?:boost|teamwork-preview|goal|learn|grill-me|browser|schedule)\s*""",
        RegexOption.IGNORE_CASE
    )

    private val METADATA_TAG_REGEX = Regex(
        """<[a-zA-Z0-9_\-]+(?:\s+[^>]*)?>[\s\S]*?</[a-zA-Z0-9_\-]+>"""
    )

    /**
     * 从转录日志、CLI 历史或任务说明中提炼高水准技术标题
     */
    fun generateTitle(
        transcriptFile: File?,
        taskFile: File?,
        cliHistoryFile: File?,
        sessionId: String,
        currentTitle: String? = null,
        language: AppLanguage = I18nManager.currentLanguage
    ): String {
        // 1. 优先从 transcript.jsonl 中深入检索前 15 条消息
        if (transcriptFile != null && transcriptFile.exists() && transcriptFile.length() > 0L) {
            val titleFromTranscript = extractFromTranscript(transcriptFile)
            if (!titleFromTranscript.isNullOrBlank()) {
                return titleFromTranscript
            }
        }

        // 2. 尝试从 task.md 中提取
        if (taskFile != null && taskFile.exists() && taskFile.length() > 0L) {
            val titleFromTask = extractFromTaskMd(taskFile)
            if (!titleFromTask.isNullOrBlank()) {
                return titleFromTask
            }
        }

        // 3. 尝试从 CLI history.jsonl 中提取
        if (cliHistoryFile != null && cliHistoryFile.exists() && cliHistoryFile.length() > 0L) {
            val titleFromCli = extractFromCliHistory(cliHistoryFile, sessionId)
            if (!titleFromCli.isNullOrBlank()) {
                return titleFromCli
            }
        }

        // 4. 若现有标题并非默认占位符或裸 XML 标签，清洗后保留现有标题
        if (!currentTitle.isNullOrBlank() &&
            !currentTitle.startsWith("<") &&
            !currentTitle.contains("<USER_REQUEST", ignoreCase = true) &&
            !currentTitle.contains("</USER_REQUEST", ignoreCase = true) &&
            !currentTitle.startsWith("会话 ") &&
            !currentTitle.startsWith("Session ") &&
            !currentTitle.startsWith("Chat (")
        ) {
            val cleanedCurrent = cleanRawPrompt(currentTitle)
            if (cleanedCurrent.isNotBlank() && !cleanedCurrent.startsWith("<")) {
                return formatCleanTitle(cleanedCurrent)
            }
        }

        return if (language == AppLanguage.ZH_CN) "研发任务 ${sessionId.take(8)}" else "Dev Task ${sessionId.take(8)}"
    }

    private fun extractFromTranscript(transcriptFile: File): String? {
        val userPrompts = mutableListOf<String>()
        try {
            transcriptFile.useLines { lines ->
                for (line in lines) {
                    val cleanedLine = line.removePrefix("\uFEFF").trim()
                    if (cleanedLine.contains("\"USER_INPUT\"")) {
                        try {
                            val json = (Json.parseToJsonElement(cleanedLine) as? kotlinx.serialization.json.JsonObject) ?: continue
                            val content = json["content"]?.jsonPrimitive?.contentOrNull.orEmpty()
                            val cleaned = cleanRawPrompt(content)
                            if (cleaned.isNotBlank()) {
                                userPrompts.add(cleaned)
                                if (userPrompts.size >= 15) break
                            }
                        } catch (e: CancellationException) {
                            throw e
                        } catch (_: Throwable) {}
                    }
                }
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Throwable) {}

        // 寻找第一个非无意义词且具备充分语义长度的实质性指令
        for (prompt in userPrompts) {
            val normalized = prompt.trim()
            if (normalized.length >= 4 && !isTrivialPrompt(normalized)) {
                return formatCleanTitle(normalized)
            }
        }

        // 若前序全是短语，倒序找最后一条实质指令
        for (prompt in userPrompts.reversed()) {
            val normalized = prompt.trim()
            if (normalized.length >= 3 && !isTrivialPrompt(normalized)) {
                return formatCleanTitle(normalized)
            }
        }

        return userPrompts.firstOrNull()?.let { formatCleanTitle(it) }
    }

    private fun extractFromTaskMd(taskFile: File): String? {
        return try {
            taskFile.useLines { lines ->
                lines.firstOrNull { it.isNotBlank() }
                    ?.removePrefix("\uFEFF")
                    ?.removePrefix("#")
                    ?.trim()
                    ?.takeIf { it.isNotBlank() && !isTrivialPrompt(it) }
                    ?.let { formatCleanTitle(it) }
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Throwable) {
            null
        }
    }

    private fun extractFromCliHistory(historyFile: File, sessionId: String): String? {
        val candidates = mutableListOf<String>()
        try {
            historyFile.useLines { lines ->
                for (line in lines) {
                    val cleanedLine = line.removePrefix("\uFEFF").trim()
                    if (cleanedLine.contains(sessionId)) {
                        try {
                            val json = (Json.parseToJsonElement(cleanedLine) as? kotlinx.serialization.json.JsonObject) ?: continue
                            val display = json["display"]?.jsonPrimitive?.contentOrNull.orEmpty()
                            val cleaned = cleanRawPrompt(display)
                            if (cleaned.isNotBlank() && !isTrivialPrompt(cleaned)) {
                                candidates.add(cleaned)
                            }
                        } catch (e: CancellationException) {
                            throw e
                        } catch (_: Throwable) {}
                    }
                }
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Throwable) {}

        return candidates.firstOrNull()?.let { formatCleanTitle(it) }
    }

    fun cleanRawPrompt(raw: String): String {
        // 1. 优先提取闭合的 <USER_REQUEST> 内文（不区分大小写）
        val userRequestMatch = Regex("""<USER_REQUEST>([\s\S]*?)</USER_REQUEST>""", RegexOption.IGNORE_CASE).find(raw)
        var text = if (userRequestMatch != null && userRequestMatch.groupValues[1].isNotBlank()) {
            userRequestMatch.groupValues[1]
        } else {
            raw
        }

        // 2. 剥离所有成对或单边元数据标签与 XML 风格标签（杜绝任何 <USER_REQUEST>、<task> 逃逸）
        text = text.replace(Regex("""</?USER_REQUEST[^>]*>""", RegexOption.IGNORE_CASE), " ")
        text = text.replace(METADATA_TAG_REGEX, " ")
        text = text.replace(Regex("""<[^>]+>"""), " ")

        // 3. 剥离行首与行尾的斜杠命令（如 /boost, /hur, /teamwork-preview 等悬挂指令）
        text = text.trim()
        text = text.replace(SLASH_COMMAND_REGEX, "")
        text = text.replace(Regex("""^/[a-zA-Z0-9_\-]+\s*"""), "")
        text = text.replace(Regex("""(?:\s+/[a-zA-Z0-9_\-]+)+$"""), "") // 清理句末如 " /hur" 等悬挂命令
        text = text.replace(Regex("""^[#*\-`\s]+"""), "")
        text = text.replace(Regex("""^\*{0,2}(?:Task|任务)\*{0,2}[:：]\s*""", RegexOption.IGNORE_CASE), "")
        text = text.replace(Regex("""^[【\[].*?[】\]][:：]?\s*"""), "")

        // 4. 提取首个有效行
        for (line in text.lines()) {
            var trimmed = line.trim().replace(Regex("""^[【\[].*?[】\]][:：]?\s*"""), "").trim()
            trimmed = trimmed.replace(Regex("""(?:\s+/[a-zA-Z0-9_\-]+)+$"""), "")
            if (trimmed.isNotBlank() && !trimmed.startsWith("<") && !trimmed.startsWith(">") && !trimmed.startsWith("#") && !trimmed.startsWith("---")) {
                return trimmed
            }
        }
        return ""
    }

    fun formatCleanTitle(text: String, language: AppLanguage = I18nManager.currentLanguage): String {
        var clean = text.trim()
            .replace(Regex("""(?:\s+/[a-zA-Z0-9_\-]+)+$"""), "") // 去除尾部 /hur 等残余命令
            .trimEnd('。', '！', '!', '？', '?', '\n', ' ', '，', ',', ':', '：', ';', '；')

        val sentences = clean.split(Regex("""[。！？!\n]""")).map { it.trim() }.filter { it.isNotBlank() }

        // 寻找首个长度 >= 6 的完整句子；若无，若整段 clean 长度 >= 4 则使用整段
        val sentence = sentences.firstOrNull { it.length >= 6 }
            ?: if (clean.length >= 4) clean else sentences.firstOrNull() ?: clean

        val maxLen = if (language == AppLanguage.EN_US) 60 else 45
        return if (sentence.length > maxLen) {
            "${sentence.take(maxLen)}..."
        } else {
            sentence
        }
    }
}
