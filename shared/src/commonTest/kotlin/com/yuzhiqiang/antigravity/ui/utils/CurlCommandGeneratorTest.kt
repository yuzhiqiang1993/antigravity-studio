package com.yuzhiqiang.antigravity.ui.utils

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import kotlin.test.Test
import kotlin.test.assertTrue

class CurlCommandGeneratorTest {

    @Test
    fun generatesPostCurlWithHeadersAndBody() {
        val log = ActivityLog(
            id = "test-log-1",
            method = "POST",
            path = "/v1internal:streamGenerateContent",
            requestHeaders = mapOf(
                "Content-Type" to "application/json",
                "Authorization" to "Bearer secret_token_123"
            ),
            requestBody = "{\"prompt\": \"Hello world\"}"
        )

        val curl = CurlCommandGenerator.generate(log, proxyPort = 8321)
        assertTrue(curl.contains("curl -X POST 'http://127.0.0.1:8321/v1internal:streamGenerateContent'"))
        assertTrue(curl.contains("-H 'Authorization: Bearer secret_token_123'"))
        assertTrue(curl.contains("-H 'Content-Type: application/json'"))
        assertTrue(curl.contains("--data-raw '{\"prompt\": \"Hello world\"}'"))
    }

    @Test
    fun escapesSingleQuotesInBody() {
        val log = ActivityLog(
            id = "test-log-2",
            method = "POST",
            path = "/v1/chat/completions",
            requestBody = "{\"msg\": \"It's fine\"}"
        )

        val curl = CurlCommandGenerator.generate(log, proxyPort = 8321)
        assertTrue(curl.contains("--data-raw '{\"msg\": \"It'\\''s fine\"}'"))
    }

    @Test
    fun filtersInternalAndIgnoredHeaders() {
        val log = ActivityLog(
            id = "test-log-3",
            method = "GET",
            path = "/v1/models",
            requestHeaders = mapOf(
                ":authority" to "localhost",
                "Host" to "127.0.0.1",
                "Content-Length" to "0",
                "Custom-Header" to "value"
            )
        )

        val curl = CurlCommandGenerator.generate(log, proxyPort = 8321)
        assertTrue(!curl.contains(":authority"))
        assertTrue(!curl.contains("Host"))
        assertTrue(!curl.contains("Content-Length"))
        assertTrue(curl.contains("-H 'Custom-Header: value'"))
    }
}
