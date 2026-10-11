package com.yuzhiqiang.antigravity.domain.model.session

/** Pure title rules shared by readers and presentation. */
object SessionTitleRules {

    const val MAX_AI_TITLE_LENGTH_ZH = 20
    const val MAX_AI_TITLE_WORDS_EN = 30

    private val TITLE_WORD_REGEX = Regex("""\S+""")

    fun isWithinAiTitleLimit(text: String, isZh: Boolean): Boolean = if (isZh) {
        countCodePoints(text) <= MAX_AI_TITLE_LENGTH_ZH
    } else {
        TITLE_WORD_REGEX.findAll(text).count() <= MAX_AI_TITLE_WORDS_EN
    }

    /** 与 JDK `String.codePointCount(0, length)` 等价，代理对计为一个字符。 */
    private fun countCodePoints(text: String): Int {
        var count = 0
        var index = 0
        while (index < text.length) {
            val isSurrogatePair = text[index].isHighSurrogate() &&
                index + 1 < text.length && text[index + 1].isLowSurrogate()
            index += if (isSurrogatePair) 2 else 1
            count++
        }
        return count
    }

    /**
     * 比较时忽略排版差异；不修改实际展示的标题或技术名称。
     *
     * NFKC 归一化覆盖全角折叠、兼容表意文字与连字等完整 Unicode 兼容映射，
     * 暂无等价的纯 Kotlin 标准库实现，故保留 JDK 实现。
     */
    fun normalizeAiTitleForComparison(text: String): String =
        java.text.Normalizer.normalize(text, java.text.Normalizer.Form.NFKC)
            .lowercase()
            .replace(Regex("""[\s\p{P}]+"""), "")

    /** 本地兜底使用字符或单词边界收尾，英文不再按字符数截断。 */
    fun formatAiTitle(text: String, isZh: Boolean): String {
        val sentence = formatCleanTitle(text, Int.MAX_VALUE)
        if (isWithinAiTitleLimit(sentence, isZh)) return sentence
        if (!isZh) {
            val lastWord = TITLE_WORD_REGEX.findAll(sentence).take(MAX_AI_TITLE_WORDS_EN).last()
            return sentence.take(lastWord.range.last + 1)
        }
        val clauseEnd = sentence.take(MAX_AI_TITLE_LENGTH_ZH + 1).indexOfLast { it in "，,；;" }
        val end = if (clauseEnd >= 8) clauseEnd else MAX_AI_TITLE_LENGTH_ZH
        return sentence.take(end).trimEnd(' ', '，', ',', '；', ';', '：', ':')
    }

    private val TRIVIAL_WORDS = setOf(
        "开始", "继续", "好的", "确认", "启动", "确定", "运行", "好的收到", "收到", "同意",
        "执行", "push", "commit", "提交", "开始吧", "可以", "行", "没问题",
        "你好", "hi", "hello", "在吗", "你是什么模型", "你是谁", "测试",
        "go", "yes", "ok", "run", "start", "continue", "proceed", "done"
    )

    private val TRIVIAL_PATTERNS = listOf(
        // 不携带业务对象的流程指令；“提交失败”“继续优化账号路由”等具体诉求仍保留。
        Regex("""^(?:(?:很好|好的|功能没问题|没问题)[\s，,。]*)?(?:开始(?:实现|执行)?|继续|执行|提交(?:一版)?(?:代码)?|push|commit)(?:吧|一下)?[\s,，。!！?？~～]*$""", RegexOption.IGNORE_CASE),
        // 问候 + 询问模型/身份，例如 "hi, 你是什么模型", "你好，你是谁", "hello who are you"
        Regex("""^(?:hi|hello|hey|你好|您好|哈喽|在吗)[\s,，!！?？~～]*(?:你是谁|你是什么模型|你能做什么|你是哪个模型|你是gemini吗|你是gpt吗|介绍一下自己|who are you|what model are you)?[\s,，!！?？~～]*$""", RegexOption.IGNORE_CASE),
        // 纯询问身份/模型，例如 "你是什么模型", "你是谁", "who are you"
        Regex("""^(?:你是谁|你是什么模型|你能做什么|你是哪个模型|你是gemini吗|你是gpt吗|介绍一下自己|who are you|what model are you|what can you do)[\s,，!！?？~～]*$""", RegexOption.IGNORE_CASE),
        // 纯确认/操作单字词，例如 "好的", "收到", "push", "commit", "继续", "开始", "ok"
        Regex("""^(?:好|好的|收到|行|可以|确定|确认|开始|继续|运行|执行|提交|push|commit|ok|okay|yes|yeah|sure|go|run|start|continue|proceed|done|next)[\s,，!！?？~～]*$""", RegexOption.IGNORE_CASE)
    )

    private val PUNCTUATION_AND_SPACE_REGEX = Regex("""[，,。！？!?\s~～、:：]+""")
    private val USER_REQUEST_TAG_EXTRACT_REGEX = Regex("""<USER_REQUEST>([\s\S]*?)</USER_REQUEST>""", RegexOption.IGNORE_CASE)
    private val USER_REQUEST_TAG_STRIP_REGEX = Regex("""</?USER_REQUEST[^>]*>""", RegexOption.IGNORE_CASE)
    private val XML_TAG_STRIP_REGEX = Regex("""<[^>]+>""")
    private val LEADING_SLASH_COMMAND_REGEX = Regex("""^/[a-zA-Z0-9_\-]+\s*""")
    private val TRAILING_SLASH_COMMAND_REGEX = Regex("""(?:\s+/[a-zA-Z0-9_\-]+)+$""")
    private val LEADING_SYMBOLS_REGEX = Regex("""^[#*\-`\s]+""")
    private val LEADING_TASK_PREFIX_REGEX = Regex("""^\*{0,2}(?:Task|任务)\*{0,2}[:：]\s*""", RegexOption.IGNORE_CASE)
    private val BRACKETED_PREFIX_REGEX = Regex("""^[【\[].*?[】\]][:：]?\s*""")
    private val SENTENCE_SPLIT_REGEX = Regex("""[。！？!\n]""")

    fun isTrivialPrompt(text: String): Boolean {
        val trimmed = text.trim()
        if (trimmed.isBlank()) return true
        val normalized = trimmed
            .replace(PUNCTUATION_AND_SPACE_REGEX, "")
            .lowercase()
        if (normalized.isBlank()) return true
        if (normalized in TRIVIAL_WORDS) return true
        for (pattern in TRIVIAL_PATTERNS) {
            if (pattern.matches(trimmed)) return true
        }
        return false
    }

    private val SLASH_COMMAND_REGEX = Regex(
        """^/(?:boost|teamwork-preview|goal|learn|grill-me|browser|schedule)\s*""",
        RegexOption.IGNORE_CASE
    )

    private val METADATA_TAG_REGEX = Regex(
        """<[a-zA-Z0-9_\-]+(?:\s+[^>]*)?>[\s\S]*?</[a-zA-Z0-9_\-]+>"""
    )

    fun cleanRawPrompt(raw: String): String = cleanPromptLines(raw).firstOrNull().orEmpty()

    fun cleanPromptLines(raw: String): Sequence<String> {
        // 1. 优先提取闭合的 <USER_REQUEST> 内文（不区分大小写）
        val userRequestMatch = USER_REQUEST_TAG_EXTRACT_REGEX.find(raw)
        var text = if (userRequestMatch != null && userRequestMatch.groupValues[1].isNotBlank()) {
            userRequestMatch.groupValues[1]
        } else {
            raw
        }

        // 2. 剥离所有成对或单边元数据标签与 XML 风格标签（杜绝任何 <USER_REQUEST>、<task> 逃逸）
        text = text.replace(USER_REQUEST_TAG_STRIP_REGEX, " ")
        text = text.replace(METADATA_TAG_REGEX, " ")
        text = text.replace(XML_TAG_STRIP_REGEX, " ")

        // 3. 剥离行首与行尾的斜杠命令（如 /boost, /hur, /teamwork-preview 等悬挂指令）
        text = text.trim()
        text = text.replace(SLASH_COMMAND_REGEX, "")
        text = text.replace(LEADING_SLASH_COMMAND_REGEX, "")
        text = text.replace(TRAILING_SLASH_COMMAND_REGEX, "") // 清理句末如 " /hur" 等悬挂命令
        text = text.replace(LEADING_SYMBOLS_REGEX, "")
        text = text.replace(LEADING_TASK_PREFIX_REGEX, "")
        text = text.replace(BRACKETED_PREFIX_REGEX, "")

        // 4. 保留有效内容行，调用者可按标题或上下文需要选择首行或多行。
        return text.lineSequence().map { line ->
            line.trim().replace(BRACKETED_PREFIX_REGEX, "").trim()
                .replace(TRAILING_SLASH_COMMAND_REGEX, "")
        }.filter { line ->
            line.isNotBlank() && !line.startsWith("<") && !line.startsWith(">") &&
                    !line.startsWith("#") && !line.startsWith("---")
        }
    }

    fun formatCleanTitle(text: String, maxLength: Int): String {
        val clean = text.trim()
            .replace(TRAILING_SLASH_COMMAND_REGEX, "") // 去除尾部 /hur 等残余命令
            .trimEnd('。', '！', '!', '？', '?', '\n', ' ', '，', ',', ':', '：', ';', '；')

        val sentences = clean.split(SENTENCE_SPLIT_REGEX).map { it.trim() }.filter { it.isNotBlank() }

        // 寻找首个长度 >= 6 的完整句子；若无，若整段 clean 长度 >= 4 则使用整段
        val sentence = sentences.firstOrNull { it.length >= 6 }
            ?: if (clean.length >= 4) clean else sentences.firstOrNull() ?: clean

        return if (sentence.length > maxLength) {
            "${sentence.take(maxLength)}..."
        } else {
            sentence
        }
    }

    fun formatCleanTitle(text: String, isZh: Boolean = true): String {
        return formatCleanTitle(text, maxLength = if (isZh) 45 else 60)
    }

    fun extractTitleFromMarkdown(
        lines: Sequence<String>,
        isZh: Boolean = true,
        maxLength: Int = if (isZh) 45 else 60
    ): String? {
        for (line in lines) {
            val trimmed = line.removePrefix("\uFEFF").trim()
            if (trimmed.startsWith("#") && !trimmed.startsWith("##")) {
                val title = trimmed.removePrefix("#").trim()
                if (title.isNotBlank() && !isTrivialPrompt(title) && !title.startsWith("[")) {
                    return formatCleanTitle(title, maxLength)
                }
            }
        }
        return null
    }
}
