package wire

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 命令行构造和 HTTP 解码共用字段定义。指针区分零值和未提供的可选参数。
type LoginRequest struct {
	Target          string                     `json:"target,omitempty"`
	OpenBrowser     *bool                      `json:"open_browser"`
	WaitSeconds     int                        `json:"wait_seconds"`
	BrowserTarget   *model.BrowserLaunchTarget `json:"browser_target,omitempty"`
	AutoBindBrowser bool                       `json:"auto_bind_browser,omitempty"`
}

type CodeRequest struct {
	Input string `json:"input"`
}

type PoolRequest = model.ControlRelayConfigInput

type DeleteAccountRequest struct {
	Target  string `json:"target"`
	Confirm bool   `json:"confirm"`
}

type AccountProxyRequest struct {
	TestBeforeSave bool   `json:"test_before_save,omitempty"`
	Target         string `json:"target"`
	Enabled        *bool  `json:"enabled,omitempty"`
	Protocol       string `json:"protocol,omitempty"`
	Host           string `json:"host,omitempty"`
	Port           int    `json:"port,omitempty"`
	Username       string `json:"username,omitempty"`
	Password       string `json:"password,omitempty"`
	PasswordEnv    string `json:"password_env,omitempty"`
}

type AccountSwitchRequest struct {
	Confirm       bool   `json:"confirm"`
	Target        string `json:"target"`
	ApplyIDE      bool   `json:"apply_ide"`
	ApplyAppCLI   bool   `json:"apply_app_cli"`
	RestartIDE    bool   `json:"restart_ide"`
	RestartApp    bool   `json:"restart_app"`
	RestartVSCode bool   `json:"restart_vscode"`
}

type AccountMetaRequest struct {
	Target   string    `json:"target"`
	Primary  *bool     `json:"primary,omitempty"`
	Pinned   *bool     `json:"pinned,omitempty"`
	Disabled *bool     `json:"disabled,omitempty"`
	Tags     *[]string `json:"tags,omitempty"`
	Note     *string   `json:"note,omitempty"`
	Tier     *string   `json:"ultra_tier,omitempty"`
}

type AccountTagRequest struct {
	Action  string `json:"action"` // create | rename | delete
	Tag     string `json:"tag"`
	NewTag  string `json:"new_tag,omitempty"`
	Confirm bool   `json:"confirm,omitempty"`
}

type QuotaRefreshRequest struct {
	All                bool   `json:"all,omitempty"`
	Target             string `json:"target,omitempty"`
	CheckAvailability  bool   `json:"check_availability,omitempty"`
	Enabled            *bool  `json:"enabled,omitempty"`
	ActiveSeconds      *int   `json:"active_seconds,omitempty"`
	BackgroundSeconds  *int   `json:"background_seconds,omitempty"`
	IdleRefreshEnabled *bool  `json:"idle_refresh_enabled,omitempty"`
	RefreshNow         bool   `json:"refresh_now"`
}

type AccountCheckRequest struct {
	Target string `json:"target"`
	Model  string `json:"model,omitempty"`
}

type AccountAvailabilityRequest struct {
	Target string `json:"target"`
}

type AccountClaimResetRequest struct {
	Target  string `json:"target"`
	ResetID string `json:"reset_id"`
	Confirm bool   `json:"confirm"`
}

type AccountRevokeRequest struct {
	Target  string `json:"target"`
	Confirm bool   `json:"confirm"`
}

type AccountWakeRequest struct {
	Action      string   `json:"action"` // status | quick | start | stop
	Target      string   `json:"target,omitempty"`
	Accounts    []string `json:"accounts,omitempty"`
	Targets     []string `json:"targets,omitempty"`
	Prompt      string   `json:"prompt,omitempty"`
	Concurrency int      `json:"concurrency,omitempty"`
	GeminiModel string   `json:"gemini_model,omitempty"`
	ClaudeModel string   `json:"claude_model,omitempty"`
	Confirm     bool     `json:"confirm,omitempty"`
}

type AccountClaudeScreenRequest struct {
	Action      string   `json:"action"` // status | start | stop | apply
	Accounts    []string `json:"accounts,omitempty"`
	ModelIDs    []string `json:"model_ids,omitempty"`
	Rounds      int      `json:"rounds,omitempty"`
	Concurrency int      `json:"concurrency,omitempty"`
	Confirm     bool     `json:"confirm,omitempty"`
}
