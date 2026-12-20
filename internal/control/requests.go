package control

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

// CLI 发送与服务端解码使用同一组请求结构，避免把内部配置直接传入控制面。
type controlRequest interface {
	loginRequest | codeRequest | poolRequest | deleteAccountRequest |
		hostRequest | hostControlRequest | hostClearRequest | enableHUDRequest | experimentsRequest |
		model.ControlBYOKUpsertRequest | testModelRequest | toggleBindingRequest | removeProviderRequest |
		themePathRequest | themeInstallRequest | themeCommunityInstallRequest | themeActivateHostRequest |
		model.SaveThemePackDraftRequest | themePackRequest | model.ApplyThemeRequest |
		themeExportAppRequest | themeUninstallRequest
}

// 命令行构造和 HTTP 解码共用字段定义。指针区分零值和未提供的可选参数。
type loginRequest struct {
	OpenBrowser *bool `json:"open_browser"`
	WaitSeconds int   `json:"wait_seconds"`
}

type codeRequest struct {
	Input string `json:"input"`
}

type poolRequest struct {
	Enabled                  *bool     `json:"enabled,omitempty"`
	Strategy                 *string   `json:"strategy,omitempty"`
	CandidateMinPercent      *int      `json:"candidate_min_percent,omitempty"`
	RateLimitCooldownSeconds *int      `json:"rate_limit_cooldown_seconds,omitempty"`
	ExcludedAccountIDs       *[]string `json:"excluded_account_ids,omitempty"`
}

type deleteAccountRequest struct {
	Target  string `json:"target"`
	Confirm bool   `json:"confirm"`
}

type hostRequest struct {
	Host string `json:"host"`
}

type hostControlRequest struct {
	Host          string `json:"host"`
	Action        string `json:"action"` // start | restart | stop
	Confirm       bool   `json:"confirm"`
	SkipPreflight bool   `json:"skip_preflight"`
}

type hostClearRequest struct {
	Host    string `json:"host"`
	Confirm bool   `json:"confirm"`
}

type enableHUDRequest struct {
	Host          string  `json:"host"`
	OptimizeModel *string `json:"optimize_model,omitempty"`
}

type experimentsRequest struct {
	Enabled   *bool           `json:"enabled,omitempty"`
	Overrides map[string]bool `json:"overrides"`
	Remove    []string        `json:"remove"`
	Replace   bool            `json:"replace"`
}

type testModelRequest struct {
	Target     string `json:"target"`
	CheckTools bool   `json:"check_tools"`
}

type toggleBindingRequest struct {
	BindingID string `json:"binding_id"`
}

type removeProviderRequest struct {
	ProviderID string `json:"provider_id"`
	Confirm    bool   `json:"confirm"`
}

type themePathRequest struct {
	Path string `json:"path"`
}

type themeInstallRequest struct {
	Path     string `json:"path"`
	Target   string `json:"target,omitempty"` // "host" | "studio"
	Apply    bool   `json:"apply,omitempty"`
	Activate bool   `json:"activate,omitempty"`
	Mode     string `json:"mode,omitempty"` // "" | "light" | "dark"
}

type themeCommunityInstallRequest struct {
	ThemeID  string `json:"theme_id"`
	Activate bool   `json:"activate,omitempty"`
	Mode     string `json:"mode,omitempty"` // "" | "light" | "dark"
}

type themeActivateHostRequest struct {
	Source string `json:"source,omitempty"` // "" | "antigravity_plugin" | "preset" | "pack"
	PackID string `json:"pack_id"`
	Mode   string `json:"mode,omitempty"` // "" | "light" | "dark"
}

type themePackRequest struct {
	Dir    string `json:"dir"`
	Output string `json:"output,omitempty"`
}

type themeExportAppRequest struct {
	Source string `json:"source,omitempty"`
	PackID string `json:"pack_id"`
}

type themeUninstallRequest struct {
	PackID  string `json:"pack_id"`
	Target  string `json:"target,omitempty"` // "" | "host" | "studio"
	Confirm bool   `json:"confirm"`
}
