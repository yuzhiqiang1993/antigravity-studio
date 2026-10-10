package com.yuzhiqiang.antigravity.domain.model.proxy

import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol

object DiagnosticCodes {
    const val ANTHROPIC_SAMPLING_STRIPPED = "ANTHROPIC_SAMPLING_STRIPPED"
    const val CLAUDE_BUDGET_CLAMPED = "CLAUDE_BUDGET_CLAMPED"
    const val GEMINI_BUDGET_CLAMPED = "GEMINI_BUDGET_CLAMPED"
    const val RESPONSES_NAMESPACE_FLATTENED = "RESPONSES_NAMESPACE_FLATTENED"
    const val ORPHAN_TOOL_RESULT_SYNTHESIZED = "ORPHAN_TOOL_RESULT_SYNTHESIZED"
    const val TOOL_SCHEMA_SANITIZED = "TOOL_SCHEMA_SANITIZED"
    const val UNSUPPORTED_TOOL_TYPE = "UNSUPPORTED_TOOL_TYPE"
}

class ConversionDiagnosticCollector {
    private val items = mutableListOf<ConversionDiagnostic>()
    private val lock = Any()

    fun record(diagnostic: ConversionDiagnostic) {
        synchronized(lock) {
            if (!items.contains(diagnostic)) {
                items.add(diagnostic)
            }
        }
    }

    fun record(
        code: String,
        message: String,
        path: String? = null,
        severity: DiagnosticSeverity = DiagnosticSeverity.WARNING,
        sourceProtocol: ProviderProtocol? = null,
        targetProtocol: ProviderProtocol? = null
    ) {
        record(
            ConversionDiagnostic(
                code = code,
                path = path,
                message = message,
                severity = severity,
                sourceProtocol = sourceProtocol,
                targetProtocol = targetProtocol
            )
        )
    }

    fun getAll(): List<ConversionDiagnostic> = synchronized(lock) { items.toList() }

    fun checkLossPolicy(policy: ToolLossPolicy) {
        synchronized(lock) {
            when (policy) {
                ToolLossPolicy.ALLOW -> Unit
                ToolLossPolicy.SAFE -> {
                    val error = items.firstOrNull { it.severity == DiagnosticSeverity.ERROR }
                    if (error != null) {
                        throw ConversionLossException(error)
                    }
                }
                ToolLossPolicy.STRICT -> {
                    val anyLoss = items.firstOrNull()
                    if (anyLoss != null) {
                        throw ConversionLossException(anyLoss)
                    }
                }
            }
        }
    }
}
