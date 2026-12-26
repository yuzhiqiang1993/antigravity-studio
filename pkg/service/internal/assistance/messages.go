package assistance

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgHostCredentialsExpired = model.LocalizedMessage{
		"zh-CN": "账号调度已关闭，当前宿主账号凭据失效，请重新登录。",
		"en-US": "Relay is off and the host account credentials expired; sign in again.",
	}
	msgHostAccountUnavailable = model.LocalizedMessage{
		"zh-CN": "账号调度已关闭，宿主账号 %s 未录入或不可用，请同步账号或开启调度。",
		"en-US": "Relay is off and host account %s is missing or unavailable; sync it or enable relay.",
	}
	msgHostNotSignedIn = model.LocalizedMessage{
		"zh-CN": "账号调度已关闭且宿主未登录账号，请先登录或开启调度。",
		"en-US": "Relay is off and no host account is signed in; sign in or enable relay.",
	}
	msgAccountRefreshFailed = model.LocalizedMessage{
		"zh-CN": "调度账号凭据已过期且续期失败，请重新登录。",
		"en-US": "Selected account credentials expired and refresh failed; sign in again.",
	}
	msgModelUnsupported = model.LocalizedMessage{
		"zh-CN": "账号池内没有支持 %s 的账号，请切换模型或改用 BYOK。",
		"en-US": "No account in the pool supports %s; switch models or use BYOK.",
	}
	msgQuotaExhausted = model.LocalizedMessage{
		"zh-CN": "账号池内可用账号额度已耗尽，请等待重置或改用 BYOK。",
		"en-US": "All eligible accounts are out of quota; wait for reset or use BYOK.",
	}
	msgQuotaBelowThreshold = model.LocalizedMessage{
		"zh-CN": "账号池内可用账号额度均低于阈值，请检查或改用 BYOK。",
		"en-US": "All eligible accounts are below the quota threshold; check accounts or use BYOK.",
	}
	msgNoEligibleAccount = model.LocalizedMessage{
		"zh-CN": "账号池内暂无可用账号（已排除或冷却中），请检查或改用 BYOK。",
		"en-US": "No eligible account available (excluded or cooling down); check accounts or use BYOK.",
	}

	msgBYOKModelUnlisted = model.LocalizedMessage{
		"zh-CN": "当前服务商列表中没有所选自定义模型 %q，请在「模型」页打开服务商 %q 并重新获取模型列表；若仍未列出，请改选其他模型",
		"en-US": "The selected BYOK model %q is not in the current provider list. Open provider %q in Models and fetch the model list again; if it is still missing, select another model",
	}
	msgNoDefaultTitleModel = model.LocalizedMessage{
		"zh-CN": "当前目录没有可用的默认轻量模型，请在设置或修改会话标题弹窗中手动选择会话标题提炼模型",
		"en-US": "No lightweight default is available; choose a session title model in Settings or the Rename Session dialog",
	}
	msgNoDefaultPromptModel = model.LocalizedMessage{
		"zh-CN": "当前目录没有可用的默认轻量模型，请在客户端界面增强设置中选择提示词优化模型",
		"en-US": "No lightweight default is available; choose a prompt optimization model in Client UI Enhancements",
	}
	msgTitleModelUnavailable = model.LocalizedMessage{
		"zh-CN": "所选会话标题提炼模型 %q 已不可用，请重新选择",
		"en-US": "The selected session title model %q is no longer available; select another model",
	}
	msgPromptModelUnavailable = model.LocalizedMessage{
		"zh-CN": "所选提示词优化模型 %q 已不可用，请重新选择",
		"en-US": "The selected optimization model %q is no longer available; select another model",
	}
	msgInvalidConversationID = model.LocalizedMessage{"zh-CN": "会话 ID 格式非法", "en-US": "Invalid conversation ID"}
	msgPromptModelMismatch   = model.LocalizedMessage{
		"zh-CN": "请求的模型与设置中的提示词优化模型不一致，请刷新后重试",
		"en-US": "The requested model differs from the saved optimization model; refresh and retry",
	}
	msgPromptBusy = model.LocalizedMessage{
		"zh-CN": "当前提示词优化请求较多，请稍候重试",
		"en-US": "Too many prompt optimization requests in progress; try again shortly",
	}
	msgPromptCooldown = model.LocalizedMessage{
		"zh-CN": "操作过于频繁，请稍候再试",
		"en-US": "Please wait a moment before polishing again",
	}

	msgRecentSessionSummary = model.LocalizedMessage{"zh-CN": "【近期会话摘要】", "en-US": "[Recent Session Summary]"}
	msgProjectRules         = model.LocalizedMessage{"zh-CN": "【项目规则摘要】", "en-US": "[Project Rules Excerpt]"}
	msgWorkspaceOverview    = model.LocalizedMessage{"zh-CN": "【工作区概况】", "en-US": "[Workspace Overview]"}
	msgWorkspaceProject     = model.LocalizedMessage{"zh-CN": "- 项目：%s", "en-US": "- Project: %s"}
	msgWorkspaceOS          = model.LocalizedMessage{"zh-CN": "- 系统：%s", "en-US": "- OS: %s"}
	msgWorkspaceStack       = model.LocalizedMessage{"zh-CN": "- 技术栈：%s", "en-US": "- Stack: %s"}
	msgWorkspaceBranch      = model.LocalizedMessage{"zh-CN": "- Git 分支：%s", "en-US": "- Git Branch: %s"}
	msgWorkspaceChanges     = model.LocalizedMessage{"zh-CN": "- 近期变更文件：%s", "en-US": "- Changed Files: %s"}
	msgWorkspaceTopLevel    = model.LocalizedMessage{"zh-CN": "- 顶层结构：%s", "en-US": "- Top-level: %s"}
)
