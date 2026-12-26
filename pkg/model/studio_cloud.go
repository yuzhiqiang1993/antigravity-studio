package model

import (
	"net/url"
	"strings"
)

const (
	// DefaultStudioAPIBaseURL Studio 云端统计、公告与社区基准服务默认基址。
	DefaultStudioAPIBaseURL = "https://studio.agycockpit.com"
	// EnvStudioAPIBaseURL 覆写或关闭（off/none/false/0）Studio 云端服务基址的环境变量名。
	EnvStudioAPIBaseURL = "ANTIGRAVITY_STUDIO_API_BASE_URL"
)

// ResolveStudioAPIBaseURL 本地主题源默认禁用云端统计，显式 API 设置优先。
func ResolveStudioAPIBaseURL(override, registry string) string {
	if value := strings.TrimSpace(override); value != "" {
		switch strings.ToLower(value) {
		case "off", "none", "false", "0":
			return ""
		}
		return NormalizeHTTPBaseURL(value)
	}
	registry = strings.ToLower(registry)
	if strings.Contains(registry, LoopbackIPv4) || strings.Contains(registry, "localhost") {
		return ""
	}
	return DefaultStudioAPIBaseURL
}

func NormalizeHTTPBaseURL(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ""
	}
	return trimmed
}

// StudioAnnouncementPayload 承载多形态动态公告（官方重置 / X 推文 / 版本图文）的结构化扩展信息。
type StudioAnnouncementPayload struct {
	EventID          string   `json:"event_id,omitempty"`
	EventKind        string   `json:"event_kind,omitempty"`
	ResetType        string   `json:"reset_type,omitempty"`
	Scope            string   `json:"scope,omitempty"`
	EventAt          int64    `json:"event_at,omitempty"`
	ScheduledFor     int64    `json:"scheduled_for,omitempty"`
	Author           string   `json:"author,omitempty"`
	EchoCount        int      `json:"echo_count,omitempty"`
	Verification     string   `json:"verification,omitempty"`
	RawText          string   `json:"raw_text,omitempty"`
	SourceURL        string   `json:"source_url,omitempty"`
	AvgIntervalDays  float64  `json:"avg_interval_days,omitempty"`
	DaysSinceLast    int      `json:"days_since_last,omitempty"`
	AttributionText  string   `json:"attribution_text,omitempty"`
	AttributionURL   string   `json:"attribution_url,omitempty"`
	License          string   `json:"license,omitempty"`
	InActiveWindow   bool     `json:"in_active_window,omitempty"`
	ShowRefreshQuota bool     `json:"show_refresh_quota,omitempty"`
	TweetURL         string   `json:"tweet_url,omitempty"`
	AuthorName       string   `json:"author_name,omitempty"`
	AuthorHandle     string   `json:"author_handle,omitempty"`
	AuthorAvatar     string   `json:"author_avatar,omitempty"`
	MediaURLs        []string `json:"media_urls,omitempty"`
	PublishedAt      int64    `json:"published_at,omitempty"`
	CoverImageURL    string   `json:"cover_image_url,omitempty"`
	Highlights       []string `json:"highlights,omitempty"`
}

// StudioAnnouncement 描述由后端按版本、平台和语言动态下发的客户端公告或多形态动态。
type StudioAnnouncement struct {
	ID          string                     `json:"id"`
	Kind        string                     `json:"kind,omitempty"` // "notice" | "x_post" | "release" | "gemini_reset"
	Title       string                     `json:"title"`
	Body        string                     `json:"body"`
	Level       string                     `json:"level"` // "info" | "warning" | "important"
	ActionLabel string                     `json:"action_label,omitempty"`
	ActionURL   string                     `json:"action_url,omitempty"`
	Payload     *StudioAnnouncementPayload `json:"payload,omitempty"`
	Dismissible bool                       `json:"dismissible"`
	Pinned      bool                       `json:"pinned"`
	UpdatedAt   int64                      `json:"updated_at"`
}

// StudioAnnouncementFeed 包含当前生效的公告列表及官方 Gemini 额度重置摘要。
type StudioAnnouncementFeed struct {
	Items        []StudioAnnouncement       `json:"items"`
	ResetSummary *StudioAnnouncementPayload `json:"reset_summary,omitempty"`
}
