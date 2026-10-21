package proxy

import (
	"reflect"
	"strconv"
	"strings"
)

// 工具 JSON Schema 规范化。
//
// 1:1 对齐 CMP `OpenAiAdapterUtils.normalizeJsonSchema`：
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
	object, ok := value.(map[string]any)
	if !ok {
		return value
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
					mapped[name] = NormalizeJSONSchema(schema)
				}
				normalized[key] = mapped
			} else {
				normalized[key] = child
			}

		case key == "dependencies":
			if nested, ok := child.(map[string]any); ok {
				mapped := make(map[string]any, len(nested))
				for name, dependency := range nested {
					mapped[name] = NormalizeJSONSchema(dependency)
				}
				normalized[key] = mapped
			} else {
				normalized[key] = child
			}

		case isSchemaArrayKey(key):
			if items, ok := child.([]any); ok {
				normalizedItems := make([]any, len(items))
				for i, item := range items {
					normalizedItems[i] = NormalizeJSONSchema(item)
				}
				normalized[key] = normalizedItems
			} else {
				normalized[key] = child
			}

		case key == "items":
			if items, ok := child.([]any); ok {
				normalizedItems := make([]any, len(items))
				for i, item := range items {
					normalizedItems[i] = NormalizeJSONSchema(item)
				}
				normalized[key] = normalizedItems
			} else {
				normalized[key] = NormalizeJSONSchema(child)
			}

		case isSchemaSingleKey(key):
			normalized[key] = NormalizeJSONSchema(child)

		default:
			normalized[key] = child
		}
	}
	return normalized
}

// SchemaChanged 判断规范化前后是否发生变化（用于记录有损转换诊断）。
func SchemaChanged(before, after any) bool {
	return !reflect.DeepEqual(before, after)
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
