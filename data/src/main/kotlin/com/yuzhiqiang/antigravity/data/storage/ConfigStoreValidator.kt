package com.yuzhiqiang.antigravity.data.storage

import com.yuzhiqiang.antigravity.domain.model.AppConfig
import com.yuzhiqiang.antigravity.domain.model.CompressionPolicyTargetType
import com.yuzhiqiang.antigravity.domain.model.ModelIdentity
import com.yuzhiqiang.antigravity.domain.model.ModelModality
import com.yuzhiqiang.antigravity.domain.model.ModelRole
import com.yuzhiqiang.antigravity.domain.model.ModelRouteVariant
import com.yuzhiqiang.antigravity.domain.model.OutboundProxyMode
import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import com.yuzhiqiang.antigravity.domain.model.ReasoningMappingSupport
import com.yuzhiqiang.antigravity.domain.model.ProviderModelBinding
import java.net.URI

/**
 * canonical config.v2.json 的领域约束校验。
 *
 * 校验只接受当前 AppConfig 契约，不负责补救不符合契约的数据。
 */
internal object ConfigStoreValidator {
    fun validate(config: AppConfig) {
        require(config.schemaVersion == AppConfig.CURRENT_SCHEMA_VERSION) {
            "不支持的配置 schema_version：${config.schemaVersion}"
        }
        require(config.proxyPort in 1024..65535) {
            "代理端口必须位于 1024 - 65535 之间"
        }
        if (config.outboundProxy.mode == OutboundProxyMode.MANUAL) {
            require(
                config.outboundProxy.host.isNotBlank() &&
                        "://" !in config.outboundProxy.host &&
                        "/" !in config.outboundProxy.host
            ) { "手动代理地址必须是不带协议和路径的主机名或 IP" }
            require(config.outboundProxy.port in 1..65535) { "手动代理端口必须位于 1 - 65535 之间" }
        }
        val providerIds = config.providers.map { provider ->
            require(provider.id.isNotBlank()) { "Provider ID 不能为空" }
            require(provider.name.isNotBlank()) { "Provider 名称不能为空" }
            require(
                provider.baseUrl.isNotBlank() ||
                        !provider.modelsEndpoint.isNullOrBlank() ||
                        !provider.generateEndpoint.isNullOrBlank()
            ) { "Provider ${provider.id} 必须配置 Base URL 或请求端点" }
            require(provider.connectTimeoutMs > 0L && provider.requestTimeoutMs > 0L && provider.streamIdleTimeoutMs > 0L) {
                "Provider ${provider.id} 的超时必须大于 0"
            }
            require(provider.connectTimeoutMs <= provider.requestTimeoutMs) {
                "Provider ${provider.id} 的连接超时不能超过请求超时"
            }
            require(provider.maxRetries >= 0) {
                "Provider ${provider.id} 的重试次数不能为负数"
            }
            require(provider.retryDelayMs >= 0L) {
                "Provider ${provider.id} 的重试间隔不能为负数"
            }
            val providerLabel = provider.name.takeIf { it.isNotBlank() }?.let { "服务商「$it」" } ?: "Provider ${provider.id}"
            validateEndpoint(provider.baseUrl.takeIf { it.isNotBlank() }, "$providerLabel Base URL")
            validateEndpoint(provider.modelsEndpoint, "$providerLabel models endpoint")
            validateEndpoint(provider.generateEndpoint, "$providerLabel generate endpoint")
            validateHeaders(provider.headers.orEmpty(), "$providerLabel headers")
            validateHeaders(provider.headerOverrides.orEmpty(), "$providerLabel header overrides")
            provider.id
        }
        require(providerIds.size == providerIds.toSet().size) { "Provider ID 不能重复" }

        val canonicalIds = config.canonicalModels.map { model ->
            require(model.canonicalModelId.isNotBlank()) { "Canonical Model ID 不能为空" }
            require(model.providerVendor.isNotBlank()) { "Canonical Model ${model.canonicalModelId} 的 Provider Vendor 不能为空" }
            require(model.displayName.isNotBlank()) { "Canonical Model ${model.canonicalModelId} 的显示名称不能为空" }
            model.canonicalModelId
        }
        require(canonicalIds.size == canonicalIds.toSet().size) { "Canonical Model ID 不能重复" }

        val bindingIds = config.providerModelBindings.map { model ->
            val label = modelLabel(model)
            require(model.bindingId.isNotBlank()) { "Provider Model Binding ID 不能为空" }
            require(model.providerConfigId in providerIds) {
                "${label}关联的服务商不存在（ID: ${model.providerConfigId}）"
            }
            require(model.providerModelId.isNotBlank()) {
                "${label}的模型 ID 不能为空"
            }
            require(model.displayName.isNotBlank()) {
                "模型「${model.providerModelId}」的显示名称不能为空"
            }
            model.canonicalModelId?.let { canonicalModelId ->
                require(canonicalModelId in canonicalIds) {
                    "${label}引用的标准模型（$canonicalModelId）不存在"
                }
            }
            validateModelCapabilities(model)
            validateReasoningCapabilities(
                model,
                config.providers.first { provider -> provider.id == model.providerConfigId }.protocol
            )
            listOf(
                model.tokenLimits.contextWindow,
                model.tokenLimits.inputTokenLimit,
                model.tokenLimits.outputTokenLimit
            ).filterNotNull().forEach { limit ->
                require(limit in 1L..4_294_967_295L) {
                    "${label}设置的 Token 上限超出支持范围"
                }
            }
            val contextWindow = model.tokenLimits.contextWindow
            val inputTokenLimit = model.tokenLimits.inputTokenLimit
            val outputTokenLimit = model.tokenLimits.outputTokenLimit
            require(contextWindow == null || contextWindow >= 2L) {
                "${label}的上下文窗口（context_window）至少需要 2 Token"
            }
            require(inputTokenLimit == null || inputTokenLimit >= 2L) {
                "${label}的输入 Token 上限（input_token_limit）至少需要 2 Token"
            }
            require(outputTokenLimit == null || outputTokenLimit > 0L) {
                "${label}的最大输出 Token（output_token_limit）必须大于 0"
            }
            model.compressionPolicy?.validate("${label}压缩策略")
            model.bindingId
        }
        require(bindingIds.size == bindingIds.toSet().size) { "Provider Model Binding ID 不能重复" }

        val variantIds = config.modelRouteVariants.map { variant ->
            val label = variantLabel(variant)
            require(variant.variantId.isNotBlank()) { "Model Route Variant ID 不能为空" }
            require(variant.bindingId == null || variant.bindingId in bindingIds) {
                "${label}关联的模型不存在"
            }
            require(variant.catalogModelId.isNotBlank()) {
                "${label}的 catalog_model_id 不能为空"
            }
            require(isValidCustomRuntimeModelId(variant.runtimeModelId)) {
                "${label}的 runtime_model_id 必须位于 MODEL_PLACEHOLDER_M400-M599 槽位"
            }
            require(variant.displayName.isNotBlank()) {
                "模型路由「${variant.variantId}」的显示名称不能为空"
            }
            variant.variantId
        }
        require(variantIds.size == variantIds.toSet().size) { "Model Route Variant ID 不能重复" }
        val linkedBindingIds = config.modelRouteVariants.mapNotNull { variant -> variant.bindingId }.toSet()
        require(bindingIds.all(linkedBindingIds::contains)) {
            "每个 Provider Model Binding 都必须至少关联一个 Model Route Variant"
        }
        val acceptedIds = mutableMapOf<String, String>()
        config.modelRouteVariants.forEach { variant ->
            ModelIdentity.acceptedIds(variant).forEach { acceptedId ->
                val normalized = ModelIdentity.normalizeModelId(acceptedId)
                val existingOwner = acceptedIds.putIfAbsent(normalized, variant.variantId)
                require(existingOwner == null || existingOwner == variant.variantId) {
                    "Route Variant ${variant.variantId} 与 $existingOwner 的可接受模型标识冲突：$normalized"
                }
            }
        }
        config.modelRouteVariants.forEach { variant ->
            val level = variant.reasoningProfile?.level ?: return@forEach
            if (level != com.yuzhiqiang.antigravity.domain.model.ReasoningLevel.OFF &&
                level != com.yuzhiqiang.antigravity.domain.model.ReasoningLevel.AUTO
            ) {
                val binding = config.providerModelBindings.first { it.bindingId == variant.bindingId }
                val provider = config.providers.first { it.id == binding.providerConfigId }
                val mapping = ReasoningMappingSupport.resolveMapping(
                    provider.protocol,
                    level,
                    ReasoningMappingSupport.parse(binding.capabilities.reasoning.levels),
                    binding.tokenLimits.outputTokenLimit
                )
                require(mapping != null) {
                    "${variantLabel(variant)} 设置的思考档位「${level.label}」不受所选模型或服务商支持"
                }
            }
        }
        val policyTargets = config.compressionPolicyAssignments.map { assignment ->
            require(assignment.targetId.isNotBlank()) { "压缩策略目标 ID 不能为空" }
            val targetExists = when (assignment.targetType) {
                CompressionPolicyTargetType.OFFICIAL_CATALOG_MODEL -> true
                CompressionPolicyTargetType.PROVIDER_MODEL_BINDING -> assignment.targetId in bindingIds
                CompressionPolicyTargetType.MODEL_ROUTE_VARIANT -> assignment.targetId in variantIds
            }
            require(targetExists) {
                "压缩策略引用了不存在的目标 ${assignment.targetType}:${assignment.targetId}"
            }
            assignment.policy.validate("compression_policy_assignments[${assignment.targetId}]")
            assignment.targetType to assignment.targetId
        }
        require(policyTargets.size == policyTargets.toSet().size) { "同一目标不能重复配置压缩策略" }
    }

    private fun validateEndpoint(endpoint: String?, label: String) {
        endpoint?.trim()?.takeIf { it.isNotEmpty() }?.let { value ->
            val uri = runCatching { URI(value.replace("{model}", "model")) }.getOrNull()
            val host = uri?.let(::extractHost)
            require(
                uri != null &&
                        uri.scheme?.lowercase() in setOf("http", "https") &&
                        !host.isNullOrBlank() &&
                        uri.rawUserInfo == null &&
                        uri.fragment == null
            ) {
                "$label 必须是以 http:// 或 https:// 开头的有效地址"
            }
        }
    }

    private fun extractHost(uri: URI): String? {
        uri.host?.takeIf { it.isNotBlank() }?.let { return it }
        val authority = uri.rawAuthority ?: return null
        val hostPort = authority.substringAfter('@')
        val host = if (hostPort.startsWith('[')) {
            hostPort.substringBefore(']').removePrefix("[")
        } else {
            hostPort.substringBefore(':')
        }
        return host.trim().takeIf { it.isNotEmpty() }
    }

    private fun isValidCustomRuntimeModelId(value: String): Boolean {
        val number = value.removePrefix("MODEL_PLACEHOLDER_M")
        if (number.isEmpty() || (number.length > 1 && number.startsWith('0')) ||
            value != "MODEL_PLACEHOLDER_M$number"
        ) return false
        return number.toIntOrNull()?.let { it in 400 until 600 } == true
    }

    private fun validateHeaders(headers: Map<String, String>, label: String) {
        headers.forEach { (name, value) ->
            require(name.isNotBlank() && name.all(::isHeaderNameChar)) {
                "$label 的 Header 名称无效：$name"
            }
            require(value.none { it == '\r' || it == '\n' || it.code == 0 }) {
                "$label 的 Header $name 包含非法控制字符"
            }
        }
    }

    private fun isHeaderNameChar(value: Char): Boolean {
        return value.isLetterOrDigit() || "!#$%&'*+-.^_`|~".contains(value)
    }

    private fun modelLabel(model: ProviderModelBinding): String {
        val name = model.displayName.trim().ifEmpty { model.providerModelId.trim() }
        return if (name.isNotEmpty()) "模型「$name」" else "模型（ID: ${model.bindingId}）"
    }

    private fun variantLabel(variant: ModelRouteVariant): String {
        val name = variant.displayName.trim().ifEmpty { variant.variantId.trim() }
        return if (name.isNotEmpty()) "模型路由「$name」" else "模型路由（ID: ${variant.variantId}）"
    }

    private fun validateModelCapabilities(model: ProviderModelBinding) {
        val label = modelLabel(model)
        val capabilities = model.capabilities
        require(capabilities.roles.isNotEmpty() && capabilities.roles.all { role ->
            role == ModelRole.AGENT || role == ModelRole.IMAGE_GENERATION
        }) {
            "${label}只能声明对话或图像生成角色"
        }
        require(ModelModality.TEXT in capabilities.inputModalities) {
            "${label}必须支持文本输入"
        }
        require(capabilities.outputModalities.isNotEmpty() && capabilities.outputModalities.all { modality ->
            modality == ModelModality.TEXT || modality == ModelModality.IMAGE
        }) {
            "${label}的输出模态只能是文本或图像"
        }
        val isAgent = ModelRole.AGENT in capabilities.roles
        val hasTextOutput = ModelModality.TEXT in capabilities.outputModalities
        require(isAgent == hasTextOutput) {
            "${label}作为对话模型，必须支持文本输出"
        }
        val isImage = ModelRole.IMAGE_GENERATION in capabilities.roles
        val hasImageOutput = ModelModality.IMAGE in capabilities.outputModalities
        require(isImage == hasImageOutput) {
            "${label}作为图像生成模型，必须支持图像输出"
        }

        val normalizedMimeTypes = capabilities.inputMimeTypes.map { it.trim().lowercase() }
        require(normalizedMimeTypes.all { it.isNotBlank() && it.contains('/') }) {
            "${label}的输入文件类型（MIME）格式无效"
        }
        require(normalizedMimeTypes.size == normalizedMimeTypes.toSet().size) {
            "${label}的输入文件类型（MIME）不能重复"
        }
        val declaredModalities = normalizedMimeTypes.map { mime ->
            when {
                mime.startsWith("image/") -> ModelModality.IMAGE
                mime.startsWith("audio/") || mime.startsWith("video/audio/") -> ModelModality.AUDIO
                mime.startsWith("video/") -> ModelModality.VIDEO
                else -> ModelModality.DOCUMENT
            }
        }.toSet()
        listOf(
            ModelModality.IMAGE,
            ModelModality.AUDIO,
            ModelModality.VIDEO,
            ModelModality.DOCUMENT
        ).forEach { modality ->
            val modalityName = when (modality) {
                ModelModality.IMAGE -> "图像"
                ModelModality.AUDIO -> "音频"
                ModelModality.VIDEO -> "视频"
                ModelModality.DOCUMENT -> "文档"
                else -> modality.name.lowercase()
            }
            require((modality in capabilities.inputModalities) == (modality in declaredModalities)) {
                "${label}的 $modalityName 输入模态必须与声明的 MIME 文件类型一致"
            }
        }
    }

    private fun validateReasoningCapabilities(
        model: ProviderModelBinding,
        provider: ProviderProtocol
    ) {
        val label = modelLabel(model)
        val reasoning = model.capabilities.reasoning
        val budget = reasoning.thinkingBudget
        val minBudget = reasoning.minThinkingBudget
        val hasBudget = budget != null || minBudget != null
        require(budget == null || budget >= -1) {
            "${label}的思考预算（thinking_budget）必须是 -1、0 或正整数"
        }
        require(minBudget == null || minBudget > 0) {
            "${label}的最小思考预算（min_thinking_budget）必须大于 0"
        }
        if (hasBudget) {
            require(provider == ProviderProtocol.GEMINI_GENERATE_CONTENT) {
                "${label}仅 Gemini 协议支持配置模型级思考预算"
            }
        }
        require(!(reasoning.supported == false && (hasBudget || ReasoningMappingSupport.hasConfiguredLevels(reasoning.levels)))) {
            "${label}未开启深度思考，不能保留思考配置"
        }
        val minimum = minBudget
        val default = budget
        if (minimum != null && default != null) {
            require(default == -1 || (default > 0 && minimum <= default)) {
                "${label}的最小思考预算不能超过思考预算上限"
            }
        }
        val mappings = ReasoningMappingSupport.parse(reasoning.levels)
        if (minimum != null) {
            mappings.values
                .filter { mapping -> mapping.kind.equals("budget_tokens", ignoreCase = true) }
                .mapNotNull(ReasoningMappingSupport::mappingValueAsInt)
                .forEach { budgetVal ->
                    require(budgetVal >= minimum) {
                        "${label}的思考预算 $budgetVal 低于最小预算限制 $minimum"
                    }
                }
        }
        mappings.forEach { (_, mapping) ->
            require(ReasoningMappingSupport.isSupported(provider, mapping, model.tokenLimits.outputTokenLimit)) {
                "${label}设置的思考档位不受 ${provider.displayName} 协议支持"
            }
        }
    }
}
