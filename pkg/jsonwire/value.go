package jsonwire

// Value 是不可变的开放 JSON 字段。空值在可选字段中与未提供相同。
// 解析时沿用旧版数字精度与键排序，保证配置和备份的编码稳定。
type Value string

func (v *Value) UnmarshalJSON(raw []byte) error {
	if string(raw) == "null" {
		*v = ""
		return nil
	}
	text, err := NormalizeValue(raw)
	if err == nil {
		*v = Value(text)
	}
	return err
}

func (v Value) MarshalJSON() ([]byte, error) {
	if v == "" {
		return []byte("null"), nil
	}
	return []byte(v), nil
}

// Text 返回原始字符串，不把数字、空对象等值强制转换为文本。
func (v Value) Text() (string, bool) { return String([]byte(v)) }
