package accounts

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type jobStatus struct {
	wake               model.AccountWakeProgress
	claude             auth.ClaudeScreeningProgress
	running, screening bool
}

func (j *jobStatus) summary(p *kit.Page) string {
	if j.screening {
		return screeningText(p, j.claude)
	}
	return wakeText(p, j.wake)
}

func screeningText(p *kit.Page, progress auth.ClaudeScreeningProgress) string {
	return p.T("claudeScreeningProgressOverview", "finished", strconv.Itoa(progress.FinishedCount), "total", strconv.Itoa(progress.TotalCount), "success", strconv.Itoa(progress.SuccessCount), "failed", strconv.Itoa(progress.FailedCount))
}

func wakeText(p *kit.Page, progress model.AccountWakeProgress) string {
	if progress.IsRunning {
		return p.T("accountsWakeStatusRunning", "current", strconv.Itoa(progress.FinishedCount), "total", strconv.Itoa(progress.TotalCount))
	}
	return p.T("accountsWakeStep3FinishedSummary", "total", strconv.Itoa(progress.TotalCount), "success", strconv.Itoa(progress.SuccessCount), "failed", strconv.Itoa(progress.FailedCount))
}

func (v *page) loadJobs() {
	svc := v.Svc
	var j jobStatus
	v.Load("jobs", func() error {
		j.wake = svc.GetAccountWakeProgress()
		j.claude = svc.GetClaudeScreeningProgress()
		j.running, j.screening = j.wake.IsRunning || j.claude.IsRunning, j.claude.IsRunning
		return nil
	}, func(err error) {
		if err != nil {
			v.Error(err)
			return
		}
		previous := v.jobs.Peek()
		v.jobs.Set(&j)
		if previous.wake.IsRunning && !j.wake.IsRunning || previous.claude.IsRunning && !j.claude.IsRunning {
			v.reload()
		}
	})
}

func (v *page) wakeLabel(item model.AccountWakeItemState) string {
	key := "accountsWakeDetailsPendingCall"
	switch item.Status {
	case model.AccountWakeStatusSuccess:
		key = "accountsWakeStatusSuccess"
	case model.AccountWakeStatusPartialSuccess:
		key = "accountsWakeStatusPartial"
	case model.AccountWakeStatusFailed:
		key = "accountsWakeStatusFailed"
	case model.AccountWakeStatusRateLimited:
		key = "accountsWakeStatusRateLimited"
	case model.AccountWakeStatusRunning:
		key = "accountsWakeDetailsCalling"
	}
	text := v.T(key)
	for _, result := range []struct {
		family string
		status *string
		skip   *bool
	}{{"Gemini", item.GeminiAssignedStatus, item.GeminiSkipped}, {"Claude", item.ClaudeAssignedStatus, item.ClaudeSkipped}} {
		if result.skip != nil && *result.skip {
			text += " · " + result.family + " " + v.T("accountsWakeTargetSkippedBadge")
		} else if result.status != nil {
			text += " · " + result.family + " " + v.providerLabel(*result.status)
		}
	}
	return text
}

type wakeForm struct {
	gemini, claude *ui.Signal[bool]
	prompt         *ui.Signal[string]
}

func (d *sheet) wakeOptions() wakeForm {
	f := wakeForm{ui.NewSignal(d.tab.Peek() == 0), ui.NewSignal(d.tab.Peek() == 1), ui.NewSignal(d.T("accountsWakeDefaultPrompt"))}
	kit.Muted(d.T("accountsWakeDesc"))
	kit.Toolbar(func() {
		kit.Checkbox(f.gemini, "Gemini")
		kit.Checkbox(f.claude, "Claude")
		kit.Spacer()
		kit.DialogQuietButton(d.T("accountsWakePromptReset"), "rotate-ccw", func() { f.prompt.Set(d.T("accountsWakeDefaultPrompt")) })
	})
	ui.TextInput(f.prompt).Password(d.Private).Placeholder(d.T("accountsWakePromptPlaceholder")).Label(d.T("accountsWakePromptLabel"))
	return f
}

func (f wakeForm) request() model.AccountWakeRequest {
	req := model.AccountWakeRequest{Prompt: strings.TrimSpace(f.prompt.Peek())}
	if f.gemini.Peek() {
		req.Targets = append(req.Targets, model.AccountWakeTargetGemini)
	}
	if f.claude.Peek() {
		req.Targets = append(req.Targets, model.AccountWakeTargetClaude)
	}
	return req
}

func (f wakeForm) invalid() bool {
	return !f.gemini.Get() && !f.claude.Get() || strings.TrimSpace(f.prompt.Get()) == ""
}

func (v *page) wakeOne(e *entry) {
	v.openDialog(sheetOptions{
		title:    v.T("accountsWakeSingleTitle"),
		subtitle: v.Mask(e.Profile.Email),
		icon:     "zap",
		width:    520,
	}, func(d *sheet) {
		svc, id := v.Svc, e.ID
		var f wakeForm
		ui.Column().Style(kit.DialogCardStyle).Children(func() { f = d.wakeOptions() })
		label := ui.NewSignal("")
		ui.Show(func() bool { return label.Get() != "" }, func() {
			ui.Column().Style(kit.DialogSoftCardStyle).Children(func() { ui.Text(label).Style(s.FontSize(12.5)) })
		})
		busy := func() bool { return v.Busy("wake:" + id) }
		ui.Show(busy, func() {
			ui.ProgressBar(-1.0).Label(v.T("accountsWakeDetailsCalling"))
			kit.DialogOutlineButton(v.T("accountsWakeStopBtn"), "square", func() { v.Do("stop:"+id, func() error { return svc.StopQuickWakeAccount(id) }, nil) })
		}, func() {
			d.footer(v.T("accountsWakeExecuteNow"), f.invalid, func() {
				req := f.request()
				var result *model.AccountWakeItemState
				failure := errors.New(v.T("accountsWakeStatusFailed"))
				label.Set("")
				v.Do("wake:"+id, func() error {
					var err error
					result, err = svc.QuickWakeAccount(id, req.Targets, req.Prompt)
					if err != nil || result == nil {
						return failure
					}
					return nil
				}, func() {
					v.reload()
					if d.current() {
						label.Set(v.wakeLabel(*result))
					} else {
						v.Toast(v.wakeLabel(*result))
					}
				})
			})
		})
	})
}

func (v *page) jobDialog(screen bool) { v.openJob(screen, "") }

func (v *page) openJob(screen bool, accountID string) {
	title, icon := "accountsWakeTitle", "zap"
	if screen {
		title, icon = "claudeScreeningTitle", "shield-check"
	}
	initial := v.jobs.Peek()
	showResult := initial.wake.IsRunning || initial.wake.FinishedCount > 0
	if screen {
		showResult = initial.claude.IsRunning || accountID == "" && initial.claude.FinishedCount > 0
	}
	results := ui.NewSignal(showResult)
	show := func() bool {
		j := v.jobs.Get()
		return results.Get() || screen && j.claude.IsRunning || !screen && j.wake.IsRunning
	}
	var formActions func()
	v.openDialog(sheetOptions{
		title: v.T(title), icon: icon, width: 580,
		footer: func(d *sheet) {
			ui.Show(show, func() { d.jobResultActions(screen, results) }, func() { formActions() })
		},
	}, func(d *sheet) {
		ui.Column().Style(s.Gap(12), kit.ChangeFade(show)).Children(func() {
			ui.Show(show, func() { d.jobResults(screen) }, func() { formActions = d.jobForm(screen, results, accountID) })
		})
	})
}

func (d *sheet) jobForm(screen bool, results *ui.Signal[bool], accountID string) func() {
	svc := d.Svc
	var initialIDs []string
	for _, e := range d.visible.Peek() {
		if (accountID == "" && !e.Disabled || e.ID == accountID) && jobEligible(e, screen) {
			initialIDs = append(initialIDs, e.ID)
		}
	}
	selected := ui.NewSet(initialIDs...)
	d.jobSelection(screen, selected)
	concurrency, rounds := ui.NewSignal(1.0), ui.NewSignal(1.0)
	models := ui.NewSignalFunc([]string(nil), nil)
	var f wakeForm
	if screen {
		kit.Muted(d.T("claudeScreeningSubtitle"))
		options := ui.NewSignalFunc([]string(nil), nil)
		var ids []string
		d.Load("claude-models", func() error {
			for _, m := range svc.GetAvailableClaudeModels() {
				ids = append(ids, m.ID)
			}
			return nil
		}, func(err error) {
			if err != nil {
				d.Error(err)
				return
			}
			options.Set(ids)
			if len(ids) > 0 {
				models.Set(ids[:1:1])
			} else {
				d.Toast(d.T("accountsDebugApiNoModels"))
			}
		})
		ui.Text(d.T("claudeScreeningModelsTitle"))
		kit.DialogMultiSelect(models, options, d.T("claudeScreeningModelsTitle")).Label(d.T("claudeScreeningModelsTitle")).Style(s.Width(s.Fill))
	} else {
		f = d.wakeOptions()
	}
	kit.Toolbar(func() {
		ui.Text(d.T("accountsWakeConcurrencyLabel"))
		ui.NumberInput(concurrency, 1, 2, 1).Label(d.T("accountsWakeConcurrencyLabel")).Style(s.Width(100))
		if screen {
			ui.Text(d.T("claudeScreeningRounds"))
			ui.NumberInput(rounds, 1, 5, 1).Label(d.T("claudeScreeningRounds")).Style(s.Width(100))
		}
	})
	label := "accountsWakeStartBtn"
	if screen {
		label = "claudeScreeningStart"
	}
	blocked := func() bool {
		return selected.Len() == 0 || d.Busy("job-start") || screen && len(models.Get()) == 0 || !screen && f.invalid()
	}
	start := func() {
		ids, n := selected.PeekKeys(), int(concurrency.Peek())
		var req model.AccountWakeRequest
		if !screen {
			req = f.request()
			req.AccountIDs = ids
			req.Concurrency = n
		}
		modelIDs, passes := append([]string(nil), models.Peek()...), int(rounds.Peek())
		failure := errors.New(d.T("accountsWakeStatusFailed"))
		if screen {
			failure = errors.New(d.T("claudeScreeningStartFailed"))
		}
		d.Do("job-start", func() error {
			if screen {
				if svc.PrepareClaudeScreening(passes, len(modelIDs)).IsRunning {
					return failure
				}
				svc.SetAllClaudeScreeningSelected(false)
				for _, id := range ids {
					svc.ToggleClaudeScreeningAccount(id, true)
				}
				if svc.StartClaudeScreening(modelIDs, passes, n) != nil {
					return failure
				}
			} else {
				var accounts []model.AccountWakeSelectionAccount
				for _, id := range ids {
					accounts = append(accounts, model.AccountWakeSelectionAccount{AccountID: id})
				}
				if svc.PrepareAccountWake(accounts).IsRunning || svc.StartAccountWake(req) != nil {
					return failure
				}
			}
			return nil
		}, func() { d.loadJobs(); results.Set(true) })
	}
	return func() {
		kit.DialogOutlineButton(d.T("commonCancel"), "", d.close)
		kit.DialogPrimaryButton(d.T(label), "", start).Disabled(blocked)
	}
}

func jobEligible(e *entry, screen bool) bool {
	if e.issue == "accountsBadgeSuspendedAccount" || !e.HasUsableCredential {
		return false
	}
	return !screen || e.HasRefreshToken
}

func (d *sheet) jobSelection(screen bool, selected *ui.Set[string]) {
	query := ui.NewSignal("")
	snap := d.data.Peek()
	if snap == nil {
		return
	}
	rows := snap.accounts
	shown := ui.NewMemoFunc(func() []*entry {
		var list []*entry
		q := norm(query.Get())
		for _, e := range rows {
			if jobEligible(e, screen) && (q == "" || strings.Contains(norm(e.Profile.Email+" "+value(e.CustomNote)), q)) {
				list = append(list, e)
			}
		}
		return list
	}, nil)
	kit.Toolbar(func() {
		input := ui.SearchField(query).Password(d.Private).Placeholder(d.T("claudeScreeningSearch")).Label(d.T("claudeScreeningSearch")).Style(stretch, s.Height(34), s.Radius(9))
		ui.Shortcut(ui.Cmd, ui.KeyF, func() { input.Focus() })
		ui.Text(func() string { return d.T("accountsWakeSelectedStats", "count", strconv.Itoa(selected.Len())) }).Style(secondary)
	})
	kit.Toolbar(func() {
		kit.DialogQuietButton(d.T("accountsWakeSelectAll"), "", func() {
			for _, e := range shown.Peek() {
				selected.Add(e.ID)
			}
		})
		kit.DialogQuietButton(d.T("accountsWakeDeselectAll"), "", func() { selected.Clear() }).Disabled(func() bool { return selected.Len() == 0 })
		key := "accountsWakeSelectOnlyInactive"
		if screen {
			key = "claudeScreeningSelectUntested"
		}
		kit.DialogQuietButton(d.T(key), "", func() {
			selected.Clear()
			for _, e := range shown.Peek() {
				five := e.windows[d.tab.Peek()].five
				if screen && (e.ClaudeStatus == "" || e.ClaudeStatus == model.ProviderStatusUntested) || !screen && (five == nil || five.ResetUnix() <= d.clock.Peek()) {
					selected.Add(e.ID)
				}
			}
		})
	})
	ui.ScrollView().Scrollbars(false).Style(kit.DialogSoftCardStyle, s.Height(140), s.Padding(8, 12), s.Gap(5)).Children(func() {
		ui.Dynamic(func() {
			if len(shown.Get()) == 0 {
				kit.Muted(d.T("accountsWakeFilterEmpty"))
				if query.Get() != "" {
					kit.DialogQuietButton(d.T("accountsWakeResetFilter"), "x", func() { query.Set("") })
				}
				return
			}
			for _, e := range shown.Get() {
				checked := ui.NewSignal(selected.PeekHas(e.ID))
				ui.Watch(func() bool { return selected.Has(e.ID) }, func(on, _ bool) { checked.Set(on) })
				kit.Checkbox(checked, d.Mask(e.Profile.Email)).OnChange(func() { selected.Set(e.ID, checked.Peek()) })
			}
		})
	})
}

func (d *sheet) jobResults(screen bool) {
	ui.Dynamic(func() {
		j := d.jobs.Get()
		snap := d.data.Get()
		if snap == nil {
			return
		}
		entries := snap.accounts
		total, finished := j.wake.TotalCount, j.wake.FinishedCount
		if screen {
			total, finished = j.claude.TotalCount, j.claude.FinishedCount
			kit.Heading(screeningText(d.Page, j.claude))
		} else {
			kit.Heading(wakeText(d.Page, j.wake))
		}
		ui.ProgressBar(float64(finished) / float64(max(total, 1))).Label(d.title)
		ui.ScrollView().Scrollbars(false).Style(s.MaxHeight(300), s.Gap(8)).Children(func() {
			for _, e := range entries {
				var text string
				if screen {
					state, ok := j.claude.States[e.ID]
					if !ok || !state.IsSelected {
						continue
					}
					text = fmt.Sprintf("%d/%d  ·  %s", state.CurrentAttempt, state.TotalAttempts, d.providerLabel(state.AssignedStatus))
					if state.Status == auth.ClaudeScreeningTesting {
						text = d.T("accountsWakeDetailsCalling") + "  " + text
					}
					if state.Status == auth.ClaudeScreeningFailed && state.AssignedStatus == "" {
						text = d.T("accountsWakeStatusFailed")
					}
				} else {
					state, ok := j.wake.States[e.ID]
					if !ok || !state.IsSelected {
						continue
					}
					text = d.wakeLabel(state)
				}
				ui.Row().Style(line).Children(func() {
					ui.Text(d.Mask(e.Profile.Email)).Style(stretch, short).TruncateMiddle().TooltipTruncated()
					ui.Text(text).Style(secondary, s.MaxWidth(s.Percent(54))).TooltipTruncated()
				})
			}
		})
	})
}

func (d *sheet) jobResultActions(screen bool, results *ui.Signal[bool]) {
	svc := d.Svc
	ui.DynamicOn(func() bool {
		if screen {
			return d.jobs.Get().claude.IsRunning
		}
		return d.jobs.Get().wake.IsRunning
	}, func(running bool) {
		if running {
			kit.DialogOutlineButton(d.T("accountsWakeStopBtn"), "square", func() {
				d.Do("job-stop", func() error {
					if screen {
						svc.StopClaudeScreening()
					} else {
						svc.StopAccountWake()
					}
					return nil
				}, d.loadJobs)
			}).Style(s.TextColor(bad)).Disabled(func() bool { return d.Busy("job-stop") })
			kit.Spacer()
			kit.DialogPrimaryButton(d.T("accountsWakeRunInBackground"), "", d.close)
			return
		}
		kit.DialogOutlineButton(d.T("accountsWakeReconfigure"), "", func() { results.Set(false) })
		kit.Spacer()
		if screen {
			kit.DialogPrimaryButton(d.T("claudeScreeningApplyAndClose"), "check", func() {
				var count int
				d.Do("job-apply", func() error { var err error; count, err = svc.ApplyClaudeScreeningResults(); return err }, func() { d.saved(d.T("claudeScreeningAppliedNotice", "count", strconv.Itoa(count))) })
			}).Disabled(func() bool { return d.Busy("job-apply") || d.jobs.Get().claude.FinishedCount == 0 })
		} else {
			kit.DialogPrimaryButton(d.T("accountsWakeCompleteBtn"), "check", d.close)
		}
	})
}
