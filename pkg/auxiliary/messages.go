package auxiliary

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgPromptOptimization = model.LocalizedMessage{"zh-CN": "提示词优化", "en-US": "Prompt optimization"}
	msgMissingPromptModel = model.LocalizedMessage{"zh-CN": "请先选择提示词优化模型", "en-US": "Select a prompt optimization model first"}
	msgSwitchPromptModel  = model.LocalizedMessage{
		"zh-CN": "请更换提示词优化模型配置后重试",
		"en-US": "please switch the optimization model and retry",
	}
	msgEmptyPrompt   = model.LocalizedMessage{"zh-CN": "待优化的提示词不能为空", "en-US": "Prompt to optimize cannot be empty"}
	msgPromptTooLong = model.LocalizedMessage{
		"zh-CN": "待优化的提示词过长（上限 24000 字符 / 32KB），请精简后重试",
		"en-US": "Prompt is too long to optimize (limit: 24,000 chars / 32KB); shorten it and retry",
	}
	msgInvalidOptimizedPrompt = model.LocalizedMessage{
		"zh-CN": "未能从模型响应中解析出有效优化提示词",
		"en-US": "Failed to parse an optimized prompt from model response",
	}
	msgEmptyProxyPrompt = model.LocalizedMessage{
		"zh-CN": "本地代理响应中没有可用优化内容",
		"en-US": "Local proxy response has no usable optimization content",
	}
	msgInvalidProxyPrompt = model.LocalizedMessage{
		"zh-CN": "未能从本地代理响应中解析出有效优化提示词",
		"en-US": "Failed to parse an optimized prompt from local proxy response",
	}

	msgTitleGeneration   = model.LocalizedMessage{"zh-CN": "会话标题生成", "en-US": "Session title generation"}
	msgMissingTitleModel = model.LocalizedMessage{"zh-CN": "请先选择会话标题提炼模型", "en-US": "Select a session title model first"}
	msgSwitchTitleModel  = model.LocalizedMessage{
		"zh-CN": "请更换会话标题提炼模型配置后重试",
		"en-US": "please switch the session title model and retry",
	}
	msgEmptyTitleConversation = model.LocalizedMessage{
		"zh-CN": "没有可用于生成标题的会话内容",
		"en-US": "No session content available for title generation",
	}
	msgInvalidTitles = model.LocalizedMessage{
		"zh-CN": "未能从大模型响应中解析出有效标题",
		"en-US": "Failed to parse valid session titles from model response",
	}
	msgEmptyProxyTitles = model.LocalizedMessage{
		"zh-CN": "本地代理响应中没有可用的标题内容",
		"en-US": "Local proxy response has no usable title content",
	}
	msgInvalidProxyTitles = model.LocalizedMessage{
		"zh-CN": "未能从本地代理响应中解析出有效标题",
		"en-US": "Failed to parse valid session titles from local proxy response",
	}

	msgGatewayNotRunning = model.LocalizedMessage{
		"zh-CN": "本地代理网关未运行，无法调用模型 %s，请开启网关或%s",
		"en-US": "Local proxy gateway is not running, cannot call model %s; start the gateway or %s",
	}
	msgModelCallFailed = model.LocalizedMessage{"zh-CN": "模型 %s 调用失败: %w，%s", "en-US": "Model %s call failed: %w; %s"}
	msgActionTimeout   = model.LocalizedMessage{
		"zh-CN": "%s超时（总上限 %d 秒），请检查网络连接或更换更快的 Flash 模型: %w",
		"en-US": "%s timed out (%ds limit); check your network or try a faster Flash model: %w",
	}
	msgNoAccountOrQuota = model.LocalizedMessage{
		"zh-CN": "当前没有可用于模型 %s 的健康账号或可用配额，%s",
		"en-US": "No healthy account or quota available for model %s; %s",
	}
	msgRequestFailed      = model.LocalizedMessage{"zh-CN": "%s请求失败: %w", "en-US": "%s request failed: %w"}
	msgProxyRequestFailed = model.LocalizedMessage{"zh-CN": "本地代理%s请求失败: %w", "en-US": "Local proxy %s request failed: %w"}
	msgUpstreamHTTPError  = model.LocalizedMessage{"zh-CN": "上游返回 HTTP %d: %s", "en-US": "Upstream returned HTTP %d: %s"}
	msgProxyHTTPError     = model.LocalizedMessage{"zh-CN": "本地代理返回 HTTP %d: %s", "en-US": "Local proxy returned HTTP %d: %s"}
	msgResponseTooLarge   = model.LocalizedMessage{
		"zh-CN": "%s响应超过 %d 字节上限",
		"en-US": "%s response exceeded %d bytes limit",
	}
	msgProxyResponseTooLarge = model.LocalizedMessage{
		"zh-CN": "本地代理%s响应超过 %d 字节上限",
		"en-US": "Local proxy %s response exceeded %d bytes limit",
	}
)
