package nativeui

import (
	"slices"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 只合并本窗口实际修改的字段。工作区导入路径由会话页独立写入。
func mergeWindowPreferences(dst *store.DesktopPreferences, before, after store.DesktopPreferences) {
	mergePreference(&dst.ActivityListMode, before.ActivityListMode, after.ActivityListMode)
	mergePreference(&dst.OverviewListMode, before.OverviewListMode, after.OverviewListMode)
	mergePreference(&dst.ThemePreviewAutoplay, before.ThemePreviewAutoplay, after.ThemePreviewAutoplay)
	mergePreference(&dst.RefreshBatchCheckAvailability, before.RefreshBatchCheckAvailability, after.RefreshBatchCheckAvailability)
	mergePreference(&dst.RefreshSingleCheckAvailability, before.RefreshSingleCheckAvailability, after.RefreshSingleCheckAvailability)
	if !slices.Equal(before.SidebarOrder, after.SidebarOrder) || before.PasswordBookPinned != after.PasswordBookPinned {
		dst.SidebarOrder = after.SidebarOrder
		dst.PasswordBookPinned = after.PasswordBookPinned
	}

	c, a, b := &dst.CardViewConfig, before.CardViewConfig, after.CardViewConfig
	mergePreference(&c.Density, a.Density, b.Density)
	mergePreference(&c.QuotaStyle, a.QuotaStyle, b.QuotaStyle)
	mergePreference(&c.ResetTime, a.ResetTime, b.ResetTime)
	mergePreference(&c.FeatureModels, a.FeatureModels, b.FeatureModels)
	mergePreference(&c.NoteMode, a.NoteMode, b.NoteMode)
	mergePreference(&c.ShowTierBadge, a.ShowTierBadge, b.ShowTierBadge)
	mergePreference(&c.ShowRuntimeRow, a.ShowRuntimeRow, b.ShowRuntimeRow)
	mergePreference(&c.ShowCustomTags, a.ShowCustomTags, b.ShowCustomTags)
	mergePreference(&c.ShowProxy, a.ShowProxy, b.ShowProxy)
	mergePreference(&c.ShowBankedReset, a.ShowBankedReset, b.ShowBankedReset)
	mergePreference(&c.ShowSyncTime, a.ShowSyncTime, b.ShowSyncTime)
	mergePreference(&c.ShowDiagnostics, a.ShowDiagnostics, b.ShowDiagnostics)
}

func mergePreference[T bool | string](dst *T, before, after T) {
	if before != after {
		*dst = after
	}
}
