package com.yuzhiqiang.antigravity.domain.model

/** Raw catalog responses are diagnostic data and are never configuration state. */
data class ProviderCatalogResult(
    val models: List<DiscoveredModelInfo> = emptyList(),
    val rawBody: String? = null,
    val errorMessage: String? = null
)

data class ModelConnectionResult(
    val success: Boolean,
    val latencyMs: Long = 0,
    val statusCode: Int = 0,
    val error: String? = null
)
