package com.yuzhiqiang.antigravity.proxy.server

/**
 * 零拷贝/零分配的大模型标识快速字节流与字符流扫描器。
 *
 * 采用状态机扫描 JSON 报文首尾窗口（默认 64KiB），在不需要全量反序列化整个大型请求体的情况下，
 * 快速提取顶层或 envelope 包装内的 `model`/`modelId`/`model_id`/`planModel` 字段。
 *
 * 性能与线程安全特性：
 * - 纯函数设计，无内部可变状态，完全线程安全。
 * - 避免全量字符串分配与 JSON AST 构建，大幅降低大请求并发时的 GC 压力与延迟。
 */
object ModelIdByteScanner {

    /**
     * 从原始字节数组快速嗅探 modelId。
     *
     * @param rawBytes 原始请求二进制字节（通常为前缀切片）
     * @return 嗅探到的唯一 modelId；若未找到或存在多个冲突候选者则返回 null
     */
    fun sniffModelId(rawBytes: ByteArray): String? {
        if (rawBytes.isEmpty()) return null
        val candidates = mutableSetOf<String>()
        scanModelIdFromBytes(rawBytes, 0, rawBytes.size, candidates)
        return if (candidates.size == 1) candidates.first() else null
    }

    /**
     * 从原始字符序列快速嗅探 modelId。
     *
     * @param rawBody 原始请求字符串（通常为前缀切片）
     * @return 嗅探到的唯一 modelId；若未找到或存在多个冲突候选者则返回 null
     */
    fun sniffModelId(rawBody: CharSequence): String? {
        if (rawBody.isEmpty()) return null
        val candidates = mutableSetOf<String>()
        scanModelIdFromChars(rawBody, 0, rawBody.length, candidates)
        return if (candidates.size == 1) candidates.first() else null
    }

    private fun scanModelIdFromBytes(
        bytes: ByteArray,
        startIndex: Int,
        limitIndex: Int,
        outCandidates: MutableSet<String>
    ) {
        var braceDepth = 0
        var bracketDepth = 0
        var requestEnvelopeDepth = -1
        var i = startIndex
        val end = minOf(bytes.size, limitIndex)

        while (i < end) {
            val b = bytes[i].toInt()
            if (b == '"'.code || b == '\''.code) {
                val quote = b
                val strStart = i + 1
                i++
                while (i < end) {
                    val ch = bytes[i].toInt()
                    if (ch == '\\'.code) {
                        i += 2
                        continue
                    }
                    if (ch == quote) break
                    i++
                }
                if (i >= end) return
                val strEnd = i
                i++ // skip closing quote

                val isTargetDepth = bracketDepth == 0 &&
                        (braceDepth == 1 || (braceDepth == 2 && requestEnvelopeDepth == 2))
                if (isTargetDepth) {
                    while (i < end && isJsonWhitespace(bytes[i].toInt())) {
                        i++
                    }
                    if (i < end && bytes[i].toInt() == ':'.code) {
                        i++ // skip ':'
                        val keyLen = strEnd - strStart
                        if (braceDepth == 1 && isRequestKeyBytes(bytes, strStart, keyLen)) {
                            while (i < end && isJsonWhitespace(bytes[i].toInt())) {
                                i++
                            }
                            if (i < end && bytes[i].toInt() == '{'.code) {
                                braceDepth++
                                requestEnvelopeDepth = 2
                                i++
                            }
                            continue
                        }
                        if (isModelKeyBytes(bytes, strStart, keyLen)) {
                            while (i < end && isJsonWhitespace(bytes[i].toInt())) {
                                i++
                            }
                            if (i < end) {
                                val valQuote = bytes[i].toInt()
                                if (valQuote == '"'.code || valQuote == '\''.code) {
                                    val valStart = i + 1
                                    i++
                                    while (i < end) {
                                        val vc = bytes[i].toInt()
                                        if (vc == '\\'.code) {
                                            i += 2
                                            continue
                                        }
                                        if (vc == valQuote) break
                                        i++
                                    }
                                    if (i < end) {
                                        val rawModel = bytes.decodeToString(valStart, i).trim().removePrefix("models/")
                                        if (rawModel.isNotEmpty()) {
                                            outCandidates.add(rawModel)
                                            if (outCandidates.size > 1) {
                                                return
                                            }
                                        }
                                        i++
                                    }
                                }
                            }
                        }
                    }
                }
                continue
            }

            when (b) {
                '{'.code -> braceDepth++
                '}'.code -> {
                    if (braceDepth > 0) braceDepth--
                    if (braceDepth < requestEnvelopeDepth) {
                        requestEnvelopeDepth = -1
                    }
                }
                '['.code -> bracketDepth++
                ']'.code -> if (bracketDepth > 0) bracketDepth--
            }
            i++
        }
    }

    private fun scanModelIdFromChars(
        chars: CharSequence,
        startIndex: Int,
        limitIndex: Int,
        outCandidates: MutableSet<String>
    ) {
        var braceDepth = 0
        var bracketDepth = 0
        var requestEnvelopeDepth = -1
        var i = startIndex
        val end = minOf(chars.length, limitIndex)

        while (i < end) {
            val c = chars[i]
            if (c == '"' || c == '\'') {
                val quote = c
                val strStart = i + 1
                i++
                while (i < end) {
                    val ch = chars[i]
                    if (ch == '\\') {
                        i += 2
                        continue
                    }
                    if (ch == quote) break
                    i++
                }
                if (i >= end) return
                val strEnd = i
                i++

                val isTargetDepth = bracketDepth == 0 &&
                        (braceDepth == 1 || (braceDepth == 2 && requestEnvelopeDepth == 2))
                if (isTargetDepth) {
                    while (i < end && isJsonWhitespace(chars[i].code)) {
                        i++
                    }
                    if (i < end && chars[i] == ':') {
                        i++
                        val keyLen = strEnd - strStart
                        if (braceDepth == 1 && isRequestKeyChars(chars, strStart, keyLen)) {
                            while (i < end && isJsonWhitespace(chars[i].code)) {
                                i++
                            }
                            if (i < end && chars[i] == '{') {
                                braceDepth++
                                requestEnvelopeDepth = 2
                                i++
                            }
                            continue
                        }
                        if (isModelKeyChars(chars, strStart, keyLen)) {
                            while (i < end && isJsonWhitespace(chars[i].code)) {
                                i++
                            }
                            if (i < end) {
                                val valQuote = chars[i]
                                if (valQuote == '"' || valQuote == '\'') {
                                    val valStart = i + 1
                                    i++
                                    while (i < end) {
                                        val vc = chars[i]
                                        if (vc == '\\') {
                                            i += 2
                                            continue
                                        }
                                        if (vc == valQuote) break
                                        i++
                                    }
                                    if (i < end) {
                                        val rawModel = chars.subSequence(valStart, i).toString().trim().removePrefix("models/")
                                        if (rawModel.isNotEmpty()) {
                                            outCandidates.add(rawModel)
                                            if (outCandidates.size > 1) {
                                                return
                                            }
                                        }
                                        i++
                                    }
                                }
                            }
                        }
                    }
                }
                continue
            }

            when (c) {
                '{' -> braceDepth++
                '}' -> {
                    if (braceDepth > 0) braceDepth--
                    if (braceDepth < requestEnvelopeDepth) {
                        requestEnvelopeDepth = -1
                    }
                }
                '[' -> bracketDepth++
                ']' -> if (bracketDepth > 0) bracketDepth--
            }
            i++
        }
    }

    private fun isJsonWhitespace(b: Int): Boolean =
        b == ' '.code || b == '\n'.code || b == '\r'.code || b == '\t'.code

    private fun isRequestKeyBytes(bytes: ByteArray, offset: Int, length: Int): Boolean =
        length == 7 && matchAscii(bytes, offset, "request")

    private fun isRequestKeyChars(chars: CharSequence, offset: Int, length: Int): Boolean =
        length == 7 && matchChars(chars, offset, "request")

    private fun isModelKeyBytes(bytes: ByteArray, offset: Int, length: Int): Boolean {
        return when (length) {
            5 -> matchAscii(bytes, offset, "model")
            7 -> matchAscii(bytes, offset, "modelId")
            8 -> matchAscii(bytes, offset, "model_id")
            9 -> matchAscii(bytes, offset, "planModel")
            10 -> matchAscii(bytes, offset, "plan_model")
            14 -> matchAscii(bytes, offset, "requestedModel")
            15 -> matchAscii(bytes, offset, "requested_model")
            else -> false
        }
    }

    private fun isModelKeyChars(chars: CharSequence, offset: Int, length: Int): Boolean {
        return when (length) {
            5 -> matchChars(chars, offset, "model")
            7 -> matchChars(chars, offset, "modelId")
            8 -> matchChars(chars, offset, "model_id")
            9 -> matchChars(chars, offset, "planModel")
            10 -> matchChars(chars, offset, "plan_model")
            14 -> matchChars(chars, offset, "requestedModel")
            15 -> matchChars(chars, offset, "requested_model")
            else -> false
        }
    }

    private fun matchAscii(bytes: ByteArray, offset: Int, target: String): Boolean {
        for (idx in 0 until target.length) {
            if (bytes[offset + idx].toInt() != target[idx].code) return false
        }
        return true
    }

    private fun matchChars(chars: CharSequence, offset: Int, target: String): Boolean {
        for (idx in 0 until target.length) {
            if (chars[offset + idx] != target[idx]) return false
        }
        return true
    }
}
