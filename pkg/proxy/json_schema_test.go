package proxy_test

import (
	"encoding/json"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
)

// 规范化只应作用于 schema 位置：type 小写、数值约束去引号、深层递归；enum 等实例值保持原样。
func TestNormalizeJSONSchema(t *testing.T) {
	input := map[string]any{
		"type": "OBJECT",
		"properties": map[string]any{
			"name":  map[string]any{"type": "STRING", "minLength": "3"},
			"tags":  map[string]any{"type": "array", "items": map[string]any{"type": "STRING"}},
			"mode":  map[string]any{"type": "string", "enum": []any{"FAST", "SLOW"}},
			"score": map[string]any{"type": "number", "minimum": "0.5"},
		},
		"required": []any{"name"},
		"anyOf": []any{
			map[string]any{"type": "STRING"},
			map[string]any{"type": "NULL"},
		},
	}

	normalized, ok := proxy.NormalizeJSONSchema(input).(map[string]any)
	if !ok {
		t.Fatal("规范化结果不是对象")
	}
	if normalized["type"] != "object" {
		t.Errorf("顶层 type = %v", normalized["type"])
	}
	props := normalized["properties"].(map[string]any)
	name := props["name"].(map[string]any)
	if name["type"] != "string" {
		t.Errorf("name.type = %v", name["type"])
	}
	if name["minLength"] != float64(3) {
		t.Errorf("minLength 应转为数字: %#v", name["minLength"])
	}
	tags := props["tags"].(map[string]any)
	items := tags["items"].(map[string]any)
	if items["type"] != "string" {
		t.Errorf("items.type = %v", items["type"])
	}
	// enum 是实例值，必须原样保留
	mode := props["mode"].(map[string]any)
	enum := mode["enum"].([]any)
	if enum[0] != "FAST" || enum[1] != "SLOW" {
		t.Errorf("enum 不应被改写: %#v", enum)
	}
	score := props["score"].(map[string]any)
	if score["minimum"] != 0.5 {
		t.Errorf("minimum 应转为数字: %#v", score["minimum"])
	}
	anyOf := normalized["anyOf"].([]any)
	if anyOf[0].(map[string]any)["type"] != "string" {
		t.Errorf("anyOf[0].type = %v", anyOf[0])
	}
}

// 未变化的 schema 不应触发 TOOL_SCHEMA_SANITIZED 诊断。
func TestBuildOpenAIChatRequestBodySchemaDiagnostics(t *testing.T) {
	dirty := []byte(`{
		"model": "m",
		"contents": [{"role": "user", "parts": [{"text": "hi"}]}],
		"tools": [{"functionDeclarations": [
			{"name": "lookup", "parameters": {"type": "OBJECT", "properties": {"q": {"type": "STRING", "minLength": "2"}}}}
		]}]
	}`)
	neutral, err := proxy.ParseInboundRequest(dirty, false)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	neutral.TargetModelID = "provider-model"

	diag := model.NewDiagnosticCollector()
	raw, err := proxy.BuildOpenAIChatRequestBody(neutral, nil, diag)
	if err != nil {
		t.Fatalf("构造失败: %v", err)
	}

	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	tools := body["tools"].([]any)
	fn := tools[0].(map[string]any)["function"].(map[string]any)
	params := fn["parameters"].(map[string]any)
	if params["type"] != "object" {
		t.Errorf("下发 schema type 未规范化: %v", params["type"])
	}
	found := false
	for _, item := range diag.GetAll() {
		if item.Code == model.DiagnosticToolSchemaSanitized {
			found = true
		}
	}
	if !found {
		t.Errorf("缺少 TOOL_SCHEMA_SANITIZED 诊断: %+v", diag.GetAll())
	}
}
