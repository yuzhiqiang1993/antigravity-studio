package accounts

import (
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type removalImpact struct {
	members, left, bindings, running int
	disablesPool                     bool
	hosts                            string
}

type removalTarget struct {
	store.AccountTarget
	login string
	bound bool
}

func removalRef(e *entry) removalTarget {
	return removalTarget{store.TargetForAccount(e.AccountInfo), e.login, e.browserBound}
}

func (v *page) removalImpact(targets map[string]removalTarget) (removalImpact, bool) {
	d := v.data.Peek()
	if d == nil || len(targets) == 0 {
		return removalImpact{}, false
	}
	remaining := &snapshot{relay: d.relay}
	hosts := map[string]bool{}
	var result removalImpact
	active := v.active.Peek()
	found := 0
	for _, e := range d.accounts {
		target, selected := targets[e.ID]
		if !selected {
			remaining.accounts = append(remaining.accounts, e)
			continue
		}
		if removalRef(e) != target {
			return result, false
		}
		found++
		if e.inPool {
			result.members++
		}
		if e.browserBound {
			result.bindings++
		}
		if e.login != "" {
			hosts[e.login] = true
		}
		for _, family := range []string{gemini, claude} {
			result.running += len(active[activityKey{e.ID, family}]) + len(active[activityKey{emailKey(e), family}])
		}
	}
	after := poolSelection(remaining)
	result.left = after.members
	result.disablesPool = poolSelection(d).enabled && !after.enabled
	result.hosts = strings.Join(slices.Sorted(maps.Keys(hosts)), ", ")
	return result, found == len(targets)
}

func (v *page) removalSummary(impact removalImpact) {
	if impact.running > 0 || impact.disablesPool || impact.hosts != "" {
		ui.Column().Style(kit.DialogBannerStyle(warn), s.Gap(6), s.FontSize(12.5), s.LineHeight(1.5)).Children(func() {
			if impact.running > 0 {
				ui.Text(v.T("accountsRemoveRequests", "count", strconv.Itoa(impact.running))).Style(s.FontWeight(s.Semibold))
			}
			if impact.disablesPool {
				ui.Text(v.T("accountsRemoveGuard")).Style(s.FontWeight(s.Semibold))
			}
			if impact.hosts != "" {
				ui.Text(v.T("accountsDeleteActiveHostWarning", "hosts", impact.hosts))
			}
		})
	}
	ui.Column().Style(kit.DialogSoftCardStyle, s.Gap(6)).Children(func() {
		row := func(icon, text string) {
			ui.Row().Style(line, s.Align(s.Start)).Children(func() {
				kit.Icon(icon, 14).Style(s.TextColor(s.Palette.TextMuted), s.MarginTop(2))
				ui.Text(text).Style(stretch, s.FontSize(12.5), s.LineHeight(1.5))
			})
		}
		if impact.members > 0 {
			row("list-checks", v.T("accountsRemovePool", "count", strconv.Itoa(impact.members), "left", strconv.Itoa(impact.left)))
		}
		if impact.bindings > 0 {
			row("globe", v.T("accountsRemoveBindings", "count", strconv.Itoa(impact.bindings)))
		}
		row("info", v.T("accountsRemoveEffects"))
	})
}

func (v *page) remove(e *entry) {
	title, label := v.T("accountsDeleteConfirmTitle"), v.T("accountsDeleteConfirmBtn")
	if e.login != "" {
		title, label = v.T("accountsDeleteActiveHostTitle"), v.T("accountsDeleteActiveHostConfirmBtn")
	}
	target := removalRef(e)
	svc, changed := v.Svc, errors.New(v.T("accountsRemoveStale"))
	v.confirmRemoval(map[string]removalTarget{e.ID: target}, title, label, v.T("accountsDeleteConfirmMsg", "email", v.Mask(target.Email)), func() {
		v.Do("remove:"+target.ID, func() error {
			err := service.DeleteConfirmedAccount(svc, target.AccountTarget)
			if errors.Is(err, store.ErrAccountTargetChanged) {
				return changed
			}
			return err
		}, func() { v.reload(); v.Toast(v.T("noticeAccountRemoved")) })
	})
}

func (v *page) clean() {
	targets := map[string]removalTarget{}
	confirmed := map[string]string{}
	for _, e := range v.data.Peek().accounts {
		if !e.IsActive && (e.Status == model.AccountStatusError || e.Status == model.AccountStatusExpired || !e.HasUsableCredential && !e.HasRefreshToken) {
			targets[e.ID] = removalRef(e)
			confirmed[e.ID] = e.Profile.Email
		}
	}
	if len(targets) == 0 {
		v.Toast(v.T("noticeCleanAccountsNone"))
		return
	}
	svc := v.Svc
	v.confirmRemoval(targets, v.T("accountsCleanInvalidMenu"), v.T("accountsDeleteConfirmBtn"), "", func() {
		var count int
		v.Do("clean", func() error { var err error; count, err = service.CleanConfirmedAccounts(svc, confirmed); return err }, func() {
			v.reload()
			v.Toast(v.T("noticeCleanAccountsSuccess", "count", strconv.Itoa(count)))
		})
	})
}

func (v *page) confirmRemoval(targets map[string]removalTarget, title, label, detail string, run func()) {
	initial, ok := v.removalImpact(targets)
	if !ok {
		v.Toast(v.T("accountsRemoveStale"))
		return
	}
	confirm := func(d *sheet) {
		if !d.current() {
			return
		}
		d.close()
		current, ok := v.removalImpact(targets)
		// 请求自然结束不增加风险；新增在途请求或账号身份变化时不沿用旧确认。
		if current.running <= initial.running {
			current.running = initial.running
		}
		if !ok || current != initial {
			v.Toast(v.T("accountsRemoveStale"))
			return
		}
		run()
	}
	v.openDialog(sheetOptions{title: title, icon: "trash-2", iconColor: bad, width: 500, footer: func(d *sheet) {
		kit.DialogOutlineButton(v.T("commonCancel"), "", d.close).AutoFocus()
		kit.DialogDangerButton(label, "trash-2", func() { confirm(d) })
	}}, func(d *sheet) {
		if detail != "" {
			ui.Text(v.Mask(detail)).Style(s.FontSize(13), s.FontWeight(s.Medium), s.LineHeight(1.5))
		} else {
			names := make([]string, 0, len(targets))
			for _, target := range targets {
				names = append(names, v.Mask(target.Email))
			}
			slices.Sort(names)
			ui.Text(v.T("accountsPoolQuotaSampleCount", "count", strconv.Itoa(len(names)))).Style(s.FontWeight(s.Semibold))
			accountNames(names)
		}
		v.removalSummary(initial)
	})
}

func accountNames(names []string) {
	ui.ScrollView().Scrollbars(false).Style(kit.DialogSoftCardStyle, s.MaxHeight(128), s.Gap(6)).Children(func() {
		for _, name := range names {
			ui.Text(name).Style(s.SingleLine(true), s.FontSize(12)).TruncateMiddle().TooltipTruncated()
		}
	})
}
