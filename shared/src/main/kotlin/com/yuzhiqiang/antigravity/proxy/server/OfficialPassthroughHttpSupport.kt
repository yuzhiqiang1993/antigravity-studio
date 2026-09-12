package com.yuzhiqiang.antigravity.proxy.server

import io.ktor.http.HttpHeaders
import io.ktor.server.application.ApplicationCall
import io.ktor.client.statement.HttpResponse

internal object OfficialPassthroughHttpSupport {
    private val HOP_BY_HOP_HEADERS = setOf(
        HttpHeaders.Host.lowercase(),
        HttpHeaders.ContentLength.lowercase(),
        HttpHeaders.Connection.lowercase(),
        "keep-alive",
        "proxy-authenticate",
        "proxy-authorization",
        "te",
        "trailer",
        "transfer-encoding",
        "upgrade"
    )

    private val INTERNAL_HEADERS = setOf(
        HttpHeaders.ContentType.lowercase(),
        HttpHeaders.AcceptEncoding.lowercase(),
        "x-antigravity-studio-token",
        "x-antigravity-studio-internal-probe",
        "x-antigravity-client",
        "x-client-type",
        "x-client-name",
        "x-client-version",
        "x-agy-byok-token",
        "x-agy-byok-internal-probe"
    )

    fun isInternalHeader(name: String): Boolean {
        if (isHopByHopHeader(name)) return true
        return name.lowercase() in INTERNAL_HEADERS
    }

    fun isHopByHopHeader(name: String): Boolean {
        if (name.startsWith(":")) return true
        return name.lowercase() in HOP_BY_HOP_HEADERS
    }

    fun copyForwardResponseHeaders(call: ApplicationCall, response: HttpResponse) {
        response.headers.forEach { name, values ->
            if (isHopByHopHeader(name) ||
                name.equals(HttpHeaders.ContentType, ignoreCase = true) ||
                name.equals(HttpHeaders.ContentLength, ignoreCase = true) ||
                name.startsWith("Access-Control-", ignoreCase = true)
            ) {
                return@forEach
            }
            values.forEach { value -> call.response.headers.append(name, value) }
        }
    }
}
