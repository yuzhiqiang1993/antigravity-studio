package com.yuzhiqiang.antigravity.domain.model.proxy

import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
enum class DiagnosticSeverity {
    @SerialName("warning")
    WARNING,

    @SerialName("error")
    ERROR
}

@Serializable
data class ConversionDiagnostic(
    @SerialName("code") val code: String,
    @SerialName("path") val path: String? = null,
    @SerialName("message") val message: String,
    @SerialName("severity") val severity: DiagnosticSeverity = DiagnosticSeverity.WARNING,
    @SerialName("source_protocol") val sourceProtocol: ProviderProtocol? = null,
    @SerialName("target_protocol") val targetProtocol: ProviderProtocol? = null
)

@Serializable
enum class ToolLossPolicy {
    @SerialName("allow")
    ALLOW,

    @SerialName("safe")
    SAFE,

    @SerialName("strict")
    STRICT
}

class ConversionLossException(
    val diagnostic: ConversionDiagnostic
) : RuntimeException("${diagnostic.code}: ${diagnostic.message}")
