package com.yuzhiqiang.antigravity.data.session.title

import com.yuzhiqiang.antigravity.domain.model.session.SessionTitleRules
import java.io.File

internal object MarkdownTitleReader {
    fun extract(file: File?, isZh: Boolean): String? {
        if (file == null || !file.exists() || file.length() <= 0L) return null
        return try {
            file.useLines { lines ->
                SessionTitleRules.extractTitleFromMarkdown(lines, isZh, Int.MAX_VALUE)
            }
        } catch (_: Throwable) {
            null
        }
    }
}
