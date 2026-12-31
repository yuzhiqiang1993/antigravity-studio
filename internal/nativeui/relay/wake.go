package relay

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	selectStep = iota
	configStep
	resultsStep
)

const wakeKey = "relay.wake"

type wakeOptions struct {
	gemini, claude *ui.Signal[bool]
	prompt         *ui.Signal[string]
}

func newOptions(p *page) wakeOptions {
	return wakeOptions{ui.NewSignal(true), ui.NewSignal(true), ui.NewSignal(p.T("accountsWakeDefaultPrompt"))}
}

func (o wakeOptions) targets() []model.AccountWakeTarget {
	var targets []model.AccountWakeTarget
	if o.gemini.Get() {
		targets = append(targets, model.AccountWakeTargetGemini)
	}
	if o.claude.Get() {
		targets = append(targets, model.AccountWakeTargetClaude)
	}
	return targets
}

func (o wakeOptions) text(p *page) string {
	if prompt := strings.TrimSpace(o.prompt.Peek()); prompt != "" {
		return prompt
	}
	return p.T("accountsWakeDefaultPrompt")
}

type waking struct {
	*page
	wakeOptions
	result         *ui.Signal[*model.AccountWakeProgress]
	step, parallel *ui.Signal[int]
	filter         filters
	expanded       *ui.Set[string]
	chosen         *ui.Memo[[]member]
	single         *ui.Signal[*quickWake]
	sessions       map[string]*quickWake
}

func (w *waking) init(v *page) {
	*w = waking{page: v, wakeOptions: newOptions(v), result: ui.NewSignal[*model.AccountWakeProgress](nil),
		step: ui.NewSignal(selectStep), parallel: ui.NewSignal(0), filter: newFilters(), expanded: ui.NewSet[string](),
		single: ui.NewSignal[*quickWake](nil), sessions: make(map[string]*quickWake)}
	w.chosen = ui.NewMemoFunc(w.selectedMembers, nil)
	v.On("account_wake_progress", w.load)
	w.load()
	ui.Watch(func() bool {
		r, live := w.result.Get(), v.live.Get()
		if v.tab.Get() != wakeTab || r == nil || live == nil || r.IsRunning || r.FinishedCount > 0 || len(live.members) == 0 || w.step.Get() == resultsStep {
			return false
		}
		return len(r.States) != len(live.members) || slices.ContainsFunc(live.members, func(m member) bool { _, ok := r.States[m.id]; return !ok })
	}, func(needed, _ bool) {
		if needed {
			w.prepare(false)
		}
	})
	ui.DialogFor(w.single, w.quickDialog)
}

func recommended(n int) int { return max(1, (n+1)/2) }

// 0 表示自动推荐。主动修改选择集后重算，实际并发上限仍由执行器控制。
func (w *waking) concurrencyValue() int {
	n := len(w.chosen.Get())
	if value := w.parallel.Get(); value > 0 {
		return min(value, max(1, n))
	}
	return recommended(n)
}

func (w *waking) acceptProgress(r *model.AccountWakeProgress) {
	previous := w.result.Peek()
	w.result.Set(r)
	if r.IsRunning || r.FinishedCount > 0 && (previous == nil || previous.FinishedCount == 0) {
		w.step.Set(resultsStep)
	}
	if previous != nil && previous.IsRunning && !r.IsRunning {
		if r.FinishedCount == r.TotalCount {
			w.Toast(w.summary())
		}
		w.reload()
	}
}

func (w *waking) load() {
	svc := w.Svc
	var r model.AccountWakeProgress
	// 单号事件只有通知作用。重新读取批量快照，避免单号的临时 RUNNING 状态进入批次。
	w.Load("relay.wake.progress", func() error { r = svc.GetAccountWakeProgress(); return nil }, func(err error) {
		if err != nil {
			w.Error(err)
			return
		}
		w.acceptProgress(&r)
	})
}

func (w *waking) command(work func() error, done func()) {
	svc := w.Svc
	var r model.AccountWakeProgress
	w.Do(wakeKey, func() error {
		if err := work(); err != nil {
			return err
		}
		r = svc.GetAccountWakeProgress()
		return nil
	}, func() {
		w.acceptProgress(&r)
		w.load()
		if done != nil && !r.IsRunning {
			done()
		}
	})
}

func (w *waking) prepare(discard bool) {
	svc := w.Svc
	w.command(func() error {
		r := svc.GetAccountWakeProgress()
		if !r.IsRunning && (discard || r.FinishedCount == 0) {
			svc.PrepareAccountWake(nil)
		}
		return nil
	}, func() {
		if discard {
			w.expanded.Clear()
			w.parallel.Set(0)
			w.step.Set(selectStep)
		}
	})
}

func (w *waking) selectedMembers() []member {
	var selected []member
	r, live := w.result.Get(), w.live.Get()
	if r == nil || live == nil {
		return nil
	}
	for _, m := range live.members {
		if m.canWake && r.States[m.id].IsSelected {
			selected = append(selected, m)
		}
	}
	return selected
}

func (w *waking) busy() bool { return w.Busy(wakeKey) }

func (w *waking) selectRows(rows []member, keep func(member) bool) {
	r := w.result.Peek()
	if r.IsRunning || w.busy() {
		return
	}
	var on, off []string
	for _, m := range rows {
		st, ok := r.States[m.id]
		if !ok {
			continue
		}
		want := m.canWake && keep(m)
		if want != st.IsSelected {
			if want {
				on = append(on, m.id)
			} else {
				off = append(off, m.id)
			}
		}
	}
	if len(rows) > 0 {
		w.parallel.Set(0)
	}
	if len(on)+len(off) == 0 {
		return
	}
	svc := w.Svc
	w.command(func() error {
		// 空切片在服务端表示全部账号。两个非空差集必须按序提交。
		if len(off) > 0 {
			svc.SetAccountWakeSelection(off, false)
		}
		if len(on) > 0 {
			svc.SetAccountWakeSelection(on, true)
		}
		return nil
	}, nil)
}

func (o wakeOptions) inactive(m member, now int64) bool {
	return o.gemini.Get() && m.gemini.activeUntil <= now || o.claude.Get() && (!m.hasQuota || m.hasClaude && m.claude.activeUntil <= now)
}

func (w *waking) start() {
	if w.busy() || w.result.Peek().IsRunning {
		return
	}
	req := model.AccountWakeRequest{Targets: w.targets(), Prompt: w.text(w.page), Concurrency: w.concurrencyValue()}
	for _, m := range w.chosen.Get() {
		req.AccountIDs = append(req.AccountIDs, m.id)
	}
	if len(req.AccountIDs) == 0 || len(req.Targets) == 0 {
		return
	}
	svc := w.Svc
	failed := errors.New(w.T("accountsWakeStatusFailed"))
	w.Confirm(w.T("accountsWakeExecuteNow"), w.T("accountsWakeDesc")+"\n"+w.stats(), func() {
		w.command(func() error {
			if err := svc.StartAccountWake(req); err != nil {
				return failed
			}
			return nil
		}, func() { w.step.Set(resultsStep) })
	})
}

func (w *waking) stop() {
	svc := w.Svc
	w.Confirm(w.T("accountsWakeStopBtn"), w.summary(), func() {
		w.command(func() error { svc.StopAccountWake(); return nil }, func() { w.Toast(w.T("accountsWakeStatusStopped")) })
	})
}

func (w *waking) stats() string {
	return w.T("accountsWakeSelectedStats", "count", strconv.Itoa(len(w.chosen.Get()))) + "  ·  " + w.T("accountsWakeConcurrencyStats", "count", strconv.Itoa(w.concurrencyValue()))
}

// 秒表与窗口倒计时都使用窗口时钟，窗口隐藏期间暂停、恢复时补刷，关闭弹窗或切换步骤即取消。
func viewClock(interval time.Duration) *ui.Signal[time.Time] {
	ctx := ui.Current()
	now := ui.NewSignal(ctx.Now())
	ui.Watch(ctx.WindowHidden().Get, func(hidden, _ bool) {
		if hidden {
			return
		}
		now.Set(ctx.Now())
		var tick, cancel func()
		stopped := false
		tick = func() {
			if stopped {
				return
			}
			now.Set(ctx.Now())
			cancel = ctx.After(interval, tick)
		}
		cancel = ctx.After(interval, tick)
		ui.OnCleanup(func() {
			stopped = true
			if cancel != nil {
				cancel()
			}
		})
	})
	return now
}

func minuteClock() *ui.Memo[int64] {
	clock := viewClock(time.Minute)
	return ui.NewMemo(func() int64 { return clock.Get().Unix() })
}
