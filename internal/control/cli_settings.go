package control

import "flag"

// 设置只提交显式传入的参数。保留 flag 的标准解析、错误和帮助信息。
type settingsFlags struct {
	*flag.FlagSet
	assign map[string]func()
}

func newSettingsFlags() *settingsFlags {
	return &settingsFlags{FlagSet: newQuietFlagSet("settings"), assign: make(map[string]func())}
}

func (fs *settingsFlags) optionalBool(dst **bool, name, usage string) {
	v := fs.Bool(name, false, usage)
	fs.assign[name] = func() { *dst = v }
}

func (fs *settingsFlags) optionalString(dst **string, name, usage string) {
	v := fs.String(name, "", usage)
	fs.assign[name] = func() { *dst = v }
}

func bindDesktopPrefFlags(fs *settingsFlags) func(*settingsRequest) {
	var dp desktopPreferencesPatch
	var card accountCardViewPatch
	fs.optionalBool(&dp.RefreshBatchCheckAvailability, "refresh-batch-availability", "批量刷新额度时默认检查账号可用性")
	fs.optionalBool(&dp.RefreshSingleCheckAvailability, "refresh-single-availability", "单个刷新额度时默认检查账号可用性")
	fs.optionalString(&dp.ActivityListMode, "activity-list-mode", "活动列表模式 cluster | timeline")
	fs.optionalString(&dp.OverviewListMode, "overview-list-mode", "总览列表模式 cluster | timeline")
	fs.optionalBool(&dp.ThemePreviewAutoplay, "theme-preview-autoplay", "自动播放主题预览")
	fs.optionalString(&card.Density, "card-density", "账号卡片密度 standard | compact")
	fs.optionalString(&card.QuotaStyle, "card-quota-style", "额度样式 ring | bar")
	fs.optionalString(&card.ResetTime, "card-reset-time", "额度重置时间 countdown | full | hidden")
	fs.optionalString(&card.FeatureModels, "card-feature-models", "特性模型显示方式 summary | all | hidden")
	fs.optionalString(&card.NoteMode, "card-note-mode", "备注显示方式 filled | always | hidden")
	fs.optionalBool(&card.ShowTierBadge, "card-show-tier", "显示套餐标识")
	fs.optionalBool(&card.ShowRuntimeRow, "card-show-runtime", "显示运行状态")
	fs.optionalBool(&card.ShowCustomTags, "card-show-tags", "显示自定义标签")
	fs.optionalBool(&card.ShowProxy, "card-show-proxy", "显示账号代理")
	fs.optionalBool(&card.ShowBankedReset, "card-show-banked", "显示可用重置次数")
	fs.optionalBool(&card.ShowSyncTime, "card-show-sync-time", "显示同步时间")
	fs.optionalBool(&card.ShowDiagnostics, "card-show-diagnostics", "显示诊断信息")
	return func(req *settingsRequest) {
		if card != (accountCardViewPatch{}) {
			dp.CardView = &card
		}
		if dp != (desktopPreferencesPatch{}) {
			req.DesktopPreferences = &dp
		}
	}
}
