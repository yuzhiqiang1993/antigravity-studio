package model

// ComposerHUDSidebarConfig 宿主左侧边栏底部（设置上方）卡片配置：仅包含账号池与当前宿主登录账号/额度。
type ComposerHUDSidebarConfig struct {
	Enabled          bool   `json:"enabled"`
	Expanded         bool   `json:"expanded,omitempty"`
	ShowPoolQuota    bool   `json:"show_pool_quota,omitempty"`
	PoolFamily       string `json:"pool_family,omitempty"`
	PoolWindow       string `json:"pool_window,omitempty"`
	ShowPoolMembers  bool   `json:"show_pool_members,omitempty"`
	ShowHostAccount  bool   `json:"show_host_account,omitempty"`
	ShowAccountQuota bool   `json:"show_account_quota,omitempty"`
}

// DefaultComposerHUDSidebarConfig 返回默认左侧边栏配置：双池额度 + 当前宿主账号与额度（默认折叠为单行）。
func DefaultComposerHUDSidebarConfig() ComposerHUDSidebarConfig {
	return ComposerHUDSidebarConfig{
		Enabled:          true,
		ShowPoolQuota:    true,
		PoolFamily:       "both",
		ShowPoolMembers:  true,
		ShowHostAccount:  true,
		ShowAccountQuota: true,
	}
}

func normalizePoolFamily(raw string) string {
	switch raw {
	case "gemini", "claude", "both":
		return raw
	default:
		return ""
	}
}

func normalizePoolWindow(raw string) string {
	if raw == QuotaWindowFiveHour || raw == QuotaWindowWeekly {
		return raw
	}
	return ""
}

func normalizePoolSidebarConfig(raw *ComposerHUDSidebarConfig) *ComposerHUDSidebarConfig {
	if raw == nil {
		return nil
	}
	norm := *raw
	norm.PoolFamily = normalizePoolFamily(norm.PoolFamily)
	norm.PoolWindow = normalizePoolWindow(norm.PoolWindow)
	return &norm
}

// EffectivePoolSidebar 返回生效的左侧边栏配置；历史配置未显式设置时采用默认值。
func (c ComposerHUDConfig) EffectivePoolSidebar() ComposerHUDSidebarConfig {
	if c.PoolSidebar == nil {
		return DefaultComposerHUDSidebarConfig()
	}
	return *normalizePoolSidebarConfig(c.PoolSidebar)
}

// ComposerHUDPoolQuota 只向宿主传递聚合值与当前宿主登录账号信息，不包含池内其他成员身份或凭据。
type ComposerHUDPoolQuota struct {
	Hidden            bool                      `json:"hidden,omitempty"`
	Sidebar           *ComposerHUDSidebarConfig `json:"sidebar,omitempty"`
	ActiveFamily      string                    `json:"active_family,omitempty"`
	HostAccount       string                    `json:"host_account,omitempty"`
	HostDisabled      bool                      `json:"host_disabled,omitempty"`
	HostExcluded      bool                      `json:"host_excluded,omitempty"`
	HostQuota         *ComposerHUDQuotaSummary  `json:"host_quota,omitempty"`
	Threshold         int                       `json:"threshold"`
	FiveHourThreshold int                       `json:"five_hour_threshold,omitempty"`
	WeeklyThreshold   int                       `json:"weekly_threshold,omitempty"`
	Families          []ComposerHUDPoolFamily   `json:"families,omitempty"`
}

type ComposerHUDPoolFamily struct {
	Family    string                 `json:"family"`
	Members   int                    `json:"members"`
	Available int                    `json:"available"`
	FiveHour  *ComposerHUDPoolWindow `json:"five_hour,omitempty"`
	Weekly    *ComposerHUDPoolWindow `json:"weekly,omitempty"`
}

// ComposerHUDPoolWindow 以 1 Pro = 100% 累加，进度条使用剩余量与该窗口容量之比。
type ComposerHUDPoolWindow struct {
	Remaining float64 `json:"remaining"`
	Capacity  float64 `json:"capacity"`

	// 仅原生账号页展示，宿主 HUD 继续使用原来的净余量和容量。
	Reserved      float64 `json:"-"` // 每号实际剩余中被阈值保留的部分
	WeeklyBlocked float64 `json:"-"` // 超过 5h 阈值但受周额度限制的部分
}

// ActualRemaining 返回扣除调度预留和周窗口限制前的实际剩余。
func (w ComposerHUDPoolWindow) ActualRemaining() float64 {
	return w.Remaining + w.Reserved + w.WeeklyBlocked
}
