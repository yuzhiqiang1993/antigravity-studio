package activity

import (
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func observedNetwork(step model.ActivityAttempt) *model.AttemptNetwork {
	n := step.Network
	if n == nil {
		return nil
	}
	observed := func(ms *int64) *int64 {
		if ms != nil && *ms >= 0 && *ms <= step.WaitMs {
			return ms
		}
		return nil
	}
	out := model.AttemptNetwork{Reused: n.Reused, FirstByteMs: observed(n.FirstByteMs)}
	if !n.Reused {
		out.DNSMs, out.TCPMs, out.TLSMs = observed(n.DNSMs), observed(n.TCPMs), observed(n.TLSMs)
	}
	if out == (model.AttemptNetwork{}) {
		return nil
	}
	return &out
}

type phaseTime struct {
	name string
	ms   *int64
}

func (a *screen) networkPhases(n *model.AttemptNetwork) []phaseTime {
	if n == nil {
		return nil
	}
	return []phaseTime{{"DNS", n.DNSMs}, {"TCP", n.TCPMs}, {"TLS", n.TLSMs}, {a.T("activityTraceFirstByte"), n.FirstByteMs}}
}

func (a *screen) networkTimes(n *model.AttemptNetwork) string {
	if n == nil {
		return a.T("activityTraceUnobserved")
	}
	var parts []string
	if n.Reused {
		parts = append(parts, a.T("activityTraceReused"))
	}
	for _, p := range a.networkPhases(n) {
		if p.ms != nil {
			elapsed := traceTime(*p.ms)
			if *p.ms == 0 {
				elapsed = "<1 ms"
			}
			parts = append(parts, p.name+" "+elapsed)
		}
	}
	return strings.Join(parts, " · ")
}

// 不把退避等待归到网络或调度；最后一次确有同状态响应时，才计算响应头之后的处理与交付。
func (a *screen) traceSummary(r *record, t *requestTimeline) (prep, delivery, hint string) {
	if len(t.Attempts) == 0 || r.DurationMs <= 0 {
		return
	}
	total := r.DurationMs
	major := func(name string, ms int64) {
		if ms > total/2 && ms <= total && ms >= 250 {
			hint = a.T("activityTraceDominant", "phase", name, "percent", percent(100*float64(ms)/float64(total)))
		}
	}
	first := t.Attempts[0]
	before := first.StartMs
	if t.SelectionMs != nil {
		major(a.T("trayMenuSchedulingTitle"), *t.SelectionMs)
		before -= *t.SelectionMs
	}
	if before >= 0 && before <= total {
		name := a.T("activityTracePrepare")
		prep = name + " " + traceTime(before)
		major(name, before)
	}
	for _, step := range t.Attempts {
		for _, p := range a.networkPhases(step.Network) {
			if p.ms != nil {
				major(p.name, *p.ms)
			}
		}
	}
	last := t.Attempts[len(t.Attempts)-1]
	if t.Omitted == 0 && !last.Project && last.Status != 0 && last.Status == r.StatusCode && last.StartMs <= total && last.WaitMs <= total-last.StartMs {
		after := total - last.StartMs - last.WaitMs
		name := a.T("activityTraceReceive")
		delivery = name + " " + traceTime(after)
		major(name, after)
	}
	return
}
