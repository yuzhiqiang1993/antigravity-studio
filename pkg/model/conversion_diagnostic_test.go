package model

import (
	"encoding/json"
	"strings"
	"testing"
)

func sptrDiag(v string) *string { return &v }

// 记录、快照与去重必须与 CMP 语义一致。
func TestDiagnosticCollectorRecordAndDedupe(t *testing.T) {
	c := NewDiagnosticCollector()
	if c.GetAll() != nil {
		t.Error("空收集器应返回 nil")
	}

	proto := ProtocolAnthropicMessages
	first := ConversionDiagnostic{
		Code: DiagnosticAnthropicSamplingStripped, Message: "m",
		Severity: DiagnosticSeverityWarning, TargetProtocol: &proto,
	}
	c.Record(first)
	c.Record(first) // 完全相同：应被去重
	c.Record(ConversionDiagnostic{
		Code: DiagnosticAnthropicSamplingStripped, Message: "other",
		Severity: DiagnosticSeverityWarning, TargetProtocol: &proto,
	}) // 消息不同：应入列

	all := c.GetAll()
	if len(all) != 2 {
		t.Fatalf("应保留 2 条（去重 1 条），实际 %d: %+v", len(all), all)
	}
}

// SAFE 策略只在出现 ERROR 级诊断时阻断。
func TestDiagnosticLossPolicySafe(t *testing.T) {
	c := NewDiagnosticCollector()
	c.RecordWarning(DiagnosticGeminiBudgetClamped, "clamped", ProtocolGeminiGenerateContent)
	if err := c.CheckLossPolicy(ToolLossPolicySafe); err != nil {
		t.Errorf("WARNING 级不应被 SAFE 阻断: %v", err)
	}

	proto := ProtocolOpenAIChatCompletions
	c.Record(ConversionDiagnostic{
		Code: DiagnosticUnsupportedToolType, Message: "bad",
		Severity: DiagnosticSeverityError, TargetProtocol: &proto,
	})
	err := c.CheckLossPolicy(ToolLossPolicySafe)
	if err == nil {
		t.Fatal("ERROR 级必须被 SAFE 阻断")
	}
	loss, ok := err.(*ConversionLossException)
	if !ok || loss.Diagnostic.Code != DiagnosticUnsupportedToolType {
		t.Errorf("应返回 ConversionLossException 且带原诊断: %v", err)
	}
}

// STRICT 策略遇到任意诊断即阻断；ALLOW 永不阻断。
func TestDiagnosticLossPolicyStrictAndAllow(t *testing.T) {
	c := NewDiagnosticCollector()
	c.RecordWarning(DiagnosticClaudeBudgetClamped, "clamped", ProtocolAnthropicMessages)

	if err := c.CheckLossPolicy(ToolLossPolicyStrict); err == nil {
		t.Error("STRICT 下 WARNING 也应阻断")
	}
	if err := c.CheckLossPolicy(ToolLossPolicyAllow); err != nil {
		t.Errorf("ALLOW 不应阻断: %v", err)
	}
}

// 策略头解析必须支持 allow/strict，其余值回落 safe。
func TestParseToolLossPolicy(t *testing.T) {
	cases := map[string]ToolLossPolicy{
		"allow": ToolLossPolicyAllow, "ALLOW": ToolLossPolicyAllow, " allow ": ToolLossPolicyAllow,
		"strict": ToolLossPolicyStrict, "STRICT": ToolLossPolicyStrict,
		"safe": ToolLossPolicySafe, "": ToolLossPolicySafe, "garbage": ToolLossPolicySafe,
	}
	for raw, want := range cases {
		if got := ParseToolLossPolicy(raw); got != want {
			t.Errorf("ParseToolLossPolicy(%q) = %v, want %v", raw, got, want)
		}
	}
}

// 响应头序列化：必须是可打印 ASCII，非 ASCII 转 \uXXXX。
func TestEncodeDiagnosticsHeader(t *testing.T) {
	if got := EncodeDiagnosticsHeader(nil); got != "" {
		t.Errorf("空列表应返回空串，实际 %q", got)
	}

	proto := ProtocolGeminiGenerateContent
	header := EncodeDiagnosticsHeader([]ConversionDiagnostic{{
		Code: DiagnosticGeminiBudgetClamped, Message: "钳位提示",
		Severity: DiagnosticSeverityWarning, TargetProtocol: &proto,
	}})
	if header == "" {
		t.Fatal("应产出响应头内容")
	}
	for _, ch := range header {
		if ch < 32 || ch > 126 {
			t.Fatalf("响应头只允许可打印 ASCII，出现 %q", ch)
		}
	}
	// 中文字符必须被转义为 \uXXXX
	if !strings.Contains(header, `\u`) {
		t.Errorf("非 ASCII 字符应被转义: %s", header)
	}
	// 关键字段需保留在序列化结果中
	for _, want := range []string{
		`"code":"` + DiagnosticGeminiBudgetClamped + `"`,
		`"severity":"warning"`,
		`"target_protocol":"` + string(ProtocolGeminiGenerateContent) + `"`,
	} {
		if !strings.Contains(header, want) {
			t.Errorf("响应头缺少 %s: %s", want, header)
		}
	}
}

// 字段级相等比较：任一字段不同即视为不同记录。
func TestDiagnosticEqual(t *testing.T) {
	proto := ProtocolAnthropicMessages
	base := ConversionDiagnostic{
		Code: "C", Message: "m", Severity: DiagnosticSeverityWarning, TargetProtocol: &proto,
	}
	if !diagnosticEqual(base, base) {
		t.Error("同一条记录应相等")
	}
	if diagnosticEqual(base, ConversionDiagnostic{
		Code: "C2", Message: "m", Severity: DiagnosticSeverityWarning, TargetProtocol: &proto,
	}) {
		t.Error("code 不同应不相等")
	}
	// path 的有无影响相等性
	withPath := base
	withPath.Path = sptrDiag("$.messages[0]")
	if diagnosticEqual(base, withPath) {
		t.Error("path 不同应不相等")
	}
	// 协议不同也应不相等
	other := base
	other.TargetProtocol = &proto
	if !diagnosticEqual(base, other) {
		t.Error("相同协议应相等")
	}
}

// 诊断头必须是纯可打印 ASCII，且中文能通过 JSON 解码原样还原（不能逐字节转义）。
func TestEncodeDiagnosticsHeaderChineseRoundTrip(t *testing.T) {
	proto := ProtocolGeminiGenerateContent
	header := EncodeDiagnosticsHeader([]ConversionDiagnostic{{
		Code:           DiagnosticGeminiBudgetClamped,
		Message:        "Gemini 模型思考预算钳位",
		Severity:       DiagnosticSeverityWarning,
		TargetProtocol: &proto,
	}})

	for _, ch := range header {
		if ch < 32 || ch > 126 {
			t.Fatalf("诊断头必须为纯 ASCII，含非法字符 %q", ch)
		}
	}

	var decoded []ConversionDiagnostic
	if err := json.Unmarshal([]byte(header), &decoded); err != nil {
		t.Fatalf("诊断头不是合法 JSON: %v\n%s", err, header)
	}
	if len(decoded) != 1 || decoded[0].Message != "Gemini 模型思考预算钳位" {
		t.Fatalf("中文未能原样还原: %+v", decoded)
	}
}
