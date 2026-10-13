package com.yuzhiqiang.antigravity.proxy.server

import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.server.application.ApplicationCall
import io.ktor.server.response.header
import io.ktor.server.response.respond
import java.net.URI
import java.net.URISyntaxException

/**
 * 代理服务器安全拦截器：
 * 专职负责 Host 白名单校验、Origin 校验与 CORS 响应头注入。
 */
object ProxySecurityInterceptor {

    const val PROXY_HOP_HEADER = "X-Antigravity-Proxy-Hop"
    private val HTTP_SCHEMES = setOf("http", "https")
    private val LOCAL_ORIGIN_HOSTS = setOf("localhost", "127.0.0.1", "[::1]")

    fun isHopExceeded(hopHeaderValue: String?): Boolean {
        val hop = hopHeaderValue?.toIntOrNull() ?: 0
        return hop > 1
    }

    /**
     * 校验请求并注入 CORS 头。
     * 若校验失败，将直接向客户端回复 403 Forbidden 并返回 false。
     */
    suspend fun interceptCall(call: ApplicationCall): Boolean {
        val hostHeader = call.request.headers[HttpHeaders.Host]
        if (!isAllowedHost(hostHeader)) {
            call.respond(
                HttpStatusCode.Forbidden,
                "Forbidden: Invalid Host header '$hostHeader'. Antigravity Studio is a model endpoint reverse proxy, not a general HTTP proxy. Do not configure it as http.proxy in your editor or system."
            )
            return false
        }
        val hopHeader = call.request.headers[PROXY_HOP_HEADER]
        if (isHopExceeded(hopHeader)) {
            call.respond(
                HttpStatusCode(429, "Loop Detected"),
                "Loop Detected: Request has exceeded proxy hop limit."
            )
            return false
        }
        val originHeader = call.request.headers[HttpHeaders.Origin]
        if (originHeader != null && !isTrustedOrigin(originHeader)) {
            call.respond(HttpStatusCode.Forbidden, "Forbidden: Untrusted Origin")
            return false
        }
        applyCorsHeaders(call)
        return true
    }

    /**
     * 仅允许环回地址与 localhost 请求
     */
    fun isAllowedHost(hostHeader: String?): Boolean {
        if (hostHeader.isNullOrBlank()) return true
        val trimmed = hostHeader.trim().lowercase()
        val host = when {
            trimmed.startsWith('[') -> trimmed.substringBefore(']').removePrefix("[")
            trimmed.count { it == ':' } == 1 -> trimmed.substringBefore(':')
            else -> trimmed
        }
        return host == "127.0.0.1" || host == "localhost" || host == "::1"
    }

    /**
     * 校验跨域 Origin 头，支持 IDE 扩展及本地来源
     */
    fun isTrustedOrigin(origin: String?): Boolean {
        if (origin.isNullOrBlank() || origin.trim().lowercase() == "null") return true
        val lower = origin.trim().lowercase()
        // 扩展来源沿用既有兼容策略，HTTP(S) 必须精确匹配 host，不能匹配字符串前缀。
        if (lower.startsWith("vscode-webview://") || lower.startsWith("chrome-extension://")) return true
        val uri = try {
            URI(lower)
        } catch (_: URISyntaxException) {
            return false
        }
        if (uri.scheme !in HTTP_SCHEMES || uri.rawUserInfo != null ||
            !uri.rawPath.isNullOrEmpty() || uri.rawQuery != null || uri.rawFragment != null ||
            uri.port != -1 && uri.port !in 1..65535 || uri.rawAuthority?.endsWith(':') == true
        ) return false
        return uri.host in LOCAL_ORIGIN_HOSTS
    }

    /**
     * 注入标准化 CORS 头
     */
    fun applyCorsHeaders(call: ApplicationCall) {
        val origin = call.request.headers[HttpHeaders.Origin]
        if (!origin.isNullOrBlank() && origin.trim().lowercase() != "null" && isTrustedOrigin(origin)) {
            call.response.header(HttpHeaders.AccessControlAllowOrigin, origin.trim())
            call.response.header(HttpHeaders.Vary, HttpHeaders.Origin)
            call.response.header(
                HttpHeaders.AccessControlAllowMethods,
                "GET, POST, PUT, DELETE, PATCH, HEAD, OPTIONS"
            )
            call.response.header(HttpHeaders.AccessControlAllowHeaders, "*")
        }
    }
}
