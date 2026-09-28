package com.yuzhiqiang.antigravity.domain.model.session

/** Pure title rules shared by readers and presentation. */
object SessionTitleRules {

    private val TRIVIAL_WORDS = setOf(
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

    fun cleanRawPrompt(raw: String): String {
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

        // 4. 提取首个有效行
        for (line in text.lines()) {
            var trimmed = line.trim().replace(BRACKETED_PREFIX_REGEX, "").trim()
            trimmed = trimmed.replace(TRAILING_SLASH_COMMAND_REGEX, "")
            if (trimmed.isNotBlank() && !trimmed.startsWith("<") && !trimmed.startsWith(">") && !trimmed.startsWith("#") && !trimmed.startsWith("---")) {
                return trimmed
            }
        }
        return ""
    }

    fun formatCleanTitle(text: String, maxLength: Int): String {
        var clean = text.trim()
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

    fun extractTitleFromMarkdown(lines: Sequence<String>, isZh: Boolean = true): String? {
        for (line in lines) {
            val trimmed = line.removePrefix("\uFEFF").trim()
            if (trimmed.startsWith("#") && !trimmed.startsWith("##")) {
                val title = trimmed.removePrefix("#").trim()
                if (title.isNotBlank() && !isTrivialPrompt(title) && !title.startsWith("[")) {
                    return formatCleanTitle(title, isZh)
                }
            }
        }
        return null
    }
}
