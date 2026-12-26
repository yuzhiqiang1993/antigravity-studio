package auth

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgAuthFailed      = model.LocalizedMessage{"zh-CN": "授权失败", "en-US": "Authorization failed"}
	msgGoogleAuthError = model.LocalizedMessage{"zh-CN": "Google 返回错误：%s", "en-US": "Google returned an error: %s"}
	msgAuthRetry       = model.LocalizedMessage{"zh-CN": "关闭这个标签页，回到 Studio 重新授权。", "en-US": "Close this tab and try again in Studio."}
	msgAuthInvalid     = model.LocalizedMessage{"zh-CN": "授权校验未通过", "en-US": "Could not verify authorization"}
	msgAuthStale       = model.LocalizedMessage{
		"zh-CN": "授权链接可能已失效，或来自其他窗口。",
		"en-US": "The authorization link may have expired or come from another window.",
	}
	msgAuthIncomplete = model.LocalizedMessage{"zh-CN": "授权未完成", "en-US": "Authorization incomplete"}
	msgExchangeFailed = model.LocalizedMessage{"zh-CN": "未能从 Google 获取凭据：%s", "en-US": "Could not get credentials from Google: %s"}
	msgCheckProxy     = model.LocalizedMessage{
		"zh-CN": "检查系统代理或 Studio 的「设置 → 网络代理」后重新授权。也可以复制地址栏中的链接，粘贴到 Studio 里重试。",
		"en-US": "Check your system proxy or the proxy settings in Studio, then try again. You can also copy the URL from the address bar and paste it into Studio.",
	}
	msgAuthOK     = model.LocalizedMessage{"zh-CN": "授权成功", "en-US": "Authorization complete"}
	msgAuthLinked = model.LocalizedMessage{"zh-CN": "已关联 Google 账号，正在同步额度。", "en-US": "Your Google account is linked. Studio is syncing your quota."}
	msgAuthClose  = model.LocalizedMessage{"zh-CN": "可以关闭这个标签页，回到 Studio 继续使用。", "en-US": "You can close this tab and return to Studio."}
)
