package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// HostOwnershipReceipt 收据统合结构
type HostOwnershipReceipt struct {
	SchemaVersion int                 `json:"schema_version"`
	Launch        *LaunchReceipt      `json:"launch,omitempty"`
	Environment   *EnvironmentReceipt `json:"environment,omitempty"`
	Ide           *IdeReceipt         `json:"ide,omitempty"`
	Extension     *ExtensionReceipt   `json:"extension,omitempty"`
}

// LaunchReceipt 客户端独立启动代理端点收据
//
// 沿用历史 camelCase 字段，读取时同时兼容早期 Go 的 snake_case。
// 兼容目标是旧数据向 Go 单向迁移，不要求已退役的 CMP 读取新版收据。
type LaunchReceipt struct {
	SchemaVersion int    `json:"schema_version"`
	AppEndpoint   string `json:"appEndpoint,omitempty"`
	CliEndpoint   string `json:"cliEndpoint,omitempty"`
	IdeEndpoint   string `json:"ideEndpoint,omitempty"`
}

// UnmarshalJSON 同时兼容 camelCase（CMP 标准）与历史 Go 版本的 snake_case 写法。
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
	r.AppEndpoint = firstNonEmptyString(camel.AppEndpoint, snake.AppEndpoint)
	r.CliEndpoint = firstNonEmptyString(camel.CliEndpoint, snake.CliEndpoint)
	r.IdeEndpoint = firstNonEmptyString(camel.IdeEndpoint, snake.IdeEndpoint)
	return nil
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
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

// CMP 使用 camelCase（唯独 schema_version 除外），早期 Go 使用 snake_case。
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
