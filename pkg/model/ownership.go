package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// LaunchReceipt 客户端独立启动代理端点收据
//
// 端点字段以 camelCase 写入；读取旧收据时也接受早期 Go 的 snake_case，schema_version 拼写不变。
type LaunchReceipt struct {
	SchemaVersion int    `json:"schema_version"`
	AppEndpoint   string `json:"appEndpoint,omitempty"`
	CliEndpoint   string `json:"cliEndpoint,omitempty"`
	IdeEndpoint   string `json:"ideEndpoint,omitempty"`
}

// UnmarshalJSON 同时兼容 camelCase与历史 Go 版本的 snake_case 写法。
func (r *LaunchReceipt) UnmarshalJSON(data []byte) error {
	var camel struct {
		SchemaVersion int    `json:"schema_version"`
		AppEndpoint   string `json:"appEndpoint"`
		CliEndpoint   string `json:"cliEndpoint"`
		IdeEndpoint   string `json:"ideEndpoint"`
	}
	if err := json.Unmarshal(data, &camel); err != nil {
		return err
	}
	var snake struct {
		SchemaVersion int    `json:"schema_version"`
		AppEndpoint   string `json:"app_endpoint"`
		CliEndpoint   string `json:"cli_endpoint"`
		IdeEndpoint   string `json:"ide_endpoint"`
	}
	_ = json.Unmarshal(data, &snake)

	r.SchemaVersion = camel.SchemaVersion
	if r.SchemaVersion == 0 {
		r.SchemaVersion = snake.SchemaVersion
	}
	r.AppEndpoint = FirstNonEmpty(camel.AppEndpoint, snake.AppEndpoint)
	r.CliEndpoint = FirstNonEmpty(camel.CliEndpoint, snake.CliEndpoint)
	r.IdeEndpoint = FirstNonEmpty(camel.IdeEndpoint, snake.IdeEndpoint)
	return nil
}

// FirstNonEmpty 返回第一个非空字符串。只含空白的字符串仍然算作有值。
func FirstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// FirstNonEmptyTrimmed 返回第一个去掉首尾空白后仍非空的字符串。
func FirstNonEmptyTrimmed(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// FirstTrimmedMapString 返回对象里第一个去掉首尾空白后仍非空的字符串字段。
// 非字符串、空白字符串和缺失字段都会跳过。
func FirstTrimmedMapString(obj map[string]any, keys ...string) string {
	for _, key := range keys {
		value, ok := obj[key].(string)
		if !ok {
			continue
		}
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// FirstMapBool 返回对象里第一个布尔字段。第二个结果表示是否找到。
func FirstMapBool(obj map[string]any, keys ...string) (bool, bool) {
	for _, key := range keys {
		if value, ok := obj[key].(bool); ok {
			return value, true
		}
	}
	return false, false
}

// EnvironmentReceipt 共享环境变量引用计数与接管收据。
// 沿用已有字段拼写，Go 新增的恢复元数据直接保存在同一收据中。
type EnvironmentReceipt struct {
	SchemaVersion    int     `json:"schema_version"`
	ManagedEndpoint  string  `json:"managedEndpoint"`
	OriginalEndpoint *string `json:"originalEndpoint"`
	// 改端口的系统调用失败/超时后，两种托管值都可能仍存在。
	PreviousManagedEndpoint string `json:"previousManagedEndpoint,omitempty"`
	AppOwner                bool   `json:"appOwner"`
	CliOwner                bool   `json:"cliOwner"`
	ExtensionOwner          bool   `json:"extensionOwner"`
	IdeOwner                bool   `json:"ideOwner"`
}

func (r *EnvironmentReceipt) HasNoOwner() bool {
	return !r.AppOwner && !r.CliOwner && !r.ExtensionOwner && !r.IdeOwner
}

// IdeReceipt IDE 配置接管收据（快照原始文件内容以备回滚）
type IdeReceipt struct {
	SchemaVersion   int    `json:"schema_version"`
	SettingsPath    string `json:"settingsPath"`
	ManagedEndpoint string `json:"managedEndpoint"`
	OriginalContent string `json:"originalContent"`
	// 写新端点前落盘，直到 settings 成功提交后才清除。
	PreviousManagedEndpoint string `json:"previousManagedEndpoint,omitempty"`
}

// ExtensionReceipt VS Code 扩展配置接管收据
type ExtensionReceipt struct {
	SchemaVersion   int    `json:"schema_version"`
	SettingsPath    string `json:"settingsPath"`
	ManagedEndpoint string `json:"managedEndpoint"`
	OriginalContent string `json:"originalContent"`
	// nil 表示旧收据没有字段所有权证据；空 map 表示接管未修改任何字段。

	RemovedFields map[string]json.RawMessage `json:"removedFields"`
}

// 读取环境与设置收据时，将早期 Go 的 snake_case 别名归入对应的 camelCase 字段。
// 两种拼写同时出现时必须相等，不能把显式 null/空串当作缺失再回退。
func decodeOwnershipReceipt(data []byte, target any, aliases map[string]string, booleanFields ...string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields == nil {
		return fmt.Errorf("ownership receipt must be an object")
	}
	for camel, snake := range aliases {
		value, exists := fields[snake]
		if !exists {
			continue
		}
		if other, exists := fields[camel]; exists {
			var a, b bytes.Buffer
			_ = json.Compact(&a, value)
			_ = json.Compact(&b, other)
			if !bytes.Equal(a.Bytes(), b.Bytes()) {
				return fmt.Errorf("conflicting ownership fields %s and %s", camel, snake)
			}
		}
		fields[camel] = value
		delete(fields, snake)
	}
	for key, raw := range fields {
		for _, name := range booleanFields {
			if !strings.EqualFold(key, name) {
				continue
			}
			// encoding/json 默认忽略大小写匹配，不能让变体绕过原始字段校验。
			if key != name {
				return fmt.Errorf("noncanonical ownership field %s", key)
			}
			value := string(bytes.TrimSpace(raw))
			if value != "true" && value != "false" {
				return fmt.Errorf("ownership field %s must be a boolean, not null or another type", name)
			}
		}
	}
	normalized, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	return json.Unmarshal(normalized, target)
}

func (r *EnvironmentReceipt) UnmarshalJSON(data []byte) error {
	type plain EnvironmentReceipt
	var value plain
	if err := decodeOwnershipReceipt(data, &value, map[string]string{
		"managedEndpoint": "managed_endpoint", "originalEndpoint": "original_endpoint",
		"appOwner": "app_owner", "cliOwner": "cli_owner",
		"extensionOwner": "extension_owner", "ideOwner": "ide_owner",
		"previousManagedEndpoint": "previous_managed_endpoint",
	}, "appOwner", "cliOwner", "extensionOwner", "ideOwner"); err != nil {
		return err
	}
	*r = EnvironmentReceipt(value)
	return nil
}

func (r *IdeReceipt) UnmarshalJSON(data []byte) error {
	type plain IdeReceipt
	var value plain
	if err := decodeOwnershipReceipt(data, &value, settingsReceiptAliases); err != nil {
		return err
	}
	*r = IdeReceipt(value)
	return nil
}

func (r *ExtensionReceipt) UnmarshalJSON(data []byte) error {
	type plain ExtensionReceipt
	var value plain
	if err := decodeOwnershipReceipt(data, &value, settingsReceiptAliases); err != nil {
		return err
	}
	*r = ExtensionReceipt(value)
	return nil
}

var settingsReceiptAliases = map[string]string{
	"settingsPath": "settings_path", "managedEndpoint": "managed_endpoint", "originalContent": "original_content",
	"previousManagedEndpoint": "previous_managed_endpoint", "removedFields": "removed_fields",
}

// HostControlResult 宿主进程与服务控制回执
type HostControlResult struct {
	HostType HostType `json:"host_type"`
	Action   string   `json:"action"` // start, stop, restart, inject, restore
	Success  bool     `json:"success"`
	Message  string   `json:"message"`
	PID      int      `json:"pid,omitempty"`
}
