package com.yuzhiqiang.antigravity.data.session.title

import com.yuzhiqiang.antigravity.domain.model.session.SessionTitleRules
import java.io.File

/**
 * 本地语义提炼引擎：
 * 清理口语与准备步骤，保留用户原句中的具体对象和目标。
 */
class LocalSemanticTitleRefiner {

    companion object {
        private val SLASH_COMMAND_SUFFIX_REGEX = Regex("""(?:\s+/[a-zA-Z0-9_\-]+)+$""")
        private val SLASH_COMMAND_INLINE_REGEX = Regex("""(?<!\S)/[a-zA-Z][a-zA-Z0-9_\-]*(?=\s|$)""")
        private val ZH_SPOKEN_PREFIX_REGEX = Regex("""^(?:这里的|这个|请帮我|帮我|麻烦帮我|请问|我希望|我想要|我想|请)\s*""")
        private val ZH_POLITE_PREFIX_REGEX = Regex("""^(?:麻烦|能否|可以帮我|帮我把|把)\s*""")
        private val ZH_PREPARATION_PREFIX_REGEX = Regex("""^(?:先|仔细)?(?:熟悉|了解|阅读|分析).*?(?:然后|之后|接着)[，,]?\s*(?:我希望|我想要|我想|请)?\s*""")
        private val ERROR_CLASS_REGEX = Regex("""([A-Za-z0-9_]+Service|[A-Za-z0-9_]+Manager|[A-Za-z0-9_]+ViewModel|[A-Za-z0-9_]+Exception)""")
        private val EN_POLITE_PREFIX_REGEX = Regex("""^(?:please|can you|help me|could you)\s+""", RegexOption.IGNORE_CASE)
    }

    /** 清理请求表达，保留原有语义；不按词库拼接动作和目标。 */
    fun distillVerbObject(rawText: String, isZh: Boolean, contextText: String = ""): String? {
        var text = rawText.replace(SLASH_COMMAND_SUFFIX_REGEX, "")
            .replace(SLASH_COMMAND_INLINE_REGEX, "").trim()
        if (isZh) {
            text = text.replace(ZH_PREPARATION_PREFIX_REGEX, "")
                .replace(ZH_SPOKEN_PREFIX_REGEX, "")
                .replace(ZH_POLITE_PREFIX_REGEX, "")
            // 保留既有请求量文案纠正语义，避免把否定的旧文案带入标题。
            if (text.contains("文案") && text.contains("请求") && text.contains("不是") && text.contains("而是")) {
                val metric = if (text.contains("最近")) "最近请求数" else "请求量"
                val module = if (contextText.contains("CompactSessionCard", ignoreCase = true)) "会话卡片" else ""
                return "${module}调整${metric}文案"
            }
        } else {
            text = text.replace(EN_POLITE_PREFIX_REGEX, "")
        }
        return text.takeIf { it.isNotBlank() }
    }

    /**
     * 云端不可用时从原始诉求提取标题，避免用猜测的主题覆盖具体意图。
     */
    fun localSemanticRefine(
        contextText: String,
        currentTitle: String?,
        sessionId: String,
        planFile: File? = null,
        walkthroughFile: File? = null,
        taskFile: File? = null,
        isZh: Boolean = (java.util.Locale.getDefault().language == "zh")
    ): String {
        // 1. 最高优先级：从权威工程文档中提取一级标题（方案设计计划或验证总结）
        val docTitle = MarkdownTitleReader.extract(planFile, isZh)
            ?: MarkdownTitleReader.extract(walkthroughFile, isZh)
            ?: MarkdownTitleReader.extract(taskFile, isZh)

        if (!docTitle.isNullOrBlank()) {
            return SessionTitleRules.formatAiTitle(docTitle, isZh)
        }

        // 用户诉求与文件、提交、助手回复分开，辅助材料不参与本地选题。
        val requestSection = when {
            contextText.contains("【用户诉求脉络】：") -> contextText.substringAfter("【用户诉求脉络】：").substringBefore("【关键解决成果")
            contextText.contains("【初始诉求】：") -> contextText.substringAfter("【初始诉求】：").substringBefore("【关键解决成果")
            contextText.contains("[User Request Context]:") -> contextText.substringAfter("[User Request Context]:").substringBefore("[Key Outcome")
            contextText.contains("[Initial Request]:") -> contextText.substringAfter("[Initial Request]:").substringBefore("[Key Outcome")
            else -> contextText
        }.substringBefore("【辅助参考】").substringBefore("[Supporting Context]")

        // 只将用户提供的异常视为排查对象，助手自身的代理报错不能改变用户目标。
        if (requestSection.contains("Resolved 'dirty' @Composable scopes", ignoreCase = true) ||
            requestSection.contains("Exception", ignoreCase = true) ||
            requestSection.contains("Error", ignoreCase = true) ||
            requestSection.contains("com.yuzhiqiang", ignoreCase = true)
        ) {
            val errorClass = ERROR_CLASS_REGEX.find(requestSection)?.value
            if (!errorClass.isNullOrBlank()) {
                val title = if (isZh) "排查 $errorClass 报错的原因" else "Troubleshoot the $errorClass error"
                return SessionTitleRules.formatAiTitle(title, isZh)
            }
        }

        val rawCandidates = requestSection.lines()
            .map { it.trim() }
            .filter { line ->
                line.isNotBlank() &&
                        !line.startsWith("<") &&
                        !line.startsWith("---") &&
                        !line.startsWith("[代码块") &&
                        !line.startsWith("[Code block") &&
                        !line.startsWith("…") &&
                        !line.startsWith("...") &&
                        !line.startsWith("【") &&
                        !line.startsWith("[")
            }
            .filter { it.isNotBlank() }

        // 保留最多两个相关诉求，避免只取第一行而丢掉业务约束或第二个目标。
        val meaningfulCandidates = rawCandidates.map { SessionTitleRules.cleanRawPrompt(it) }
            .filter { it.length >= 3 && !SessionTitleRules.isTrivialPrompt(it) }
        val firstLine = meaningfulCandidates.firstOrNull().orEmpty()
        val selectedLine = if (firstLine.endsWith('：') || firstLine.endsWith(':')) {
            // 冒号后的清单不是一句话；保留引出清单之前已经说清的目标。
            val listIntroStart = firstLine.indexOfLast { it == '，' || it == ',' }
            firstLine.take(if (listIntroStart > 0) listIntroStart else firstLine.length).trimEnd('：', ':')
        } else {
            meaningfulCandidates.take(2).joinToString(if (isZh) "；" else "; ")
        }

        val textToProcess = if (selectedLine.isNotBlank()) {
            selectedLine
        } else {
            currentTitle?.takeIf {
                it.isNotBlank() &&
                        !it.startsWith("会话 ") &&
                        !it.startsWith("Session ") &&
                        !it.startsWith("<") &&
                        !it.startsWith("Chat (") &&
                        !it.startsWith("【初始诉求") &&
                        !it.startsWith("【用户指令")
            } ?: ""
        }

        if (textToProcess.isBlank()) {
            return if (isZh) "研发任务 ${sessionId.take(8)}" else "Dev Task ${sessionId.take(8)}"
        }

        val distilled = distillVerbObject(textToProcess, isZh, contextText) ?: textToProcess
        return SessionTitleRules.formatAiTitle(distilled, isZh)
    }
}
