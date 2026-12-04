package model

import (
	"fmt"
	"regexp"
	"strings"
)

// MaxHostExperimentOverrides 单次配置允许保存的宿主实验标志覆写上限。
const MaxHostExperimentOverrides = 128

var hostExperimentFlagPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$`)

// HostExperimentsConfig 控制本地网关对宿主 /v1internal:listExperiments 响应的实验标志覆写规则。
type HostExperimentsConfig struct {
	Enabled   bool            `json:"enabled"`
	Overrides map[string]bool `json:"overrides,omitempty"`
}

// HostExperimentsStatus 汇总网关对宿主实验接口的拦截与生效遥测状态。
type HostExperimentsStatus struct {
	RelayProxyRunning     bool   `json:"relay_proxy_running"`
	Enabled               bool   `json:"enabled"`
	ActiveOverrideCount   int    `json:"active_override_count"`
	InterceptCount        int64  `json:"intercept_count"`
	LastInterceptedAtMs   int64  `json:"last_intercepted_at_ms"`
	LastAppliedCount      int    `json:"last_applied_count"`
	LastUpstreamFlagCount int    `json:"last_upstream_flag_count"`
	LastClientSource      string `json:"last_client_source,omitempty"`
	LastError             string `json:"last_error,omitempty"`
}

func (status HostExperimentsStatus) WithExperimentConfig(cfg HostExperimentsConfig) HostExperimentsStatus {
	status.Enabled = cfg.Enabled
	status.ActiveOverrideCount = len(cfg.Overrides)
	return status
}

// IsValidHostExperimentFlagName 校验实验标志名是否为受支持的合法标识符。
func IsValidHostExperimentFlagName(name string) bool {
	return hostExperimentFlagPattern.MatchString(name)
}

// NormalizeHostExperimentsConfig 校验并规范化宿主实验标志覆写配置，非法键名或超限时返回明确错误。
func NormalizeHostExperimentsConfig(cfg HostExperimentsConfig) (HostExperimentsConfig, error) {
	if len(cfg.Overrides) == 0 {
		cfg.Overrides = nil
		return cfg, nil
	}
	normalized := make(map[string]bool, len(cfg.Overrides))
	for rawKey, val := range cfg.Overrides {
		key := strings.TrimSpace(rawKey)
		if key == "" {
			return cfg, fmt.Errorf("实验标志名不能为空")
		}
		if !IsValidHostExperimentFlagName(key) {
			return cfg, fmt.Errorf("实验标志名 %q 格式无效，仅支持字母、数字、点、下划线和连字符", key)
		}
		normalized[key] = val
	}
	if len(normalized) > MaxHostExperimentOverrides {
		return cfg, fmt.Errorf("实验标志覆写数量不能超过 %d 项", MaxHostExperimentOverrides)
	}
	if len(normalized) == 0 {
		cfg.Overrides = nil
		return cfg, nil
	}
	cfg.Overrides = normalized
	return cfg, nil
}

// SanitizeHostExperimentsConfig 在读取磁盘历史配置时清洗异常字段，避免损坏配置阻断启动。
func SanitizeHostExperimentsConfig(cfg HostExperimentsConfig) HostExperimentsConfig {
	if len(cfg.Overrides) == 0 {
		cfg.Overrides = nil
		return cfg
	}
	sanitized := make(map[string]bool, min(len(cfg.Overrides), MaxHostExperimentOverrides))
	for rawKey, val := range cfg.Overrides {
		key := strings.TrimSpace(rawKey)
		if !IsValidHostExperimentFlagName(key) {
			continue
		}
		sanitized[key] = val
		if len(sanitized) >= MaxHostExperimentOverrides {
			break
		}
	}
	if len(sanitized) == 0 {
		cfg.Overrides = nil
		return cfg
	}
	cfg.Overrides = sanitized
	return cfg
}
