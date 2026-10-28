package model

// AccountWakeTarget 账号配额唤醒目标模型族。
type AccountWakeTarget string

const (
	AccountWakeTargetGemini AccountWakeTarget = "GEMINI"
	AccountWakeTargetArgon  AccountWakeTarget = "ARGON"
	AccountWakeTargetClaude AccountWakeTarget = "CLAUDE"
)

// AccountWakeStatus 单账号唤醒执行状态。
type AccountWakeStatus string

const (
	AccountWakeStatusPending        AccountWakeStatus = "PENDING"
	AccountWakeStatusRunning        AccountWakeStatus = "RUNNING"
	AccountWakeStatusSuccess        AccountWakeStatus = "SUCCESS"
	AccountWakeStatusPartialSuccess AccountWakeStatus = "PARTIAL_SUCCESS"
	AccountWakeStatusRateLimited    AccountWakeStatus = "RATE_LIMITED"
	AccountWakeStatusFailed         AccountWakeStatus = "FAILED"
)

// AccountWakeItemState 单账号唤醒明细状态。
type AccountWakeItemState struct {
	AccountID            string            `json:"account_id"`
	Email                string            `json:"email"`
	Status               AccountWakeStatus `json:"status"`
	IsSelected           bool              `json:"is_selected"`
	Prompt               *string           `json:"prompt,omitempty"`
	GeminiModel          *string           `json:"gemini_model,omitempty"`
	GeminiResponse       *string           `json:"gemini_response,omitempty"`
	GeminiSuccess        *bool             `json:"gemini_success,omitempty"`
	GeminiMessage        *string           `json:"gemini_message,omitempty"`
	GeminiAssignedStatus *ProviderStatus   `json:"gemini_assigned_status,omitempty"`
	GeminiSkipped        *bool             `json:"gemini_skipped,omitempty"`
	ArgonModel           *string           `json:"argon_model,omitempty"`
	ArgonResponse        *string           `json:"argon_response,omitempty"`
	ArgonSuccess         *bool             `json:"argon_success,omitempty"`
	ArgonMessage         *string           `json:"argon_message,omitempty"`
	ArgonAssignedStatus  *ProviderStatus   `json:"argon_assigned_status,omitempty"`
	ArgonSkipped         *bool             `json:"argon_skipped,omitempty"`
	ClaudeModel          *string           `json:"claude_model,omitempty"`
	ClaudeResponse       *string           `json:"claude_response,omitempty"`
	ClaudeSuccess        *bool             `json:"claude_success,omitempty"`
	ClaudeMessage        *string           `json:"claude_message,omitempty"`
	ClaudeAssignedStatus *ProviderStatus   `json:"claude_assigned_status,omitempty"`
	ClaudeSkipped        *bool             `json:"claude_skipped,omitempty"`
	ErrorMessage         *string           `json:"error_message,omitempty"`
}

// AccountWakeProgress 批量唤醒整体进度。
type AccountWakeProgress struct {
	IsRunning     bool                            `json:"is_running"`
	TotalCount    int                             `json:"total_count"`
	FinishedCount int                             `json:"finished_count"`
	SuccessCount  int                             `json:"success_count"`
	FailedCount   int                             `json:"failed_count"`
	States        map[string]AccountWakeItemState `json:"states"`
}

// AccountWakeSelectionAccount 账号选择态对应的账号标识与邮箱。
type AccountWakeSelectionAccount struct {
	AccountID string `json:"account_id"`
	Email     string `json:"email"`
}

// AccountWakeRequest 启动一次批量唤醒。
type AccountWakeRequest struct {
	AccountIDs  []string            `json:"account_ids"`
	Targets     []AccountWakeTarget `json:"targets"`
	Concurrency int                 `json:"concurrency"`
	Prompt      string              `json:"prompt"`
	GeminiModel string              `json:"gemini_model,omitempty"`
	ClaudeModel string              `json:"claude_model,omitempty"`
}
