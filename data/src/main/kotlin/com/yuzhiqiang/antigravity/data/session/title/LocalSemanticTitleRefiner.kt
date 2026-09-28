package com.yuzhiqiang.antigravity.data.session.title

import com.yuzhiqiang.antigravity.domain.model.session.SessionTitleRules
import java.io.File

/**
 * 本地语义提炼引擎：
 * 承载本地语义词库、停用词过滤、动宾结构重组、模块感知与正则提取算法。
 */
class LocalSemanticTitleRefiner {

    companion object {
        private val SLASH_COMMAND_SUFFIX_REGEX = Regex("""(?:\s+/[a-zA-Z0-9_\-]+)+$""")
        private val SLASH_COMMAND_INLINE_REGEX = Regex("""/[a-zA-Z0-9_\-]+""")
        private val ZH_SPOKEN_PREFIX_REGEX = Regex("""^(?:在运行.*?期间，出现了下面的提示[：:]?\s*|这里的|这个|请帮我|帮我|麻烦帮我|请问|我想|请|看一下|看下|仔细分析一下原因[，,]?\s*|分析一下|分析下)\s*""")
        private val ZH_POLITE_PREFIX_REGEX = Regex("""^(?:麻烦|能否|可以帮我|帮我把|把)\s*""")
        private val ZH_NEED_ACTION_REGEX = Regex("""(?:需要|想要)?\s*(调整|修改|优化|修复|更新|重构)\s*一下""")
        private val SUB_SEGMENT_DELIMITER_REGEX = Regex("""[，,。！？!\s不是而是、]+""")
        private val WHITESPACE_REGEX = Regex("""\s+""")
        private val ERROR_CLASS_REGEX = Regex("""([A-Za-z0-9_]+Service|[A-Za-z0-9_]+Manager|[A-Za-z0-9_]+ViewModel|[A-Za-z0-9_]+Exception)""")
        private val RUNTIME_PROMPT_PREFIX_REGEX = Regex("""^在运行.*?期间，出现了下面的提示[：:]?\s*""")
        private val UI_COPY_CHANGE_PREFIX_REGEX = Regex("""^这里的\s*UI\s*文案调整一下[，,]?\s*改成[：:]?\s*""")
        private val ANALYZE_REASON_PREFIX_REGEX = Regex("""^[请帮我想]?仔细分析一下原因[，,]?\s*""")
        private val TROUBLESHOOT_PREFIX_REGEX = Regex("""^[请帮我]?排查一下[，,]?\s*""")
        private val LOOK_PREFIX_REGEX = Regex("""^[请帮我]?看一下[，,]?\s*""")
        private val EN_POLITE_PREFIX_REGEX = Regex("""^(?:please|can you|help me|could you)\s+""", RegexOption.IGNORE_CASE)
        private val SENTENCE_SPLIT_REGEX = Regex("""[，,、：:\s]+""")
    }

    /**
     * 智能动宾与关键词短语提取器，将口语或长句抽象为干练的标题（如：“会话卡片调整请求量文案”、“修复弹窗抖动”）
     */
    fun distillVerbObject(rawText: String, isZh: Boolean, contextText: String = ""): String? {
        var s = rawText
            .replace(SLASH_COMMAND_SUFFIX_REGEX, "") // 清理尾部 /hur
            .replace(SLASH_COMMAND_INLINE_REGEX, "")
            .trim()

        if (isZh) {
            // 剥离口语前导
            s = s.replace(ZH_SPOKEN_PREFIX_REGEX, "")
            s = s.replace(ZH_POLITE_PREFIX_REGEX, "")

            // 识别上下文涉及的具体业务模块定语
            val detectedModule = when {
                contextText.contains("CompactSessionCard", ignoreCase = true) -> "会话卡片"
                contextText.contains("SessionRenameDialog", ignoreCase = true) || contextText.contains("RenameDialog", ignoreCase = true) -> "重命名弹窗"
                contextText.contains("AccountPool", ignoreCase = true) -> "账号代理池"
                contextText.contains("SessionStrings", ignoreCase = true) -> "会话模块"
                else -> null
            }

            // 寻找核心动作动词
            val actionVerbs = listOf(
                "重构", "优化", "修复", "排查", "分析", "调整", "修改", "更新", "实现",
                "适配", "完善", "治理", "梳理", "设计", "测试", "对齐", "规范", "熟悉", "支持", "审查"
            )

            // 高频业务/技术目标词（长词优先匹配）
            val targetKeywords = listOf(
                "代码规范", "Kotlin规范", "UI 文案", "UI文案", "请求计数", "请求量", "请求数", "文案", "弹窗", "模型", "路由", "标题", "样式", "配置",
                "布局", "单测", "测试", "接口", "鉴权", "Token", "数据源", "卡片", "列表", "按钮",
                "日志", "并发", "主题", "背景", "尺寸", "缓存", "网络", "凭据", "账号", "架构", "设计"
            )

            var foundAction = actionVerbs.find { s.contains(it) }
            val foundTargets = targetKeywords.filter { s.contains(it) }

            // 如果句子包含“需要...一下”，例如“文案需要调整一下”
            if (foundAction == null && s.contains("需要") && s.contains("一下")) {
                val actionMatch = ZH_NEED_ACTION_REGEX.find(s)
                if (actionMatch != null) {
                    foundAction = actionMatch.groupValues[1]
                }
            }

            val basePhrase = if (foundAction != null) {
                if (foundTargets.isNotEmpty()) {
                    val hasRequest = foundTargets.any { it.startsWith("请求") }
                    val hasCopy = foundTargets.contains("文案")
                    if (hasRequest && hasCopy) {
                        "${foundAction}请求量文案"
                    } else if (foundTargets.size >= 2) {
                        "${foundAction}${foundTargets[0]}${foundTargets[1]}"
                    } else {
                        "${foundAction}${foundTargets.first()}"
                    }
                } else {
                    val afterAction = s.substringAfter(foundAction).trim().trimStart('：', ':', ' ')
                    val subSegment = afterAction.split(SUB_SEGMENT_DELIMITER_REGEX).firstOrNull { it.isNotBlank() }
                    if (!subSegment.isNullOrBlank() && subSegment.length in 2..8) {
                        "${foundAction}$subSegment"
                    } else null
                }
            } else if (foundTargets.isNotEmpty()) {
                val firstTarget = foundTargets.first()
                if (s.contains("报错") || s.contains("异常") || s.contains("失败")) {
                    "排查${firstTarget}异常"
                } else {
                    "优化$firstTarget"
                }
            } else null

            if (basePhrase != null) {
                if (detectedModule != null && !basePhrase.contains(detectedModule) && !basePhrase.contains("会话") && !basePhrase.contains("弹窗")) {
                    val combined = "$detectedModule$basePhrase"
                    if (combined.length in 8..18) {
                        return combined
                    }
                }
                return basePhrase
            }
        } else {
            val actionVerbs = listOf(
                "Refactor", "Optimize", "Fix", "Troubleshoot", "Analyze", "Update", "Implement", "Adapt"
            )
            val matchedAction = actionVerbs.find { s.contains(it, ignoreCase = true) }
            if (matchedAction != null) {
                val words = s.split(WHITESPACE_REGEX).filter { it.isNotBlank() }
                if (words.size in 2..6) {
                    return words.joinToString(" ")
                }
            }
        }

        return null
    }

    /**
     * 本地高阶语义提炼引擎（当无法调用云端 LLM 时的自洽平滑降级，保证 100% 成功且有区分度）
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
            return docTitle
        }

        // 2. 全局扫描整个对话上下文中是否存在长错误堆栈、异常或关键组件类名
        if (contextText.contains("Resolved 'dirty' @Composable scopes", ignoreCase = true) ||
            contextText.contains("Exception", ignoreCase = true) ||
            contextText.contains("Error", ignoreCase = true) ||
            contextText.contains("com.yuzhiqiang", ignoreCase = true)
        ) {
            val errorClass = ERROR_CLASS_REGEX.find(contextText)?.value
            if (!errorClass.isNullOrBlank()) {
                return if (isZh) "分析 $errorClass 报错原因与排查" else "Troubleshoot and analyze $errorClass error"
            }
        }

        // 3. 从 contextText 中精确定位用户指令区块（优先从【用户诉求脉络】或【初始诉求】章节中获取）
        val requestSection = when {
            contextText.contains("【用户诉求脉络】：") -> contextText.substringAfter("【用户诉求脉络】：").substringBefore("【关键解决成果")
            contextText.contains("【初始诉求】：") -> contextText.substringAfter("【初始诉求】：").substringBefore("【关键解决成果")
            contextText.contains("[User Request Context]:") -> contextText.substringAfter("[User Request Context]:").substringBefore("[Key Outcome")
            contextText.contains("[Initial Request]:") -> contextText.substringAfter("[Initial Request]:").substringBefore("[Key Outcome")
            else -> contextText
        }

        val rawCandidates = requestSection.lines()
            .map { it.trim() }
            .filter { line ->
                line.isNotBlank() &&
                        !line.startsWith("<") &&
                        !line.startsWith("---") &&
                        !line.startsWith("[代码块") &&
                        !line.startsWith("[Code block") &&
                        !line.startsWith("……") &&
                        !line.startsWith("...") &&
                        !line.startsWith("【") &&
                        !line.startsWith("[")
            }
            .filter { it.isNotBlank() }

        // 过滤无意义短语，寻找首个具备充分信息量的技术指令
        var selectedLine = ""
        for (candidate in rawCandidates) {
            val cleaned = SessionTitleRules.cleanRawPrompt(candidate)
            if (cleaned.isNotBlank() && !SessionTitleRules.isTrivialPrompt(cleaned) && cleaned.length >= 4) {
                selectedLine = cleaned
                break
            }
        }

        // 若正向未找到长指令，倒序找一个非无意义词
        if (selectedLine.isBlank()) {
            for (candidate in rawCandidates.reversed()) {
                val cleaned = SessionTitleRules.cleanRawPrompt(candidate)
                if (cleaned.isNotBlank() && !SessionTitleRules.isTrivialPrompt(cleaned) && cleaned.length >= 3) {
                    selectedLine = cleaned
                    break
                }
            }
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

        // 尝试智能动宾提炼（结合上下文关键模块名赋予具体辨识度）
        val distilled = distillVerbObject(textToProcess, isZh, contextText)
        if (!distilled.isNullOrBlank()) {
            val formattedDistilled = SessionTitleRules.formatCleanTitle(distilled, isZh)
            if (formattedDistilled.isNotBlank() && !formattedDistilled.startsWith("【")) {
                return formattedDistilled
            }
        }

        var text = textToProcess
            .replace(SLASH_COMMAND_SUFFIX_REGEX, "") // 清理句尾如 " /hur"
            .replace(SLASH_COMMAND_INLINE_REGEX, "")

        // 剥离口语与包裹前缀
        text = text.replace(RUNTIME_PROMPT_PREFIX_REGEX, "")
        text = text.replace(UI_COPY_CHANGE_PREFIX_REGEX, if (isZh) "调整 UI 文案为：" else "Update UI copy: ")
        text = text.replace(ANALYZE_REASON_PREFIX_REGEX, "")
        text = text.replace(TROUBLESHOOT_PREFIX_REGEX, if (isZh) "排查" else "Troubleshoot ")
        text = text.replace(LOOK_PREFIX_REGEX, if (isZh) "分析" else "Analyze ")
        text = text.replace(EN_POLITE_PREFIX_REGEX, "")

        // 提炼关键词与动作
        val clean = SessionTitleRules.cleanRawPrompt(text)
        val formatted = SessionTitleRules.formatCleanTitle(clean, isZh)

        // 过滤口语与句子结构：如果提炼出的结果仍然包含口语从句（如“不是...而是...”），绝不可作为标题原样返回！
        val isSpokenSentence = (formatted.contains("不是") && formatted.contains("而是")) ||
                formatted.startsWith("这里的") || formatted.startsWith("帮我") || formatted.length > 16

        // 如果提炼结果无效或仍为口语长句，做安全回退
        if (isSpokenSentence || formatted.isBlank() || formatted.startsWith("【初始诉求") || formatted.startsWith("【用户指令")) {
            return if (!currentTitle.isNullOrBlank() && !currentTitle.startsWith("会话 ") && !currentTitle.startsWith("Session ")) {
                SessionTitleRules.formatCleanTitle(currentTitle, isZh)
            } else {
                if (isZh) "研发任务 ${sessionId.take(8)}" else "Dev Task ${sessionId.take(8)}"
            }
        }

        // 如果提炼结果与当前标题一模一样，执行深度结构重组，赋予差异化辨识度
        if (formatted.equals(currentTitle?.trim(), ignoreCase = true)) {
            val sentences = formatted.split(SENTENCE_SPLIT_REGEX).filter { it.isNotBlank() }
            if (sentences.size >= 2) {
                return if (isZh) "${sentences.first()}与${sentences.last()}" else "${sentences.first()} & ${sentences.last()}"
            }
            return if (isZh) "推进：$formatted" else "Next: $formatted"
        }

        return formatted
    }
}
