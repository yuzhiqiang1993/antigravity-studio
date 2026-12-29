package model

// 设置页和本机控制面共用这三种预设。窗口切换和配置持久化由调用方决定。
const (
	SettingsPresetLight   = "light"
	SettingsPresetSaver   = "saver"
	SettingsPresetDefault = "default"
)

// ApplySettingsPreset 只修改预设涉及的字段，调用方可以在此之后应用用户的显式选择。
func ApplySettingsPreset(c *AppConfig, preset string) {
	switch preset {
	case SettingsPresetLight:
		c.LightweightMode = true
		c.TrayConfig.ShowOnlyIcon = false
		c.TrayConfig.Style = TrayTitleStyleCompact
		c.TrayConfig = NormalizeTrayTitleConfig(c.TrayConfig)
		c.SessionAutoRefreshSeconds = 60
	case SettingsPresetSaver:
		c.LightweightMode = true
		c.SubagentModelPolicy.Mode = SubagentModelModeInherit
		c.SubagentModelPolicy.ModelID = nil
		c.PolicyGuardianModelPolicy = PolicyGuardianModelPolicy{Mode: SubagentModelModeInherit}
	case SettingsPresetDefault:
		c.LightweightMode = false
		c.ReduceMotion = false
		c.SessionAutoRefreshSeconds = 60
		c.DesktopNotificationsEnabled = true
		c.SubagentModelPolicy = SubagentModelPolicy{Mode: SubagentModelModeOfficialDefault}
		c.PolicyGuardianModelPolicy = PolicyGuardianModelPolicy{Mode: SubagentModelModeOfficialDefault}
		c.ActivityPersistenceEnabled = true
		c.ActivityRetentionDays = 7
		c.CollectNonChatLogs = false
	}
}
