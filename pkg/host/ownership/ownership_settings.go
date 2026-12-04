package ownership

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func readOwnershipSettings(path string) (string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "{}", nil
	}
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(string(data)) == "" {
		return "{}", nil
	}
	return string(data), nil
}

// OwnershipSetting 描述 JSONC 顶层字段在原文本中的字节边界与原始值。
type OwnershipSetting struct {
	Start, ValueStart, End int
	Value                  json.RawMessage
}

// SanitizeJSONCForOffsets 将 JSONC 中的注释（//、/* */）与尾随逗号替换成等长空格，
// 保持每个字段与原文本字节偏移 1:1 对应，从而在不破坏用户注释的前提下安全编辑。
func SanitizeJSONCForOffsets(raw []byte) []byte {
	out := slices.Clone(raw)
	inString := false
	for i := 0; i < len(out); i++ {
		var handled bool
		i, inString, handled = stepJSONCString(out, i, inString)
		if handled {
			continue
		}
		if out[i] == '/' && i+1 < len(out) {
			if out[i+1] == '/' {
				for i < len(out) && out[i] != '\n' {
					if out[i] != '\r' {
						out[i] = ' '
					}
					i++
				}
				continue
			}
			if out[i+1] == '*' {
				out[i] = ' '
				out[i+1] = ' '
				i += 2
				for i < len(out) {
					if out[i] == '*' && i+1 < len(out) && out[i+1] == '/' {
						out[i] = ' '
						out[i+1] = ' '
						i++
						break
					}
					if out[i] != '\n' && out[i] != '\r' {
						out[i] = ' '
					}
					i++
				}
				continue
			}
		}
	}
	// 消除尾随逗号（如 {"a": 1, } 或 [1, ]）
	inString = false
	for i := 0; i < len(out); i++ {
		var handled bool
		i, inString, handled = stepJSONCString(out, i, inString)
		if handled {
			continue
		}
		if out[i] == ',' {
			j := i + 1
			for j < len(out) && (out[j] == ' ' || out[j] == '\t' || out[j] == '\r' || out[j] == '\n') {
				j++
			}
			if j < len(out) && (out[j] == '}' || out[j] == ']') {
				out[i] = ' '
			}
		}
	}
	return out
}

// stepJSONCString 推进 JSON 字符串状态。handled 为真时调用方继续下一字节；
// 转义序列会把索引停在被转义字节上，交给 for 循环再前进一步。
func stepJSONCString(out []byte, i int, inString bool) (int, bool, bool) {
	if inString {
		if out[i] == '\\' && i+1 < len(out) {
			return i + 1, true, true
		}
		if out[i] == '"' {
			return i, false, true
		}
		return i, true, true
	}
	if out[i] == '"' {
		return i, true, true
	}
	return i, false, false
}

// ParseOwnershipSettings 支持标准 JSON 与带注释/尾逗号的 JSONC 对象，不删除注释或重排用户配置。
func ParseOwnershipSettings(content string) (map[string]OwnershipSetting, error) {
	data := SanitizeJSONCForOffsets([]byte(content))
	if !json.Valid(data) {
		return nil, fmt.Errorf("配置不是有效的 JSON 对象，未覆盖文件")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, fmt.Errorf("settings must be a JSON object")
	}
	fields := make(map[string]OwnershipSetting)
	for decoder.More() {
		start := int(decoder.InputOffset())
		for start < len(data) && (strings.ContainsRune(" \t\r\n,", rune(data[start]))) {
			start++
		}
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, ok := token.(string)
		if !ok {
			return nil, fmt.Errorf("invalid settings key")
		}
		valueStart := int(decoder.InputOffset())
		for valueStart < len(data) && strings.ContainsRune(" \t\r\n:", rune(data[valueStart])) {
			valueStart++
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		fields[key] = OwnershipSetting{start, valueStart, int(decoder.InputOffset()), value}
	}
	return fields, nil
}

// value == nil 删除字段，否则仅替换原值或在对象尾部插入，不重新序列化其他字段。
func editOwnershipSetting(content, key string, value json.RawMessage) (string, error) {
	fields, err := ParseOwnershipSettings(content)
	if err != nil {
		return "", err
	}
	if value != nil && !json.Valid(SanitizeJSONCForOffsets(value)) {
		return "", fmt.Errorf("invalid original settings value for %q", key)
	}
	field, exists := fields[key]
	if exists {
		if value != nil {
			return content[:field.ValueStart] + string(value) + content[field.End:], nil
		}
		start, end := field.Start, field.End
		previousEnd, nextStart := 0, len(content)
		for _, other := range fields {
			if other.End < start && other.End > previousEnd {
				previousEnd = other.End
			}
			if other.Start > end && other.Start < nextStart {
				nextStart = other.Start
			}
		}
		if previousEnd > 0 {
			start = previousEnd
		} else if nextStart < len(content) {
			end = nextStart
		}
		return content[:start] + content[end:], nil
	}
	if value == nil {
		return content, nil
	}
	sanitized := string(SanitizeJSONCForOffsets([]byte(content)))
	end := strings.LastIndex(sanitized, "}")
	if end < 0 {
		end = strings.LastIndex(content, "}")
	}
	separator := ""
	if len(fields) > 0 {
		prevIdx := end - 1
		for prevIdx >= 0 && strings.ContainsRune(" \t\r\n", rune(sanitized[prevIdx])) {
			prevIdx--
		}
		if prevIdx >= 0 && content[prevIdx] != ',' && content[prevIdx] != '{' {
			separator = ","
		}
	}
	encodedKey, _ := json.Marshal(key)
	return content[:end] + separator + "\n  " + string(encodedKey) + ": " + string(value) + "\n" + content[end:], nil
}

func (s *HostOwnershipStore) atomicWriteJSON(target string, v any) error {
	bytes, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteFileAtomically(target, bytes, true)
}

var (
	systemEnvMu       sync.RWMutex
	systemEnvReader   = readSystemEnvironmentUrlDefault
	systemEnvWriter   = writeSystemEnvironmentUrlDefault
	systemEnvUnsetter = unsetSystemEnvironmentUrlDefault
)

// SetSystemEnvHooksForTest 允许单元测试注入模拟的环境变量读写钩子
func SetSystemEnvHooksForTest(
	reader func() string,
	writer func(string) error,
	unsetter func() error,
) {
	systemEnvMu.Lock()
	defer systemEnvMu.Unlock()
	if reader == nil {
		systemEnvReader = readSystemEnvironmentUrlDefault
	} else {
		systemEnvReader = func(context.Context) (string, bool, error) {
			value := reader()
			return value, value != "", nil
		}
	}
	if writer == nil {
		systemEnvWriter = writeSystemEnvironmentUrlDefault
	} else {
		systemEnvWriter = writer
	}
	if unsetter == nil {
		systemEnvUnsetter = unsetSystemEnvironmentUrlDefault
	} else {
		systemEnvUnsetter = unsetter
	}
}

func readSystemEnvironmentState() (string, bool, error) {
	return readSystemEnvironmentStateContext(context.Background())
}

func readSystemEnvironmentStateContext(ctx context.Context) (string, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	systemEnvMu.RLock()
	fn := systemEnvReader
	systemEnvMu.RUnlock()
	return fn(ctx)
}

func writeSystemEnvironmentUrl(endpoint string) error {
	systemEnvMu.RLock()
	fn := systemEnvWriter
	systemEnvMu.RUnlock()
	return fn(endpoint)
}

func unsetSystemEnvironmentUrl() error {
	systemEnvMu.RLock()
	fn := systemEnvUnsetter
	systemEnvMu.RUnlock()
	return fn()
}

// SetSystemEnvironmentHooksForTest 支持不存在、空值、读取失败的隔离测试。
func SetSystemEnvironmentHooksForTest(reader func() (string, bool, error), writer func(string) error, unsetter func() error) {
	SetSystemEnvHooksForTest(nil, writer, unsetter)
	if reader != nil {
		systemEnvMu.Lock()
		systemEnvReader = func(context.Context) (string, bool, error) { return reader() }
		systemEnvMu.Unlock()
	}
}

// ExtractJetskiEndpoint 只读取顶层端点，避免误命中嵌套对象或字符串内容。
func ExtractJetskiEndpoint(content string) (string, bool) {
	fields, err := ParseOwnershipSettings(content)
	if err != nil {
		return "", false
	}
	field, ok := fields[IdeSettingKey]
	var endpoint *string
	if !ok || json.Unmarshal(field.Value, &endpoint) != nil || endpoint == nil {
		return "", false
	}
	return *endpoint, true
}

// updateJetskiEndpoint 仅改端点，不重新序列化整个配置；调用方先验证 JSON。
func updateJetskiEndpoint(content string, endpoint string) string {
	value, _ := json.Marshal(endpoint)
	updated, err := editOwnershipSetting(content, IdeSettingKey, value)
	if err != nil {
		return content
	}
	return updated
}

// restoreManagedJetskiEndpoint 把收据对应的托管端点回滚到接管前的值。
// 若端点已被外部改掉则保持文件原样；若除托管端点外没有其他改动，直接恢复原始内容，
// 避免重新序列化带来的格式漂移。
func restoreManagedJetskiEndpoint(content string, receipt *model.IdeReceipt) string {
	if receipt == nil {
		return content
	}
	current, ok := ExtractJetskiEndpoint(content)
	if !ok || (current != receipt.ManagedEndpoint && (receipt.PreviousManagedEndpoint == "" || current != receipt.PreviousManagedEndpoint)) {
		return content
	}
	if content == updateJetskiEndpoint(receipt.OriginalContent, current) {
		return receipt.OriginalContent
	}
	fields, err := ParseOwnershipSettings(receipt.OriginalContent)
	if err != nil {
		return content
	}
	// RawMessage 保留原 null/空串/缺失区别，且不会对引号做字符串拼接。
	updated, err := editOwnershipSetting(content, IdeSettingKey, fields[IdeSettingKey].Value)
	if err != nil {
		return content
	}
	return updated
}

// SplitUTF8BOM 拆分可选的 UTF-8 BOM 前缀与正文。
func SplitUTF8BOM(s string) (bom string, body string) {
	const utf8BOM = "\xef\xbb\xbf"
	if rest, ok := strings.CutPrefix(s, utf8BOM); ok {
		return utf8BOM, rest
	}
	return "", s
}

// UpsertJSONCStringField 在保留全部 JSONC 注释、格式和既有字段的前提下，设置或插入字符串类型字段。
func UpsertJSONCStringField(content, key, value string, fields map[string]OwnershipSetting) (string, error) {
	encodedValue, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	if field, exists := fields[key]; exists {
		return content[:field.ValueStart] + string(encodedValue) + content[field.End:], nil
	}

	sanitized := string(SanitizeJSONCForOffsets([]byte(content)))
	closingBrace := strings.LastIndex(sanitized, "}")
	if closingBrace < 0 {
		return "", fmt.Errorf("argv.json 缺少结束大括号")
	}

	encodedKey, err := json.Marshal(key)
	if err != nil {
		return "", err
	}
	indent := detectJSONCIndent(content, sanitized, fields)
	lineBreak := "\n"
	if strings.Contains(content, "\r\n") {
		lineBreak = "\r\n"
	}

	if len(fields) == 0 {
		openingBrace := strings.Index(sanitized, "{")
		if openingBrace >= 0 && closingBrace > openingBrace {
			between := content[openingBrace+1 : closingBrace]
			if strings.TrimSpace(between) == "" {
				return content[:openingBrace+1] + lineBreak + indent + string(encodedKey) + ": " + string(encodedValue) + lineBreak + content[closingBrace:], nil
			}
		}
		prefix := ""
		if closingBrace > 0 && content[closingBrace-1] != '\n' {
			prefix = lineBreak
		}
		return content[:closingBrace] + prefix + indent + string(encodedKey) + ": " + string(encodedValue) + lineBreak + content[closingBrace:], nil
	}

	lastEnd := 0
	for _, field := range fields {
		if field.End > lastEnd {
			lastEnd = field.End
		}
	}
	if lastEnd <= 0 || lastEnd > closingBrace {
		return "", fmt.Errorf("argv.json 末字段偏移越界")
	}

	hasTrailingComma := hasNonCommentComma(content[lastEnd:closingBrace])

	var b strings.Builder
	b.Grow(len(content) + len(encodedKey) + len(encodedValue) + 16)
	b.WriteString(content[:lastEnd])
	if !hasTrailingComma {
		b.WriteByte(',')
	}
	tail := content[lastEnd:closingBrace]
	b.WriteString(tail)
	if len(tail) > 0 && !strings.HasSuffix(tail, "\n") {
		b.WriteString(lineBreak)
	}
	b.WriteString(indent)
	b.Write(encodedKey)
	b.WriteString(": ")
	b.Write(encodedValue)
	b.WriteString(lineBreak)
	b.WriteString(content[closingBrace:])
	return b.String(), nil
}

// hasNonCommentComma 判断 JSONC 片段中（忽略 // 与 /* */ 注释后）是否已包含逗号。
func hasNonCommentComma(segment string) bool {
	for i := 0; i < len(segment); i++ {
		if segment[i] == '/' && i+1 < len(segment) {
			if segment[i+1] == '/' {
				i += 2
				for i < len(segment) && segment[i] != '\n' {
					i++
				}
				continue
			}
			if segment[i+1] == '*' {
				i += 2
				for i+1 < len(segment) && !(segment[i] == '*' && segment[i+1] == '/') {
					i++
				}
				i++
				continue
			}
		}
		if segment[i] == ',' {
			return true
		}
	}
	return false
}

// detectJSONCIndent 探测已有 JSONC 对象中的字段行首缩进风格（如 \t 或空格）。
func detectJSONCIndent(content, sanitized string, fields map[string]OwnershipSetting) string {
	for _, field := range fields {
		pos := field.Start
		if pos > len(sanitized) {
			continue
		}
		for pos < len(sanitized) && (sanitized[pos] == ' ' || sanitized[pos] == '\t' || sanitized[pos] == '\r' || sanitized[pos] == '\n' || sanitized[pos] == ',') {
			pos++
		}
		lineStart := strings.LastIndexByte(content[:pos], '\n')
		if lineStart >= 0 {
			indent := content[lineStart+1 : pos]
			if indent != "" && strings.Trim(indent, " \t") == "" {
				return indent
			}
		}
	}
	return "\t"
}
