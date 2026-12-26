package controlplane

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgPromptPrefix = model.LocalizedMessage{
		"zh-CN": "先只读运行 `studioctl status --json`，也可用对应的 Studio MCP 工具。目标不明确时再问我。",
		"en-US": "Start with `studioctl status --json` or equivalent Studio MCP tools. Ask only if the target is unclear. ",
	}
	msgPromptSuffix = model.LocalizedMessage{
		"zh-CN": "只改我同意的范围，操作后复查。重启、覆盖、计费测试和公开发送前单独确认。",
		"en-US": " Change only what I approve and verify the result. Confirm restarts, overwrites, paid tests and public posts separately.",
	}

	msgUniversalTitle  = model.LocalizedMessage{"zh-CN": "开始使用 Studio", "en-US": "Get started with Studio"}
	msgUniversalPrompt = model.LocalizedMessage{
		"zh-CN": "我本机装了 Antigravity Studio。请先只读运行 `studioctl status --json` 和 `studioctl --help`（也可用对应的 Studio MCP 工具）了解当前状态和可用命令，告诉我现在还缺什么，再问我想先做什么（如接入客户端、登录或排查账号额度、配置多账号独立浏览器与防关联代理、添加第三方模型、调整精灵/主题或排查报错）并帮我完成。只改我同意的范围，操作后复查；重启、覆盖、计费测试和公开发送前单独确认，不要索取密钥。",
		"en-US": "I have Antigravity Studio installed locally. Start read-only with `studioctl status --json` and `studioctl --help` (or equivalent Studio MCP tools) to check the current setup and commands, tell me what is missing, then ask what I want to do next (connect a client, sign in or check quota, configure isolated multi-account browsers & proxies, add BYOK models, customize the sprite/theme, or troubleshoot) and handle it for me. Change only what I approve and verify the result; confirm restarts, overwrites, paid tests and public posts separately, and never request keys in chat.",
	}

	msgOnboardingTitle  = model.LocalizedMessage{"zh-CN": "首次接入", "en-US": "Set up a client"}
	msgOnboardingPrompt = model.LocalizedMessage{
		"zh-CN": "帮我接入正在用的客户端。沿用可用账号或第三方模型，缺登录时帮我打开授权页。接入后等我正常发一条消息，按接入时间用 verify 核对成功记录。",
		"en-US": "Connect my client. Reuse an available account or provider. If sign-in is needed, open the authorization page for me. After my next message, use verify from the setup time to confirm success.",
	}

	msgModelsTitle  = model.LocalizedMessage{"zh-CN": "找不到模型", "en-US": "Missing model"}
	msgModelsPrompt = model.LocalizedMessage{
		"zh-CN": "运行 `studioctl models list --query NAME --json`（用实际名称替换 NAME），核对来源、启用状态和客户端目录，帮我修好缺的那一步。",
		"en-US": "Substitute the model name for NAME in `studioctl models list --query NAME --json`, then check its source, visibility and routing. Fix the missing step.",
	}

	msgHUDTitle  = model.LocalizedMessage{"zh-CN": "接入 HUD 或调整精灵", "en-US": "Set up HUD or adjust the sprite"}
	msgHUDPrompt = model.LocalizedMessage{
		"zh-CN": "运行 `studioctl hud status --json`，检查客户端实际注入和主题支持。按我的要求接入或调整精灵显隐、大小、速度和三阶段阈值。说明哪些设置影响其他客户端。",
		"en-US": "Run `studioctl hud status --json`. Check injection and theme support. Set up the HUD or adjust sprite visibility, size, speed and growth thresholds as requested. Explain any shared settings.",
	}

	msgFailureTitle  = model.LocalizedMessage{"zh-CN": "最近一次失败", "en-US": "Latest failure"}
	msgFailurePrompt = model.LocalizedMessage{
		"zh-CN": "运行 `studioctl failure --json`，按实际客户端指定 `--host`，可加 `--id ID` 或 `--model ID` 筛选。核对记录再解释原因和下一步。",
		"en-US": "Run `studioctl failure --json` with `--host` set to the confirmed client. Filter by request (`--id ID`) or model (`--model ID`) as needed. Verify the match and explain the next step.",
	}

	msgIssueTitle  = model.LocalizedMessage{"zh-CN": "准备问题反馈", "en-US": "Draft feedback"}
	msgIssuePrompt = model.LocalizedMessage{
		"zh-CN": "用 `studioctl failure --json` 和我核对失败记录。经我同意，用记录的实际 ID 运行 `studioctl issue --id ID --json`，只预览脱敏草稿，不打开链接或提交。",
		"en-US": "Use `studioctl failure --json` to identify the record with me. With my approval, substitute its ID in `studioctl issue --id ID --json`. Preview the redacted draft only. Do not open links or submit.",
	}

	msgThemeTitle  = model.LocalizedMessage{"zh-CN": "定制主题", "en-US": "Customize themes"}
	msgThemePrompt = model.LocalizedMessage{
		"zh-CN": "运行 `studioctl theme list --json`，先列出本机主题，让我选择要应用的主题和范围。",
		"en-US": "Use `studioctl theme list --json` to list local themes. Ask which theme to apply and where.",
	}

	msgBYOKTitle  = model.LocalizedMessage{"zh-CN": "接第三方模型", "en-US": "Add BYOK"}
	msgBYOKPrompt = model.LocalizedMessage{
		"zh-CN": "用 `studioctl byok presets --json` 查看预设，帮我添加服务商和模型。密钥由我在 Studio 本机填写，不要在聊天里索取。",
		"en-US": "List `studioctl byok presets --json` and add my provider and models. I will enter credentials locally in Studio. Never request keys in chat.",
	}

	msgDoctorTitle  = model.LocalizedMessage{"zh-CN": "排查连接", "en-US": "Troubleshoot"}
	msgDoctorPrompt = model.LocalizedMessage{
		"zh-CN": "先解释本机看到的异常。`studioctl doctor --json` 会联网探测，先问我是否同意，再按结果帮我处理并验证。",
		"en-US": "Explain local warnings first. Ask before running the network probes in `studioctl doctor --json`, then help me fix and verify the connection.",
	}

	msgVerifyTitle  = model.LocalizedMessage{"zh-CN": "确认消息走了哪个账号", "en-US": "Verify which account replied"}
	msgVerifyPrompt = model.LocalizedMessage{
		"zh-CN": "用 `studioctl verify --host HOST --json` 查最近成功的主对话，用实际客户端替换 HOST。区分登录账号、实际执行账号和第三方线路，说明对应时间。",
		"en-US": "Run `studioctl verify --host HOST --json` for my actual client. Report when the last main chat succeeded and distinguish the signed-in account, serving account and third-party routes.",
	}

	msgAccountTitle  = model.LocalizedMessage{"zh-CN": "有额度却用不了", "en-US": "Investigate unused quota"}
	msgAccountPrompt = model.LocalizedMessage{
		"zh-CN": "从账号列表定位目标，用 `studioctl account check ACCOUNT --json` 检查实际账号，按需指定模型。核对授权、5 小时和周额度、排除名单与冷却，帮我处理原因。",
		"en-US": "Look up my account and substitute its ID in `studioctl account check ACCOUNT --json`. Check model access, authorization, both quota windows, exclusions and cooldowns. Help me resolve the cause.",
	}

	msgProxyTitle  = model.LocalizedMessage{"zh-CN": "给一个账号配代理", "en-US": "Set a proxy for one account"}
	msgProxyPrompt = model.LocalizedMessage{
		"zh-CN": "先核对目标账号和已有线路。帮我给这个账号单独配代理，使用 account proxy set 的 --test 选项，测试通过才保存。不要改全局代理或让我发送密码。",
		"en-US": "Check the account and its current route. Set a dedicated proxy with account proxy set and --test so failed verification preserves the old route. Leave global settings alone and never request passwords in chat.",
	}

	msgBrowserTitle  = model.LocalizedMessage{"zh-CN": "配多账号独立浏览器", "en-US": "Set up isolated browsers"}
	msgBrowserPrompt = model.LocalizedMessage{
		"zh-CN": "运行 `studioctl browser list --json` 和 `studioctl account list --json`，看看本机有哪些浏览器、可用代理端口（local_proxy_hints）和还没绑定的账号，再按代理地区给我一套配置方案（独立浏览器、代理、区域时区/语言、指纹和启动网址；我有现成目录就挂载不复制）。我确认后再动手配，配完核对一遍。",
		"en-US": "Run `studioctl browser list --json` and `studioctl account list --json` to check installed browsers, reachable proxy ports (local_proxy_hints), and unbound accounts. Propose a per-account setup plan (proxy, region timezone/locale, fingerprint, and startup URLs; mount existing folders without copying if I have them). Wait for my approval before applying, then verify.",
	}

	msgUsageTitle  = model.LocalizedMessage{"zh-CN": "查费用和响应速度", "en-US": "Review cost and latency"}
	msgUsagePrompt = model.LocalizedMessage{
		"zh-CN": "用 `studioctl usage --json` 查近七天的用量。找出费用高或响应慢的模型，注明样本数、缺失价格和估算范围。",
		"en-US": "Run `studioctl usage --json` for the last seven days. Identify costly or slow models. Include sample counts, missing prices and the scope of estimates.",
	}

	msgSessionsTitle  = model.LocalizedMessage{"zh-CN": "找回会话或换端续聊", "en-US": "Find or continue a conversation"}
	msgSessionsPrompt = model.LocalizedMessage{
		"zh-CN": "用 `studioctl session list --json` 帮我按标题或项目找会话。换端时先预览目标项目，等我确认再复制会话和附件，保留原件。",
		"en-US": "Use `studioctl session list --json` to find a conversation by title or project. Preview the destination and wait for approval before copying it with attachments. Keep the original.",
	}

	msgMaintenanceTitle  = model.LocalizedMessage{"zh-CN": "换机前检查备份", "en-US": "Check backups before migrating"}
	msgMaintenancePrompt = model.LocalizedMessage{
		"zh-CN": "用 `studioctl maintenance --json` 检查已有备份范围。先问我再读取同步目标预览差异。说明哪些数据需要另行迁移，不要执行同步或清理。",
		"en-US": "Use `studioctl maintenance --json` to check backup coverage. Ask before reading the sync target to preview differences. List what needs separate migration. Do not sync or delete anything.",
	}
)
