package com.yuzhiqiang.antigravity.ui.utils

import com.yuzhiqiang.antigravity.domain.model.ActivityLog

/**
 * 将活动调用日志转换为标准 cURL 调试命令的工具类
 */
object CurlCommandGenerator {

    /**
     * 生成可以在终端中直接运行的完整 cURL 命令行
     * @param log 对应的活动日志
     * @param proxyPort 本地代理服务器监听端口（默认 8321）
     * @return 格式化后的 cURL 字符串
     */
    fun generate(log: ActivityLog, proxyPort: Int = 8321): String {
        val method = log.method.uppercase()
        val path = if (log.path.startsWith("/")) log.path else "/${log.path}"
        val url = "http://127.0.0.1:$proxyPort$path"

        val sb = StringBuilder()
        sb.append("curl -X ").append(method).append(" '").append(url).append("'")

        // Headers
        log.requestHeaders?.forEach { (key, value) ->
            if (shouldIncludeHeader(key)) {
                sb.append(" \\\n  -H '").append(escapeSingleQuotes(key)).append(": ")
                    .append(escapeSingleQuotes(value)).append("'")
            }
        }

        // Body
        val body = log.requestBody
        if (!body.isNullOrBlank() && method != "GET" && method != "HEAD") {
            sb.append(" \\\n  --data-raw '").append(escapeSingleQuotes(body)).append("'")
        }

        return sb.toString()
    }

    private fun shouldIncludeHeader(name: String): Boolean {
        val lower = name.lowercase()
        return lower !in IGNORED_HEADERS && !lower.startsWith(":")
    }

    private fun escapeSingleQuotes(text: String): String {
        return text.replace("'", "'\\''")
    }

    private val IGNORED_HEADERS = setOf(
        "content-length",
        "host",
        "connection",
        "accept-encoding"
    )
}
