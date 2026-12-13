package codec

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 工具 JSON Schema 规范化。
//
// 上游对 schema 的宽容度差异很大（尤其 OpenAI 兼容网关），常见 400 触发点有三类：
//   - `type` 写成大写（"STRING"）或数组；
//   - 数值约束写成字符串（"minLength": "3"）；
//   - 深层嵌套的 schema 未按位置递归规范化。
//
// 这里只遍历「schema 位置」的键，注解与实例值保持原样，避免误改 enum / default。

var schemaIntegerKeys = map[string]struct{}{
	"minLength": {}, "maxLength": {},
	"minItems": {}, "maxItems": {},
	"minProperties": {}, "maxProperties": {},
}

var schemaNumberKeys = map[string]struct{}{
	"minimum": {}, "maximum": {}, "multipleOf": {},
}

var schemaMapKeys = map[string]struct{}{
	"properties": {}, "patternProperties": {}, "definitions": {}, "$defs": {}, "dependentSchemas": {},
}

var schemaSingleKeys = map[string]struct{}{
	"additionalProperties": {}, "additionalItems": {}, "items": {}, "contains": {}, "propertyNames": {},
	"not": {}, "if": {}, "then": {}, "else": {}, "unevaluatedProperties": {}, "unevaluatedItems": {},
	"contentSchema": {},
}

var schemaArrayKeys = map[string]struct{}{
	"allOf": {}, "anyOf": {}, "oneOf": {}, "prefixItems": {},
}

// NormalizeJSONSchema 递归规范化工具参数 schema。
func NormalizeJSONSchema(value any) any {
	root, ok := value.(map[string]any)
	if !ok {
		return value
	}
	return normalizeJSONSchemaWithRoot(root, root, nil)
}

func normalizeJSONSchemaWithRoot(value any, root map[string]any, activeRefs map[string]bool) any {
	object, ok := value.(map[string]any)
	if !ok {
		return value
	}

	if ref, ok := object["$ref"].(string); ok && strings.HasPrefix(ref, "#/") {
		if activeRefs[ref] {
			return normalizeRefSiblings(object, root, activeRefs)
		}
		if target, found := resolveLocalJSONPointer(root, ref); found {
			nextRefs := cloneRefSet(activeRefs)
			nextRefs[ref] = true
			base, _ := normalizeJSONSchemaWithRoot(target, root, nextRefs).(map[string]any)
			merged := make(map[string]any, len(base)+len(object))
			for k, v := range base {
				merged[k] = v
			}
			for k, v := range normalizeRefSiblings(object, root, nextRefs) {
				merged[k] = v
			}
			return finalizeArraySchema(merged)
		}
	}

	normalized := make(map[string]any, len(object))
	for key, child := range object {
		switch {
		case key == "type":
			normalized[key] = normalizeSchemaType(child)

		case isSchemaIntegerKey(key):
			normalized[key] = numericStringToNumber(child, false)

		case isSchemaNumberKey(key):
			normalized[key] = numericStringToNumber(child, true)

		case isSchemaMapKey(key):
			if nested, ok := child.(map[string]any); ok {
				mapped := make(map[string]any, len(nested))
				for name, schema := range nested {
					mapped[name] = normalizeJSONSchemaWithRoot(schema, root, activeRefs)
				}
				normalized[key] = mapped
			} else {
				normalized[key] = child
			}

		case key == "dependencies":
			if nested, ok := child.(map[string]any); ok {
				mapped := make(map[string]any, len(nested))
				for name, dependency := range nested {
					mapped[name] = normalizeJSONSchemaWithRoot(dependency, root, activeRefs)
				}
				normalized[key] = mapped
			} else {
				normalized[key] = child
			}

		case isSchemaArrayKey(key):
			if items, ok := child.([]any); ok {
				normalizedItems := make([]any, len(items))
				for i, item := range items {
					normalizedItems[i] = normalizeJSONSchemaWithRoot(item, root, activeRefs)
				}
				normalized[key] = normalizedItems
			} else {
				normalized[key] = child
			}

		case key == "items":
			if items, ok := child.([]any); ok {
				normalizedItems := make([]any, len(items))
				for i, item := range items {
					normalizedItems[i] = normalizeJSONSchemaWithRoot(item, root, activeRefs)
				}
				normalized[key] = collapseTupleSchemaItems(normalizedItems)
			} else {
				normalized[key] = normalizeJSONSchemaWithRoot(child, root, activeRefs)
			}

		case isSchemaSingleKey(key):
			normalized[key] = normalizeJSONSchemaWithRoot(child, root, activeRefs)

		default:
			normalized[key] = child
		}
	}
	return finalizeArraySchema(normalized)
}

func normalizeRefSiblings(object map[string]any, root map[string]any, activeRefs map[string]bool) map[string]any {
	if len(object) <= 1 {
		return map[string]any{}
	}
	withoutRef := make(map[string]any, len(object)-1)
	for k, v := range object {
		if k == "$ref" {
			continue
		}
		withoutRef[k] = v
	}
	res, _ := normalizeJSONSchemaWithRoot(withoutRef, root, activeRefs).(map[string]any)
	if res == nil {
		return map[string]any{}
	}
	return res
}

func cloneRefSet(src map[string]bool) map[string]bool {
	out := make(map[string]bool, len(src)+1)
	for k, v := range src {
		out[k] = v
	}
	return out
}

func resolveLocalJSONPointer(root map[string]any, ref string) (map[string]any, bool) {
	if !strings.HasPrefix(ref, "#/") {
		return nil, false
	}
	var current any = root
	for _, token := range strings.Split(ref[2:], "/") {
		token = strings.ReplaceAll(strings.ReplaceAll(token, "~1", "/"), "~0", "~")
		m, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		next, exists := m[token]
		if !exists {
			return nil, false
		}
		current = next
	}
	target, ok := current.(map[string]any)
	return target, ok
}

func finalizeArraySchema(normalized map[string]any) map[string]any {
	if prefixItems, ok := normalized["prefixItems"].([]any); ok {
		if _, hasItems := normalized["items"].(map[string]any); !hasItems {
			normalized["items"] = collapseTupleSchemaItems(prefixItems)
		}
		delete(normalized, "prefixItems")
	}
	if schemaHasArrayType(normalized["type"]) && normalized["items"] == nil {
		normalized["items"] = map[string]any{}
	}
	return normalized
}

func collapseTupleSchemaItems(items []any) map[string]any {
	var first map[string]any
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok || len(m) == 0 {
			return map[string]any{}
		}
		if first == nil {
			first = m
			continue
		}
		if !reflect.DeepEqual(first, m) {
			return map[string]any{}
		}
	}
	if first == nil {
		return map[string]any{}
	}
	return first
}

func schemaHasArrayType(schemaType any) bool {
	switch v := schemaType.(type) {
	case string:
		return v == "array"
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == "array" {
				return true
			}
		}
	}
	return false
}

// SchemaChanged 判断规范化前后是否发生变化（用于记录有损转换诊断）。
func SchemaChanged(before, after any) bool {
	return !reflect.DeepEqual(before, after)
}

func defaultObjectToolSchema() map[string]any {
	return map[string]any{"type": "object", "properties": map[string]any{}}
}

// ensureObjectToolSchema 确保工具顶层参数 Schema 包含合法的 type 字段（缺省补 "object"），
// 避免 Anthropic 等严格上游返回 input_schema.type: Field required。
func ensureObjectToolSchema(schema map[string]any) map[string]any {
	if schema == nil {
		return defaultObjectToolSchema()
	}
	rawType, hasType := schema["type"]
	missingType := !hasType || rawType == nil
	if !missingType {
		if text, ok := rawType.(string); ok && strings.TrimSpace(text) == "" {
			missingType = true
		}
	}
	if !missingType {
		return schema
	}
	out := make(map[string]any, len(schema)+2)
	for k, v := range schema {
		out[k] = v
	}
	out["type"] = "object"
	_, hasProps := out["properties"]
	_, hasAllOf := out["allOf"]
	_, hasAnyOf := out["anyOf"]
	_, hasOneOf := out["oneOf"]
	_, hasRef := out["$ref"]
	if !hasProps && !hasAllOf && !hasAnyOf && !hasOneOf && !hasRef {
		out["properties"] = map[string]any{}
	}
	return out
}

// lowercaseSchemaTypes 仅递归将 schema 位置上的大写 type 枚举转为小写，
// 完整保留 $ref、$defs、definitions、prefixItems、数值约束字符串及 enum/default 实例值。
func lowercaseSchemaTypes(value any) any {
	object, ok := value.(map[string]any)
	if !ok {
		return value
	}
	out := make(map[string]any, len(object))
	for key, child := range object {
		switch {
		case key == "type":
			out[key] = normalizeSchemaType(child)
		case isSchemaMapKey(key) || key == "dependencies":
			if nested, ok := child.(map[string]any); ok {
				mapped := make(map[string]any, len(nested))
				for name, sub := range nested {
					mapped[name] = lowercaseSchemaTypes(sub)
				}
				out[key] = mapped
			} else {
				out[key] = child
			}
		case isSchemaArrayKey(key):
			if items, ok := child.([]any); ok {
				mapped := make([]any, len(items))
				for i, item := range items {
					mapped[i] = lowercaseSchemaTypes(item)
				}
				out[key] = mapped
			} else {
				out[key] = child
			}
		case key == "items":
			if items, ok := child.([]any); ok {
				mapped := make([]any, len(items))
				for i, item := range items {
					mapped[i] = lowercaseSchemaTypes(item)
				}
				out[key] = mapped
			} else {
				out[key] = lowercaseSchemaTypes(child)
			}
		case isSchemaSingleKey(key):
			out[key] = lowercaseSchemaTypes(child)
		default:
			out[key] = child
		}
	}
	return out
}

func normalizeToolDefinitionParameters(tool NeutralToolDefinition, protocol string, diag *model.DiagnosticCollector) map[string]any {
	if tool.RawJSONSchema {
		if tool.Parameters == nil {
			return defaultObjectToolSchema()
		}
		normalized, _ := lowercaseSchemaTypes(tool.Parameters).(map[string]any)
		return ensureObjectToolSchema(normalized)
	}
	return ensureObjectToolSchema(normalizeToolParameters(tool.Name, tool.Parameters, protocol, diag))
}

func normalizeToolParameters(toolName string, params map[string]any, protocol string, diag *model.DiagnosticCollector) map[string]any {
	if params == nil {
		return defaultObjectToolSchema()
	}
	if normalized, ok := NormalizeJSONSchema(params).(map[string]any); ok {
		if diag != nil && protocol != "" && SchemaChanged(params, normalized) {
			diag.RecordWarning(
				model.DiagnosticToolSchemaSanitized,
				fmt.Sprintf("工具 '%s' 参数 Schema 被规范化清理", toolName),
				protocol,
			)
		}
		return normalized
	}
	return params
}

func normalizeSchemaType(child any) any {
	switch value := child.(type) {
	case string:
		return strings.ToLower(value)
	case []any:
		items := make([]any, len(value))
		for i, item := range value {
			if text, ok := item.(string); ok {
				items[i] = strings.ToLower(text)
			} else {
				items[i] = item
			}
		}
		return items
	default:
		return child
	}
}

func numericStringToNumber(child any, allowFloat bool) any {
	text, ok := child.(string)
	if !ok {
		return child
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return child
	}
	if integer, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		return float64(integer)
	}
	if allowFloat {
		if number, err := strconv.ParseFloat(trimmed, 64); err == nil {
			return number
		}
	}
	return child
}

func isSchemaIntegerKey(key string) bool { _, ok := schemaIntegerKeys[key]; return ok }
func isSchemaNumberKey(key string) bool  { _, ok := schemaNumberKeys[key]; return ok }
func isSchemaMapKey(key string) bool     { _, ok := schemaMapKeys[key]; return ok }
func isSchemaArrayKey(key string) bool   { _, ok := schemaArrayKeys[key]; return ok }
func isSchemaSingleKey(key string) bool  { _, ok := schemaSingleKeys[key]; return ok }
