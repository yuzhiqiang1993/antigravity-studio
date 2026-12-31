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

var (
	msgToolCall = LocalizedMessage{
		"zh-CN": "调用工具",
		"en-US": "Tool Call",
		"zh-TW": "呼叫工具",
		"ja":    "ツール呼び出し",
		"ko":    "도구 호출",
		"es":    "Llamada a herramienta",
		"pt-BR": "Chamada de ferramenta",
		"id":    "Panggilan alat",
		"vi":    "Gọi công cụ",
		"ru":    "Вызов инструмента",
	}
	msgBackgroundTask = LocalizedMessage{
		"zh-CN": "后台任务",
		"en-US": "Background Task",
		"zh-TW": "背景工作",
		"ja":    "バックグラウンドタスク",
		"ko":    "백그라운드 작업",
		"es":    "Tarea en segundo plano",
		"pt-BR": "Tarefa em segundo plano",
		"id":    "Tugas latar belakang",
		"vi":    "Tác vụ nền",
		"ru":    "Фоновая задача",
	}
	msgBackgroundTasks = PluralMessage{
		"zh-CN": {Other: "%d 后台任务"},
		"en-US": {One: "%d Background Task", Other: "%d Background Tasks"},
		"zh-TW": {Other: "%d 個背景工作"},
		"ja":    {Other: "%d 件のバックグラウンドタスク"},
		"ko":    {Other: "백그라운드 작업 %d개"},
		"es":    {One: "%d tarea en segundo plano", Other: "%d tareas en segundo plano"},
		"pt-BR": {One: "%d tarefa em segundo plano", Other: "%d tarefas em segundo plano"},
		"id":    {Other: "%d tugas latar belakang"},
		"vi":    {Other: "%d tác vụ nền"},
		"ru":    {One: "%d фоновая задача", Few: "%d фоновые задачи", Other: "%d фоновых задач"},
	}
)

// 只在初始化时展开同义工具名，运行期查一次表即可取得本地化标签。
var actionLabels = loadActionLabels()

type actionDictionary struct {
	Tools     map[string]LocalizedMessage
	Auxiliary map[string]LocalizedMessage
	Phases    map[SessionFlowPhase]LocalizedMessage
}

func loadActionLabels() actionDictionary {
	var source struct {
		Tools map[string][]struct {
			Names  []string
			Labels LocalizedMessage
		}
		Auxiliary map[string]LocalizedMessage
		Phases    map[SessionFlowPhase]LocalizedMessage
	}
	if err := json.Unmarshal(actionLabelsJSON, &source); err != nil {
		panic(err)
	}
	tools := make(map[string]LocalizedMessage)
	for _, groups := range source.Tools {
		for _, group := range groups {
			for _, name := range group.Names {
				if _, exists := tools[name]; exists {
					panic("重复的工具名称: " + name)
				}
				tools[name] = group.Labels
			}
		}
	}
	return actionDictionary{Tools: tools, Auxiliary: source.Auxiliary, Phases: source.Phases}
}

// ResolveToolActionLabelForLang 按语言解析全端统一工具调用动作文案。
func ResolveToolActionLabelForLang(toolName, lang string) string {
	label, _ := toolActionLabel(toolName, lang)
	return label
}

func toolActionLabel(toolName, lang string) (string, bool) {
	clean := strings.TrimSpace(strings.ToLower(toolName))
	if label, ok := actionLabels.Tools[clean]; ok {
		return label.Text(lang), true
	}
	if strings.HasPrefix(clean, "browser_") ||
		strings.Contains(clean, "playwright") ||
		strings.Contains(clean, "chrome-devtools") ||
		strings.Contains(clean, "puppeteer") {
		return actionLabels.Tools["open_browser_url"].Text(lang), true
	}
	return msgToolCall.Text(lang), false
}

// IsAuxiliaryCompressionState 判断是否为辅助压缩状态。复审动作不在此列。
func IsAuxiliaryCompressionState(state string) bool {
	switch state {
	case "prompt_optimize",
		"prompt_prediction",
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
	return ResolveActionLabelForLang(flowPhase, actionKind, toolCallName, actionTarget, LanguageChinese)
}

// FormatBackgroundTaskLabelForLang 按语言与后台任务数量格式化统一动作标签。
func FormatBackgroundTaskLabelForLang(count int, lang string) string {
	if count > 1 {
		return fmt.Sprintf(msgBackgroundTasks.Text(lang, count), count)
	}
	return msgBackgroundTask.Text(lang)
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
	kind = strings.TrimSpace(actionKind)
	toolName := strings.TrimSpace(toolCallName)
	target = strings.TrimSpace(actionTarget)

	switch flowPhase {
	case PhaseFailed, PhaseCancelled, PhaseInterrupted, PhaseUnknown:
		return "", actionLabels.Phases[flowPhase].Text(lang), target
	}
	if text, ok := actionLabels.Auxiliary[kind]; ok {
		if (kind == "agent_monitoring" || kind == "agent_review") && target == "" {
			target = toolName
		}
		return kind, text.Text(lang), target
	}
	if kind == "background_task" {
		return kind, FormatBackgroundTaskLabelForLang(1, lang), target
	}
	if kind == "tool_call" || kind == "local_tool" || toolName != "" {
		if kind == "local_tool" && toolName == "" {
			toolName = "run_command"
		}
		text, known := toolActionLabel(toolName, lang)
		if target == "" && !known {
			target = toolName
		}
		return "tool_call", text, target
	}
	if flowPhase == PhaseCompleted || flowPhase == PhaseFinished {
		return "", actionLabels.Phases[flowPhase].Text(lang), target
	}

	switch kind {
	case "waiting":
		return "waiting", actionLabels.Phases["WAITING"].Text(lang), ""
	case "retrying":
		return "retrying", actionLabels.Phases["RETRYING"].Text(lang), target
	case "dispatching":
		flowPhase = PhaseDispatching
	case "responding":
		flowPhase = PhaseStreamingBack
	case "thinking":
		flowPhase = PhaseThinking
	}
	switch flowPhase {
	case PhaseDispatching:
		return "dispatching", actionLabels.Phases[flowPhase].Text(lang), ""
	case PhaseStreamingBack:
		return "responding", actionLabels.Phases[flowPhase].Text(lang), ""
	default:
		return "thinking", actionLabels.Phases[PhaseThinking].Text(lang), ""
	}
}

// ResolveSessionActionLabel 解析在途会话节点对应的规范动作与展示对象（默认中文）。
func ResolveSessionActionLabel(sess *ActiveSessionNodeState) (kind, label, target string) {
	return ResolveSessionActionLabelForLang(sess, LanguageChinese)
}

// ResolveSessionActionLabelForLang 按指定语言解析在途会话节点对应的规范动作与展示对象。
func ResolveSessionActionLabelForLang(sess *ActiveSessionNodeState, lang string) (kind, label, target string) {
	if sess == nil {
		return "thinking", actionLabels.Phases[PhaseThinking].Text(lang), ""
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
	if actionKind == "wait_confirm" {
		return "wait_confirm", actionLabels.Tools["ask_question"].Text(lang), strings.TrimSpace(sess.ActionTarget)
	}
	if actionKind == "local_tool" && rawLabel != "" {
		wait := actionLabels.Tools["ask_question"]
		for _, label := range wait {
			if rawLabel == label {
				return "wait_confirm", wait.Text(lang), strings.TrimSpace(sess.ActionTarget)
			}
		}
	}
	return ResolveActionLabelForLang(sess.FlowPhase, sess.ActionKind, sess.ToolCallName, sess.ActionTarget, lang)
}
