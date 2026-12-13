package model

// NodeCheckSource 只暴露本机配置的显示名和引用，不传递原文、路径或订阅地址。
type NodeCheckSource struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Client string `json:"client"`
}

type NodeCheckKernel struct {
	ID        string `json:"id"`
	Path      string `json:"path"`
	Automatic bool   `json:"automatic"`
}

type NodeCheckSources struct {
	DirectAllowed bool              `json:"direct_allowed"`
	Profiles      []NodeCheckSource `json:"profiles"`
	Kernels       []NodeCheckKernel `json:"kernels"`
}

// NodeCheckRequest 配置和内核仅接受后端已发现或原生选择器返回的引用。
type NodeCheckRequest struct {
	Direct    bool     `json:"direct"`
	SourceIDs []string `json:"source_ids"`
	KernelID  string   `json:"kernel_id"`
	Ports     string   `json:"ports"`
}

// NodeCheckResult 推荐只引用机场和节点显示名，不包含节点连接参数或原始公网 IP。
type NodeCheckResult struct {
	Provider      string `json:"provider"`
	Name          string `json:"name"`
	Protocol      string `json:"protocol"`
	Compatibility bool   `json:"compatibility"`
	Region        string `json:"region"`
	ExitGroup     string `json:"exit_group"`
	ExitChanged   bool   `json:"exit_changed"`
	Status        string `json:"status"`
	Rank          int    `json:"rank"`
	LatencyMS     int64  `json:"latency_ms"`
	Success       int    `json:"success"`
	WorstMS       int64  `json:"worst_ms"`
	MeanMS        int64  `json:"mean_ms"`
	BytesPerSec   int64  `json:"bytes_per_sec"`
	Transfers     int    `json:"transfers"`
}

// NodeCheckActiveItem 描述体检过程中正在探测的单条线路及当前子步骤（仅含脱敏展示字段）。
type NodeCheckActiveItem struct {
	Provider  string `json:"provider"`
	Name      string `json:"name"`
	Protocol  string `json:"protocol"`
	Region    string `json:"region,omitempty"`
	Step      string `json:"step"`
	Current   int    `json:"current,omitempty"`
	Total     int    `json:"total,omitempty"`
	LatencyMS int64  `json:"latency_ms,omitempty"`
}

// NodeCheckSnapshot 进度按阶段计数，运行中附带在途节点与近期完成流水，结束后携带完整结果。
type NodeCheckSnapshot struct {
	RunID     int64                 `json:"run_id"`
	Revision  int64                 `json:"revision"`
	Stage     string                `json:"stage"`
	Total     int                   `json:"total"`
	Completed int                   `json:"completed"`
	Skipped   int                   `json:"skipped"`
	Notices   int                   `json:"notices"`
	Qualified int                   `json:"qualified"`
	Error     string                `json:"error"`
	CheckedAt int64                 `json:"checked_at,omitempty"`
	Active    []NodeCheckActiveItem `json:"active,omitempty"`
	Recent    []NodeCheckResult     `json:"recent,omitempty"`
	Results   []NodeCheckResult     `json:"results"`
}
