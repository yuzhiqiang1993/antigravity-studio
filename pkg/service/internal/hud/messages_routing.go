package hud

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgOfficialDirect = model.LocalizedMessage{"zh-CN": "官方直连", "en-US": "Official Direct"}
	msgGatewayRelay   = model.LocalizedMessage{"zh-CN": "网关转发", "en-US": "Gateway Relay"}
	msgWeeklyBadge    = model.LocalizedMessage{"zh-CN": "周 %s", "en-US": "Wk %s"}

	msgReasonWeeklyReset = model.LocalizedMessage{
		"zh-CN": "按周额度重置时间优先分配给 %s",
		"en-US": "Prioritized by earliest weekly reset: %s",
	}
	msgReasonReuseBinding     = model.LocalizedMessage{"zh-CN": "沿用当前会话绑定账号：%s", "en-US": "Reused session account: %s"}
	msgReasonBindAccount      = model.LocalizedMessage{"zh-CN": "已为当前会话绑定账号：%s", "en-US": "Bound session account: %s"}
	msgReasonTemporaryAccount = model.LocalizedMessage{
		"zh-CN": "当前模型权限临时切号（保留原绑定）：%s",
		"en-US": "Temporary model-scoped account (binding preserved): %s",
	}
	msgReasonPrimaryHost   = model.LocalizedMessage{"zh-CN": "优先使用客户端登录账号：%s", "en-US": "Preferred client account: %s"}
	msgReasonRelayDisabled = model.LocalizedMessage{"zh-CN": "未开启账号轮换，直连宿主账号：%s", "en-US": "Relay off, using host account: %s"}
	msgReasonPoolDisabled  = model.LocalizedMessage{
		"zh-CN": "账号调度已关闭，使用宿主账号：%s",
		"en-US": "Scheduling off, using host account: %s",
	}
	msgReasonSingleAccount   = model.LocalizedMessage{"zh-CN": "单账号准入通过，使用账号：%s", "en-US": "Single account admitted: %s"}
	msgReasonFailover        = model.LocalizedMessage{"zh-CN": "主账号暂不可用，切至备用账号：%s", "en-US": "Primary unavailable, failed over to: %s"}
	msgReasonKeepBackup      = model.LocalizedMessage{"zh-CN": "继续使用当前接力备用账号：%s", "en-US": "Keeping backup relay account: %s"}
	msgReasonNextBackup      = model.LocalizedMessage{"zh-CN": "请求异常自动重试，切换至下一备用账号：%s", "en-US": "Retrying on next backup account: %s"}
	msgReasonPrimaryRestored = model.LocalizedMessage{
		"zh-CN": "主账号已恢复可用，切回宿主账号：%s",
		"en-US": "Primary restored, switched back to: %s",
	}
	msgReasonAuxiliary = model.LocalizedMessage{
		"zh-CN": "辅助轻量请求，免占绑定分配给 %s",
		"en-US": "Auxiliary task routed without binding: %s",
	}
	msgReasonInheritBinding    = model.LocalizedMessage{"zh-CN": "继承父会话绑定账号：%s", "en-US": "Inherited parent session account: %s"}
	msgReasonRoundRobin        = model.LocalizedMessage{"zh-CN": "按负载均衡分配给 %s", "en-US": "Routed via round robin: %s"}
	msgReasonRoundRobinRetry   = model.LocalizedMessage{"zh-CN": "遇到错误重试，按负载均衡分配给 %s", "en-US": "Retried via round robin: %s"}
	msgReasonLastGasp          = model.LocalizedMessage{"zh-CN": "全部账号冷却中，启用保底账号：%s", "en-US": "All accounts cooling down, fallback: %s"}
	msgReasonSoftBypass        = model.LocalizedMessage{"zh-CN": "断路器软放行试探：%s", "en-US": "Circuit breaker soft-bypass attempt: %s"}
	msgReasonEligibleCandidate = model.LocalizedMessage{"zh-CN": "按候选顺序分配给可用账号：%s", "en-US": "Fallback to eligible candidate: %s"}
	msgReasonSingleOrRelayOff  = model.LocalizedMessage{
		"zh-CN": "单账号或未开启轮换，使用 %s",
		"en-US": "Single account or relay off, using %s",
	}
	msgReasonSingleOrRelayOffNoTarget = model.LocalizedMessage{"zh-CN": "单账号或未开启轮换，使用 ", "en-US": "Single account or relay off"}
	msgReasonProvider                 = model.LocalizedMessage{"zh-CN": "已由网关转换并路由至服务商 %s", "en-US": "Converted and routed via provider %s"}
	msgReasonPoolRelay                = model.LocalizedMessage{"zh-CN": "已触发账号池接力，由 %s 承接本轮请求", "en-US": "Account pool relay active via %s"}
	msgReasonHandledBy                = model.LocalizedMessage{"zh-CN": "由账号 %s 承接本轮请求", "en-US": "Handled by account %s"}
	msgReasonRetriedOnce              = model.LocalizedMessage{"zh-CN": "%s（已重试 %d 次）", "en-US": "%s (retried %d time)"}
	msgReasonRetried                  = model.LocalizedMessage{"zh-CN": "%s（已重试 %d 次）", "en-US": "%s (retried %d times)"}
)
