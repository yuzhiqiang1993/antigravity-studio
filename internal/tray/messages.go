package tray

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgActiveSessions = model.LocalizedMessage{"zh-CN": "会话 %d", "en-US": "SES %d"}
	msgAvgLatency     = model.LocalizedMessage{"zh-CN": "耗时 %.2fs", "en-US": "LAT %.2fs"}
	msgHideWindow     = model.LocalizedMessage{"zh-CN": "隐藏主窗口", "en-US": "Hide main window"}
	msgLightweight    = model.LocalizedMessage{"zh-CN": "轻量模式", "en-US": "Lightweight mode"}
	msgOpenTray       = model.LocalizedMessage{"zh-CN": "打开托盘面板", "en-US": "Open tray panel"}
	msgOpenWindow     = model.LocalizedMessage{"zh-CN": "打开主窗口", "en-US": "Open main window"}
	msgQuit           = model.LocalizedMessage{"zh-CN": "退出 Antigravity Studio", "en-US": "Quit Antigravity Studio"}
	msgRateLimited    = model.LocalizedMessage{"zh-CN": "官方限流", "en-US": "Rate limited"}
	msgLowQuota       = model.LocalizedMessage{"zh-CN": "额度告急", "en-US": "Low quota"}
	msgStandby        = model.LocalizedMessage{"zh-CN": "待命中", "en-US": "Standby"}
	msgProxyNotReady  = model.LocalizedMessage{"zh-CN": "代理未就绪", "en-US": "Gateway not ready"}
	msgPoolCount      = model.LocalizedMessage{"zh-CN": "%s (%d 个账号)", "en-US": "%s (%d accounts)"}
	msgOneSession     = model.LocalizedMessage{"zh-CN": "1 个会话", "en-US": "1 session"}
	msgSessions       = model.LocalizedMessage{"zh-CN": "%d 个会话", "en-US": "%d sessions"}
	msgCooldown       = model.LocalizedMessage{"zh-CN": "429 冷却中", "en-US": "429 cooldown"}
	msgLatency        = model.LocalizedMessage{"zh-CN": "耗时 %.2fs", "en-US": "Latency %.2fs"}
)
