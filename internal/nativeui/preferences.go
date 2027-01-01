package nativeui

import (
	"log"
	"reflect"
	"slices"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func (w *window) bindPreferences(prefs *store.DesktopPreferences) {
	w.root.Prefs = prefs
	for _, id := range prefs.SidebarOrder {
		if id == "passwords" || id == "browsers" || id == store.SidebarAccountManager {
			w.browserTab = id == "browsers"
			break
		}
	}
	w.root.Sidebar = ui.NewSignalFunc(prefs.EffectiveSidebarOrder(), slices.Equal[[]string])

	// 保存、外部更新、窗口恢复共用串行队列。Load 只保留最后一个待执行任务，
	// 每次都与上次成功提交的窗口快照比较，保留中间合并的修改和撤销。
	last := *prefs
	var mu sync.Mutex
	var closed, pending bool
	syncSnapshot := func(next store.DesktopPreferences, closing bool) (store.DesktopPreferences, error) {
		mu.Lock()
		defer mu.Unlock()
		if closed {
			return last, nil
		}
		closed = closing
		if reflect.DeepEqual(last, next) {
			if closing {
				return last, nil
			}
			return store.LoadDesktopPreferences(w.svc.GetAppInfo().DataDir)
		}
		var latest store.DesktopPreferences
		err := store.UpdateDesktopPreferences(w.svc.GetAppInfo().DataDir, func(saved *store.DesktopPreferences) {
			mergeWindowPreferences(saved, last, next)
			latest = *saved
		})
		if err == nil {
			last = next
		}
		return latest, err
	}
	syncPreferences := func() {
		next := *prefs
		var latest store.DesktopPreferences
		w.root.Load("preferences", func() error {
			var err error
			latest, err = syncSnapshot(next, false)
			return err
		}, func(err error) {
			if err != nil {
				w.root.Error(err)
				return
			}
			pending = false
			// 只有没有后续任务时才发布，防止旧结果覆盖进行中的交互。
			mu.Lock()
			last = latest
			mu.Unlock()
			if !reflect.DeepEqual(*prefs, latest) {
				w.root.ApplyPreferences(latest)
			}
		})
	}
	w.root.SavePreferences = func() {
		pending = true
		syncPreferences()
	}
	// 卸载后页面队列不会再执行。只在有未完成的编辑时等待在途操作并提交最后的差量。
	ui.OnCleanup(func() {
		if pending {
			if _, err := syncSnapshot(*prefs, true); err != nil {
				log.Printf("[Native] 关窗时未能保存界面偏好: %v", err)
			}
		}
	})
	w.root.On("desktop_preferences_updated", syncPreferences)
	w.root.Post(syncPreferences) // 轻量模式重建窗口时，内存快照可能已过期。
}

// 只合并本窗口实际修改的字段。工作区导入路径由会话页独立写入。
func mergeWindowPreferences(dst *store.DesktopPreferences, before, after store.DesktopPreferences) {
	mergePreference(&dst.ActivityListMode, before.ActivityListMode, after.ActivityListMode)
	mergePreference(&dst.OverviewListMode, before.OverviewListMode, after.OverviewListMode)
	mergePreference(&dst.ThemePreviewAutoplay, before.ThemePreviewAutoplay, after.ThemePreviewAutoplay)
	mergePreference(&dst.RefreshBatchCheckAvailability, before.RefreshBatchCheckAvailability, after.RefreshBatchCheckAvailability)
	mergePreference(&dst.RefreshSingleCheckAvailability, before.RefreshSingleCheckAvailability, after.RefreshSingleCheckAvailability)
	if !slices.Equal(before.SwitchRestartHosts, after.SwitchRestartHosts) {
		dst.SwitchRestartHosts = slices.Clone(after.SwitchRestartHosts)
	}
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
