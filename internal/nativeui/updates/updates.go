// Package updates 展示桌面版本更新，下载、校验、安装与重启均由服务层负责。
package updates

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	changeKey     = "updates.change"
	autoKey       = "updates.install"
	configKey     = "updates.preferences"
	checkInterval = time.Hour
	openDedupGap  = 5 * time.Second
)

type preferences struct {
	loaded, check, download bool
	ignored                 string
	checkedAt               int64
}

type screen struct {
	*kit.Page
	prefs      *ui.Signal[preferences]
	loaded     *ui.Signal[bool]
	release    *ui.Signal[model.UpdateCheckResult]
	download   *ui.Signal[model.UpdateDownloadState]
	checking   *ui.Signal[bool]
	checkError *ui.Signal[string]
	active     *ui.Signal[int]
	sessionSeq uint64
	settling   *ui.Signal[bool]
	autoTried  *ui.Signal[bool]
	autoError  *ui.Signal[string]
	launched   *ui.Signal[bool]
	leaving    *ui.Signal[bool]
}

func newScreen(p *kit.Page) *screen {
	return &screen{
		Page: p, prefs: ui.NewSignal(preferences{}), loaded: ui.NewSignal(false),
		release: ui.NewSignal(model.UpdateCheckResult{}), download: ui.NewSignal(model.UpdateDownloadState{}),
		checking: ui.NewSignal(false), checkError: ui.NewSignal(""),
		active: ui.NewSignal(0), settling: ui.NewSignal(false),
		autoTried: ui.NewSignal(false), autoError: ui.NewSignal(""), launched: ui.NewSignal(false), leaving: ui.NewSignal(false),
	}
}

// View 挂载时读取本地快照并按策略触发一次最新检查，避免下载或强制更新中被打断。
func View(p *kit.Page) {
	v := beacons[ui.Current()]
	if v == nil || v.Svc != p.Svc || v.Lang != p.Lang || v.Private != p.Private {
		v = newScreen(p)
		v.observe()
	} else {
		v.readSnapshot()
	}
	p.RequestClose = v.dismiss
	if v.Svc != nil && v.download.Peek().Status != "downloading" && !v.launched.Peek() &&
		v.release.Peek().Enforcement != model.UpdateEnforcementRequired {
		c := ui.Current()
		ui.OnCleanup(c.After(0, func() { v.check(openViewCheck) }))
	}
	v.render()
}

func (v *screen) observe() {
	v.On("update_available update_download_progress open_update_dialog", v.readSnapshot)
	v.On("config_updated", v.readPreferences)
	v.watchActive()
	// 无新版时不订阅高频会话事件。隐藏后恢复时，On 会重新读取本地计数。
	ui.Watch(func() bool { return v.release.Get().HasUpdate }, func(available, _ bool) {
		if !available {
			v.active.Set(0)
			return
		}
		v.OnSessions(v.sessions)
		v.On("proxy_status_changed", v.readActive)
		v.readActive()
	})
	v.readSnapshot()
	v.readPreferences()
}

func (v *screen) readSnapshot() {
	svc := v.Svc
	var snapshot model.UpdateSnapshot
	v.Load("updates.snapshot", func() error {
		snapshot = svc.GetUpdateSnapshot()
		return nil
	}, func(error) {
		v.apply(snapshot)
	})
}

func (v *screen) apply(snapshot model.UpdateSnapshot) {
	var r model.UpdateCheckResult
	if snapshot.Release != nil && snapshot.Release.HasUpdate {
		r = *snapshot.Release
	}
	d := snapshot.DownloadState
	previous := v.release.Peek()
	if previous.LatestVersion != r.LatestVersion || assetName(previous) != assetName(r) || !ready(r, d) {
		v.launched.Set(false)
		v.autoTried.Set(false)
		v.autoError.Set("")
	}
	v.release.Set(r)
	v.download.Set(d)
	v.loaded.Set(true)
}

func (v *screen) readPreferences() {
	svc := v.Svc
	var next preferences
	v.Load(configKey, func() error {
		cfg := svc.GetConfig()
		next = preferences{
			loaded: true, check: cfg.AutoCheckUpdate,
			download: cfg.IsAutoDownloadUpdateEnabled(), checkedAt: cfg.LastCheckUpdateTimestamp,
		}
		if cfg.IgnoredVersion != nil {
			next.ignored = strings.TrimSpace(*cfg.IgnoredVersion)
		}
		return nil
	}, func(error) {
		if next.checkedAt > v.prefs.Peek().checkedAt {
			v.checkError.Set("")
		}
		v.prefs.Set(next)
	})
}

func (v *screen) savePreference(check, value bool) {
	svc := v.Svc
	v.Do(configKey, func() error {
		cfg := svc.GetConfig()
		if check {
			cfg.AutoCheckUpdate = value
		} else {
			cfg.AutoDownloadUpdate = &value
		}
		return svc.SaveConfig(cfg)
	}, v.readPreferences)
}

func (v *screen) blocked() bool {
	return v.checking.Get() || v.leaving.Get() || v.Busy(changeKey) || v.Busy(autoKey) || v.Busy(configKey)
}

type checkReason uint8

const (
	manualCheck checkReason = iota
	startupCheck
	openWindowCheck
	openViewCheck
	periodicCheck
)

func (v *screen) canAutoCheck() bool {
	cfg := v.prefs.Peek()
	return cfg.check && !v.launched.Peek() && !v.blocked() && v.download.Peek().Status != "downloading"
}

// 首次启用自动检查与每次重新打开主窗口时立即检查，失焦切回按 1 小时间隔复查。
func (v *screen) watchChecks(state *Prompts) {
	c := ui.Current()
	hidden, active := c.WindowHidden(), c.WindowActive()
	ui.Watch(func() bool {
		return v.loaded.Get() && v.prefs.Get().check && !v.launched.Get() && v.download.Get().Status != "downloading" && !v.blocked()
	}, func(enabled, _ bool) {
		if enabled && !state.startup {
			state.startup, state.lastAttempt = true, c.Now()
			v.check(startupCheck)
		}
	})
	ui.Watch(hidden.Get, func(hide, wasHidden bool) {
		if !wasHidden || hide || !v.loaded.Peek() {
			return
		}
		if v.release.Peek().HasUpdate {
			v.readSnapshot()
		}
		if !v.canAutoCheck() {
			return
		}
		state.lastAttempt = c.Now()
		v.check(openWindowCheck)
	})
	first := true
	ui.Watch(func() bool { return active.Get() && !hidden.Get() }, func(on, _ bool) {
		if first {
			first = false
			return
		}
		if !on || !v.loaded.Peek() {
			return
		}
		if v.release.Peek().HasUpdate {
			v.readSnapshot()
		}
		if !v.canAutoCheck() {
			return
		}
		now := c.Now()
		cfg := v.prefs.Peek()
		if now.Sub(state.lastAttempt) >= checkInterval && now.Sub(time.UnixMilli(cfg.checkedAt)) >= checkInterval {
			state.lastAttempt = now
			v.check(periodicCheck)
		}
	})
}

func (v *screen) check(reason checkReason) {
	if v.blocked() || v.download.Peek().Status == "downloading" {
		return
	}
	hasUpdate := v.release.Peek().HasUpdate
	if reason == openViewCheck && hasUpdate {
		if ts := v.prefs.Peek().checkedAt; ts > 0 && time.Since(time.UnixMilli(ts)) < openDedupGap {
			return
		}
	}
	v.checkError.Set("")
	v.checking.Set(true)
	svc := v.Svc
	var result *model.UpdateCheckResult
	v.Load("updates.check", func() error {
		switch reason {
		case startupCheck, openWindowCheck:
			if !svc.GetConfig().AutoCheckUpdate {
				return nil
			}
		case periodicCheck:
			cfg := svc.GetConfig()
			if !cfg.AutoCheckUpdate || time.Since(time.UnixMilli(cfg.LastCheckUpdateTimestamp)) < checkInterval {
				return nil
			}
		case openViewCheck:
			if hasUpdate {
				if ts := svc.GetConfig().LastCheckUpdateTimestamp; ts > 0 && time.Since(time.UnixMilli(ts)) < openDedupGap {
					return nil
				}
			}
		}
		var err error
		result, err = svc.CheckForUpdate()
		return err
	}, func(err error) {
		v.checking.Set(false)
		v.readSnapshot()
		v.readPreferences()
		if reason != manualCheck && reason != openViewCheck {
			return
		}
		if err != nil {
			v.checkError.Set(err.Error())
		} else if reason == manualCheck && (result == nil || !result.HasUpdate) && v.prefs.Peek().ignored == "" {
			v.Toast(v.T("storeUpdateAlreadyLatest"))
		}
	})
}

func (v *screen) sessions(nodes []model.ActiveSessionNodeState) {
	if !v.release.Peek().HasUpdate {
		return
	}
	v.sessionSeq++
	count := 0
	for i := range nodes {
		if !nodes[i].IsRetiring {
			count++
		}
	}
	v.active.Set(count)
}

func (v *screen) readActive() {
	svc, seq := v.Svc, v.sessionSeq
	var count int
	v.Load("updates.active", func() error {
		// GetSummary 已排除处于退场动画的节点。
		count = svc.GetSummary().ActiveReqs
		return nil
	}, func(error) {
		if v.sessionSeq == seq && v.release.Peek().HasUpdate {
			v.active.Set(count)
		}
	})
}

func (v *screen) watchActive() {
	ui.Watch(v.active.Get, func(count, previous int) {
		settling := count == 0 && previous > 0
		v.settling.Set(settling)
		if settling {
			ui.OnCleanup(ui.Current().After(2*time.Second, func() { v.settling.Set(false) }))
		}
	})
}

func (v *screen) clearIgnored(version string) {
	svc := v.Svc
	retry := errors.New(v.T("commonRetry"))
	v.Do(changeKey, func() error {
		ignored := svc.GetConfig().IgnoredVersion
		if ignored == nil || strings.TrimSpace(*ignored) != version {
			return retry
		}
		return svc.ClearIgnoredVersion()
	}, func() {
		v.Toast(v.T("settingsClearIgnoredVersionNotice"))
		v.readPreferences()
		v.check(manualCheck)
	})
}

func (v *screen) dismiss() {
	if v.Navigate != nil && !v.blocked() && v.release.Peek().Enforcement != model.UpdateEnforcementRequired {
		v.Navigate("dismiss")
	}
}

func (v *screen) ignore(r model.UpdateCheckResult) {
	svc := v.Svc
	retry := errors.New(v.T("updateBeaconReview"))
	v.Confirm(v.T("updateDialogIgnoreVersion"), versionLabel(r), func() {
		v.Do(changeKey, func() error {
			snapshot := svc.GetUpdateSnapshot()
			if snapshot.Release == nil || snapshot.Release.LatestVersion != r.LatestVersion || !canIgnore(*snapshot.Release, snapshot.DownloadState) {
				return retry
			}
			return svc.IgnoreUpdateVersion(r.LatestVersion)
		}, func() {
			v.Toast(v.T("storeUpdateIgnoredNotice", "version", r.LatestVersion))
			if current := v.release.Peek(); !current.HasUpdate || current.LatestVersion == r.LatestVersion {
				v.dismiss()
			}
		})
	})
}

func (v *screen) startDownload(r model.UpdateCheckResult) {
	svc := v.Svc
	v.Do(changeKey, func() error { return svc.StartUpdateDownload(r.LatestVersion) }, v.readSnapshot)
}

func (v *screen) cancelDownload(r model.UpdateCheckResult) {
	svc := v.Svc
	retry := errors.New(v.T("updateBeaconReview"))
	v.Confirm(v.T("updateDialogCancelDownload"), versionLabel(r), func() {
		v.Do(changeKey, func() error {
			snapshot := svc.GetUpdateSnapshot()
			if snapshot.Release == nil || snapshot.Release.LatestVersion != r.LatestVersion || snapshot.DownloadState.Status != "downloading" {
				return retry
			}
			svc.CancelUpdateDownload()
			return nil
		}, v.readSnapshot)
	})
}

func (v *screen) openReleases() {
	svc := v.Svc
	link := v.release.Peek().ReleaseURL
	if !strings.HasPrefix(link, model.UpdateReleasesPageURL+"/") {
		link = model.UpdateReleasesPageURL
	}
	v.Do("updates.releases", func() error { return svc.OpenExternalURL(link) }, func() {
		if !v.release.Peek().HasUpdate && v.restricted() {
			v.dismiss()
		}
	})
}

type action int

const (
	automatic action = iota
	manual
	quit
)

func (v *screen) confirm(r model.UpdateCheckResult, mode action) {
	title := v.T("updateDialogAutoInstall")
	detail := versionLabel(r) + "\n" + assetName(r)
	count, settling := v.active.Peek(), v.settling.Peek()
	switch mode {
	case manual:
		title = v.T("updateDialogInstallNow")
	case quit:
		title = v.T("updateDialogQuitApp")
		detail = model.AppName
	}
	if count > 0 && mode == automatic {
		title = v.T("updateDialogForceRestartTitle")
		detail += "\n" + v.T("updateDialogForceRestartMessage", "count", strconv.Itoa(count))
	} else if count > 0 {
		detail += "\n" + v.T("updateDialogInFlightWarning", "count", strconv.Itoa(count))
	} else if settling {
		detail += "\n" + v.T("updateBeaconSettling")
	}
	v.Confirm(title, detail, func() {
		if !settling && count == 0 && v.settling.Peek() {
			v.confirm(r, mode)
			return
		}
		v.install(r, mode, count)
	})
}

func (v *screen) install(r model.UpdateCheckResult, mode action, confirmed int) {
	if v.blocked() {
		return
	}
	if v.active.Peek() > confirmed {
		v.confirm(r, mode)
		return
	}
	svc := v.Svc
	stale := errors.New(v.T("updateBeaconReview"))
	wait := errors.New(v.T("updateBeaconSettling"))
	key := changeKey
	failure := "storeUpdateLaunchInstallerFailed"
	if mode == automatic {
		v.autoTried.Set(false)
		v.autoError.Set("")
		key = autoKey
		failure = "storeUpdateAutoInstallFailed"
	}
	v.Do(key, func() error {
		// 确认框停留期间，安装包可能已被替换，也可能有新请求开始。
		if mode != quit && !canInstall(svc.GetUpdateSnapshot(), r, mode) {
			return stale
		}
		if svc.GetSummary().ActiveReqs > confirmed {
			return wait
		}
		if mode == quit {
			svc.QuitAfterUpdate()
			return nil
		}
		var err error
		if mode == automatic {
			err = svc.AutoInstallUpdate()
		} else {
			err = svc.InstallUpdate()
		}
		if err != nil {
			message := v.safeMessage(err.Error())
			// 安装失败可能是验签使本地包失效，只有同一有效安装包才能切换到手动安装。
			fallback := mode == automatic && canInstall(svc.GetUpdateSnapshot(), r, automatic)
			v.Post(func() {
				current := v.release.Peek()
				if fallback && current.LatestVersion == r.LatestVersion && assetName(current) == assetName(r) && ready(current, v.download.Peek()) {
					v.autoError.Set(message)
					v.autoTried.Set(true)
				}
				v.readSnapshot()
				if mode == automatic && current.HasUpdate {
					v.openDialog()
				}
			})
			return errors.New(v.T(failure, "error", message))
		}
		return nil
	}, func() {
		if mode == manual {
			if current := v.release.Peek(); current.LatestVersion != r.LatestVersion || assetName(current) != assetName(r) {
				v.readSnapshot()
				return
			}
			v.launched.Set(true)
			v.autoTried.Set(false)
		} else {
			v.autoTried.Set(mode == automatic)
			v.leaving.Set(true)
		}
	})
}
