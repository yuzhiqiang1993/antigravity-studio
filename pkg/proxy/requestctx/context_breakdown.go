package requestctx

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"math"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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
func AnalyzeRequestContextWeights(bodyBytes []byte) ContextWeights {
	var weights ContextWeights
	if len(bodyBytes) == 0 || !json.Valid(bodyBytes) {
		return weights
	}

	root, ok := jsonwire.IndexObject(bodyBytes, 0)
	if !ok || len(root) == 0 {
		return weights
	}

	payload := root
	if reqRaw := firstRawSpan(root["request"]); len(reqRaw) > 0 {
		if inner, innerOK := jsonwire.IndexObject(reqRaw, 0); innerOK && len(inner) > 0 {
			payload = inner
		}
	}

	sysText := extractSystemInstructionText(payload, root)
	if sysText != "" {
		skillsLen := extractTaggedBlockLength(sysText, "<skills>", "</skills>")
		mcpPromptLen := extractTaggedBlockLength(sysText, "<mcp_servers>", "</mcp_servers>")
		remaining := max(int64(len(sysText))-skillsLen-mcpPromptLen, 0)
		weights.SystemPromptLen += remaining
		weights.SkillsLen += skillsLen
		weights.McpLen += mcpPromptLen
	}

	if toolsRaw := firstRawSpan(payload["tools"], root["tools"]); len(toolsRaw) > 0 {
		jsonwire.ScanArray(toolsRaw, 0, func(_, _ int, tRaw []byte) {
			if tFields, tOK := jsonwire.IndexObject(tRaw, 0); tOK {
				if declsRaw := firstRawSpan(tFields["functionDeclarations"]); len(declsRaw) > 0 {
					hasDecls := false
					jsonwire.ScanArray(declsRaw, 0, func(_, _ int, dRaw []byte) {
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

// ModelContextProfile 保存方案 A 解析出的模型上下文画像
type ModelContextProfile struct {
	// WorkingLimitConfirmed 表示有当前目录、模型绑定或显式压缩配置佐证工作窗口。
	WorkingLimitConfirmed bool
	WorkingLimit          int64
	PhysicalLimit         int64
	CompressionThreshold  int64
	LimitKind             string
}

// BuildContextBreakdownWithProfile 基于真实请求体权重分布与模型上下文画像构建 ContextBreakdown 结构体。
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

func extractSystemInstructionText(payload, root map[string]jsonwire.FieldSpan) string {
	var sb strings.Builder
	for _, key := range []string{"systemInstruction", "system_instruction", "system", "instructions"} {
		raw := firstRawSpan(payload[key], root[key])
		if len(raw) == 0 {
			continue
		}
		if text, ok := jsonwire.String(raw); ok {
			sb.WriteString(text)
			continue
		}
		if string(raw) == "null" {
			continue
		}
		// 保留标签中的 < > & 以及原来 Encoder.Encode 附加的换行。
		if normalized, err := jsonwire.NormalizeValue(raw); err == nil {
			if plain, err := jsontext.AppendFormat(nil, normalized, jsontext.EscapeForJS(true)); err == nil {
				sb.Write(plain)
				sb.WriteByte('\n')
			}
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

func firstRawSpan(spans ...jsonwire.FieldSpan) []byte {
	for _, s := range spans {
		trimmed := bytes.TrimSpace(s.Raw)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			return trimmed
		}
	}
	return nil
}
