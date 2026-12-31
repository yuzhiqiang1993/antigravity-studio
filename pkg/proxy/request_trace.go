package proxy

import (
	"context"
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

// requestTrace 属于单一请求，结算时随原日志一起入队，既不参与重试判断也不单独写库。
type requestTrace struct {
	model.ActivityTrace
	next string
}

func (t *requestTrace) summary() *model.ActivityTrace {
	if len(t.Attempts) == 0 && t.SelectionMs == nil {
		return nil
	}
	return &t.ActivityTrace
}

func traceOffset(origin, now time.Time) int64 {
	if origin.IsZero() {
		return 0
	}
	return max(0, now.Sub(origin).Milliseconds())
}

func (t *requestTrace) add(entry model.ActivityAttempt) *model.ActivityAttempt {
	const limit = 32
	if len(t.Attempts) >= limit {
		t.Omitted++
		return &entry
	}
	t.Attempts = append(t.Attempts, entry)
	return &t.Attempts[len(t.Attempts)-1]
}

func (t *requestTrace) do(client *http.Client, req *http.Request, origin time.Time, entry model.ActivityAttempt) (*http.Response, error, *model.ActivityAttempt) {
	start := time.Now()
	entry.StartMs = traceOffset(origin, start)
	entry.Retry, t.next = t.next, ""
	var phases attemptPhases
	resp, err := client.Do(phases.observe(req))
	entry.WaitMs = time.Since(start).Milliseconds()
	entry.Network = phases.snapshot()
	if resp != nil {
		entry.Status = resp.StatusCode
	}
	switch {
	case errors.Is(err, context.Canceled) || errors.Is(req.Context().Err(), context.Canceled):
		entry.Failure = model.RelayFailureClientCancelled
	case os.IsTimeout(err) || errors.Is(err, context.DeadlineExceeded):
		entry.Failure = model.ErrorSourceUpstreamTimeout
	case err != nil:
		entry.Failure = model.RelayFailureUpstreamTransport
	}
	return resp, err, t.add(entry)
}

func (p *officialPipeline) traceProjectFailure(err error) {
	entry := model.ActivityAttempt{
		Project: true, AccountID: p.accountID, Decision: p.decisionReasonCode,
		StartMs: traceOffset(p.start, p.attemptStart), WaitMs: time.Since(p.attemptStart).Milliseconds(),
	}
	var httpErr *network.CloudCodeProjectHTTPError
	if errors.As(err, &httpErr) {
		entry.Status = httpErr.StatusCode
	} else if errors.Is(err, network.ErrCloudCodeProjectTransport) {
		entry.Failure = model.RelayFailureUpstreamTransport
	}
	p.trace.add(entry)
}
