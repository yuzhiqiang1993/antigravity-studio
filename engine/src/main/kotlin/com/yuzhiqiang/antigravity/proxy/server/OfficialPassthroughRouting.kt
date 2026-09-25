package com.yuzhiqiang.antigravity.proxy.server

import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.server.application.ApplicationCall
import java.net.URI

internal object OfficialPassthroughRouting {
    private data class CachedBaseEndpoint(
        val raw: String,
        val validationError: String?
    )

    private val cachedBaseEndpoint by lazy {
        val endpoint = System.getenv("ANTIGRAVITY_CLOUD_CODE_URL")
            ?.trim()
            ?.takeIf { it.isNotEmpty() }
            ?: "https://daily-cloudcode-pa.googleapis.com"
        val parsed = runCatching { URI(endpoint) }.getOrNull()
        val isLoopback = parsed?.host?.let {
            it.equals("127.0.0.1", ignoreCase = true) ||
                    it.equals("localhost", ignoreCase = true) ||
                    it == "::1"
        } == true
        val error = when {
            parsed == null -> "Official Cloud Code endpoint is invalid"
            parsed.scheme !in setOf("http", "https") || parsed.host.isNullOrBlank() -> "Official Cloud Code endpoint must be an absolute HTTP(S) URL"
            !parsed.query.isNullOrBlank() || !parsed.fragment.isNullOrBlank() || !parsed.userInfo.isNullOrBlank() ->
                "Official Cloud Code endpoint cannot contain embedded credentials, query or fragment"
            parsed.scheme.equals("http", ignoreCase = true) && !isLoopback -> "非回环官方 Cloud Code 地址必须使用 HTTPS"
            else -> null
        }
        CachedBaseEndpoint(endpoint, error)
    }

    fun officialUrl(
        path: String,
        query: String,
        actualPortProvider: () -> Int
    ): Result<String> {
        val base = cachedBaseEndpoint
        if (base.validationError != null) {
            return Result.failure(IllegalArgumentException(base.validationError))
        }
        if (isLocalProxyEndpoint(base.raw, actualPortProvider)) {
            return Result.failure(
                IllegalStateException("Official Cloud Code endpoint points to the local proxy; refusing recursive passthrough")
            )
        }
        val suffix = if (query.isBlank()) path else "$path?$query"
        return Result.success(base.raw.trimEnd('/') + suffix)
    }

    fun rewriteOfficialUrls(
        body: String,
        call: ApplicationCall,
        actualPortProvider: () -> Int
    ): String {
        val scheme = call.request.headers["X-Forwarded-Proto"] ?: "http"
        val hostHeader = call.request.headers[HttpHeaders.Host]
        val proxyTarget = if (!hostHeader.isNullOrBlank()) {
            "$scheme://$hostHeader"
        } else {
            "http://127.0.0.1:" + actualPortProvider()
        }
        return body
            .replace("https://daily-cloudcode-pa.googleapis.com", proxyTarget)
            .replace("https://cloudcode-pa.googleapis.com", proxyTarget)
    }

    fun isTextualContentType(contentType: ContentType): Boolean {
        return contentType.contentType.equals("text", ignoreCase = true) ||
                contentType.contentType.equals("application", ignoreCase = true) &&
                contentType.contentSubtype.lowercase() in setOf(
            "json", "javascript", "xml", "x-www-form-urlencoded", "grpc+json"
        )
    }

    private fun isLocalProxyEndpoint(endpoint: String, actualPortProvider: () -> Int): Boolean {
        return try {
            val uri = URI(endpoint)
            val host = uri.host?.lowercase()
            val localHost = host == "127.0.0.1" || host == "localhost" || host == "::1"
            localHost && (uri.port == -1 || uri.port == actualPortProvider())
        } catch (_: Exception) {
            false
        }
    }
}
