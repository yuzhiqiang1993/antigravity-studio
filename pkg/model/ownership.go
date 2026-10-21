package model

import "encoding/json"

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
// 字段名必须与 CMP `HostOwnershipStore.LaunchReceipt` 完全一致（camelCase），
// 两个应用共享同一份 `host-launch-ownership.json`；早期 Go 版误用 snake_case，
// 导致读不出 CMP 写入的收据（IDE/APP/CLI 永远被判定为 DIRECT），
// 也会写出 CMP 无法识别的文件。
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

// EnvironmentReceipt 共享环境变量引用计数与接管收据
type EnvironmentReceipt struct {
	SchemaVersion    int    `json:"schema_version"`
	ManagedEndpoint  string `json:"managed_endpoint"`
	OriginalEndpoint string `json:"original_endpoint,omitempty"`
	AppOwner         bool   `json:"app_owner"`
	CliOwner         bool   `json:"cli_owner"`
	ExtensionOwner   bool   `json:"extension_owner"`
	IdeOwner         bool   `json:"ide_owner"`
}

func (r *EnvironmentReceipt) HasNoOwner() bool {
	return !r.AppOwner && !r.CliOwner && !r.ExtensionOwner && !r.IdeOwner
}

// IdeReceipt IDE 配置接管收据（快照原始文件内容以备回滚）
type IdeReceipt struct {
	SchemaVersion   int    `json:"schema_version"`
	SettingsPath    string `json:"settings_path"`
	ManagedEndpoint string `json:"managed_endpoint"`
	OriginalContent string `json:"original_content"`
}

// ExtensionReceipt VS Code 扩展配置接管收据
type ExtensionReceipt struct {
	SchemaVersion   int    `json:"schema_version"`
	SettingsPath    string `json:"settings_path"`
	ManagedEndpoint string `json:"managed_endpoint"`
	OriginalContent string `json:"original_content"`
}

// HostControlResult 宿主进程与服务控制回执
type HostControlResult struct {
	HostType HostType `json:"host_type"`
	Action   string   `json:"action"` // start, stop, restart, inject, restore
	Success  bool     `json:"success"`
	Message  string   `json:"message"`
	PID      int      `json:"pid,omitempty"`
}
