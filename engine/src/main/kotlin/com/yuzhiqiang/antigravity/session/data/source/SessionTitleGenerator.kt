package com.yuzhiqiang.antigravity.session.data.source

import com.yuzhiqiang.antigravity.session.domain.model.SessionTitleRules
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

    fun isTrivialPrompt(text: String): Boolean = SessionTitleRules.isTrivialPrompt(text)

    fun cleanRawPrompt(raw: String): String = SessionTitleRules.cleanRawPrompt(raw)

    fun formatCleanTitle(text: String, language: AppLanguage = I18nManager.currentLanguage): String =
        SessionTitleRules.formatCleanTitle(text, maxLength = if (language == AppLanguage.EN_US) 60 else 45)
}
