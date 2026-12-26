package hud

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgUnsupportedBridgeAction = model.LocalizedMessage{"zh-CN": "不支持的 Bridge 操作 %q", "en-US": "Unsupported bridge action %q"}
	msgInvalidConversationID   = model.LocalizedMessage{"zh-CN": "会话 ID 格式非法", "en-US": "Invalid conversation ID"}
	msgOptimizeModelMismatch   = model.LocalizedMessage{
		"zh-CN": "请求的模型与设置中的提示词优化模型不一致，请刷新后重试",
		"en-US": "The requested model differs from the saved optimization model; refresh and retry",
	}
	msgConfigStoreNotReady = model.LocalizedMessage{"zh-CN": "配置存储未初始化", "en-US": "Configuration store is not initialized"}

	msgNewChat       = model.LocalizedMessage{"zh-CN": "新会话", "en-US": "New Chat"}
	msgLiveSync      = model.LocalizedMessage{"zh-CN": "实时同步", "en-US": "Live Sync"}
	msgLocalHistory  = model.LocalizedMessage{"zh-CN": "本地记录", "en-US": "Local History"}
	msgLocalEstimate = model.LocalizedMessage{"zh-CN": "本地估算", "en-US": "Local Estimate"}
	msgGatewayLive   = model.LocalizedMessage{"zh-CN": "网关实时", "en-US": "Gateway Live"}

	msgRateLimited     = model.LocalizedMessage{"zh-CN": "请求触发限流 (429)", "en-US": "Rate limited (429)"}
	msgContextOverflow = model.LocalizedMessage{"zh-CN": "输入超出模型上下文物理上限", "en-US": "Input exceeds model context limit"}
	msgQuotaExhausted  = model.LocalizedMessage{"zh-CN": "当前账号配额已耗尽", "en-US": "Current account quota exhausted"}
	msgAuthError       = model.LocalizedMessage{
		"zh-CN": "上游鉴权失败，请检查账号凭据",
		"en-US": "Upstream authentication failed, check credentials",
	}
	msgUpstreamUnavailable = model.LocalizedMessage{
		"zh-CN": "上游服务暂时过载或不可用",
		"en-US": "Upstream service overloaded or unavailable",
	}
	msgNetworkError     = model.LocalizedMessage{"zh-CN": "上游网络连接或响应超时", "en-US": "Upstream network error or response timeout"}
	msgRequestCanceled  = model.LocalizedMessage{"zh-CN": "当前请求已被取消", "en-US": "Request canceled"}
	msgRequestErrorCode = model.LocalizedMessage{"zh-CN": "请求异常 (%d)", "en-US": "Request error (%d)"}

	msgSubagent           = model.LocalizedMessage{"zh-CN": "子代理", "en-US": "Subagent"}
	msgSubagentRunning    = model.LocalizedMessage{"zh-CN": "运行中", "en-US": "Running"}
	msgSubagentWaiting    = model.LocalizedMessage{"zh-CN": "等待响应", "en-US": "Waiting"}
	msgSubagentTerminated = model.LocalizedMessage{"zh-CN": "已终止", "en-US": "Terminated"}
	msgSubagentDone       = model.LocalizedMessage{"zh-CN": "待命 / 已完成", "en-US": "Standby / Done"}

	msgSubagentRateLimited     = model.LocalizedMessage{"zh-CN": "限流 (429)", "en-US": "Rate Limited (429)"}
	msgSubagentQuotaExhausted  = model.LocalizedMessage{"zh-CN": "配额耗尽", "en-US": "Quota Exhausted"}
	msgSubagentContextOverflow = model.LocalizedMessage{"zh-CN": "上下文超限", "en-US": "Context Limit"}
	msgSubagentAuthError       = model.LocalizedMessage{"zh-CN": "鉴权失败", "en-US": "Auth Failed"}
	msgSubagentUpstreamBusy    = model.LocalizedMessage{"zh-CN": "上游繁忙", "en-US": "Upstream Busy"}
	msgSubagentNetworkError    = model.LocalizedMessage{"zh-CN": "网络中断", "en-US": "Network Error"}
	msgSubagentCanceled        = model.LocalizedMessage{"zh-CN": "已取消", "en-US": "Canceled"}
	msgSubagentRequestError    = model.LocalizedMessage{"zh-CN": "请求异常", "en-US": "Request Error"}
	msgSubagentRunError        = model.LocalizedMessage{"zh-CN": "运行异常", "en-US": "Run Error"}

	msgFileActionsDisabled    = model.LocalizedMessage{"zh-CN": "聊天文件快捷菜单已关闭", "en-US": "Chat file actions are disabled"}
	msgInvalidFilePath        = model.LocalizedMessage{"zh-CN": "无效的本地文件路径", "en-US": "Invalid local file path"}
	msgFolder                 = model.LocalizedMessage{"zh-CN": "文件夹", "en-US": "Folder"}
	msgFileExplorer           = model.LocalizedMessage{"zh-CN": "文件资源管理器", "en-US": "File Explorer"}
	msgFileManager            = model.LocalizedMessage{"zh-CN": "文件管理器", "en-US": "File Manager"}
	msgOpenExecutableManually = model.LocalizedMessage{
		"zh-CN": "安全保护：可执行文件请通过文件管理器手动打开",
		"en-US": "Protected: open executable files manually from your file manager",
	}
	msgNoFilesToCopy         = model.LocalizedMessage{"zh-CN": "没有可复制的本地文件", "en-US": "No valid local files to copy"}
	msgCopyFilesFailed       = model.LocalizedMessage{"zh-CN": "批量复制文件失败: %s", "en-US": "Failed to copy files: %s"}
	msgFilesCopied           = model.LocalizedMessage{"zh-CN": "已复制 %d 个文件，可直接粘贴", "en-US": "Copied %d files to clipboard"}
	msgCopyPathFailed        = model.LocalizedMessage{"zh-CN": "复制路径失败: %s", "en-US": "Failed to copy path: %s"}
	msgPathCopied            = model.LocalizedMessage{"zh-CN": "已复制路径", "en-US": "Copied path"}
	msgFileNotFound          = model.LocalizedMessage{"zh-CN": "找不到本地文件: %s", "en-US": "File not found: %s"}
	msgUnsupportedFileAction = model.LocalizedMessage{"zh-CN": "不支持的文件操作: %s", "en-US": "Unsupported file action: %s"}

	msgRevealFailed     = model.LocalizedMessage{"zh-CN": "打开文件管理器失败: %s", "en-US": "Failed to reveal file: %s"}
	msgFileRevealed     = model.LocalizedMessage{"zh-CN": "已在%s中显示", "en-US": "Revealed in %s"}
	msgExecutionBlocked = model.LocalizedMessage{"zh-CN": "出于安全考虑已拦截直接运行", "en-US": "Blocked direct execution for safety"}
	msgRevealedInstead  = model.LocalizedMessage{
		"zh-CN": "安全保护：未直接运行，已在%s中定位",
		"en-US": "Safety guard: revealed in %s instead of executing",
	}
	msgAppNotAllowed = model.LocalizedMessage{
		"zh-CN": "所选打开方式不在本机关联应用列表中",
		"en-US": "Selected app is not an authorized handler for this file",
	}
	msgOpenFailed        = model.LocalizedMessage{"zh-CN": "打开失败: %s", "en-US": "Failed to open: %s"}
	msgOpenedInApp       = model.LocalizedMessage{"zh-CN": "已在 %s 中打开", "en-US": "Opened in %s"}
	msgOpenFileFailed    = model.LocalizedMessage{"zh-CN": "打开文件失败: %s", "en-US": "Failed to open file: %s"}
	msgFileOpened        = model.LocalizedMessage{"zh-CN": "已打开: %s", "en-US": "Opened: %s"}
	msgCopyFileFailed    = model.LocalizedMessage{"zh-CN": "复制文件失败: %s", "en-US": "Failed to copy file: %s"}
	msgFileCopied        = model.LocalizedMessage{"zh-CN": "已复制文件，可直接粘贴", "en-US": "Copied file to clipboard"}
	msgReadContentFailed = model.LocalizedMessage{"zh-CN": "读取文件内容失败: %s", "en-US": "Failed to read file: %s"}
	msgCopyContentFailed = model.LocalizedMessage{"zh-CN": "复制文件内容失败: %s", "en-US": "Failed to copy content: %s"}
	msgContentCopied     = model.LocalizedMessage{"zh-CN": "已复制文件内容", "en-US": "Copied file content"}

	msgSaveAs          = model.LocalizedMessage{"zh-CN": "另存为...", "en-US": "Save As..."}
	msgSaveAsBusy      = model.LocalizedMessage{"zh-CN": "已有另存为窗口正在打开", "en-US": "A Save As dialog is already open"}
	msgSaveAsFailed    = model.LocalizedMessage{"zh-CN": "另存为失败: %s", "en-US": "Save As failed: %s"}
	msgSaveAsCanceled  = model.LocalizedMessage{"zh-CN": "已取消另存为", "en-US": "Save As cancelled"}
	msgSameDestination = model.LocalizedMessage{"zh-CN": "目标与原文件相同，无需重复保存", "en-US": "Destination matches source file"}
	msgSaveFileFailed  = model.LocalizedMessage{"zh-CN": "保存文件失败: %s", "en-US": "Failed to save file: %s"}
	msgSavedAs         = model.LocalizedMessage{"zh-CN": "已另存为: %s", "en-US": "Saved as: %s"}
)
