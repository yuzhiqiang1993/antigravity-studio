package com.yuzhiqiang.antigravity.proxy.adapters

import com.yuzhiqiang.antigravity.domain.model.Provider
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class UrlUtilsTest {

    @Test
    fun testAppendCpaCatalogVersion() {
        // Localhost port 8317 should append client_version=1
        val url8317 = "http://localhost:8317/v1/models"
        assertEquals("http://localhost:8317/v1/models?client_version=1", UrlUtils.appendCpaCatalogVersion(url8317))

        // Existing query param should append with &
        val urlWithQuery = "http://127.0.0.1:8317/v1/models?foo=bar"
        assertEquals("http://127.0.0.1:8317/v1/models?foo=bar&client_version=1", UrlUtils.appendCpaCatalogVersion(urlWithQuery))

        // Already having client_version should not duplicate
        val urlWithVersion = "http://127.0.0.1:8317/v1/models?client_version=1"
        assertEquals(urlWithVersion, UrlUtils.appendCpaCatalogVersion(urlWithVersion))

        // Non-CPA non-8317 URL should remain untouched
        val normalUrl = "https://api.openai.com/v1/models"
        assertEquals(normalUrl, UrlUtils.appendCpaCatalogVersion(normalUrl))

        // Provider explicitly marked as CPA should append client_version=1 even if remote
        val cpaProvider = Provider(id = "cpa", name = "CLI Proxy API", baseUrl = "http://remote-vps.com:9999")
        val remoteUrl = "http://remote-vps.com:9999/v1/models"
        assertEquals("http://remote-vps.com:9999/v1/models?client_version=1", UrlUtils.appendCpaCatalogVersion(remoteUrl, cpaProvider))
    }

    @Test
    fun testIsCpaCatalogUrl() {
        assertTrue(UrlUtils.isCpaCatalogUrl("http://localhost:8317/v1/models"))
        assertTrue(UrlUtils.isCpaCatalogUrl("http://127.0.0.1:8317/v1/models"))
        assertFalse(UrlUtils.isCpaCatalogUrl("https://api.anthropic.com/v1/messages"))
    }
}
