package settings

import (
	"errors"
	"reflect"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

const saveKey = "settings.save"

// 页面只保留设置模块自身管理的字段。完整配置（含凭据）只在后台读取和提交。
func preferences(c model.AppConfig) model.AppConfig {
	outbound := c.OutboundProxy
	outbound.Auth = nil
	return model.AppConfig{
		ConfigRevision: c.ConfigRevision, Language: c.Language, ReduceMotion: c.ReduceMotion,
		TrayConfig: c.TrayConfig, GlobalShowWindowShortcut: c.GlobalShowWindowShortcut,
		GlobalToggleTrayShortcut:    c.GlobalToggleTrayShortcut,
		DesktopNotificationsEnabled: c.DesktopNotificationsEnabled,
		IgnoredVersion:              c.IgnoredVersion, SubagentModelPolicy: c.SubagentModelPolicy,
		PolicyGuardianModelPolicy: c.PolicyGuardianModelPolicy, CustomPricingPath: c.CustomPricingPath,
		CollectNonChatLogs: c.CollectNonChatLogs, ActivityPersistenceEnabled: c.ActivityPersistenceEnabled,
		ActivityRetentionDays: c.ActivityRetentionDays, LightweightMode: c.LightweightMode,
		GraphicsRenderMode:        c.GraphicsRenderMode,
		SessionAutoRefreshSeconds: c.SessionAutoRefreshSeconds, DeveloperMode: c.DeveloperMode,
		GoProxyPort: c.GoProxyPort, OutboundProxy: outbound,
		HostLaunchProxyEnvEnabled: c.HostLaunchProxyEnvEnabled,
		AITitleModel:              c.AITitleModel,
		ComposerHUD:               model.ComposerHUDConfig{OptimizeModel: c.ComposerHUD.OptimizeModel},
	}
}

func stringValue(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (e *editor) reload() {
	svc := e.Svc
	var cfg model.AppConfig
	e.Load("settings.config", func() error {
		cfg = preferences(svc.GetConfig())
		return nil
	}, func(err error) {
		if err != nil {
			e.loadFailed.Set(true)
			e.Error(err)
			return
		}
		e.accept(cfg)
	})
}

func (e *editor) accept(cfg model.AppConfig) {
	if cfg.ConfigRevision < e.revision {
		return
	}
	e.loadFailed.Set(false)
	e.revision = cfg.ConfigRevision
	// 不相关的版本变化不重建控件，也不打断正在编辑的文本。
	cfg.ConfigRevision = 0
	if reflect.DeepEqual(e.saved.Peek(), &cfg) {
		return
	}
	if !e.pathDirty() || strings.TrimSpace(e.path.Peek()) == stringValue(cfg.CustomPricingPath) {
		e.resetPath(&cfg)
	}
	e.saved.Set(&cfg)
	if d := e.restored; d != nil {
		e.restored = nil
		// 上次离开时提交可能仍在途中。先对比最新值，恢复草稿时绝不自动重放写操作。
		check := cfg
		changed, err := d.apply(&check, false)
		if err != nil || changed {
			e.pending.Set(d)
			e.conflict.Set(errors.Is(err, service.ErrConfigConflict))
		}
	}
}

func (e *editor) resetPath(cfg *model.AppConfig) {
	e.pathBase.Set(stringValue(cfg.CustomPricingPath))
	e.path.Set(e.pathBase.Peek())
}

func (e *editor) pathDirty() bool {
	return strings.TrimSpace(e.path.Get()) != e.pathBase.Get()
}

// 一次交互只提交它修改的字段。读写函数也能指向一条路由规则或一个费率键。
// apply 返回是否需要写入。快照中的指针按值比较，切片和映射写入时复制。
type change struct {
	apply func(*model.AppConfig, bool) (bool, error)
	done  func()
}

func replace[T comparable](before, after T, read func(*model.AppConfig) T, write func(*model.AppConfig, T)) change {
	return change{apply: func(c *model.AppConfig, confirmed bool) (bool, error) {
		current := read(c)
		if reflect.DeepEqual(current, after) {
			return false, nil
		}
		if !confirmed && !reflect.DeepEqual(current, before) {
			return false, service.ErrConfigConflict
		}
		write(c, after)
		return true, nil
	}}
}

func field[T comparable](c *model.AppConfig, ptr func(*model.AppConfig) *T, value T) change {
	return replace(*ptr(c), value, func(cfg *model.AppConfig) T { return *ptr(cfg) },
		func(cfg *model.AppConfig, next T) { *ptr(cfg) = next })
}

// 组合修改只在所有字段都通过冲突检查后生效。失败时回读结果仍是原始快照。
func combine(fields ...change) change {
	return change{apply: func(c *model.AppConfig, confirmed bool) (bool, error) {
		draft := *c
		changed := false
		for _, f := range fields {
			write, err := f.apply(&draft, confirmed)
			if err != nil {
				return false, err
			}
			changed = changed || write
		}
		if changed {
			*c = draft
		}
		return changed, nil
	}}
}

func (e *editor) preview() *model.AppConfig {
	base := e.saved.Get()
	if d := e.pending.Get(); base != nil && d != nil {
		cfg := *base
		_, _ = d.apply(&cfg, true)
		return &cfg
	}
	return base
}

// 比对字段后仍由 SaveConfig 原子校验版本。仅因无关字段抢先提交而失败时重试一次。
// 覆盖确认只对应当时展示的版本，不能延续到下一次并发修改。
func commit(d change, confirmed *int64, read func() model.AppConfig, save func(model.AppConfig) error) (model.AppConfig, error) {
	cfg := read()
	for range 2 {
		changed, err := d.apply(&cfg, confirmed != nil && *confirmed == cfg.ConfigRevision)
		if err != nil || !changed {
			return preferences(cfg), err
		}
		err = save(cfg)
		cfg = read()
		if err == nil {
			// 提交与回读之间也可能有另一笔保存。只在当前字段仍是提交值时结束编辑。
			check := cfg
			if changed, _ := d.apply(&check, true); changed {
				return preferences(cfg), service.ErrConfigConflict
			}
			return preferences(cfg), nil
		}
		if !errors.Is(err, service.ErrConfigConflict) {
			return preferences(cfg), err
		}
	}
	return preferences(cfg), service.ErrConfigConflict
}

func (e *editor) submit(d change) {
	if e.pending.Peek() != nil {
		return
	}
	e.pending.Set(&d)
	e.save(nil)
}

func (e *editor) save(confirmed *int64) {
	d := e.pending.Peek()
	if d == nil || e.Busy(saveKey) {
		return
	}
	e.conflict.Set(false)
	svc := e.Svc
	var latest model.AppConfig
	var conflict bool
	var reloadError error
	e.Do(saveKey, func() error {
		var err error
		latest, err = commit(*d, confirmed, svc.GetConfig, svc.SaveConfig)
		conflict = errors.Is(err, service.ErrConfigConflict)
		if conflict {
			// 冲突是待用户决定的结果，保留本次输入并展示操作按钮。
			return nil
		}
		// 费率热加载可能在配置已落盘后失败。若回读证实写入，不得通过幂等重试伪报成功。
		if err != nil {
			check := latest
			if changed, checkErr := d.apply(&check, false); !changed && checkErr == nil {
				reloadError = err
				return nil
			}
		}
		return err
	}, func() {
		e.accept(latest)
		if conflict {
			e.conflict.Set(true)
			return
		}
		e.pending.Set(nil)
		if reloadError != nil {
			e.Error(reloadError)
			return
		}
		if d.done != nil {
			d.done()
		} else {
			e.Toast(e.T("settingsConfigSaved"))
		}
	})
}

func (e *editor) locked() bool { return e.pending.Get() != nil }

func (e *editor) saveFeedback() {
	ui.Dynamic(func() {
		if !e.locked() || e.Busy(saveKey) {
			return
		}
		stale := e.conflict.Get()
		message := e.T("themeWorkbenchUnsaved")
		if stale {
			message = e.T("accountsRelayConfigStale")
		}
		actionRow(message, func() {
			ui.Button(e.T("commonCancel")).OnClick(func() {
				e.Confirm(e.T("providerDiscardConfirmTitle"), message, func() {
					e.pending.Set(nil)
					e.conflict.Set(false)
					e.reload()
				})
			})
			if stale {
				ui.PrimaryButton(e.T("commonSave")).Style(kit.PrimaryFillStyle()).OnClick(func() {
					rev := e.revision
					detail := message + "\n\n" + e.conflictDetail(e.saved.Peek(), e.preview())
					e.Confirm(e.T("commonSave"), detail, func() { e.save(&rev) })
				})
			} else {
				ui.PrimaryButton(e.T("commonRetry")).Style(kit.PrimaryFillStyle()).OnClick(func() { e.save(nil) })
			}
		})
	})
}
