package activity

import (
	"encoding/json"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 只在查看详情或复制诊断时展开尝试。导出与 UI 共享白名单，账号序号仅在本次请求内有效。
type requestTimeline struct {
	SelectionAtMs int64       `json:"selection_at_ms,omitempty"`
	SelectionMs   *int64      `json:"selection_ms,omitempty"`
	Attempts      []traceStep `json:"attempts,omitempty"`
	Omitted       int         `json:"omitted,omitempty"`
}

type traceStep struct {
	Network   *model.AttemptNetwork `json:"network,omitempty"`
	StartMs   int64                 `json:"start_ms"`
	WaitMs    int64                 `json:"wait_ms"`
	Status    int                   `json:"status,omitempty"`
	Slot      int                   `json:"account_slot,omitempty"`
	Decision  string                `json:"decision,omitempty"`
	Failure   string                `json:"failure,omitempty"`
	Retry     string                `json:"retry,omitempty"`
	Project   bool                  `json:"project,omitempty"`
	accountID string
}

var traceFailureKeys = map[string]string{
	model.RelayFailureClientCancelled:     "activityRequestCancelled",
	model.RelayFailureUpstreamTransport:   "activityErrorSourceUpstreamTransport",
	model.RelayFailureDownstreamError:     "activityErrorSourceDownstreamTransport",
	model.RelayFailureAccountUnavailable:  "accountsWakeStatusFailed",
	model.RelayFailureAuthError:           "activityErrorSourceUpstreamAuth",
	model.RelayFailureInsufficientScope:   "activityErrorSourceUpstreamAuth",
	model.RelayFailureLocationUnsupported: "accountsBadgeRegionUnsupported",
	model.RelayFailureModelUnsupported:    "accountsModelDisabled",
	model.RelayFailureContextOverflow:     "activityTraceContextLimit",
	model.RelayFailureRateLimited:         "sidebarNetworkPillRateLimited",
	model.RelayFailureQuotaExhausted:      "accountsModelExhausted",
	model.RelayFailureServerOverloaded:    "modelsOfficialStatusHighTraffic",
	model.ErrorSourceUpstreamTimeout:      "activityErrorSourceTimeout",
	model.ErrorSourceUpstreamProtocol:     "activityErrorSourceUpstreamProtocol",
}

func timelineFor(r *record) *requestTimeline {
	var raw struct {
		Trace *model.ActivityTrace `json:"request_trace"`
	}
	if r.ExtraMetadataJSON == nil || json.Unmarshal([]byte(*r.ExtraMetadataJSON), &raw) != nil || raw.Trace == nil {
		return nil
	}
	t := raw.Trace
	out := &requestTimeline{Omitted: max(t.Omitted, 0)}
	if t.SelectionMs != nil && *t.SelectionMs >= 0 && t.SelectionAtMs >= 0 {
		out.SelectionAtMs, out.SelectionMs = t.SelectionAtMs, t.SelectionMs
	}
	slots := make(map[string]int)
	for _, a := range t.Attempts {
		if len(out.Attempts) >= 32 || a.StartMs < 0 || a.WaitMs < 0 {
			out.Omitted++
			continue
		}
		step := traceStep{Network: observedNetwork(a), StartMs: a.StartMs, WaitMs: a.WaitMs, Project: a.Project}
		if a.Status >= 100 && a.Status <= 599 {
			step.Status = a.Status
		}
		if a.AccountID != "" {
			if slots[a.AccountID] == 0 {
				slots[a.AccountID] = len(slots) + 1
			}
			step.Slot, step.accountID = slots[a.AccountID], a.AccountID
		}
		if key := kit.LogReasonKey(a.Decision, ""); key != "" && key != "activitySelectionServing" {
			step.Decision = a.Decision
		}
		if traceFailureKeys[a.Failure] != "" {
			step.Failure = a.Failure
		}
		if retryKeys[a.Retry] != "" {
			step.Retry = a.Retry
		}
		out.Attempts = append(out.Attempts, step)
	}
	if len(out.Attempts) == 0 && out.SelectionMs == nil {
		return nil
	}
	return out
}
