package com.yuzhiqiang.antigravity.ui.presets

import androidx.compose.ui.graphics.Color
import com.yuzhiqiang.antigravity.domain.model.ProviderProtocol
import com.yuzhiqiang.antigravity.ui.theme.AppTokens

enum class PresetCategory {
    ALL,
    AGGREGATOR,
    RECOMMENDED,
    OFFICIAL,
    LOCAL_CUSTOM
}

enum class PresetTagType {
    OFFICIAL,
    AGGREGATOR,
    LOCAL,
    CUSTOM
}

object ProviderPresetColors {
    val Blue = AppTokens.PresetColors.blue
    val BlueAlt = AppTokens.PresetColors.blueAlt
    val Sky = AppTokens.PresetColors.sky
    val Cyan = AppTokens.PresetColors.cyan
    val Indigo = AppTokens.PresetColors.indigo
    val IndigoLight = AppTokens.PresetColors.indigoLight
    val Purple = AppTokens.PresetColors.purple
    val PurpleDark = AppTokens.PresetColors.purpleDark
    val Violet = AppTokens.PresetColors.violet
    val Amber = AppTokens.PresetColors.amber
    val AmberLight = AppTokens.PresetColors.amberLight
    val Orange = AppTokens.PresetColors.orange
    val Rose = AppTokens.PresetColors.rose
    val Red = AppTokens.PresetColors.red
    val Emerald = AppTokens.PresetColors.emerald
    val EmeraldLight = AppTokens.PresetColors.emeraldLight
    val Teal = AppTokens.PresetColors.teal
    val Slate = AppTokens.PresetColors.slate
    val DarkSlate = AppTokens.PresetColors.darkSlate
}

data class PresetProviderTemplate(
    val id: String,
    val name: String,
    val nameEn: String = name,
    val protocol: ProviderProtocol,
    val defaultBaseUrl: String,
    val description: String,
    val descriptionEn: String = description,
    val categories: Set<PresetCategory> = setOf(PresetCategory.RECOMMENDED),
    val placeholderKey: String = "sk-...",
    val iconName: String = "model",
    val iconChar: String = name.take(1),
    val iconCharEn: String = nameEn.take(1),
    val iconColor: Color = ProviderPresetColors.Blue,
    val iconBgColor: Color = iconColor.copy(alpha = 0.12f),
    val tagText: String = "厂商",
    val tagType: PresetTagType = PresetTagType.OFFICIAL,
    val isCustomCard: Boolean = false
) {
    fun displayName(isZh: Boolean): String = if (isZh) name else nameEn
    fun displayIconChar(isZh: Boolean): String = if (isZh) iconChar else iconCharEn
}

object ProviderPresets {
    val allPresets: List<PresetProviderTemplate> = listOf(
        PresetProviderTemplate(
            id = "custom_openai",
            name = "自定义",
            nameEn = "Custom",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "",
            categories = setOf(PresetCategory.RECOMMENDED, PresetCategory.LOCAL_CUSTOM),
            description = "手动配置任意 OpenAI 兼容、Anthropic 或 Gemini 服务",
            descriptionEn = "Manually configure any OpenAI-compatible, Anthropic or Gemini service",
            iconChar = "+",
            iconCharEn = "+",
            iconColor = ProviderPresetColors.Purple,
            tagText = "自由配置",
            tagType = PresetTagType.CUSTOM,
            isCustomCard = true
        ),
        PresetProviderTemplate(
            id = "magpie",
            name = "Magpie",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "http://127.0.0.1:3425/v1",
            categories = setOf(PresetCategory.AGGREGATOR),
            description = "本地 Magpie 聚合网关",
            descriptionEn = "Local Magpie Gateway",
            iconChar = "M",
            iconColor = ProviderPresetColors.Teal,
            tagText = "网关",
            tagType = PresetTagType.AGGREGATOR
        ),
        PresetProviderTemplate(
            id = "cpa",
            name = "CLIProxyAPI",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "http://127.0.0.1:8317/v1",
            categories = setOf(PresetCategory.AGGREGATOR),
            description = "本地 CLIProxyAPI 聚合网关",
            descriptionEn = "Local CLIProxyAPI Gateway",
            iconChar = "C",
            iconColor = ProviderPresetColors.Indigo,
            tagText = "网关",
            tagType = PresetTagType.AGGREGATOR
        ),
        PresetProviderTemplate(
            id = "sub2api",
            name = "Sub2API",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "http://127.0.0.1:8080/v1",
            categories = setOf(PresetCategory.AGGREGATOR),
            description = "本地 Sub2API 聚合网关",
            descriptionEn = "Local Sub2API Gateway",
            iconChar = "S",
            iconColor = ProviderPresetColors.IndigoLight,
            tagText = "网关",
            tagType = PresetTagType.AGGREGATOR
        ),
        PresetProviderTemplate(
            id = "openrouter",
            name = "OpenRouter",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://openrouter.ai/api/v1",
            categories = setOf(PresetCategory.RECOMMENDED, PresetCategory.AGGREGATOR),
            description = "全球 AI 模型聚合网关，支持数百款模型",
            descriptionEn = "Global AI model aggregation gateway supporting hundreds of models",
            iconChar = "O",
            iconColor = ProviderPresetColors.Cyan,
            tagText = "网关",
            tagType = PresetTagType.AGGREGATOR
        ),
        PresetProviderTemplate(
            id = "modelgate",
            name = "ModelGate",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://mg.aid.pub/v1",
            categories = setOf(PresetCategory.AGGREGATOR),
            description = "ModelGate 聚合服务",
            descriptionEn = "ModelGate Aggregation Service",
            iconChar = "M",
            iconColor = ProviderPresetColors.Sky,
            tagText = "网关",
            tagType = PresetTagType.AGGREGATOR
        ),
        PresetProviderTemplate(
            id = "anthropic",
            name = "Claude",
            nameEn = "Claude",
            protocol = ProviderProtocol.ANTHROPIC_MESSAGES,
            defaultBaseUrl = "https://api.anthropic.com",
            categories = setOf(PresetCategory.RECOMMENDED, PresetCategory.OFFICIAL),
            description = "Anthropic Messages API",
            descriptionEn = "Anthropic Messages API",
            iconChar = "C",
            iconColor = ProviderPresetColors.Amber,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "openai",
            name = "OpenAI",
            nameEn = "OpenAI",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.openai.com/v1",
            categories = setOf(PresetCategory.RECOMMENDED, PresetCategory.OFFICIAL),
            description = "OpenAI Chat Completions API",
            descriptionEn = "OpenAI Chat Completions API",
            iconChar = "O",
            iconColor = ProviderPresetColors.Emerald,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "gemini",
            name = "Gemini",
            nameEn = "Gemini",
            protocol = ProviderProtocol.GEMINI_GENERATE_CONTENT,
            defaultBaseUrl = "https://generativelanguage.googleapis.com",
            categories = setOf(PresetCategory.RECOMMENDED, PresetCategory.OFFICIAL),
            description = "Google Gemini 原生 GenerateContent API",
            descriptionEn = "Google Gemini Native GenerateContent API",
            iconChar = "G",
            iconColor = ProviderPresetColors.Blue,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "deepseek",
            name = "DeepSeek",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.deepseek.com",
            categories = setOf(PresetCategory.RECOMMENDED, PresetCategory.OFFICIAL),
            description = "DeepSeek 官方 OpenAI 兼容接口",
            descriptionEn = "DeepSeek Official OpenAI-compatible API",
            iconChar = "D",
            iconColor = ProviderPresetColors.BlueAlt,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "ollama",
            name = "Ollama",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "http://127.0.0.1:11434/v1",
            categories = setOf(PresetCategory.LOCAL_CUSTOM),
            description = "本地大模型运行框架",
            descriptionEn = "Local LLM Runner",
            placeholderKey = "ollama",
            iconChar = "O",
            iconColor = ProviderPresetColors.EmeraldLight,
            tagText = "本地",
            tagType = PresetTagType.LOCAL
        ),
        PresetProviderTemplate(
            id = "siliconflow",
            name = "硅基流动",
            nameEn = "SiliconFlow",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.siliconflow.cn/v1",
            categories = setOf(PresetCategory.RECOMMENDED, PresetCategory.OFFICIAL),
            description = "国内推理聚合加速平台",
            descriptionEn = "Model Aggregation & Acceleration Platform",
            iconChar = "硅",
            iconCharEn = "S",
            iconColor = ProviderPresetColors.Blue,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "dashscope",
            name = "阿里云百炼",
            nameEn = "Alibaba Cloud",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://dashscope.aliyuncs.com/compatible-mode/v1",
            categories = setOf(PresetCategory.RECOMMENDED, PresetCategory.OFFICIAL),
            description = "阿里云百炼 OpenAI 兼容接口",
            descriptionEn = "Alibaba Cloud Model Studio OpenAI Compatible API",
            iconChar = "百",
            iconCharEn = "A",
            iconColor = ProviderPresetColors.Orange,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "moonshot",
            name = "Kimi",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.moonshot.cn/v1",
            categories = setOf(PresetCategory.RECOMMENDED, PresetCategory.OFFICIAL),
            description = "Moonshot AI 开放平台",
            descriptionEn = "Moonshot AI Platform",
            iconChar = "K",
            iconColor = ProviderPresetColors.Rose,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "zhipu",
            name = "智谱 AI",
            nameEn = "Zhipu AI",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://open.bigmodel.cn/api/paas/v4",
            categories = setOf(PresetCategory.OFFICIAL),
            description = "智谱 AI 开放平台",
            descriptionEn = "Zhipu AI Open Platform",
            iconChar = "智",
            iconCharEn = "Z",
            iconColor = ProviderPresetColors.BlueAlt,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "minimax",
            name = "MiniMax",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.minimaxi.com/v1",
            categories = setOf(PresetCategory.OFFICIAL),
            description = "MiniMax 官方 API",
            descriptionEn = "MiniMax API",
            iconChar = "M",
            iconColor = ProviderPresetColors.Violet,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "hunyuan",
            name = "腾讯混元",
            nameEn = "Tencent Hunyuan",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.hunyuan.cloud.tencent.com/v1",
            categories = setOf(PresetCategory.OFFICIAL),
            description = "腾讯混元 OpenAI 兼容接口",
            descriptionEn = "Tencent Hunyuan OpenAI Compatible API",
            iconChar = "混",
            iconCharEn = "T",
            iconColor = ProviderPresetColors.Sky,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "volcengine",
            name = "火山方舟",
            nameEn = "Volcengine Ark",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://ark.cn-beijing.volces.com/api/v3",
            categories = setOf(PresetCategory.OFFICIAL),
            description = "火山方舟模型推理服务",
            descriptionEn = "Volcengine Ark Model Service",
            iconChar = "火",
            iconCharEn = "V",
            iconColor = ProviderPresetColors.Red,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "qianfan",
            name = "百度千帆",
            nameEn = "Baidu Qianfan",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://qianfan.baidubce.com/v2",
            categories = setOf(PresetCategory.OFFICIAL),
            description = "百度千帆模型服务",
            descriptionEn = "Baidu Qianfan Model Service",
            iconChar = "千",
            iconCharEn = "B",
            iconColor = ProviderPresetColors.Blue,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "baichuan",
            name = "百川智能",
            nameEn = "Baichuan AI",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.baichuan-ai.com/v1",
            categories = setOf(PresetCategory.OFFICIAL),
            description = "百川智能官方 API",
            descriptionEn = "Baichuan AI API",
            iconChar = "百",
            iconCharEn = "B",
            iconColor = ProviderPresetColors.AmberLight,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "yi",
            name = "零一万物",
            nameEn = "01.AI (Yi)",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.lingyiwanwu.com/v1",
            categories = setOf(PresetCategory.OFFICIAL),
            description = "零一万物 Yi 系列模型",
            descriptionEn = "01.AI Yi Series Models",
            iconChar = "零",
            iconCharEn = "0",
            iconColor = ProviderPresetColors.EmeraldLight,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "xunfei",
            name = "讯飞星火",
            nameEn = "iFLYTEK Spark",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://spark-api-open.xf-yun.com/v1",
            categories = setOf(PresetCategory.OFFICIAL),
            description = "讯飞星火 OpenAI 兼容接口",
            descriptionEn = "iFLYTEK Spark OpenAI Compatible API",
            iconChar = "星",
            iconCharEn = "S",
            iconColor = ProviderPresetColors.Sky,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "stepfun",
            name = "阶跃星辰",
            nameEn = "StepFun",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.stepfun.com/v1",
            categories = setOf(PresetCategory.OFFICIAL),
            description = "阶跃星辰官方 API",
            descriptionEn = "StepFun API",
            iconChar = "阶",
            iconCharEn = "S",
            iconColor = ProviderPresetColors.PurpleDark,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "groq",
            name = "Groq",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.groq.com/openai/v1",
            categories = setOf(PresetCategory.AGGREGATOR),
            description = "Groq 高速推理 API",
            descriptionEn = "Groq Ultra-fast Inference API",
            iconChar = "G",
            iconColor = ProviderPresetColors.Orange,
            tagText = "网关",
            tagType = PresetTagType.AGGREGATOR
        ),
        PresetProviderTemplate(
            id = "github",
            name = "GitHub",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://models.inference.ai.azure.com",
            categories = setOf(PresetCategory.AGGREGATOR),
            description = "GitHub Models 推理接口",
            descriptionEn = "GitHub Models Inference API",
            iconChar = "G",
            iconColor = ProviderPresetColors.Slate,
            tagText = "网关",
            tagType = PresetTagType.AGGREGATOR
        ),
        PresetProviderTemplate(
            id = "mistral",
            name = "Mistral",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.mistral.ai/v1",
            categories = setOf(PresetCategory.OFFICIAL),
            description = "Mistral 官方 API",
            descriptionEn = "Mistral API",
            iconChar = "M",
            iconColor = ProviderPresetColors.Orange,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "xai",
            name = "xAI",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.x.ai/v1",
            categories = setOf(PresetCategory.OFFICIAL),
            description = "xAI Grok API",
            descriptionEn = "xAI Grok API",
            iconChar = "X",
            iconColor = ProviderPresetColors.DarkSlate,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "perplexity",
            name = "Perplexity",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.perplexity.ai",
            categories = setOf(PresetCategory.OFFICIAL),
            description = "Perplexity API",
            descriptionEn = "Perplexity API",
            iconChar = "P",
            iconColor = ProviderPresetColors.Teal,
            tagText = "厂商",
            tagType = PresetTagType.OFFICIAL
        ),
        PresetProviderTemplate(
            id = "together",
            name = "Together AI",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.together.xyz/v1",
            categories = setOf(PresetCategory.AGGREGATOR),
            description = "Together AI 模型聚合服务",
            descriptionEn = "Together AI Aggregation Service",
            iconChar = "T",
            iconColor = ProviderPresetColors.Blue,
            tagText = "网关",
            tagType = PresetTagType.AGGREGATOR
        ),
        PresetProviderTemplate(
            id = "fireworks",
            name = "Fireworks AI",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.fireworks.ai/inference/v1",
            categories = setOf(PresetCategory.AGGREGATOR),
            description = "Fireworks AI 推理服务",
            descriptionEn = "Fireworks AI Inference Service",
            iconChar = "F",
            iconColor = ProviderPresetColors.Rose,
            tagText = "网关",
            tagType = PresetTagType.AGGREGATOR
        ),
        PresetProviderTemplate(
            id = "cerebras",
            name = "Cerebras",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.cerebras.ai/v1",
            categories = setOf(PresetCategory.AGGREGATOR),
            description = "Cerebras 高速推理 API",
            descriptionEn = "Cerebras Ultra-fast Inference API",
            iconChar = "C",
            iconColor = ProviderPresetColors.Indigo,
            tagText = "网关",
            tagType = PresetTagType.AGGREGATOR
        ),
        PresetProviderTemplate(
            id = "sambanova",
            name = "SambaNova",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.sambanova.ai/v1",
            categories = setOf(PresetCategory.AGGREGATOR),
            description = "SambaNova 推理服务",
            descriptionEn = "SambaNova Inference Service",
            iconChar = "S",
            iconColor = ProviderPresetColors.PurpleDark,
            tagText = "网关",
            tagType = PresetTagType.AGGREGATOR
        ),
        PresetProviderTemplate(
            id = "deepinfra",
            name = "DeepInfra",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.deepinfra.com/v1/openai",
            categories = setOf(PresetCategory.AGGREGATOR),
            description = "DeepInfra 模型推理服务",
            descriptionEn = "DeepInfra Inference Service",
            iconChar = "D",
            iconColor = ProviderPresetColors.Sky,
            tagText = "网关",
            tagType = PresetTagType.AGGREGATOR
        ),
        PresetProviderTemplate(
            id = "huggingface",
            name = "Hugging Face",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://router.huggingface.co/v1",
            categories = setOf(PresetCategory.AGGREGATOR),
            description = "Hugging Face Inference Providers",
            descriptionEn = "Hugging Face Inference Providers",
            iconChar = "H",
            iconColor = ProviderPresetColors.Amber,
            tagText = "网关",
            tagType = PresetTagType.AGGREGATOR
        ),
        PresetProviderTemplate(
            id = "novita",
            name = "Novita AI",
            protocol = ProviderProtocol.OPENAI_CHAT_COMPLETIONS,
            defaultBaseUrl = "https://api.novita.ai/openai",
            categories = setOf(PresetCategory.AGGREGATOR),
            description = "Novita AI 推理服务",
            descriptionEn = "Novita AI Inference Service",
            iconChar = "N",
            iconColor = ProviderPresetColors.Purple,
            tagText = "网关",
            tagType = PresetTagType.AGGREGATOR
        )
    )
}
