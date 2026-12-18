package model

// SessionHandoffTarget 定义跨端会话接力的目标宿主池。
const (
	SessionHandoffTargetCLI       = "cli"
	SessionHandoffTargetSharedApp = "shared_app"
)

// SessionHandoffProjectOption 表示接力到 App / IDE / VS Code 时可选的目标原生项目。
type SessionHandoffProjectOption struct {
	ProjectID    string   `json:"project_id"`
	ProjectName  string   `json:"project_name"`
	Folders      []string `json:"folders"`
	SessionCount int      `json:"session_count"`
}

// SessionHandoffRequest 表示发起单条会话跨端克隆接力的参数。
type SessionHandoffRequest struct {
	SessionID       string `json:"session_id"`
	Target          string `json:"target"`
	TargetProjectID string `json:"target_project_id,omitempty"`
	NewTitle        string `json:"new_title,omitempty"`
}

// SessionHandoffResult 表示跨端会话接力的执行结果。
type SessionHandoffResult struct {
	NewSessionID    string `json:"new_session_id"`
	Target          string `json:"target"`
	ProjectID       string `json:"project_id,omitempty"`
	ProjectName     string `json:"project_name,omitempty"`
	Title           string `json:"title"`
	CLICommand      string `json:"cli_command,omitempty"`
	LiveDelivered   int    `json:"live_delivered"`
	NeedsHostReload bool   `json:"needs_host_reload"`
}
