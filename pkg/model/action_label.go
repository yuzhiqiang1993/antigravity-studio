package model

import "strings"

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
	"ask_question":  "等待确认",
	"notify_user":   "生成回复",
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

// ResolveToolActionLabel 根据工具名解析全端统一动作文案，未知工具返回「调用工具」。
func ResolveToolActionLabel(toolName string) string {
	clean := strings.TrimSpace(strings.ToLower(toolName))
	if clean == "" {
		return "调用工具"
	}
	if label, ok := ToolActionLabels[clean]; ok {
		return label
	}
	if strings.HasPrefix(clean, "browser_") ||
		strings.Contains(clean, "playwright") ||
		strings.Contains(clean, "chrome-devtools") ||
		strings.Contains(clean, "puppeteer") {
		return "操作浏览器"
	}
	return "调用工具"
}

// IsAuxiliaryActionKind 判断是否为后台辅助任务动作。
func IsAuxiliaryActionKind(kind string) bool {
	switch strings.TrimSpace(strings.ToLower(kind)) {
	case "compression_task",
		"agent_monitoring",
		"agent_review",
		"web_search",
		"terminal_classifier",
		"title_generation",
		"chapter_title":
		return true
	default:
		return false
	}
}

// ResolveActionLabel 按阶段、动作类型与工具名解析全端一致的动作标签。
func ResolveActionLabel(flowPhase SessionFlowPhase, actionKind, toolCallName, actionTarget string) (kind, label, target string) {
	kind = strings.TrimSpace(actionKind)
	toolName := strings.TrimSpace(toolCallName)
	target = strings.TrimSpace(actionTarget)

	switch flowPhase {
	case PhaseFailed:
		return "", "请求失败", target
	case PhaseCancelled:
		return "", "已取消", target
	case PhaseInterrupted:
		return "", "连接中断", target
	case PhaseUnknown:
		return "", "状态未知", target
	}

	switch kind {
	case "compression_task":
		return kind, "上下文压缩", target
	case "agent_monitoring":
		if target == "" && toolName != "" {
			target = toolName
		}
		return kind, "安全审查", target
	case "agent_review":
		if target == "" && toolName != "" {
			target = toolName
		}
		return kind, "安全复审", target
	case "web_search":
		return kind, "联网搜索", target
	case "terminal_classifier":
		return kind, "终端检测", target
	case "title_generation":
		return kind, "生成标题", target
	case "chapter_title":
		return kind, "章节标题", target
	case "tool_call", "local_tool":
		if kind == "local_tool" && toolName == "" {
			toolName = "run_command"
		}
		label = ResolveToolActionLabel(toolName)
		if target == "" && label == "调用工具" && toolName != "" {
			target = toolName
		}
		return "tool_call", label, target
	}

	if toolName != "" {
		label = ResolveToolActionLabel(toolName)
		if target == "" && label == "调用工具" {
			target = toolName
		}
		return "tool_call", label, target
	}

	if flowPhase == PhaseCompleted || flowPhase == PhaseFinished {
		return "", "会话回复", target
	}

	switch kind {
	case "dispatching":
		return "dispatching", "分发请求", ""
	case "responding":
		return "responding", "生成回复", ""
	case "thinking":
		return "thinking", "模型思考", ""
	default:
		switch flowPhase {
		case PhaseDispatching:
			return "dispatching", "分发请求", ""
		case PhaseStreamingBack:
			return "responding", "生成回复", ""
		default:
			return "thinking", "模型思考", ""
		}
	}
}

// ResolveSessionActionLabel 解析在途会话节点对应的规范动作与展示对象。
func ResolveSessionActionLabel(sess *ActiveSessionNodeState) (kind, label, target string) {
	if sess == nil {
		return "thinking", "模型思考", ""
	}
	if strings.TrimSpace(sess.ActionKind) == "local_tool" && strings.TrimSpace(sess.ActionLabel) == "等待确认" {
		return "tool_call", "等待确认", strings.TrimSpace(sess.ActionTarget)
	}
	return ResolveActionLabel(sess.FlowPhase, sess.ActionKind, sess.ToolCallName, sess.ActionTarget)
}
