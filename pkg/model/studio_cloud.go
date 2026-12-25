package model

const (
	// DefaultStudioAPIBaseURL Studio 云端统计、公告与社区基准服务默认基址。
	DefaultStudioAPIBaseURL = "https://studio.agycockpit.com"
	// EnvStudioAPIBaseURL 覆写或关闭（off/none/false/0）Studio 云端服务基址的环境变量名。
	EnvStudioAPIBaseURL = "ANTIGRAVITY_STUDIO_API_BASE_URL"
)

// StudioAnnouncement 描述由后端按版本、平台和语言动态下发的客户端公告。
type StudioAnnouncement struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	Level       string `json:"level"` // "info" | "warning" | "important"
	ActionLabel string `json:"action_label,omitempty"`
	ActionURL   string `json:"action_url,omitempty"`
	Dismissible bool   `json:"dismissible"`
	Pinned      bool   `json:"pinned"`
	UpdatedAt   int64  `json:"updated_at"`
}
