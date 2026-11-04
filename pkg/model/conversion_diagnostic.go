package model

import (
	"encoding/json"
	"strings"
	"sync"
)

// 协议转换诊断记录。
//
// 1:1 对齐 Kotlin `core/model/.../proxy/ConversionDiagnosticCollector.kt`
// 与 `ConversionDiagnostic.kt`。
//
// 用途：把"为了适配目标协议而被迫改写/丢弃客户端参数"这类**有损转换**显式记录下来，
// 通过 `X-Antigravity-Diagnostics` 响应头回传给客户端，而不是静默吞掉。
// 同时支撑 ToolLossPolicy 门禁：SAFE 策略下出现 ERROR 级诊断即以 422 拒绝请求。

// DiagnosticSeverity 诊断严重级别（1:1 对齐 Kotlin DiagnosticSeverity）。
type DiagnosticSeverity string

const (
	// DiagnosticSeverityWarning 有损但可继续（如参数被清洗、预算被钳位）。
	DiagnosticSeverityWarning DiagnosticSeverity = "warning"
	// DiagnosticSeverityError 必须阻断请求。
	DiagnosticSeverityError DiagnosticSeverity = "error"
)

// DiagnosticCodes 诊断编码常量（1:1 对齐 Kotlin DiagnosticCodes）。
const (
	DiagnosticAnthropicSamplingStripped   = "ANTHROPIC_SAMPLING_STRIPPED"
	DiagnosticClaudeBudgetClamped         = "CLAUDE_BUDGET_CLAMPED"
	DiagnosticGeminiBudgetClamped         = "GEMINI_BUDGET_CLAMPED"
	DiagnosticResponsesNamespaceFlattened = "RESPONSES_NAMESPACE_FLATTENED"
	DiagnosticOrphanToolResultSynthesized = "ORPHAN_TOOL_RESULT_SYNTHESIZED"
	DiagnosticToolSchemaSanitized         = "TOOL_SCHEMA_SANITIZED"
	DiagnosticUnsupportedToolType         = "UNSUPPORTED_TOOL_TYPE"
	DiagnosticUnsupportedInputContent     = "UNSUPPORTED_INPUT_CONTENT"
	DiagnosticHistoryReasoningStripped    = "HISTORY_REASONING_STRIPPED"
)

// ConversionDiagnostic 单条诊断记录（1:1 对齐 Kotlin ConversionDiagnostic）。
type ConversionDiagnostic struct {
	Code           string             `json:"code"`
	Path           *string            `json:"path,omitempty"`
	Message        string             `json:"message"`
	Severity       DiagnosticSeverity `json:"severity"`
	SourceProtocol *ProviderProtocol  `json:"source_protocol,omitempty"`
	TargetProtocol *ProviderProtocol  `json:"target_protocol,omitempty"`
}

// ToolLossPolicy 工具/参数丢失门禁策略（1:1 对齐 Kotlin ToolLossPolicy）。
type ToolLossPolicy string

const (
	// ToolLossPolicyAllow 不做任何阻断，仅记录。
	ToolLossPolicyAllow ToolLossPolicy = "allow"
	// ToolLossPolicySafe 出现 ERROR 级诊断时阻断（默认策略）。
	ToolLossPolicySafe ToolLossPolicy = "safe"
	// ToolLossPolicyStrict 出现任意诊断即阻断。
	ToolLossPolicyStrict ToolLossPolicy = "strict"
)

// ParseToolLossPolicy 解析请求头中的策略声明
// （默认 safe，对齐 ByokForwardHandler.forwardToByok 的 policy 入参）。
func ParseToolLossPolicy(raw string) ToolLossPolicy {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "allow":
		return ToolLossPolicyAllow
	case "strict":
		return ToolLossPolicyStrict
	default:
		return ToolLossPolicySafe
	}
}

// ConversionLossException 丢失门禁命中（1:1 对齐 Kotlin ConversionLossException）。
type ConversionLossException struct {
	Diagnostic ConversionDiagnostic
}

func (e *ConversionLossException) Error() string {
	return e.Diagnostic.Code + ": " + e.Diagnostic.Message
}

// DiagnosticCollector 并发安全的诊断收集器（1:1 对齐 Kotlin ConversionDiagnosticCollector）。
//
// 去重口径与 Kotlin 一致：整条记录完全相等才算重复（依赖 data class 的 equals 语义）。
type DiagnosticCollector struct {
	mu    sync.Mutex
	items []ConversionDiagnostic
}

// NewDiagnosticCollector 创建空收集器。
func NewDiagnosticCollector() *DiagnosticCollector {
	return &DiagnosticCollector{}
}

// Record 追加一条诊断，已存在的相同记录不会重复入列。
func (c *DiagnosticCollector) Record(d ConversionDiagnostic) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, existing := range c.items {
		if diagnosticEqual(existing, d) {
			return
		}
	}
	c.items = append(c.items, d)
}

// RecordWarning 便捷方法：记录一条 WARNING 级诊断。
func (c *DiagnosticCollector) RecordWarning(
	code, message string, targetProtocol ProviderProtocol,
) {
	if c == nil {
		return
	}
	proto := targetProtocol
	c.Record(ConversionDiagnostic{
		Code:           code,
		Message:        message,
		Severity:       DiagnosticSeverityWarning,
		TargetProtocol: &proto,
	})
}

// RecordError 便捷方法：记录一条 ERROR 级诊断。
func (c *DiagnosticCollector) RecordError(
	code, message string, targetProtocol ProviderProtocol,
) {
	if c == nil {
		return
	}
	proto := targetProtocol
	c.Record(ConversionDiagnostic{
		Code:           code,
		Message:        message,
		Severity:       DiagnosticSeverityError,
		TargetProtocol: &proto,
	})
}

// GetAll 返回全部诊断的快照。
func (c *DiagnosticCollector) GetAll() []ConversionDiagnostic {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) == 0 {
		return nil
	}
	out := make([]ConversionDiagnostic, len(c.items))
	copy(out, c.items)
	return out
}

// CheckLossPolicy 按策略校验诊断，命中时返回 ConversionLossException
// （1:1 对齐 Kotlin checkLossPolicy）。
func (c *DiagnosticCollector) CheckLossPolicy(policy ToolLossPolicy) error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	snapshot := make([]ConversionDiagnostic, len(c.items))
	copy(snapshot, c.items)
	c.mu.Unlock()

	switch policy {
	case ToolLossPolicyAllow:
		return nil
	case ToolLossPolicySafe:
		for _, d := range snapshot {
			if d.Severity == DiagnosticSeverityError {
				return &ConversionLossException{Diagnostic: d}
			}
		}
		return nil
	case ToolLossPolicyStrict:
		if len(snapshot) > 0 {
			return &ConversionLossException{Diagnostic: snapshot[0]}
		}
		return nil
	}
	return nil
}

// EncodeDiagnosticsHeader 序列化诊断为响应头字符串
// （1:1 对齐 Kotlin ByokForwardHandler.serializeDiagnosticsHeader：
// 先转 JSON，再把非可打印 ASCII 字符转成 \uXXXX）。
func EncodeDiagnosticsHeader(diagnostics []ConversionDiagnostic) string {
	if len(diagnostics) == 0 {
		return ""
	}
	raw, err := json.Marshal(diagnostics)
	if err != nil {
		return ""
	}
	var b strings.Builder
	for _, ch := range string(raw) {
		if ch >= 32 && ch <= 126 {
			b.WriteRune(ch)
			continue
		}
		// 非 ASCII 按「码点」转义（而非逐字节），否则中文会变成乱码：
		// 逐字节转义会把 UTF-8 的 0xE5 0xB7 0xA5 解成三个 Latin-1 字符。
		if ch <= 0xFFFF {
			b.WriteString(encodeUnicodeEscape(uint16(ch)))
			continue
		}
		// 补充平面字符需要 UTF-16 代理对
		value := ch - 0x10000
		b.WriteString(encodeUnicodeEscape(uint16(0xD800 + (value >> 10))))
		b.WriteString(encodeUnicodeEscape(uint16(0xDC00 + (value & 0x3FF))))
	}
	return b.String()
}

// encodeUnicodeEscape 把单字节格式化为 \uXXXX（大写十六进制，与 Kotlin %04x 一致）。
func encodeUnicodeEscape(code uint16) string {
	const hexDigits = "0123456789ABCDEF"
	return "\\u" + string([]byte{
		hexDigits[(code>>12)&0x0F],
		hexDigits[(code>>8)&0x0F],
		hexDigits[(code>>4)&0x0F],
		hexDigits[code&0x0F],
	})
}

// diagnosticEqual 逐字段比较两条诊断是否等价（对齐 Kotlin data class equals）。
func diagnosticEqual(a, b ConversionDiagnostic) bool {
	if a.Code != b.Code || a.Message != b.Message || a.Severity != b.Severity {
		return false
	}
	if !stringPtrEqual(a.Path, b.Path) {
		return false
	}
	if !protocolPtrEqual(a.SourceProtocol, b.SourceProtocol) {
		return false
	}
	return protocolPtrEqual(a.TargetProtocol, b.TargetProtocol)
}

func stringPtrEqual(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func protocolPtrEqual(a, b *ProviderProtocol) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
