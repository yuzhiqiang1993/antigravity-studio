package model

import (
	"fmt"
	"strconv"
	"strings"
)

// ToolActionLabels 维护全链路统一的工具调用中文动作标签（与前端 actionLabels.ts 严格同源）。
var ToolActionLabels = map[string]string{
	// 文件查看
	"view_file":         "查看文件",
	"read_file":         "查看文件",
	"read_resource":     "查看文件",
	"view_file_outline": "查看文件",
	"view_code_item":    "查看文件",
	"read_notebook":     "查看文件",
	// 文件创建
	"write_to_file": "创建文件",
	"write_file":    "创建文件",
	"create_file":   "创建文件",
	// 文件编辑
	"replace_file_content":       "编辑文件",
	"multi_replace_file_content": "编辑文件",
	"edit_file":                  "编辑文件",
	"modify_file":                "编辑文件",
	"notebook_edit":              "编辑文件",
	// 文件删除
	"delete_file": "删除文件",
	"remove_file": "删除文件",
	// 命令与终端
	"run_command":        "执行命令",
	"bash":               "执行命令",
	"execute_command":    "执行命令",
	"run_shell_command":  "执行命令",
	"command_status":     "查看终端",
	"send_command_input": "查看终端",
	"read_terminal":      "查看终端",
	"manage_task":        "查看终端",
	// 代码与文件检索
	"grep_search":  "检索文件",
	"find_by_name": "检索文件",
	"list_dir":     "检索文件",
	"glob":         "检索文件",
	"ripgrep":      "检索文件",
	"search_code":  "检索文件",
	// 联网与网页
	"search_web":       "联网搜索",
	"web_search":       "联网搜索",
	"read_url_content": "读取网页",
	"fetch_url":        "读取网页",
	"web_fetch":        "读取网页",
	// 浏览器交互
	"open_browser_url":           "操作浏览器",
	"read_browser_page":          "操作浏览器",
	"click_browser_pixel":        "操作浏览器",
	"capture_browser_screenshot": "操作浏览器",
	"browser_subagent":           "操作浏览器",
	// 规划与用户交互
	"task_boundary": "规划任务",
	"todo_write":    "规划任务",
	"update_task":   "规划任务",
	"schedule":      "规划任务",
	"ask_question":   "等待确认",
	"notify_user":    "生成回复",
	"generate_image": "生成图片",
	// 子代理与蜂群协作（精细分类）
	"invoke_subagent":  "唤起子代理",
	"agent":            "唤起子代理",
	"task":             "唤起子代理",
	"manage_subagents": "管理子代理",
	"define_subagent":  "定义子代理",
	"send_message":     "发送消息",
	"post_message":     "发送消息",
	"swarm":            "蜂群调度",
	"read_board":       "读取看板",
	"swarm_wait":       "等待协作",
}

// ToolActionLabelsEN 维护全链路统一的工具调用英文动作标签（与 frontend/src/utils/actionLabels.ts 严格同源）。
var ToolActionLabelsEN = map[string]string{
	// 文件查看
	"view_file":         "View File",
	"read_file":         "View File",
	"read_resource":     "View File",
	"view_file_outline": "View File",
	"view_code_item":    "View File",
	"read_notebook":     "View File",
	// 文件创建
	"write_to_file": "Create File",
	"write_file":    "Create File",
	"create_file":   "Create File",
	// 文件编辑
	"replace_file_content":       "Edit File",
	"multi_replace_file_content": "Edit File",
	"edit_file":                  "Edit File",
	"modify_file":                "Edit File",
	"notebook_edit":              "Edit File",
	// 文件删除
	"delete_file": "Delete File",
	"remove_file": "Delete File",
	// 命令与终端
	"run_command":        "Run Command",
	"bash":               "Run Command",
	"execute_command":    "Run Command",
	"run_shell_command":  "Run Command",
	"command_status":     "Check Terminal",
	"send_command_input": "Check Terminal",
	"read_terminal":      "Check Terminal",
	"manage_task":        "Check Terminal",
	// 代码与文件检索
	"grep_search":  "Search Files",
	"find_by_name": "Search Files",
	"list_dir":     "Search Files",
	"glob":         "Search Files",
	"ripgrep":      "Search Files",
	"search_code":  "Search Files",
	// 联网与网页
	"search_web":       "Web Search",
	"web_search":       "Web Search",
	"read_url_content": "Fetch Page",
	"fetch_url":        "Fetch Page",
	"web_fetch":        "Fetch Page",
	// 浏览器交互
	"open_browser_url":           "Browser Action",
	"read_browser_page":          "Browser Action",
	"click_browser_pixel":        "Browser Action",
	"capture_browser_screenshot": "Browser Action",
	"browser_subagent":           "Browser Action",
	// 规划与用户交互
	"task_boundary": "Plan Task",
	"todo_write":    "Plan Task",
	"update_task":   "Plan Task",
	"schedule":      "Plan Task",
	"ask_question":   "Wait Confirm",
	"notify_user":    "Replying",
	"generate_image": "Generate Image",
	// 子代理与蜂群协作
	"invoke_subagent":  "Invoke Subagent",
	"agent":            "Invoke Subagent",
	"task":             "Invoke Subagent",
	"manage_subagents": "Manage Subagents",
	"define_subagent":  "Define Subagent",
	"send_message":     "Send Message",
	"post_message":     "Send Message",
	"swarm":            "Swarm Dispatch",
	"read_board":       "Read Board",
	"swarm_wait":       "Wait Collaboration",
}

// ResolveToolActionLabelForLang 按语言解析全端统一工具调用动作文案。
func ResolveToolActionLabelForLang(toolName, lang string) string {
	isEn := IsEnglishLanguage(lang)
	clean := strings.TrimSpace(strings.ToLower(toolName))
	if clean == "" {
		if isEn {
			return "Tool Call"
		}
		return "调用工具"
	}
	if isEn {
		if label, ok := ToolActionLabelsEN[clean]; ok {
			return label
		}
	} else if label, ok := ToolActionLabels[clean]; ok {
		return label
	}
	if strings.HasPrefix(clean, "browser_") ||
		strings.Contains(clean, "playwright") ||
		strings.Contains(clean, "chrome-devtools") ||
		strings.Contains(clean, "puppeteer") {
		if isEn {
			return "Browser Action"
		}
		return "操作浏览器"
	}
	if isEn {
		return "Tool Call"
	}
	return "调用工具"
}

// IsAuxiliaryCompressionState 判断是否为辅助压缩状态。复审动作不在此列。
func IsAuxiliaryCompressionState(state string) bool {
	switch state {
	case "prompt_optimize",
		"compression_task",
		"agent_monitoring",
		"web_search",
		"terminal_classifier",
		"title_generation",
		"chapter_title":
		return true
	default:
		return false
	}
}

// IsAuxiliaryActionKind 判断是否为后台辅助任务动作。
func IsAuxiliaryActionKind(kind string) bool {
	normalized := strings.ToLower(strings.TrimSpace(kind))
	return normalized == "agent_review" || IsAuxiliaryCompressionState(normalized)
}

// ResolveActionLabel 按阶段、动作类型与工具名解析全端一致的动作标签（默认中文）。
func ResolveActionLabel(flowPhase SessionFlowPhase, actionKind, toolCallName, actionTarget string) (kind, label, target string) {
	return ResolveActionLabelForLang(flowPhase, actionKind, toolCallName, actionTarget, "zh-CN")
}

func localizedActionText(isEn bool, zh, en string) string {
	if isEn {
		return en
	}
	return zh
}

// FormatBackgroundTaskLabelForLang 按语言与后台任务数量格式化统一动作标签。
func FormatBackgroundTaskLabelForLang(count int, lang string) string {
	isEn := IsEnglishLanguage(lang)
	if count > 1 {
		if isEn {
			return fmt.Sprintf("%d Background Tasks", count)
		}
		return fmt.Sprintf("%d 后台任务", count)
	}
	return localizedActionText(isEn, "后台任务", "Background Task")
}

func parseBackgroundTaskCountFromLabel(raw string) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0
	}
	head, _, found := strings.Cut(trimmed, " ")
	if !found || head == "" {
		return 0
	}
	n, err := strconv.Atoi(head)
	if err != nil || n <= 1 {
		return 0
	}
	return n
}

// ResolveActionLabelForLang 按指定语言、阶段、动作类型与工具名解析全端一致的动作标签。
func ResolveActionLabelForLang(flowPhase SessionFlowPhase, actionKind, toolCallName, actionTarget, lang string) (kind, label, target string) {
	isEn := IsEnglishLanguage(lang)
	kind = strings.TrimSpace(actionKind)
	toolName := strings.TrimSpace(toolCallName)
	target = strings.TrimSpace(actionTarget)

	switch flowPhase {
	case PhaseFailed:
		return "", localizedActionText(isEn, "请求失败", "Failed"), target
	case PhaseCancelled:
		return "", localizedActionText(isEn, "已取消", "Cancelled"), target
	case PhaseInterrupted:
		return "", localizedActionText(isEn, "连接中断", "Interrupted"), target
	case PhaseUnknown:
		return "", localizedActionText(isEn, "状态未知", "Unknown"), target
	}

	switch kind {
	case "prompt_optimize":
		return kind, localizedActionText(isEn, "提示词优化", "Prompt Optimization"), target
	case "image_generation":
		return kind, localizedActionText(isEn, "图像生成", "Image Generation"), target
	case "compression_task":
		return kind, localizedActionText(isEn, "上下文压缩", "Context Compression"), target
	case "agent_monitoring":
		if target == "" && toolName != "" {
			target = toolName
		}
		return kind, localizedActionText(isEn, "安全审查", "Safety Review"), target
	case "agent_review":
		if target == "" && toolName != "" {
			target = toolName
		}
		return kind, localizedActionText(isEn, "安全复审", "Safety Re-review"), target
	case "web_search":
		return kind, localizedActionText(isEn, "联网搜索", "Web Search"), target
	case "terminal_classifier":
		return kind, localizedActionText(isEn, "终端检测", "Terminal Check"), target
	case "title_generation":
		return kind, localizedActionText(isEn, "生成标题", "Session Title"), target
	case "chapter_title":
		return kind, localizedActionText(isEn, "章节标题", "Chapter Title"), target
	case "background_task":
		return kind, FormatBackgroundTaskLabelForLang(1, lang), target
	case "tool_call", "local_tool":
		if kind == "local_tool" && toolName == "" {
			toolName = "run_command"
		}
		label = ResolveToolActionLabelForLang(toolName, lang)
		if target == "" && (label == "调用工具" || label == "Tool Call") && toolName != "" {
			target = toolName
		}
		return "tool_call", label, target
	}

	if toolName != "" {
		label = ResolveToolActionLabelForLang(toolName, lang)
		if target == "" && (label == "调用工具" || label == "Tool Call") {
			target = toolName
		}
		return "tool_call", label, target
	}

	if flowPhase == PhaseCompleted || flowPhase == PhaseFinished {
		return "", localizedActionText(isEn, "会话回复", "Chat Reply"), target
	}

	switch kind {
	case "dispatching":
		return "dispatching", localizedActionText(isEn, "分发请求", "Dispatching"), ""
	case "responding":
		return "responding", localizedActionText(isEn, "生成回复", "Replying"), ""
	case "thinking":
		return "thinking", localizedActionText(isEn, "模型思考", "Thinking"), ""
	default:
		switch flowPhase {
		case PhaseDispatching:
			return "dispatching", localizedActionText(isEn, "分发请求", "Dispatching"), ""
		case PhaseStreamingBack:
			return "responding", localizedActionText(isEn, "生成回复", "Replying"), ""
		default:
			return "thinking", localizedActionText(isEn, "模型思考", "Thinking"), ""
		}
	}
}

// ResolveSessionActionLabel 解析在途会话节点对应的规范动作与展示对象（默认中文）。
func ResolveSessionActionLabel(sess *ActiveSessionNodeState) (kind, label, target string) {
	return ResolveSessionActionLabelForLang(sess, "zh-CN")
}

// ResolveSessionActionLabelForLang 按指定语言解析在途会话节点对应的规范动作与展示对象。
func ResolveSessionActionLabelForLang(sess *ActiveSessionNodeState, lang string) (kind, label, target string) {
	isEn := IsEnglishLanguage(lang)
	if sess == nil {
		return "thinking", localizedActionText(isEn, "模型思考", "Thinking"), ""
	}
	rawLabel := strings.TrimSpace(sess.ActionLabel)
	actionKind := strings.TrimSpace(sess.ActionKind)
	if actionKind == "background_task" {
		count := sess.BackgroundTaskCount
		if count <= 1 {
			if parsed := parseBackgroundTaskCountFromLabel(rawLabel); parsed > 1 {
				count = parsed
			}
		}
		return "background_task", FormatBackgroundTaskLabelForLang(count, lang), strings.TrimSpace(sess.ActionTarget)
	}
	if actionKind == "local_tool" && (rawLabel == "等待确认" || rawLabel == "Wait Confirm") {
		return "tool_call", localizedActionText(isEn, "等待确认", "Wait Confirm"), strings.TrimSpace(sess.ActionTarget)
	}
	return ResolveActionLabelForLang(sess.FlowPhase, sess.ActionKind, sess.ToolCallName, sess.ActionTarget, lang)
}
