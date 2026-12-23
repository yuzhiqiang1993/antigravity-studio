package model

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

//go:embed action_labels.json
var actionLabelsJSON []byte

type actionText struct {
	ZH string `json:"zh"`
	EN string `json:"en"`
}

func (l actionText) forLanguage(english bool) string {
	return localizedActionText(english, l.ZH, l.EN)
}

// 只在初始化时展开同义工具名，运行期查一次表即可取得双语标签。
var actionLabels = loadActionLabels()

type actionDictionary struct {
	Tools     map[string]actionText
	Auxiliary map[string]actionText
	Phases    map[SessionFlowPhase]actionText
}

func loadActionLabels() actionDictionary {
	var source struct {
		Tools map[string][]struct {
			Names []string
			actionText
		}
		Auxiliary map[string]actionText
		Phases    map[SessionFlowPhase]actionText
	}
	if err := json.Unmarshal(actionLabelsJSON, &source); err != nil {
		panic(err)
	}
	tools := make(map[string]actionText)
	for _, groups := range source.Tools {
		for _, group := range groups {
			for _, name := range group.Names {
				if _, exists := tools[name]; exists {
					panic("重复的工具名称: " + name)
				}
				tools[name] = group.actionText
			}
		}
	}
	return actionDictionary{Tools: tools, Auxiliary: source.Auxiliary, Phases: source.Phases}
}

// ResolveToolActionLabelForLang 按语言解析全端统一工具调用动作文案。
func ResolveToolActionLabelForLang(toolName, lang string) string {
	label, _ := toolActionLabel(toolName, IsEnglishLanguage(lang))
	return label
}

func toolActionLabel(toolName string, english bool) (string, bool) {
	clean := strings.TrimSpace(strings.ToLower(toolName))
	if label, ok := actionLabels.Tools[clean]; ok {
		return label.forLanguage(english), true
	}
	if strings.HasPrefix(clean, "browser_") ||
		strings.Contains(clean, "playwright") ||
		strings.Contains(clean, "chrome-devtools") ||
		strings.Contains(clean, "puppeteer") {
		return actionLabels.Tools["open_browser_url"].forLanguage(english), true
	}
	return localizedActionText(english, "调用工具", "Tool Call"), false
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
	case PhaseFailed, PhaseCancelled, PhaseInterrupted, PhaseUnknown:
		return "", actionLabels.Phases[flowPhase].forLanguage(isEn), target
	}
	if text, ok := actionLabels.Auxiliary[kind]; ok {
		if (kind == "agent_monitoring" || kind == "agent_review") && target == "" {
			target = toolName
		}
		return kind, text.forLanguage(isEn), target
	}
	if kind == "background_task" {
		return kind, FormatBackgroundTaskLabelForLang(1, lang), target
	}
	if kind == "tool_call" || kind == "local_tool" || toolName != "" {
		if kind == "local_tool" && toolName == "" {
			toolName = "run_command"
		}
		text, known := toolActionLabel(toolName, isEn)
		if target == "" && !known {
			target = toolName
		}
		return "tool_call", text, target
	}
	if flowPhase == PhaseCompleted || flowPhase == PhaseFinished {
		return "", actionLabels.Phases[flowPhase].forLanguage(isEn), target
	}

	switch kind {
	case "waiting":
		return "waiting", actionLabels.Phases["WAITING"].forLanguage(isEn), ""
	case "retrying":
		return "retrying", actionLabels.Phases["RETRYING"].forLanguage(isEn), target
	case "dispatching":
		flowPhase = PhaseDispatching
	case "responding":
		flowPhase = PhaseStreamingBack
	case "thinking":
		flowPhase = PhaseThinking
	}
	switch flowPhase {
	case PhaseDispatching:
		return "dispatching", actionLabels.Phases[flowPhase].forLanguage(isEn), ""
	case PhaseStreamingBack:
		return "responding", actionLabels.Phases[flowPhase].forLanguage(isEn), ""
	default:
		return "thinking", actionLabels.Phases[PhaseThinking].forLanguage(isEn), ""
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
		return "thinking", actionLabels.Phases[PhaseThinking].forLanguage(isEn), ""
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
