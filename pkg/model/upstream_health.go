package model

// UpstreamHealthKind 描述上游节点与官方目录链路的归因类别。
type UpstreamHealthKind string

const (
	UpstreamHealthHealthy             UpstreamHealthKind = "healthy"
	UpstreamHealthLocationUnsupported UpstreamHealthKind = "location_unsupported"
	UpstreamHealthProxyIntercepted    UpstreamHealthKind = "proxy_intercepted"
	UpstreamHealthNetworkUnreachable  UpstreamHealthKind = "network_unreachable"
	UpstreamHealthCatalogIncomplete   UpstreamHealthKind = "catalog_incomplete"
)

// UpstreamHealthStateStatus 节点整体健康态等级。
const (
	UpstreamStatusHealthy   = "healthy"
	UpstreamStatusDegraded  = "degraded"
	UpstreamStatusUnhealthy = "unhealthy"
)

// UpstreamHealthStatus 向前端广播的上游节点与官方模型目录健康快照。
type UpstreamHealthStatus struct {
	Status                  string             `json:"status"`
	Kind                    UpstreamHealthKind `json:"kind"`
	Source                  string             `json:"source,omitempty"`
	Message                 string             `json:"message,omitempty"`
	OutboundEndpoint        string             `json:"outbound_endpoint,omitempty"`
	DetectedAt              int64              `json:"detected_at,omitempty"`
	LastCheckedAt           int64              `json:"last_checked_at,omitempty"`
	LastHealthyAt           int64              `json:"last_healthy_at,omitempty"`
	CachedModelCount        int                `json:"cached_model_count"`
	ExpectedModelCount      int                `json:"expected_model_count,omitempty"`
	ObservedModelCount      int                `json:"observed_model_count,omitempty"`
	FromDiskCache           bool               `json:"from_disk_cache,omitempty"`
	ConsecutiveFailures     int                `json:"consecutive_failures,omitempty"`
	CatalogHost             string             `json:"catalog_host,omitempty"`
	CatalogAccountID        string             `json:"catalog_account_id,omitempty"`
	CatalogAccountEmail     string             `json:"catalog_account_email,omitempty"`
	CatalogLastOnlineSyncAt int64              `json:"catalog_last_online_sync_at,omitempty"`
}

// HostLaunchPreflightStatus 宿主拉起前模型目录预检结果状态。
const (
	HostLaunchPreflightOK      = "ok"
	HostLaunchPreflightWarning = "warning"
	HostLaunchPreflightSkipped = "skipped"
	HostLaunchPreflightFailed  = "failed"
)

// HostLaunchPreflightResult Studio 拉起或重启已接管宿主前的模型目录预检回执。
type HostLaunchPreflightResult struct {
	HostType                HostType           `json:"host_type"`
	Status                  string             `json:"status"`
	SkipReason              string             `json:"skip_reason,omitempty"`
	ErrorKind               UpstreamHealthKind `json:"error_kind,omitempty"`
	ErrorCategory           string             `json:"error_category,omitempty"` // node, catalog, account, unknown
	Message                 string             `json:"message,omitempty"`
	ModelCount              int                `json:"model_count"`
	HasCachedCatalog        bool               `json:"has_cached_catalog"`
	ExpectedModelCount      int                `json:"expected_model_count,omitempty"`
	ObservedModelCount      int                `json:"observed_model_count,omitempty"`
	OutboundEndpoint        string             `json:"outbound_endpoint,omitempty"`
	ReusedRecentSync        bool               `json:"reused_recent_sync,omitempty"`
	LocalGeminiApiKeyActive bool               `json:"local_gemini_api_key_active,omitempty"`
	LocalGeminiApiKeySource string             `json:"local_gemini_api_key_source,omitempty"`
}
