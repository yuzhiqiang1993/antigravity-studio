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

// 自动注入项的稳定标识常量，用于前端展示与用户单项移除/恢复。
const (
	HostLaunchInjectionArgRemoteDebug = "arg:--remote-debugging-port=0"
	HostLaunchInjectionEnvGateway     = "env:CLOUD_CODE_URL"
	HostLaunchInjectionEnvHTTPProxy   = "env:HTTP_PROXY"
	HostLaunchInjectionEnvHTTPSProxy  = "env:HTTPS_PROXY"
	HostLaunchInjectionEnvNoProxy     = "env:NO_PROXY"
)

// IsRemovableHostLaunchInjection 判定指定自动注入项是否允许用户单独移除。
// NO_PROXY（保护登录回调与本机回环）与 CLOUD_CODE_URL（由网关接管收据托管）不允许在此绕过移除。
func IsRemovableHostLaunchInjection(id string) bool {
	switch strings.TrimSpace(id) {
	case HostLaunchInjectionArgRemoteDebug, HostLaunchInjectionEnvHTTPProxy, HostLaunchInjectionEnvHTTPSProxy:
		return true
	default:
		return false
	}
}

func normalizeExcludedHostKey(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(HostTypeApp):
		return string(HostTypeApp)
	case string(HostTypeIDE):
		return string(HostTypeIDE)
	case string(HostTypeExtension), string(HostTypeVSCode):
		return string(HostTypeExtension)
	default:
		return ""
	}
}

// NormalizeHostLaunchExcludedInjections 规范化并过滤用户排除的自动注入项，确保只保留合法宿主与可移除项。
func NormalizeHostLaunchExcludedInjections(raw map[string][]string) map[string][]string {
	if len(raw) == 0 {
		return nil
	}
	out := make(map[string][]string, len(raw))
	for hostKey, items := range raw {
		normHost := normalizeExcludedHostKey(hostKey)
		if normHost == "" || len(items) == 0 {
			continue
		}
		seen := make(map[string]struct{}, len(out[normHost])+len(items))
		for _, existing := range out[normHost] {
			seen[existing] = struct{}{}
		}
		for _, item := range items {
			id := strings.TrimSpace(item)
			if !IsRemovableHostLaunchInjection(id) {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out[normHost] = append(out[normHost], id)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// HostLaunchInjectionExcluded 检查某宿主的指定自动注入项是否已被用户显式移除。
func HostLaunchInjectionExcluded(excluded map[string][]string, hostType HostType, id string) bool {
	if len(excluded) == 0 || !IsRemovableHostLaunchInjection(id) {
		return false
	}
	normHost := normalizeExcludedHostKey(string(hostType))
	if normHost == "" {
		return false
	}
	checkList := func(list []string) bool {
		for _, item := range list {
			if strings.TrimSpace(item) == id {
				return true
			}
		}
		return false
	}
	if checkList(excluded[normHost]) {
		return true
	}
	if normHost == string(HostTypeExtension) {
		return checkList(excluded[string(HostTypeVSCode)])
	}
	return false
}

// HostLaunchArgItem 描述从 Studio 启动宿主时自动附加的单条命令行参数。
type HostLaunchArgItem struct {
	ID        string `json:"id"`
	Arg       string `json:"arg"`
	Source    string `json:"source"` // "composer_hud"
	Removable bool   `json:"removable"`
	Excluded  bool   `json:"excluded,omitempty"`
}

// HostLaunchEnvItem 描述从 Studio 启动宿主时自动注入的单条环境变量。
type HostLaunchEnvItem struct {
	ID        string `json:"id"`
	Key       string `json:"key"`
	Value     string `json:"value"`
	Source    string `json:"source"` // "gateway" | "proxy"
	Removable bool   `json:"removable"`
	Excluded  bool   `json:"excluded,omitempty"`
}

// HostLaunchPreview 描述从 Studio 启动指定桌面宿主时的自动注入参数与环境变量实时预览。
type HostLaunchPreview struct {
	HostType         HostType            `json:"host_type"`
	AutoArgs         []HostLaunchArgItem `json:"auto_args"`
	AutoEnv          []HostLaunchEnvItem `json:"auto_env"`
	ProxyEnvEnabled  bool                `json:"proxy_env_enabled"`
	ProxyEnvStatus   string              `json:"proxy_env_status"` // "injected" | "disabled" | "direct" | "auth_skipped" | "unavailable" | "excluded"
	ResolvedProxyURL string              `json:"resolved_proxy_url,omitempty"`
}

// HostLaunchCheckItem 表示宿主启动配置一键检测中的单个实测分项结果。
type HostLaunchCheckItem struct {
	ID        string `json:"id"`               // "host_path" | "loopback_bypass" | "proxy_tunnel" | "oauth_reachability"
	Status    string `json:"status"`           // "ok" | "warn" | "fail" | "skipped"
	Summary   string `json:"summary"`          // 简短结论（如代理地址、端口或放行状态）
	Detail    string `json:"detail,omitempty"` // 详细说明或失败排查建议
	LatencyMs int64  `json:"latency_ms,omitempty"`
}

// HostLaunchVerificationResult 汇总宿主启动参数与代理透传配置的一键真实检测结果。
type HostLaunchVerificationResult struct {
	HostType string                `json:"host_type"`
	Overall  string                `json:"overall"` // "ok" | "warn" | "fail"
	Summary  string                `json:"summary"`
	Preview  HostLaunchPreview     `json:"preview"`
	Checks   []HostLaunchCheckItem `json:"checks"`
}
