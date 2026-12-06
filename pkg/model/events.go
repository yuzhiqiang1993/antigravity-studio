package model

// ProxyStatusEvent 代理服务状态变更事件（推送至前端 Gateway Hub 与系统托盘）
type ProxyStatusEvent struct {
	IsRunning bool   `json:"is_running"`
	Port      int    `json:"port"`
	Error     string `json:"error,omitempty"`
}

// HostStatusEvent 宿主状态变更事件（推送至前端宿主卡片）
type HostStatusEvent struct {
	HostType                HostType `json:"host_type"`
	Name                    string   `json:"name"`
	IsInstalled             bool     `json:"is_installed"`
	InstallPath             string   `json:"install_path,omitempty"`
	Version                 string   `json:"version,omitempty"`
	IsRunning               bool     `json:"is_running"`
	IntegrationState        string   `json:"integration_state"`
	RuntimeRouteState       string   `json:"runtime_route_state,omitempty"`
	RestartRequired         bool     `json:"restart_required,omitempty"`
	PassthroughActive       bool     `json:"passthrough_active,omitempty"`
	LocalGeminiApiKeyActive *bool    `json:"local_gemini_api_key_active,omitempty"`
	LocalGeminiApiKeySource string   `json:"local_gemini_api_key_source,omitempty"`
	Port                    int      `json:"port"`
}

// QuotaUpdateEvent 账号配额刷新事件（推送至前端账号卡片配额环）
type QuotaUpdateEvent struct {
	AccountID string               `json:"account_id"`
	Email     string               `json:"email"`
	Quota     AccountQuotaSnapshot `json:"quota"`
}

// AppInfo 桌面应用运行时元数据
type AppInfo struct {
	Name           string `json:"name"`
	Version        string `json:"version"`
	BuildTime      string `json:"build_time"`
	GoVersion      string `json:"go_version"`
	Platform       string `json:"platform"`
	Architecture   string `json:"architecture"`
	DataDir        string `json:"data_dir"`
	RuntimeDir     string `json:"runtime_dir"`
	AppID          string `json:"app_id"`
	ProxyPort      int    `json:"proxy_port"`
	IsProxyRunning bool   `json:"is_proxy_running"`
	// RepoURL / ReleasesURL / IssuesURL 关于页快捷入口，避免前端另存一份仓库地址。
	RepoURL     string `json:"repo_url"`
	ReleasesURL string `json:"releases_url"`
	IssuesURL   string `json:"issues_url"`
}

// MemoryTrimStats 内存修剪与垃圾回收结果
type MemoryTrimStats struct {
	BeforeAllocBytes  uint64 `json:"before_alloc_bytes"`
	AfterAllocBytes   uint64 `json:"after_alloc_bytes"`
	FreedAllocBytes   uint64 `json:"freed_alloc_bytes"`
	SysBytes          uint64 `json:"sys_bytes"`
	HeapAllocBytes    uint64 `json:"heap_alloc_bytes"`
	HeapSysBytes      uint64 `json:"heap_sys_bytes"`
	HeapReleasedBytes uint64 `json:"heap_released_bytes"`
	NumGC             uint32 `json:"num_gc"`
}

// RuntimePerformanceSnapshot 进程 CPU、系统 CPU 与内存快照。
type RuntimePerformanceSnapshot struct {
	// nil 表示未支持或采集失败；成功采集的零保留为 0，JSON 不省略字段。
	ProcessCPUPercent    *float64 `json:"process_cpu_percent"`
	NormalizedCPUPercent *float64 `json:"normalized_cpu_percent"`
	SystemCPUPercent     *float64 `json:"system_cpu_percent"`
	AvailableProcessors  int      `json:"available_processors"`
	PhysicalRSSBytes     *int64   `json:"physical_rss_bytes"`
	HeapAllocBytes       int64    `json:"heap_alloc_bytes"`
	HeapInuseBytes       int64    `json:"heap_inuse_bytes"`
	HeapSysBytes         int64    `json:"heap_sys_bytes"`
	HeapReleasedBytes    int64    `json:"heap_released_bytes"`
	StackInuseBytes      int64    `json:"stack_inuse_bytes"`
	StackSysBytes        int64    `json:"stack_sys_bytes"`
	MSpanInuseBytes      int64    `json:"mspan_inuse_bytes"`
	MSpanSysBytes        int64    `json:"mspan_sys_bytes"`
	MCacheInuseBytes     int64    `json:"mcache_inuse_bytes"`
	MCacheSysBytes       int64    `json:"mcache_sys_bytes"`
	OtherSysBytes        int64    `json:"other_sys_bytes"`
	SysBytes             int64    `json:"sys_bytes"`
	NumGoroutine         int      `json:"num_goroutine"`
	NumGC                uint32   `json:"num_gc"`
}

// Model 测试请求与结果别名契约
type TestModelRequest = ModelTestRequest
type TestModelResult = ModelTestResult

// OAuthCompletedEvent Google OAuth 授权完成事件
type OAuthCompletedEvent struct {
	Success bool         `json:"success"`
	Account *AccountInfo `json:"account,omitempty"`
	Error   string       `json:"error,omitempty"`
}
