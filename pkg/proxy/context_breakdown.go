package proxy

import (
	"encoding/json"
	"math"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ContextWeights 保存请求体中各上下文分类的原始字节/字符权重
type ContextWeights struct {
	SystemPromptLen int64
	ToolsLen        int64
	MessagesLen     int64
	McpLen          int64
	SkillsLen       int64
}

func (w ContextWeights) TotalLen() int64 {
	return w.SystemPromptLen + w.ToolsLen + w.MessagesLen + w.McpLen + w.SkillsLen
}

// AnalyzeRequestContextWeights 提取入站 JSON 请求体中五大上下文分类的字符长度权重。
// 用于将上游返回的 promptTokenCount (ContextTokens) 精确按比例拆分为系统提示词、工具及子智能体、对话消息、连接器及MCP、技能。
func AnalyzeRequestContextWeights(bodyBytes []byte) ContextWeights {
	var weights ContextWeights
	if len(bodyBytes) == 0 {
		return weights
	}

	var root map[string]any
	if err := json.Unmarshal(bodyBytes, &root); err != nil || root == nil {
		return weights
	}

	payload := root
	if inner, ok := root["request"].(map[string]any); ok && inner != nil {
		payload = inner
	}

	// 1. 解析系统指令（分离 <skills> 与 <mcp_servers> 段）
	sysText := extractSystemInstructionText(payload, root)
	if sysText != "" {
		skillsLen := extractTaggedBlockLength(sysText, "<skills>", "</skills>")
		mcpPromptLen := extractTaggedBlockLength(sysText, "<mcp_servers>", "</mcp_servers>")
		remaining := int64(len(sysText)) - skillsLen - mcpPromptLen
		if remaining < 0 {
			remaining = 0
		}
		weights.SystemPromptLen += remaining
		weights.SkillsLen += skillsLen
		weights.McpLen += mcpPromptLen
	}

	// 2. 解析工具定义（区分 MCP 工具与内置/子智能体工具）
	toolsArr := firstArrayAny(payload["tools"], root["tools"])
	for _, t := range toolsArr {
		if m, ok := t.(map[string]any); ok {
			if decls, ok := m["functionDeclarations"].([]any); ok {
				for _, d := range decls {
					b, err := json.Marshal(d)
					if err != nil {
						continue
					}
					itemLen := int64(len(b))
					if isMCPToolDefinition(d) {
						weights.McpLen += itemLen
					} else {
						weights.ToolsLen += itemLen
					}
				}
				continue
			}
		}
		b, err := json.Marshal(t)
		if err != nil {
			continue
		}
		itemLen := int64(len(b))
		if isMCPToolDefinition(t) {
			weights.McpLen += itemLen
		} else {
			weights.ToolsLen += itemLen
		}
	}

	// 3. 解析对话消息体（contents / messages / input）
	msgRaw := firstNonNil(payload["contents"], root["contents"], payload["messages"], root["messages"], payload["input"], root["input"])
	if msgRaw != nil {
		if b, err := json.Marshal(msgRaw); err == nil {
			weights.MessagesLen += int64(len(b))
		}
	}

	return weights
}

// BuildContextBreakdown 基于权重（若可用）或 Antigravity 标准基线构建完整的 ContextBreakdown 结构体。
func BuildContextBreakdown(weights ContextWeights, contextTokens int64, contextLimit int64) *model.ContextBreakdown {
	if contextTokens <= 0 {
		return nil
	}
	if contextLimit <= 0 {
		contextLimit = 300_000
	}

	var sysTok, toolsTok, msgTok, mcpTok, skillsTok int64

	if totalLen := weights.TotalLen(); totalLen > 0 {
		sysTok = int64(math.Round(float64(contextTokens) * float64(weights.SystemPromptLen) / float64(totalLen)))
		toolsTok = int64(math.Round(float64(contextTokens) * float64(weights.ToolsLen) / float64(totalLen)))
		mcpTok = int64(math.Round(float64(contextTokens) * float64(weights.McpLen) / float64(totalLen)))
		skillsTok = int64(math.Round(float64(contextTokens) * float64(weights.SkillsLen) / float64(totalLen)))
		msgTok = contextTokens - sysTok - toolsTok - mcpTok - skillsTok
		if msgTok < 0 {
			msgTok = 0
		}
	} else {
		// 校准基线（对齐 Antigravity 300K 默认系统上下文开销）
		const (
			baseSys    = 10500.0
			baseTools  = 37200.0
			baseSkills = 3600.0
			baseMcp    = 600.0
			baseFixed  = baseSys + baseTools + baseSkills + baseMcp // 51900
		)
		if float64(contextTokens) >= baseFixed {
			sysTok = int64(baseSys)
			toolsTok = int64(baseTools)
			skillsTok = int64(baseSkills)
			mcpTok = int64(baseMcp)
			msgTok = contextTokens - sysTok - toolsTok - skillsTok - mcpTok
		} else {
			scale := float64(contextTokens) / baseFixed
			sysTok = int64(math.Round(baseSys * scale))
			toolsTok = int64(math.Round(baseTools * scale))
			skillsTok = int64(math.Round(baseSkills * scale))
			mcpTok = int64(math.Round(baseMcp * scale))
			msgTok = contextTokens - sysTok - toolsTok - skillsTok - mcpTok
			if msgTok < 0 {
				msgTok = 0
			}
		}
	}

	pct := func(tokens int64) float64 {
		return math.Round((float64(tokens)/float64(contextLimit))*1000) / 10
	}

	return &model.ContextBreakdown{
		SystemPromptTokens: sysTok,
		ToolsTokens:        toolsTok,
		MessagesTokens:     msgTok,
		McpTokens:          mcpTok,
		SkillsTokens:       skillsTok,
		TotalTokens:        contextTokens,
		ContextLimit:       contextLimit,
		SystemPromptPct:    pct(sysTok),
		ToolsPct:           pct(toolsTok),
		MessagesPct:        pct(msgTok),
		McpPct:             pct(mcpTok),
		SkillsPct:          pct(skillsTok),
		TotalPct:           pct(contextTokens),
	}
}

func extractSystemInstructionText(payload, root map[string]any) string {
	var sb strings.Builder
	for _, key := range []string{"systemInstruction", "system_instruction", "system", "instructions"} {
		val := firstNonNil(payload[key], root[key])
		if val == nil {
			continue
		}
		if str, ok := val.(string); ok {
			sb.WriteString(str)
			continue
		}
		enc := json.NewEncoder(&sb)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(val)
	}
	return sb.String()
}

func extractTaggedBlockLength(text, startTag, endTag string) int64 {
	var total int64
	search := text
	for {
		idx := strings.Index(search, startTag)
		if idx == -1 {
			break
		}
		endIdx := strings.Index(search[idx:], endTag)
		if endIdx == -1 {
			total += int64(len(search) - idx)
			break
		}
		blockLen := endIdx + len(endTag)
		total += int64(blockLen)
		search = search[idx+blockLen:]
	}
	return total
}

func isMCPToolDefinition(tool any) bool {
	m, ok := tool.(map[string]any)
	if !ok {
		return false
	}
	if fn, ok := m["function"].(map[string]any); ok {
		if name, ok := fn["name"].(string); ok && isMCPName(name) {
			return true
		}
	}
	if name, ok := m["name"].(string); ok && isMCPName(name) {
		return true
	}
	return false
}

func isMCPName(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasPrefix(lower, "mcp_") ||
		lower == "call_mcp_tool" ||
		lower == "list_resources" ||
		lower == "read_resource"
}

func firstNonNil(values ...any) any {
	for _, v := range values {
		if v != nil {
			return v
		}
	}
	return nil
}

func firstArrayAny(values ...any) []any {
	for _, v := range values {
		if arr, ok := v.([]any); ok {
			return arr
		}
	}
	return nil
}

// ResolveModelContextWindow 解析已知模型的标准上下文窗口上限（Token 数）
func ResolveModelContextWindow(modelID string) int64 {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	if lower == "" {
		return 300_000
	}
	if strings.Contains(lower, "argon") || strings.Contains(lower, "gemini-3") || strings.Contains(lower, "gemini-4") {
		return 300_000
	}
	if strings.Contains(lower, "gemini") {
		return 1_000_000
	}
	if strings.Contains(lower, "claude") {
		return 200_000
	}
	if strings.HasPrefix(lower, "gpt-5") || strings.HasPrefix(lower, "o3") || strings.HasPrefix(lower, "o4") {
		return 200_000
	}
	if strings.HasPrefix(lower, "gpt-4") {
		return 128_000
	}
	return 300_000
}
