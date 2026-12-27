package relay

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 上游错误可能携带完整响应或请求地址。只渲染确定的错误分类。
func failureKey(message string) string {
	lower := strings.ToLower(message)
	switch {
	case model.IsAccountSuspendedMessage(message):
		return "accountsBadgeSuspendedAccount"
	case model.IsCredentialFailureMessage(message):
		return "accountsBadgeExpired"
	case strings.Contains(lower, "429"):
		return "accountsWakeStatusRateLimited"
	case strings.Contains(lower, "403") || strings.Contains(lower, "401"):
		return "activityErrorSourceUpstreamAuth"
	case strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline exceeded"):
		return "activityErrorSourceTimeout"
	case strings.Contains(lower, "dial tcp") || strings.Contains(lower, "connection"):
		return "activityErrorSourceTransport"
	case strings.Contains(lower, "canceled"):
		return "accountsWakeStatusStopped"
	default:
		return "commonError"
	}
}

func (w *waking) summary() string {
	r := w.result.Get()
	progress := strconv.Itoa(r.FinishedCount) + "/" + strconv.Itoa(r.TotalCount)
	if r.IsRunning {
		return w.T("accountsWakeStatusRunning", "current", strconv.Itoa(r.FinishedCount), "total", strconv.Itoa(r.TotalCount))
	}
	if r.FinishedCount < r.TotalCount {
		return w.T("accountsWakeStatusStopped") + "  " + progress
	}
	skipped := 0
	for _, item := range r.States {
		if item.IsSelected && skippedAll(item) {
			skipped++
		}
	}
	summary := w.T("accountsWakeStep3FinishedSummary", "success", strconv.Itoa(max(0, r.SuccessCount-skipped)), "failed", strconv.Itoa(r.FailedCount), "total", strconv.Itoa(r.TotalCount))
	if skipped > 0 {
		summary += " · " + w.T("accountsWakeTargetSkippedBadge") + " " + strconv.Itoa(skipped)
	}
	return summary
}

func (w *waking) resultRows() []model.AccountWakeItemState {
	r := w.result.Get()
	rows := make([]model.AccountWakeItemState, 0, r.TotalCount)
	for _, item := range r.States {
		if item.IsSelected {
			rows = append(rows, item)
		}
	}
	slices.SortFunc(rows, func(a, b model.AccountWakeItemState) int {
		return cmp.Or(strings.Compare(a.Email, b.Email), strings.Compare(a.AccountID, b.AccountID))
	})
	return rows
}

func (w *waking) progressCount() string {
	r := w.result.Get()
	return fmt.Sprintf("%d/%d", r.FinishedCount, r.TotalCount)
}

func (w *waking) results() {
	running := func() bool { return w.result.Get().IsRunning }
	ui.Column().Style(outline, s.Gap(8), s.Padding(10, 14), s.Background(low)).Children(func() {
		ui.Row().Style(line, small).Children(func() {
			ui.Show(running, func() { spinner(16); ui.Text(w.T("accountsWakeStep3RunningHint")).Style(flexText) }, func() {
				kit.Icon("circle-check", 16).Style(s.TextColor(s.Palette.Success))
				ui.Text(w.summary).Style(s.Grow(1))
			})
			ui.Text(w.progressCount).Style(badge, mono, neutralBadge, s.Padding(2, 8), s.Radius(6))
		})
		progressBar(w.T("accountsWakeStep3Title"), func() float32 { r := w.result.Get(); return float32(r.FinishedCount) / float32(max(1, r.TotalCount)) }, 6, ease)
	})
	clock := minuteClock()
	members := ui.NewMemoFunc(func() map[string]member {
		rows := w.live.Get().members
		index := make(map[string]member, len(rows))
		for _, m := range rows {
			index[m.id] = m
		}
		return index
	}, nil)
	ui.Column().Style(outline, s.Padding(8), s.MinHeight(0), s.Grow(1), s.Background(low)).Children(func() {
		ui.List(w.resultRows, func(st model.AccountWakeItemState) string { return st.AccountID }, func(st model.AccountWakeItemState, _ ui.ListRow) {
			ui.Dynamic(func() {
				m := members.Get()[st.AccountID]
				if m.id == "" {
					m = member{id: st.AccountID, email: st.Email, tier: "accountsTierGroupUnknown"}
				}
				w.resultCard(st, m, clock)
			})
		}).EstimatedRowHeight(75).Style(s.Grow(1), s.MinHeight(0)).Label(w.T("accountsWakeStep3Title")).Scrollbars(false)
	})
	ui.Row().Style(wakeFooter).Children(func() {
		ui.Show(running, func() {
			ui.Row().Style(line, outline, activeBadge, s.Radius(8), s.Padding(4, 12)).Children(func() { spinner(14); ui.Text(w.summary).Style(small) })
			kit.Spacer()
			action(w.T("accountsWakeStopBtn"), s.Of(destructive, wakeButton), w.stop, nil).Disabled(w.busy)
			action(w.T("accountsWakeRunInBackground"), s.Of(filled, wakeButton), func() { w.tab.Set(poolTab) }, func() { kit.Icon("external-link", 16) })
		}, func() {
			action(w.T("accountsWakeReconfigure"), s.Of(outlined, wakeButton), func() {
				w.Confirm(w.T("accountsWakeReconfigure"), w.summary(), func() { w.prepare(true) })
			}, func() { kit.Icon("settings-2", 16) }).Disabled(w.busy)
			action(w.T("accountsWakeCompleteBtn"), s.Of(filled, wakeButton), func() { w.tab.Set(poolTab) }, func() { kit.Icon("check", 16) })
		})
	})
}

func (w *waking) resultCard(st model.AccountWakeItemState, m member, clock *ui.Memo[int64]) {
	color := s.Palette.Border
	switch st.Status {
	case model.AccountWakeStatusRunning:
		color = s.Palette.Accent
	case model.AccountWakeStatusSuccess:
		if !skippedAll(st) {
			color = s.Palette.Success
		}
	case model.AccountWakeStatusPartialSuccess, model.AccountWakeStatusRateLimited:
		color = s.Palette.Warning
	case model.AccountWakeStatusFailed:
		color = s.Palette.Danger
	}
	open := func() bool { return w.expanded.Has(st.AccountID) }
	toggle := func() { w.expanded.Toggle(st.AccountID) }
	ui.Column().Style(outline, s.Radius(10), s.Padding(8, 14), s.Margin(0, 0, 6), s.Gap(6), s.Background(color.Alpha(.08)), s.BorderColor(color.Alpha(.35)), feedback).Children(func() {
		ui.ButtonBase().Label(w.T("accountsAnomalyViewDetails")).Expanded(open).OnClick(toggle).Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(6)).Children(func() {
			ui.Row().Style(line, s.Wrap(true)).Children(func() {
				w.accountName(m, s.Of(s.FontSize(14), s.FontWeight(s.Semibold)))
				w.tierBadge(m, true)
				w.status(st)
				kit.Icon("chevron-down", 16).Style(feedback, s.When(open, s.Rotate(180)))
			})
			ui.Row().Style(line, s.Wrap(true)).Children(func() {
				w.windowLabels(m, clock, w.claude.Peek())
				for _, target := range wakeTargets(st) {
					if target.present() {
						label := w.T(target.key) + " · " + w.targetStatus(target, st.Status)
						ui.Text(label).Style(subtle, s.MaxWidth(190), s.SingleLine(true)).Tooltip(label)
					}
				}
			})
		})
		ui.Show(open, func() {
			ui.Column().Style(outline, s.Padding(14), s.Gap(10), s.Background(func() s.Color { return kit.Colors().Surface })).Children(func() {
				w.detail(st, w.wakeOptions, toggle)
			})
		})
	})
}

// 执行器把没有可执行目标的整号跳过视为正常结束，不能将其展示为唤醒成功。
func skippedAll(st model.AccountWakeItemState) bool {
	return st.Status == model.AccountWakeStatusSuccess && st.GeminiSuccess == nil && st.ClaudeSuccess == nil &&
		(st.GeminiSkipped != nil && *st.GeminiSkipped || st.ClaudeSkipped != nil && *st.ClaudeSkipped)
}

func (w *waking) status(st model.AccountWakeItemState) {
	key, tone := "accountsWakeDetailsPendingCall", neutralBadge
	switch st.Status {
	case model.AccountWakeStatusRunning:
		key, tone = "accountsWakeDetailsCalling", activeBadge
	case model.AccountWakeStatusSuccess:
		key, tone = "accountsWakeStatusSuccess", successBadge
		if skippedAll(st) {
			key, tone = "accountsWakeTargetSkippedBadge", neutralBadge
		}
	case model.AccountWakeStatusPartialSuccess:
		key, tone = "accountsWakeStatusPartial", warningBadge
	case model.AccountWakeStatusRateLimited:
		key, tone = "accountsWakeStatusRateLimited", warningBadge
	case model.AccountWakeStatusFailed:
		key, tone = "accountsWakeStatusFailed", errorBadge
	case model.AccountWakeStatusPending:
		if st.ErrorMessage != nil {
			key = "accountsWakeTargetSkippedBadge"
		}
	}
	label := func() string {
		if st.Status == model.AccountWakeStatusPending && st.ErrorMessage == nil && !w.result.Get().IsRunning {
			return w.T("accountsWakeStatusStopped")
		}
		return w.T(key)
	}
	ui.Text(label).Style(badge, tone, s.Radius(6), s.Padding(4, 8), s.MaxWidth(165)).Tooltip(label)
}

type targetResult struct {
	key                                string
	model, response, message, assigned *string
	success, skipped                   *bool
}

func wakeTargets(st model.AccountWakeItemState) [2]targetResult {
	return [2]targetResult{
		{"accountsWakeTargetGemini", st.GeminiModel, st.GeminiResponse, st.GeminiMessage, st.GeminiAssignedStatus, st.GeminiSuccess, st.GeminiSkipped},
		{"accountsWakeTargetClaude", st.ClaudeModel, st.ClaudeResponse, st.ClaudeMessage, st.ClaudeAssignedStatus, st.ClaudeSuccess, st.ClaudeSkipped},
	}
}

func (t targetResult) present() bool {
	return t.model != nil || t.success != nil || t.message != nil || t.skipped != nil || t.response != nil
}

func (w *waking) targetStatus(t targetResult, status model.AccountWakeStatus) string {
	switch {
	case t.skipped != nil && *t.skipped:
		return w.T("accountsWakeTargetSkippedBadge")
	case t.success != nil && *t.success:
		return w.T("accountsWakeStatusSuccess")
	case t.success != nil:
		if t.message != nil {
			return w.T(failureKey(*t.message))
		}
		return w.T("accountsWakeStatusFailed")
	case status == model.AccountWakeStatusRunning:
		return w.T("accountsWakeDetailsCalling")
	case status == model.AccountWakeStatusPending:
		return w.T("accountsWakeStatusStopped")
	default:
		return w.T("accountsWakeDetailsNoResponse")
	}
}

var credentialText = regexp.MustCompile(`(?i)(bearer\s+|(?:access|refresh|id)[_-]?token\b|api[_-]?key\b|ya29\.|1//[\w-]{10}|AIza[\w-]{16}|sk-[\w-]{12}|eyJ[\w-]+\.[\w-]+\.)`)

func (v *page) displayContent(text string) string {
	if v.Private || credentialText.MatchString(text) {
		return v.T("accountsCardViewNoteHidden")
	}
	return text
}

func (w *waking) detail(st model.AccountWakeItemState, options wakeOptions, collapse func()) {
	labelStyle := s.Of(small, s.Width(68), s.NoShrink(true))
	ui.Row().Style(bottomLine, s.Padding(0, 0, 4), s.Gap(12), s.Align(s.Start), s.TextColor(secondary)).Children(func() {
		ui.Text(w.T("accountsWakeDetailsRequest")).Style(labelStyle)
		prompt := options.prompt.Peek()
		if st.Prompt != nil {
			prompt = *st.Prompt
		}
		ui.Text(w.displayContent(prompt)).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.BreakAll(true))
		if collapse != nil {
			kit.IconButton("x", w.T("commonClose"), collapse).Style(s.Size(18))
		}
	})
	for i, target := range wakeTargets(st) {
		if !target.present() && (i == 0 && !options.gemini.Peek() || i == 1 && !options.claude.Peek()) {
			continue
		}
		name := w.T(target.key)
		ui.Row().Style(s.Align(s.Start), s.Gap(12), s.FontSize(12)).Children(func() {
			ui.Text(name).Style(labelStyle, s.Padding(2, 0, 0))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				if target.skipped != nil && *target.skipped {
					ui.Row().Style(line, badge, neutralBadge, s.AlignSelf(s.Start), s.Padding(2, 8), s.Gap(4), s.Radius(6)).Children(func() {
						kit.Icon("circle-minus", 11)
						ui.Text(w.T("accountsWakeTargetSkippedReason"))
					})
					return
				}
				ui.Row().Style(line, s.Gap(6), s.Wrap(true)).Children(func() {
					if target.model != nil && !credentialText.MatchString(*target.model) {
						ui.Text(*target.model).Style(subtle, mono, s.SingleLine(true)).Tooltip(*target.model)
					}
					if target.success != nil {
						if *target.success {
							kit.Icon("circle-check", 13).Style(s.TextColor(s.Palette.Success))
						} else {
							kit.Icon("circle-alert", 13).Style(s.TextColor(s.Palette.Danger))
						}
					} else if st.Status == model.AccountWakeStatusRunning {
						spinner(12)
					}
					ui.Text(func() string {
						if st.Status == model.AccountWakeStatusPending && st.ErrorMessage == nil && w.result.Get() != nil && w.result.Get().IsRunning {
							return w.T("accountsWakeDetailsPendingCall")
						}
						return w.targetStatus(target, st.Status)
					}).Style(subtle)
				})
				if target.response != nil && *target.response != "" {
					ui.Text(w.displayContent(*target.response)).Style(s.BreakAll(true), s.LineHeight(1.375))
				}
				if target.assigned != nil {
					key, _ := providerLabel(*target.assigned)
					kit.Muted(w.T("accountsWakeSyncStatus", "family", name, "status", w.T(key)))
				}
			})
		})
	}
	if st.ErrorMessage != nil {
		ui.Row().Style(line, s.TextColor(s.Palette.Danger), s.FontSize(12)).Children(func() {
			ui.Text(w.T("commonError")).Style(labelStyle)
			ui.Text(w.T(failureKey(*st.ErrorMessage))).Style(s.Grow(1))
		})
	}
}

// 快捷唤醒有独立的后端生命周期和停止键，不会重置批量向导的选择或结果。
type quickWake struct {
	wakeOptions
	member  member
	result  *ui.Signal[*model.AccountWakeItemState]
	stopped *ui.Signal[bool]
	started time.Time
	elapsed time.Duration
}

func (w *waking) openQuick(m member) {
	q := w.sessions[m.id]
	if q == nil {
		q = &quickWake{wakeOptions: newOptions(w.page), result: ui.NewSignal[*model.AccountWakeItemState](nil), stopped: ui.NewSignal(false)}
		w.sessions[m.id] = q
	}
	q.member = m
	w.single.Set(q)
}

func (w *waking) quickDialog(q *quickWake, panel ui.Element) {
	title := w.T("accountsWakeSingleTitle")
	panel.Label(title).Style(kit.DialogMotion(), s.Width(580), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(24), s.Radius(24), s.Gap(14), s.When(compact, s.Padding(16), s.Gap(8)))
	busy := func() bool { return w.Busy("relay.quick." + q.member.id) }
	closeDialog := func() { w.single.Set(nil) }
	ui.Row().Style(line, bottomLine, s.Gap(14), s.Padding(0, 0, 14), s.When(compact, s.Gap(8), s.Padding(0, 0, 8))).Children(func() {
		ui.Box().Style(outline, activeBadge, s.Size(44), s.Radius(16), s.Align(s.Center), s.Justify(s.Center)).Children(func() { kit.Icon("zap", 22) })
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Row().Style(line).Children(func() {
				ui.Text(title).Style(s.FontSize(18), s.FontWeight(s.Bold))
				ui.Text(w.T("accountsWakeBadgeWindow")).Style(badge, activeBadge, s.Radius(12))
			})
			kit.Muted(w.T("accountsWakeDesc"))
		})
		kit.IconButton("x", w.T("commonClose"), closeDialog)
	})
	ui.Row().Style(line, outline, s.Padding(10, 14), s.When(compact, s.Padding(5, 10)), s.Background(low)).Children(func() {
		kit.Icon("user", 16)
		w.accountName(q.member, s.Of(s.FontSize(13.5), s.FontWeight(s.Semibold)))
		w.tierBadge(q.member, true)
	})
	ui.ScrollView().Scrollbars(false).Style(s.MaxHeight(380), s.Gap(14), s.MinHeight(0), s.When(compact, s.Gap(8))).Children(func() {
		ui.Show(func() bool { return busy() || q.result.Get() != nil }, func() { w.quickResult(q, busy) }, func() { w.optionFields(q.wakeOptions, &q.member) })
	})
	ui.Row().Style(wakeFooter).Children(func() {
		ui.Dynamic(func() {
			if busy() {
				action(w.T("accountsWakeStopBtn"), s.Of(destructive, wakeButton), func() { w.stopQuick(q) }, nil).
					Disabled(func() bool { return q.stopped.Get() || w.Busy("relay.stop."+q.member.id) })
				action(w.T("accountsWakeRunInBackground"), s.Of(filled, wakeButton), closeDialog, func() { kit.Icon("external-link", 16) })
				return
			}
			if q.result.Get() != nil {
				action(w.T("accountsWakeReconfigure"), s.Of(outlined, wakeButton), func() { q.result.Set(nil) }, func() { kit.Icon("settings-2", 16) })
				action(w.T("accountsWakeCompleteBtn"), s.Of(filled, wakeButton), closeDialog, func() { kit.Icon("check", 16) })
			} else {
				action(w.T("commonCancel"), s.Of(outlined, wakeButton), closeDialog, nil)
				action(w.T("accountsWakeExecuteNow"), s.Of(filled, wakeButton), func() { w.startQuick(q) }, func() { kit.Icon("zap", 16) }).Disabled(func() bool {
					return len(q.targets()) == 0 || w.Busy("relay.stop."+q.member.id) || w.Busy("relay.quick.refresh."+q.member.id)
				})
			}
		})
	})
}

func (w *waking) quickResult(q *quickWake, busy func() bool) {
	count := func() int { return len(q.targets()) }
	completed := func() int {
		if busy() {
			return 0
		}
		if !q.stopped.Get() {
			return count()
		}
		finished := 0
		if item := q.result.Get(); item != nil {
			for _, t := range wakeTargets(*item) {
				if t.success != nil || t.skipped != nil && *t.skipped {
					finished++
				}
			}
		}
		return finished
	}
	ui.Column().Style(outline, s.Gap(8), s.Padding(10, 14), s.Background(low)).Children(func() {
		ui.Row().Style(line, small).Children(func() {
			ui.Show(busy, func() { spinner(16); ui.Text(w.T("accountsWakeDetailsCalling")).Style(flexText) }, func() {
				ui.Dynamic(func() {
					if q.stopped.Get() {
						kit.Muted(w.T("accountsWakeStatusStopped"))
					} else if item := q.result.Get(); item != nil {
						w.status(*item)
					}
				})
				kit.Spacer()
			})
			ui.Show(busy, func() {
				clock := viewClock(100 * time.Millisecond)
				ui.Text(func() string { return fmt.Sprintf("%.2f s", max(0, clock.Get().Sub(q.started).Seconds())) }).Style(badge, mono, neutralBadge)
			}, func() { ui.Text(fmt.Sprintf("%.2f s", q.elapsed.Seconds())).Style(badge, mono, neutralBadge) })
			ui.Text(func() string { return fmt.Sprintf("%d / %d", completed(), count()) }).Style(badge, mono, neutralBadge)
		})
		progressBar(w.T("accountsWakeSingleTitle"), func() float32 {
			if busy() {
				return .08
			}
			return float32(completed()) / float32(max(1, count()))
		}, 6, ease)
	})
	ui.Column().Style(outline, s.Padding(14), s.Gap(10), s.Background(low)).Children(func() {
		ui.Dynamic(func() {
			if busy() {
				w.detail(model.AccountWakeItemState{Status: model.AccountWakeStatusRunning}, q.wakeOptions, nil)
			} else if st := q.result.Get(); st != nil {
				w.detail(*st, q.wakeOptions, nil)
			}
		})
	})
}

func (w *waking) startQuick(q *quickWake) {
	id, targets, prompt, svc := q.member.id, q.targets(), q.text(w.page), w.Svc
	if len(targets) == 0 {
		return
	}
	failed := errors.New(w.T("accountsWakeStatusFailed"))
	q.stopped.Set(false)
	q.started = ui.Current().Now()
	var result *model.AccountWakeItemState
	var elapsed time.Duration
	w.Do("relay.quick."+id, func() error {
		start := time.Now()
		var err error
		result, err = svc.QuickWakeAccount(id, targets, prompt)
		elapsed = time.Since(start)
		if err != nil || result == nil {
			return failed
		}
		return nil
	}, func() {
		q.elapsed = elapsed
		q.result.Set(result)
		w.reload()
		if q.stopped.Peek() {
			return
		}
		if skippedAll(*result) {
			w.Toast(w.T("accountsWakeTargetSkippedBadge"))
			return
		}
		switch result.Status {
		case model.AccountWakeStatusSuccess, model.AccountWakeStatusPartialSuccess:
			// 先展示调用结果，再同步该账号额度。同步期间唤醒已经结束，停止按钮不再有效。
			refreshFailed := errors.New(w.T("accountsQuotaFetchFailed"))
			w.Do("relay.quick.refresh."+id, func() error {
				refresh, err := svc.RefreshAccountQuota(id)
				if err != nil || refresh == nil || !refresh.Success {
					return refreshFailed
				}
				return nil
			}, func() { w.Toast(w.T("accountsWakeSingleSuccessNotice")); w.reload() })
		case model.AccountWakeStatusRateLimited:
			w.Toast(w.T("accountsWakeStatusRateLimited"))
		default:
			w.Error(failed)
		}
	})
}

func (w *waking) stopQuick(q *quickWake) {
	id, svc := q.member.id, w.Svc
	w.Confirm(w.T("accountsWakeStopBtn"), w.displayEmail(q.member.email), func() {
		if !w.Busy("relay.quick." + id) {
			return
		}
		w.Do("relay.stop."+id, func() error { return svc.StopQuickWakeAccount(id) }, func() { q.stopped.Set(true) })
	})
}
