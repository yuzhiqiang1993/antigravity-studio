package nodecheck

import (
	"encoding/json"
	"errors"
	"strconv"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"go.yaml.in/yaml/v3"
)

const (
	yamlStringTag   = "!!str"
	yamlIntTag      = "!!int"
	yamlBoolTag     = "!!bool"
	yamlFloatTag    = "!!float"
	yamlNullTag     = "!!null"
	yamlMappingTag  = "!!map"
	yamlSequenceTag = "!!seq"
)

// 保留 YAML 原生类型直到字段校验完成。数字、数字字符串与显式 null 不互相转换。
type profileFields map[string]*yaml.Node

func fieldsOf(node *yaml.Node) profileFields {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	fields := make(profileFields, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i]
		if key.Tag != yamlStringTag {
			return nil
		}
		fields[key.Value] = node.Content[i+1]
	}
	return fields
}

func sequenceOf(node *yaml.Node) []*yaml.Node {
	if node == nil || node.Kind != yaml.SequenceNode {
		return nil
	}
	return node.Content
}

func newTextField(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: yamlStringTag, Value: value}
}

func numberField(n int) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: yamlIntTag, Value: strconv.Itoa(n)}
}

func fieldText(n *yaml.Node) string {
	if n != nil && n.Tag == yamlStringTag {
		return n.Value
	}
	return ""
}

func present(n *yaml.Node) bool { return n != nil && n.Tag != yamlNullTag }

func fieldNumber(n *yaml.Node) (int, bool) {
	var v int
	if n == nil || n.Tag != yamlIntTag || n.Decode(&v) != nil {
		return 0, false
	}
	return v, true
}

func enabled(n *yaml.Node) bool {
	var v bool
	return n != nil && n.Tag == yamlBoolTag && n.Decode(&v) == nil && v
}

// 内核配置只接受已校验的标量、字符串列表和受限的嵌套对象。
func (p profileFields) MarshalJSON() ([]byte, error) {
	fields := make(jsonwire.Object, len(p))
	for key, n := range p {
		if !present(n) {
			fields[key] = json.RawMessage("null")
			continue
		}
		switch n.Tag {
		case yamlStringTag:
			fields[key] = jsonwire.Scalar(n.Value)
		case yamlIntTag:
			value, ok := fieldNumber(n)
			if !ok {
				return nil, errors.New("invalid proxy number")
			}
			fields[key] = jsonwire.Scalar(value)
		case yamlBoolTag:
			fields[key] = jsonwire.Scalar(enabled(n))
		case yamlSequenceTag:
			var values []string
			if err := n.Decode(&values); err != nil {
				return nil, err
			}
			fields[key], _ = json.Marshal(values)
		case yamlMappingTag:
			raw, err := json.Marshal(fieldsOf(n))
			if err != nil {
				return nil, err
			}
			fields[key] = raw
		default:
			return nil, errors.New("unsupported proxy field")
		}
	}
	return json.Marshal(fields)
}
