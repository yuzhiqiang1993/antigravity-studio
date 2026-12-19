package codec

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 工具 JSON Schema 规范化。
//
// 上游对 schema 的宽容度差异很大（尤其 OpenAI 兼容网关），常见 400 触发点有三类：
//   - `type` 写成大写（"STRING"）或数组；
//   - 数值约束写成字符串（"minLength": "3"）；
//   - 深层嵌套的 schema 未按位置递归规范化。
//
// 这里只遍历「schema 位置」的键，注解与实例值保持原样，避免误改 enum / default。

// schemaNormalizer 只遍历 Schema 位置。原生 parametersJsonSchema 只允许调整 type，
// 其余工具还需解析本地引用、数值字符串和元组。
type schemaNormalizer struct {
	root      jsonwire.Object
	active    map[string]bool
	typesOnly bool
	err       error
}

func normalizeToolDefinitionParameters(tool NeutralToolDefinition, protocol string, diag *model.DiagnosticCollector) (jsonwire.Object, error) {
	params := tool.Parameters
	if params == nil {
		return defaultObjectToolSchema(), nil
	}
	n := schemaNormalizer{root: params, active: make(map[string]bool), typesOnly: tool.RawJSONSchema && protocol != model.ProtocolGeminiGenerateContent}
	normalized := n.object(params)
	if n.err != nil {
		return nil, n.err
	}
	if protocol == model.ProtocolGeminiGenerateContent {
		return normalized, nil
	}
	if !n.typesOnly && diag != nil && !maps.EqualFunc(params, normalized, func(a, b json.RawMessage) bool { return bytes.Equal(a, b) }) {
		diag.RecordWarning(model.DiagnosticToolSchemaSanitized, fmt.Sprintf("工具 '%s' 参数 Schema 被规范化清理", tool.Name), protocol)
	}
	return ensureObjectToolSchema(normalized), nil
}

func (n *schemaNormalizer) object(object jsonwire.Object) jsonwire.Object {
	ref := object.Text("$ref")
	if !n.typesOnly && strings.HasPrefix(ref, "#/") {
		if n.active[ref] {
			return n.siblings(object)
		}
		if target := resolveLocalJSONPointer(n.root, ref); target != nil {
			n.active[ref] = true
			base := n.object(target)
			if n.err != nil {
				return nil
			}
			maps.Copy(base, n.siblings(object))
			delete(n.active, ref)
			return finalizeArraySchema(base)
		}
	}
	out := make(jsonwire.Object, len(object))
	for key, child := range object {
		out[key] = n.field(key, child)
		if n.err != nil {
			return nil
		}
	}
	if n.typesOnly {
		return out
	}
	return finalizeArraySchema(out)
}

func (n *schemaNormalizer) siblings(object jsonwire.Object) jsonwire.Object {
	siblings := maps.Clone(object)
	delete(siblings, "$ref")
	return n.object(siblings)
}

func resolveLocalJSONPointer(root jsonwire.Object, ref string) jsonwire.Object {
	for part := range strings.SplitSeq(ref[2:], "/") {
		key := strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		root = root.Object(key)
		if root == nil {
			break
		}
	}
	return root
}

func (n *schemaNormalizer) field(key string, child json.RawMessage) json.RawMessage {
	switch key {
	case "type":
		if values := jsonwire.Array(child); values != nil {
			for i, value := range values {
				values[i] = lowercaseSchemaType(value)
			}
			return schemaBytes(n, values)
		}
		return lowercaseSchemaType(child)
	case "minLength", "maxLength", "minItems", "maxItems", "minProperties", "maxProperties":
		return n.numericBound(child, false)
	case "minimum", "maximum", "multipleOf":
		return n.numericBound(child, true)
	case "properties", "patternProperties", "definitions", "$defs", "dependentSchemas", "dependencies":
		if nested := jsonwire.ViewObject(child); nested != nil {
			for name, value := range nested {
				nested[name] = n.subschema(value)
			}
			return schemaBytes(n, nested)
		}
	case "allOf", "anyOf", "oneOf", "prefixItems", "items":
		if items := jsonwire.Array(child); items != nil {
			for i, value := range items {
				items[i] = n.subschema(value)
			}
			if key == "items" && !n.typesOnly {
				return collapseTupleSchemaItems(items)
			}
			return schemaBytes(n, items)
		}
		if key == "items" {
			return n.subschema(child)
		}
	case "additionalProperties", "additionalItems", "contains", "propertyNames", "not", "if", "then", "else",
		"unevaluatedProperties", "unevaluatedItems", "contentSchema":
		return n.subschema(child)
	}
	return child
}

func (n *schemaNormalizer) subschema(raw json.RawMessage) json.RawMessage {
	obj := jsonwire.ViewObject(raw)
	if obj == nil || n.err != nil {
		return raw
	}
	return schemaBytes(n, n.object(obj))
}

func schemaBytes[T jsonwire.Object | []json.RawMessage | float64](n *schemaNormalizer, value T) json.RawMessage {
	if n.err != nil {
		return nil
	}
	var raw json.RawMessage
	raw, n.err = json.Marshal(value)
	return raw
}

func lowercaseSchemaType(raw json.RawMessage) json.RawMessage {
	if s, ok := jsonwire.String(raw); ok {
		return jsonwire.Scalar(strings.ToLower(s))
	}
	return raw
}

func (n *schemaNormalizer) numericBound(raw json.RawMessage, allowFloat bool) json.RawMessage {
	if n.typesOnly {
		return raw
	}
	text, ok := jsonwire.String(raw)
	if !ok {
		return raw
	}
	text = strings.TrimSpace(text)
	if i, err := strconv.ParseInt(text, 10, 64); err == nil {
		return schemaBytes(n, float64(i))
	}
	if allowFloat {
		if value, err := strconv.ParseFloat(text, 64); err == nil {
			return schemaBytes(n, value)
		}
	}
	return raw
}

func finalizeArraySchema(normalized jsonwire.Object) jsonwire.Object {
	if prefix := normalized.Array("prefixItems"); prefix != nil {
		if raw := normalized["items"]; len(raw) == 0 || raw[0] != '{' {
			normalized["items"] = collapseTupleSchemaItems(prefix)
		}
		delete(normalized, "prefixItems")
	}
	if !normalized.Present("items") && schemaHasArrayType(normalized["type"]) {
		normalized["items"] = json.RawMessage("{}")
	}
	return normalized
}

// 入站 schema 的值已按标准 JSON 语义归一化，嵌套对象按键排序输出。
func collapseTupleSchemaItems(items []json.RawMessage) json.RawMessage {
	if len(items) == 0 || len(items[0]) == 0 || items[0][0] != '{' {
		return json.RawMessage("{}")
	}
	for _, item := range items[1:] {
		if !bytes.Equal(items[0], item) {
			return json.RawMessage("{}")
		}
	}
	return items[0]
}

func schemaHasArrayType(raw json.RawMessage) bool {
	if value, ok := jsonwire.String(raw); ok {
		return value == "array"
	}
	for _, item := range jsonwire.Array(raw) {
		if value, _ := jsonwire.String(item); value == "array" {
			return true
		}
	}
	return false
}

func defaultObjectToolSchema() jsonwire.Object {
	return jsonwire.Object{"type": jsonwire.Scalar("object"), "properties": json.RawMessage("{}")}
}

// 只有缺失类型时才补默认的 object。组合 Schema 和引用不额外注入 properties。
func ensureObjectToolSchema(schema jsonwire.Object) jsonwire.Object {
	if text, ok := schema.String("type"); schema.Present("type") && (!ok || strings.TrimSpace(text) != "") {
		return schema
	}
	schema["type"] = jsonwire.Scalar("object")
	for _, key := range []string{"properties", "allOf", "anyOf", "oneOf", "$ref"} {
		if _, ok := schema[key]; ok {
			return schema
		}
	}
	schema["properties"] = json.RawMessage("{}")
	return schema
}
