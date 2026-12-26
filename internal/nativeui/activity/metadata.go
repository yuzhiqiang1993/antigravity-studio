package activity

import (
	"cmp"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 页面只持有用于显示的本地字段。日志的高频补全不重复扫描会话目录。
type sessionInfo struct{ title, workspace, path, brain string }

func (a *screen) readSessions() {
	svc := a.Svc
	index := make(map[string]sessionInfo)
	a.Load("activity.sessions", func() error {
		items, err := svc.GetSessions(model.SessionFilter{SortOrder: model.SessionSortOrderRecent})
		if err != nil {
			return err
		}
		for _, item := range items {
			if item.ID == "" {
				continue
			}
			path := strings.TrimSpace(item.WorkspacePath)
			name := strings.TrimSpace(item.WorkspaceName)
			if path != "" && name == "" {
				name = filepath.Base(path)
			}
			index[item.ID] = sessionInfo{clean(item.Title), clean(name), clean(path), clean(item.BrainPath)}
		}
		return nil
	}, func(err error) {
		if err == nil {
			a.metadata.Set(index)
		}
	})
}

func (a *screen) sessionCopy(id string) string {
	if path := a.metadata.Peek()[id].brain; path != "" && path != redacted {
		return a.T("sessionsCopyWithPath", "id", clean(id), "path", path)
	}
	return clean(id)
}

func (a *screen) workspace(id string) {
	if a.Private {
		return
	}
	ui.DynamicOn(func() sessionInfo { return a.metadata.Get()[id] }, func(item sessionInfo) {
		if item.workspace == "" {
			return
		}
		ui.Text("·").Style(kit.MutedStyle)
		box := ui.Row().Group().Style(s.Align(s.Center), s.Gap(3), s.MaxWidth(280), s.MinWidth(0), s.FontSize(12.5), s.TextColor(secondary))
		box.Children(func() {
			kit.Icon("folder", 12)
			a.highlight(item.workspace).Style(s.SingleLine(true)).Tooltip(strings.TrimSpace(item.workspace + "\n" + item.path))
			if item.path == "" || item.path == redacted {
				return
			}
			key := "usageWbProjectRevealLinux"
			switch runtime.GOOS {
			case "darwin":
				key = "usageWbProjectRevealMac"
			case "windows":
				key = "usageWbProjectRevealWindows"
			}
			look := s.Of(quiet, s.NoShrink(true), s.Width(20), s.Height(20), s.Opacity(.65), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)), s.Hover(s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.1))))
			copyKey := "path:" + id
			ui.ButtonBase().Label(a.T("usageWbProjectCopyPath")).Tooltip(a.T("usageWbProjectCopyPath")).Style(look).OnClick(func() { a.feedbackCopy(copyKey, item.path) }).Children(func() {
				ui.Show(func() bool { return a.copied.Get() == copyKey }, func() { kit.Icon("check", 12).Style(s.TextColor(success)) }, func() { kit.Icon("copy", 12) })
			})
			ui.ButtonBase().Label(a.T(key)).Tooltip(a.T(key)).Style(look).OnClick(func() {
				svc := a.Svc
				a.Do("activity.reveal", func() error { return svc.RevealInFileManager(item.path) }, nil)
			}).Children(func() { kit.Icon("folder-open", 12) })
		})
	})
}

// 只读已经存在的账号与额度快照，不触发刷新，不向第三方通道推断套餐。
func (a *screen) readPlans() {
	svc := a.Svc
	plans := make(map[string]string)
	a.Load("activity.plans", func() error {
		quotas := svc.GetQuotas()
		for _, acc := range svc.GetAccounts() {
			var snap *model.AccountQuotaSnapshot
			if q, ok := quotas[acc.ID]; ok {
				snap = &q
			} else if acc.Profile.Tier == "" {
				continue
			}
			label := "accountsTierFree"
			switch model.ResolveBaseAccountTier(acc, snap) {
			case model.TierEnterprise:
				label = "accountsTierEnterprise"
			case model.TierPro:
				label = "accountsTierPro"
			case model.TierUltra:
				label = "accountsTierUltra5x"
				if plan, _, _ := model.ResolveEffectivePlanTier(acc, snap); plan == model.PlanTierUltra20x {
					label = "accountsTierUltra20x"
				}
			}
			if acc.ID != "" {
				plans["id:"+acc.ID] = label
			}
			if email := strings.ToLower(strings.TrimSpace(acc.Profile.Email)); email != "" {
				plans["email:"+email] = label
			}
		}
		return nil
	}, func(err error) {
		if err == nil {
			a.plans.Set(plans)
		}
	})
}

func (a *screen) tierBadge(r *record) {
	ui.DynamicOn(func() string {
		if r.meta.Plan != "" {
			return a.Mask(clean(r.meta.Plan))
		}
		if byok(r) {
			return ""
		}
		plans := a.plans.Get()
		key := cmp.Or(plans["id:"+text(r.RoutedAccountID)], plans["email:"+strings.ToLower(text(r.RoutedAccountEmail))])
		if key == "" {
			return ""
		}
		return a.T(key)
	}, func(label string) {
		if label == "" {
			return
		}
		clr := s.LightDark(s.Hex("#3730a3"), s.Hex("#c7d2fe"))
		from := s.LightDark(s.Hex("#f6f8ff"), s.Hex("#34386b"))
		to := s.LightDark(s.Hex("#ced9ff"), s.Hex("#252454"))
		ultra := false
		switch label {
		case a.T("accountsTierUltra20x"):
			clr, from, to, ultra = s.Hex("#f1e8ff"), s.Hex("#462c64"), s.Hex("#161027"), true
		case a.T("accountsTierUltra"), a.T("accountsTierUltra5x"):
			clr, from, to, ultra = s.Hex("#fde5a9"), s.Hex("#51412a"), s.Hex("#18140f"), true
		case a.T("accountsTierFree"):
			clr, from, to = s.Palette.TextMuted, s.Palette.Surface, s.Palette.SurfaceHover
		case a.T("accountsTierEnterprise"):
			clr, from, to = info, s.Palette.Surface, info.Alpha(.16)
		}
		ui.Row().Group().Style(s.Height(17), s.NoShrink(true), s.MaxWidth(82), s.Radius(4.5), s.PaddingX(6), s.Overflow(s.Clip), s.Align(s.Center), s.BorderWidth(1), s.BorderColor(clr.Alpha(.35)), s.TextColor(clr), ui.GradientFill(ui.LinearGradient{From: from, To: to, Angle: 135}), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: clr.Alpha(.12)})).Children(func() {
			if ultra {
				label = strings.ToUpper(label)
				ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Width(s.Percent(140)), s.Right(s.Percent(60)), s.Skew(-24, 0), s.Invisible(func() bool { return !motionEnabled() }), s.GroupHover(s.TranslatePercent(175, 0)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 700 * time.Millisecond, Ease: ui.CubicBezier(0, 0, .2, 1)}}), ui.GradientFill(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: clr.Alpha(0)}, {Color: clr.Alpha(.3), At: .5}, {Color: clr.Alpha(0), At: 1}}}))
			}
			ui.Text(label).Style(mono, s.FontSize(9.5), s.FontWeight(s.Bold), s.SingleLine(true)).TooltipTruncated()
		})
	})
}
