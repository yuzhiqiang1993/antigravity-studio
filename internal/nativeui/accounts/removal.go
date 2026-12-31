package accounts

import (
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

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

func (v *page) removalSummary(impact removalImpact) string {
	lines := []string{v.T("accountsRemoveEffects")}
	if impact.members > 0 {
		lines = append(lines, v.T("accountsRemovePool", "count", strconv.Itoa(impact.members), "left", strconv.Itoa(impact.left)))
	}
	if impact.disablesPool {
		lines = append(lines, v.T("accountsRemoveGuard"))
	}
	if impact.bindings > 0 {
		lines = append(lines, v.T("accountsRemoveBindings", "count", strconv.Itoa(impact.bindings)))
	}
	if impact.running > 0 {
		lines = append(lines, v.T("accountsRemoveRequests", "count", strconv.Itoa(impact.running)))
	}
	if impact.hosts != "" {
		lines = append(lines, v.T("accountsDeleteActiveHostWarning", "hosts", impact.hosts))
	}
	return "• " + strings.Join(lines, "\n• ")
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
	var names []string
	for _, e := range v.data.Peek().accounts {
		if !e.IsActive && (e.Status == model.AccountStatusError || e.Status == model.AccountStatusExpired || !e.HasUsableCredential && !e.HasRefreshToken) {
			targets[e.ID] = removalRef(e)
			confirmed[e.ID] = e.Profile.Email
			names = append(names, v.Mask(e.Profile.Email))
		}
	}
	if len(names) == 0 {
		v.Toast(v.T("noticeCleanAccountsNone"))
		return
	}
	detail := v.T("accountsPoolQuotaSampleCount", "count", strconv.Itoa(len(names))) + "\n" + strings.Join(names, "\n")
	svc := v.Svc
	v.confirmRemoval(targets, v.T("accountsCleanInvalidMenu"), v.T("accountsDeleteConfirmBtn"), detail, func() {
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
	v.ConfirmDanger(title, detail+"\n\n"+v.removalSummary(initial), label, func() {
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
	})
}
