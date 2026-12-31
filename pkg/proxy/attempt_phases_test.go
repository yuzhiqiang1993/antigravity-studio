package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestTraceConnectionReuse(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "ok") }))
	defer srv.Close()
	client := srv.Client()
	var trace requestTrace
	for i := 0; i < 2; i++ {
		req, _ := http.NewRequestWithContext(t.Context(), "GET", srv.URL, nil)
		resp, err, step := trace.do(client, req, time.Now(), model.ActivityAttempt{})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		p := step.Network
		if p == nil || p.FirstByteMs == nil || p.DNSMs != nil || p.Reused != (i == 1) || (p.TLSMs != nil) != (i == 0) || (p.TCPMs != nil) != (i == 0) {
			t.Fatalf("attempt %d: %+v", i, p)
		}
	}
}

func TestTraceConcurrentCallbacksAndUnobservedPhases(t *testing.T) {
	req, _ := http.NewRequestWithContext(t.Context(), "POST", "http://private.invalid", nil)
	var phases attemptPhases
	h := httptrace.ContextClientTrace(phases.observe(req).Context())
	if phases.snapshot() != nil {
		t.Fatal("fabricated timing")
	}
	h.DNSStart(httptrace.DNSStartInfo{Host: "private.invalid"})
	h.DNSDone(httptrace.DNSDoneInfo{})
	h.ConnectStart("tcp", "a")
	h.ConnectStart("tcp", "b")
	h.ConnectDone("tcp", "b", nil)
	before := phases.snapshot()
	if before == nil || before.DNSMs == nil || before.TCPMs != nil {
		t.Fatal("ambiguous TCP timings")
	}
	var wg sync.WaitGroup
	wg.Go(func() { h.ConnectDone("tcp", "a", errors.New("private")); h.GotConn(httptrace.GotConnInfo{}) })
	_ = phases.snapshot()
	wg.Wait()
	h.GotConn(httptrace.GotConnInfo{Reused: true})
	if phases.snapshot() != nil {
		t.Fatal("attributed redirect to a single connection")
	}
	raw, _ := json.Marshal(before)
	if strings.Contains(string(raw), "private") {
		t.Fatal("network details leaked")
	}
}

func TestTraceLimitsAndTransportFailures(t *testing.T) {
	client := &http.Client{Transport: recoveryRoundTripper(func(*http.Request) (*http.Response, error) { return nil, context.DeadlineExceeded })}
	req, _ := http.NewRequestWithContext(t.Context(), "POST", "http://private.invalid", nil)
	var trace requestTrace
	for range 35 {
		_, err, step := trace.do(client, req, time.Now(), model.ActivityAttempt{})
		if err == nil || step.Status != 0 || step.Failure != model.ErrorSourceUpstreamTimeout || step.Network != nil {
			t.Fatalf("step %+v", step)
		}
	}
	if len(trace.Attempts) != 32 || trace.Omitted != 3 {
		t.Fatal("invalid trace size")
	}
}
