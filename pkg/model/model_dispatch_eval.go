package model

// DispatchModelSeriesOption 表示「模型优先账号」配置面板中的一个可选逻辑模型系列。
type DispatchModelSeriesOption struct {
	SeriesKey               string   `json:"seriesKey"`
	DisplayName             string   `json:"displayName"`
	Family                  string   `json:"family"`
	HasActiveAccountSupport bool     `json:"hasActiveAccountSupport"`
	OnlyInDisabledSnapshots bool     `json:"onlyInDisabledSnapshots"`
	SortOrder               *int64   `json:"sortOrder,omitempty"`
	Aliases                 []string `json:"aliases"`
}

// DispatchAccountAvailability 描述单个账号针对特定模型系列在后端真实准入规则下的可用性。
// ReasonCode 取值与前端展示原因一一对应：
// "", "excluded", "invalid_credential", "forbidden", "error",
// "rate_limited", "model_unsupported", "quota_exhausted"。
type DispatchAccountAvailability struct {
	Available  bool   `json:"available"`
	ReasonCode string `json:"reason_code,omitempty"`
	Detail     string `json:"detail,omitempty"`
}

// ModelDispatchEvaluation 是后端账号池对「模型优先账号」草稿配置的权威只读评估结果。
type ModelDispatchEvaluation struct {
	SeriesOptions []DispatchModelSeriesOption                       `json:"series_options"`
	Availability  map[string]map[string]DispatchAccountAvailability `json:"availability"`
}
