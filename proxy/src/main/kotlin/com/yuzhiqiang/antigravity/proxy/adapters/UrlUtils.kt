package com.yuzhiqiang.antigravity.proxy.adapters

import com.yuzhiqiang.antigravity.domain.model.Provider
import java.net.URI

object UrlUtils {

    private val LOCAL_HOSTS = setOf("localhost", "127.0.0.1", "::1")

    /** CPA/独立代理要求显式 client_version=1。支持回环 8317 端口、cpa 预设与 URL 特征自动识别。 */
    fun appendCpaCatalogVersion(url: String, provider: Provider? = null): String {
        val uri = runCatching { URI(url) }.getOrNull() ?: return url
        if (!isCpaCatalogUrl(url, provider)) return url
        val query = uri.rawQuery.orEmpty()
        if (query.split('&').any { it.substringBefore('=').equals("client_version", ignoreCase = true) }) {
            return url
        }
        return if (query.isBlank()) "$url?client_version=1" else "$url&client_version=1"
    }

    fun isCpaCatalogUrl(url: String, provider: Provider? = null): Boolean {
        if (provider?.id.equals("cpa", ignoreCase = true) ||
            provider?.name?.contains("cpa", ignoreCase = true) == true ||
            provider?.name?.contains("CLIProxyAPI", ignoreCase = true) == true
        ) {
            return true
        }
        val uri = runCatching { URI(url) }.getOrNull() ?: return false
        val host = uri.host?.trim('[', ']')?.lowercase()
        val isLocal = host in LOCAL_HOSTS
        return (isLocal && uri.port == 8317) || uri.rawQuery?.contains("client_version") == true
    }
}
