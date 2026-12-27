package model

import (
	"net/http"
	"regexp"
	"strings"
	"time"
)

// TokenRefreshSkewSeconds 提前续签窗口，单位为秒。
const TokenRefreshSkewSeconds = 60

var accountEmailPattern = regexp.MustCompile(`^[a-zA-Z0-9_.+-]+@[a-zA-Z0-9-]+\.[a-zA-Z0-9-.]+$`)

// IsValidAccountEmail 判定账号邮箱是否合法。
// 额外排除官方占位账号 default-user@antigravity。
func IsValidAccountEmail(email string) bool {
	trimmed := strings.TrimSpace(email)
	if trimmed == "" {
		return false
	}
	if strings.EqualFold(trimmed, "default-user@antigravity") {
		return false
	}
	return accountEmailPattern.MatchString(trimmed)
}

// IsValidAccount 判定账号数据是否可入库：
// 邮箱合法，且至少持有一个 access_token 或 refresh_token。
func IsValidAccount(acc AccountInfo) bool {
	if !IsValidAccountEmail(acc.Profile.Email) {
		return false
	}
	return strings.TrimSpace(acc.Tokens.AccessToken) != "" ||
		strings.TrimSpace(acc.Tokens.RefreshToken) != ""
}

// AccountStoreFile 对应 accounts.v1.json 根结构（完整保留 activeAccountId 与 customTags）
type AccountStoreFile struct {
	Version                  int           `json:"version"`
	Accounts                 []AccountInfo `json:"accounts"`
	ActiveAccountID          string        `json:"activeAccountId,omitempty"`
	CustomTags               []string      `json:"customTags"`
	SuppressedHostSyncEmails []string      `json:"suppressedHostSyncEmails,omitempty"`
}

type AccountStatus = string

const (
	AccountStatusActive  AccountStatus = "ACTIVE"
	AccountStatusStandby AccountStatus = "STANDBY"
	AccountStatusExpired AccountStatus = "EXPIRED"
	AccountStatusError   AccountStatus = "ERROR"
)

type AccountTier = string

const (
	TierFree       AccountTier = "FREE"
	TierPro        AccountTier = "PRO"
	TierUltra      AccountTier = "ULTRA"
	TierEnterprise AccountTier = "ENTERPRISE"
)

// TierFromEvidence 根据层级 id / name 判定套餐；known=false 表示无法识别。
func TierFromEvidence(id, name string) (AccountTier, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	name = strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.Contains(id, "ultra"), strings.Contains(name, "ultra"):
		return TierUltra, true
	case strings.Contains(id, "enterprise"), strings.Contains(name, "enterprise"):
		return TierEnterprise, true
	case id == "g1-pro-tier", strings.Contains(id, "pro"), strings.Contains(id, "premium"), strings.Contains(name, "google ai pro"), strings.Contains(name, "ai premium"):
		return TierPro, true
	case id == "free-tier", strings.Contains(name, "starter"), strings.Contains(name, "free"):
		return TierFree, true
	case strings.Contains(id, "standard"), strings.Contains(id, "basic"):
		// 需要付费许可的 standard/basic 层级。
		return TierPro, true
	default:
		return TierFree, false
	}
}

// UltraTier 表示用户手动标记的 Ultra 套餐倍率档位（空串表示按快照自动推断）。
type UltraTier = string

const (
	UltraTierAuto UltraTier = ""
	UltraTier5x   UltraTier = "5x"
	UltraTier20x  UltraTier = "20x"
)

// NormalizeUltraTier 规范化 Ultra 档位标记；空串恢复自动推断，其余仅接受 "5x" 或 "20x"。
func NormalizeUltraTier(raw string) (UltraTier, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return UltraTierAuto, true
	case "5x":
		return UltraTier5x, true
	case "20x":
		return UltraTier20x, true
	default:
		return "", false
	}
}

type ProviderStatus = string

const (
	ProviderStatusUntested    ProviderStatus = "UNTESTED"
	ProviderStatusAvailable   ProviderStatus = "AVAILABLE"
	ProviderStatusRateLimited ProviderStatus = "RATE_LIMITED"
	ProviderStatusRestricted  ProviderStatus = "RESTRICTED"
)

type AccountInfo struct {
	ID               string              `json:"id"`
	Profile          AccountProfile      `json:"profile"`
	Tokens           OAuthTokens         `json:"tokens"`
	IsActive         bool                `json:"is_active"`
	Disabled         bool                `json:"disabled,omitempty"` // 本机手动禁用，独立于凭据状态和调度排除名单。
	IsPinned         bool                `json:"is_pinned"`
	SortOrder        int                 `json:"sort_order"`
	Status           AccountStatus       `json:"status"` // ACTIVE, STANDBY, EXPIRED, ERROR
	AddedAt          int64               `json:"added_at"`
	LastRefreshedAt  int64               `json:"last_refreshed_at"`
	LastErrorMessage *string             `json:"last_error_message"`
	CustomNote       *string             `json:"custom_note"`
	Tags             []string            `json:"tags"`
	ProxyConfig      *AccountProxyConfig `json:"proxy_config"`
	// UltraTier 记录用户手动标记的 Ultra 倍率档位（"5x" | "20x"，空表示按快照自动推断）。
	UltraTier    UltraTier      `json:"ultra_tier,omitempty"`
	GeminiStatus ProviderStatus `json:"gemini_status"` // AVAILABLE, RATE_LIMITED, RESTRICTED, UNTESTED
	ClaudeStatus ProviderStatus `json:"claude_status"` // AVAILABLE, RATE_LIMITED, RESTRICTED, UNTESTED
	// CloudCodeProjectID 记录该账号经 loadCodeAssist 返回的真实 cloudaicompanionProject，供跨号接力与主动控制面请求复用。
	CloudCodeProjectID string `json:"cloud_code_project_id,omitempty"`
	// HasUsableCredential 仅用于 IPC 投影，发送前从真实凭据重算；持久化值不能用于调度判断。
	HasUsableCredential bool `json:"has_usable_credential"`
	// HasRefreshToken 仅用于 IPC 投影，发送前从真实 Refresh Token 重算；不信任持久化值。
	HasRefreshToken bool `json:"has_refresh_token"`
	// NeedsAICodeReauth 仅供界面提示个人账号切号前补授权，不影响调度资格。
	NeedsAICodeReauth bool `json:"needs_aicode_reauth,omitempty"`
}

type AccountProfile struct {
	Email     string      `json:"email"`
	Name      string      `json:"name"`
	AvatarURL string      `json:"avatarUrl"`
	Tier      AccountTier `json:"tier"` // PRO, FREE, ULTRA, ENTERPRISE
	PlanName  *string     `json:"planName,omitempty"`
}

const (
	AICodeScopeGranted = "granted"
	AICodeScopeMissing = "missing"
)

type RevokeRefreshTokenStatus = string

const (
	RevokeRefreshTokenRevoked        RevokeRefreshTokenStatus = "revoked"
	RevokeRefreshTokenAlreadyInvalid RevokeRefreshTokenStatus = "already_invalid"
	RevokeRefreshTokenNoLocalToken   RevokeRefreshTokenStatus = "no_local_token"
)

// RevokeRefreshTokenResult 描述远程撤销 Google 授权并清理本机凭据的结果。
type RevokeRefreshTokenResult struct {
	Status        RevokeRefreshTokenStatus `json:"status"`
	RemoteRevoked bool                     `json:"remote_revoked"`
	LocalCleared  bool                     `json:"local_cleared"`
}

type OAuthTokens struct {
	AccessToken     string  `json:"access_token"`
	RefreshToken    string  `json:"refresh_token"`
	ExpiryTimestamp int64   `json:"expiry_timestamp"`
	TokenType       string  `json:"token_type"`
	IDToken         *string `json:"id_token,omitempty"`
	// AICodeScope 只记录 Google 明确返回的授权结果。旧数据或未返回 scope 时为空。
	AICodeScope string `json:"aicode_scope,omitempty"`
}

// NormalizedExpiryUnix 将秒或毫秒级的 ExpiryTimestamp 统一归一化为 Unix 秒。
func (t OAuthTokens) NormalizedExpiryUnix() int64 {
	expirySec := t.ExpiryTimestamp
	if expirySec > 100_000_000_000 {
		expirySec /= 1000
	}
	return expirySec
}

// HasUsableAccessToken 判断当前是否持有非空且未过期的有效 AccessToken（排除 "host:" 占位符）。
func (t OAuthTokens) HasUsableAccessToken(now time.Time) bool {
	access := strings.TrimSpace(t.AccessToken)
	if access == "" || strings.HasPrefix(access, "host:") {
		return false
	}
	expirySec := t.NormalizedExpiryUnix()
	return expirySec == 0 || expirySec > now.Unix()
}

// IsExpiringSoon 判断凭据是否将在 bufferSeconds 内过期。
// 兼容秒级与毫秒级 ExpiryTimestamp，并识别空值或 "host:" 宿主占位令牌。
func (t OAuthTokens) IsExpiringSoon(bufferSeconds int64) bool {
	access := strings.TrimSpace(t.AccessToken)
	if (access == "" || strings.HasPrefix(access, "host:")) && strings.TrimSpace(t.RefreshToken) != "" {
		return true
	}
	expirySec := t.NormalizedExpiryUnix()
	if expirySec <= 0 {
		return false
	}
	return expirySec-time.Now().Unix() <= bufferSeconds
}

// IsExpired 判断凭据是否已完全过期。
func (t OAuthTokens) IsExpired() bool {
	return t.IsExpiringSoon(0)
}

// AccountProxyConfig 账号专属网络代理配置
type AccountProxyConfig struct {
	Enabled  bool                  `json:"enabled"`
	Protocol OutboundProxyProtocol `json:"protocol"` // "http", "socks5"
	Host     string                `json:"host"`
	Port     int                   `json:"port"`
	Username *string               `json:"username,omitempty"`
	Password *string               `json:"password,omitempty"`
}

// ActiveAccountSnapshot 对应 ~/.gemini/antigravity/active-account.json
type ActiveAccountSnapshot struct {
	Version    int    `json:"version"`
	AccountID  string `json:"accountId"`
	Email      string `json:"email"`
	Source     string `json:"source"`
	SwitchedAt int64  `json:"switchedAt"`
}

type AccountSwitchTargetStatus string

const (
	SwitchTargetNotRequested   AccountSwitchTargetStatus = "NOT_REQUESTED"
	SwitchTargetNotAvailable   AccountSwitchTargetStatus = "NOT_AVAILABLE"
	SwitchTargetConfigured     AccountSwitchTargetStatus = "CONFIGURED"
	SwitchTargetConfirmed      AccountSwitchTargetStatus = "CONFIRMED"
	SwitchTargetPendingRestart AccountSwitchTargetStatus = "PENDING_RESTART"
	SwitchTargetFailed         AccountSwitchTargetStatus = "FAILED"
)

type AccountSwitchOverallStatus string

const (
	SwitchOverallSuccess AccountSwitchOverallStatus = "SUCCESS"
	SwitchOverallWarning AccountSwitchOverallStatus = "WARNING"
	SwitchOverallError   AccountSwitchOverallStatus = "ERROR"
)

type AccountSwitchTargetResult struct {
	RollbackIncomplete bool                      `json:"-"` // 仅供本次切换汇总，不改变宿主收据或 RPC 载荷。
	Status             AccountSwitchTargetStatus `json:"status"`
	ActualEmail        *string                   `json:"actualEmail,omitempty"`
	Message            *string                   `json:"message,omitempty"`
}

type AccountSwitchReport struct {
	// Targets 使用固定 key：shared_file、system、ide、app、cli、extension。
	Targets               map[string]AccountSwitchTargetResult `json:"targets,omitempty"`
	TargetEmail           string                               `json:"targetEmail"`
	AppliedAccount        AccountInfo                          `json:"appliedAccount"`
	IDE                   AccountSwitchTargetResult            `json:"ide"`
	AppCli                AccountSwitchTargetResult            `json:"appCli"`
	IDEWasRunning         bool                                 `json:"ideWasRunning"`
	AppWasRunning         bool                                 `json:"appWasRunning"`
	OverallStatus         AccountSwitchOverallStatus           `json:"overallStatus"`
	PrimaryAccountUpdated bool                                 `json:"primaryAccountUpdated"`
	ErrorMessage          *string                              `json:"errorMessage,omitempty"`
}

type AccountSwitchRequest struct {
	TargetAccountID string `json:"targetAccountId"`
	ApplyToIDE      bool   `json:"applyToIde"`
	ApplyToAppCli   bool   `json:"applyToAppCli"`
	// 默认热切号。仅在用户明确勾选且执行前复查进程归属后，才重启对应的运行宿主。
	RestartIDE    bool `json:"restartIde"`
	RestartApp    bool `json:"restartApp"`
	RestartVSCode bool `json:"restartVsCode"`
}

// IsAccountSuspensionResponse 只有账号级的 400/403 停用响应可持久化为封禁。
func IsAccountSuspensionResponse(body string, status int) bool {
	return (status == http.StatusForbidden || status == http.StatusBadRequest) && IsAccountSuspendedMessage(body)
}

// IsAccountSuspendedMessage 判定错误信息是否属于账号级服务条款封禁或服务停用（如 ToS Violation / Project Suspended）。
func IsAccountSuspendedMessage(body string) bool {
	// 单独提及服务条款（如等待用户同意）不能证明账号停用。
	return matchesFailureMarker(body, suspensionMarkers)
}

// IsSuspended 判定账号当前是否携带已确认的服务封禁/停用记录。
func (a AccountInfo) IsSuspended() bool {
	return a.LastErrorMessage != nil && IsAccountSuspendedMessage(*a.LastErrorMessage)
}
