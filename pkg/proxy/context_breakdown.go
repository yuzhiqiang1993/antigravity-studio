package proxy

import (
	"bytes"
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
	if len(bodyBytes) == 0 || !json.Valid(bodyBytes) {
		return weights
	}

	root, ok := indexTopObjectSpans(bodyBytes, 0)
	if !ok || len(root) == 0 {
		return weights
	}

	payload := root
	if reqRaw := firstRawSpan(root["request"]); len(reqRaw) > 0 {
		if inner, innerOK := indexTopObjectSpans(reqRaw, 0); innerOK && len(inner) > 0 {
			payload = inner
		}
	}

	// 1. 解析系统指令（分离 <skills> 与 <mcp_servers> 段）
	sysText := extractSystemInstructionText(payload, root)
	if sysText != "" {
		skillsLen := extractTaggedBlockLength(sysText, "<skills>", "</skills>")
		mcpPromptLen := extractTaggedBlockLength(sysText, "<mcp_servers>", "</mcp_servers>")
		remaining := max(int64(len(sysText))-skillsLen-mcpPromptLen, 0)
		weights.SystemPromptLen += remaining
		weights.SkillsLen += skillsLen
		weights.McpLen += mcpPromptLen
	}

	// 2. 解析工具定义（区分 MCP 工具与内置/子智能体工具）
	if toolsRaw := firstRawSpan(payload["tools"], root["tools"]); len(toolsRaw) > 0 {
		scanJSONArraySpans(toolsRaw, 0, func(_, _ int, tRaw []byte) {
			if tFields, tOK := indexTopObjectSpans(tRaw, 0); tOK {
				if declsRaw := firstRawSpan(tFields["functionDeclarations"]); len(declsRaw) > 0 {
					hasDecls := false
					scanJSONArraySpans(declsRaw, 0, func(_, _ int, dRaw []byte) {
						hasDecls = true
						itemLen := int64(len(dRaw))
						if isMCPToolDefinition(dRaw) {
							weights.McpLen += itemLen
						} else {
							weights.ToolsLen += itemLen
						}
					})
					if hasDecls {
						return
					}
				}
			}
			itemLen := int64(len(tRaw))
			if isMCPToolDefinition(tRaw) {
				weights.McpLen += itemLen
			} else {
				weights.ToolsLen += itemLen
			}
		})
	}

	// 3. 解析对话消息体（contents / messages / input），直接读取零拷贝切片长度，避免大数组复制
	if msgRaw := firstRawSpan(
		payload["contents"], root["contents"],
		payload["messages"], root["messages"],
		payload["input"], root["input"],
	); len(msgRaw) > 0 {
		weights.MessagesLen += int64(len(msgRaw))
	}

	return weights
}

// 上下文工作上限口径类型（方案 A 元信息）
const (
	LimitKindPhysical            = "physical"
	LimitKindOfficialCompression = "official_compression"
	LimitKindCustomCompression   = "custom_compression"
)

// ModelContextProfile 保存方案 A 解析出的模型上下文画像：
// - WorkingLimit: 主口径（用户自定义压缩线 > 官方检查点压缩线 > 模型物理上下文窗口）
// - PhysicalLimit: 模型物理上下文窗口（maxTokens / ContextWindow / InputTokenLimit）
// - CompressionThreshold: 检查点触发预备线（token_threshold，来自有效压缩策略）
// - LimitKind: "custom_compression" | "official_compression" | "physical" | ""
type ModelContextProfile struct {
	WorkingLimit         int64
	PhysicalLimit        int64
	CompressionThreshold int64
	LimitKind            string
}

// BuildContextBreakdown 基于真实请求体权重分布构建 ContextBreakdown 结构体。
// 若无真实权重信息（如早期外部历史会话或非标准请求），严禁使用模拟基线造假，直接返回 nil。
func BuildContextBreakdown(weights ContextWeights, contextTokens int64, contextLimit int64) *model.ContextBreakdown {
	return BuildContextBreakdownWithProfile(weights, contextTokens, ModelContextProfile{
		WorkingLimit: contextLimit,
	})
}

// BuildContextBreakdownWithProfile 在 BuildContextBreakdown 基础上写入方案 A 上下文画像元信息。
func BuildContextBreakdownWithProfile(weights ContextWeights, contextTokens int64, profile ModelContextProfile) *model.ContextBreakdown {
	if contextTokens <= 0 || weights.TotalLen() <= 0 {
		return nil
	}
	contextLimit := max(profile.WorkingLimit, 0)
	physicalLimit := max(profile.PhysicalLimit, 0)
	threshold := max(profile.CompressionThreshold, 0)

	totalLen := weights.TotalLen()
	sysTok := int64(math.Round(float64(contextTokens) * float64(weights.SystemPromptLen) / float64(totalLen)))
	toolsTok := int64(math.Round(float64(contextTokens) * float64(weights.ToolsLen) / float64(totalLen)))
	mcpTok := int64(math.Round(float64(contextTokens) * float64(weights.McpLen) / float64(totalLen)))
	skillsTok := int64(math.Round(float64(contextTokens) * float64(weights.SkillsLen) / float64(totalLen)))
	msgTok := max(contextTokens-sysTok-toolsTok-mcpTok-skillsTok, 0)

	pct := func(tokens int64) float64 {
		if contextLimit <= 0 {
			return 0
		}
		return math.Round((float64(tokens)/float64(contextLimit))*1000) / 10
	}

	return &model.ContextBreakdown{
		SystemPromptTokens:   sysTok,
		ToolsTokens:          toolsTok,
		MessagesTokens:       msgTok,
		McpTokens:            mcpTok,
		SkillsTokens:         skillsTok,
		TotalTokens:          contextTokens,
		ContextLimit:         contextLimit,
		SystemPromptPct:      pct(sysTok),
		ToolsPct:             pct(toolsTok),
		MessagesPct:          pct(msgTok),
		McpPct:               pct(mcpTok),
		SkillsPct:            pct(skillsTok),
		TotalPct:             pct(contextTokens),
		PhysicalContextLimit: physicalLimit,
		CompressionThreshold: threshold,
		LimitKind:            strings.TrimSpace(profile.LimitKind),
	}
}

func extractSystemInstructionText(payload, root map[string]jsonFieldSpan) string {
	var sb strings.Builder
	for _, key := range []string{"systemInstruction", "system_instruction", "system", "instructions"} {
		raw := firstRawSpan(payload[key], root[key])
		if len(raw) == 0 {
			continue
		}
		var str string
		if json.Unmarshal(raw, &str) == nil {
			sb.WriteString(str)
			continue
		}
		var val any
		if json.Unmarshal(raw, &val) == nil && val != nil {
			enc := json.NewEncoder(&sb)
			enc.SetEscapeHTML(false)
			_ = enc.Encode(val)
		}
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

func isMCPToolDefinition(raw json.RawMessage) bool {
	var header struct {
		Name     string `json:"name"`
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	}
	if json.Unmarshal(raw, &header) != nil {
		return false
	}
	if header.Function.Name != "" && isMCPName(header.Function.Name) {
		return true
	}
	return header.Name != "" && isMCPName(header.Name)
}

func isMCPName(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasPrefix(lower, "mcp_") ||
		lower == "call_mcp_tool" ||
		lower == "list_resources" ||
		lower == "read_resource"
}

func firstRawSpan(spans ...jsonFieldSpan) []byte {
	for _, s := range spans {
		trimmed := bytes.TrimSpace(s.raw)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			return trimmed
		}
	}
	return nil
}

func firstRawJSON(values ...json.RawMessage) json.RawMessage {
	for _, v := range values {
		trimmed := bytes.TrimSpace(v)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			return trimmed
		}
	}
	return nil
}
