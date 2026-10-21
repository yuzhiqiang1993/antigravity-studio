package host

import (
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRequestLanguageServerUserStatusClosesIdleConnections(t *testing.T) {
	const email = "probe@example.com"
	const successBody = `{"userStatus":{"email":"probe@example.com"}}`
	cases := []struct {
		name        string
		tls         bool
		status      int
		body        string
		truncated   bool
		want        string
		wantIdle    bool
		repetitions int
	}{
		{name: "HTTPS_success_repeated", tls: true, status: http.StatusOK, body: successBody, want: email, wantIdle: true, repetitions: 12},
		{name: "HTTP_fallback_success_repeated", status: http.StatusOK, body: successBody, want: email, wantIdle: true, repetitions: 12},
		{name: "HTTPS_status_failure", tls: true, status: http.StatusServiceUnavailable, body: successBody, wantIdle: true, repetitions: 3},
		{name: "HTTP_fallback_status_failure", status: http.StatusServiceUnavailable, body: successBody, wantIdle: true, repetitions: 3},
		{name: "HTTPS_invalid_JSON", tls: true, status: http.StatusOK, body: `{`, wantIdle: true, repetitions: 3},
		{name: "HTTP_fallback_invalid_email", status: http.StatusOK, body: `{"userStatus":{"email":"invalid"}}`, wantIdle: true, repetitions: 3},
		{name: "HTTPS_oversized_response", tls: true, status: http.StatusOK, body: successBody + strings.Repeat(" ", lsMaxResponse), repetitions: 3},
		{name: "HTTP_fallback_read_failure", status: http.StatusOK, body: successBody, truncated: true, repetitions: 3},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			open := make(map[net.Conn]http.ConnState)
			var idle, accepted, requests int
			changed := make(chan struct{}, 1)
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				requests++
				mu.Unlock()
				if r.Method != http.MethodPost || r.URL.Path != lsUserStatusPath {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				for key, want := range map[string]string{
					"Content-Type":             "application/json",
					"Accept":                   "application/json",
					"Connect-Protocol-Version": "1",
					"X-Codeium-Csrf-Token":     "test-csrf-token",
				} {
					if got := r.Header.Get(key); got != want {
						t.Errorf("header %s = %q, want %q", key, got, want)
					}
				}
				body, err := io.ReadAll(r.Body)
				if err != nil || string(body) != lsRequestBody {
					t.Errorf("request body = %q, error = %v", body, err)
				}
				if tc.truncated {
					w.Header().Set("Content-Length", fmt.Sprint(len(tc.body)+1))
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			server.Config.ErrorLog = log.New(io.Discard, "", 0)
			server.Config.ConnState = func(conn net.Conn, state http.ConnState) {
				mu.Lock()
				switch state {
				case http.StateNew:
					accepted++
				case http.StateIdle:
					idle++
				}
				if state == http.StateClosed {
					delete(open, conn)
				} else {
					open[conn] = state
				}
				mu.Unlock()
				select {
				case changed <- struct{}{}:
				default:
				}
			}
			if tc.tls {
				server.StartTLS()
			} else {
				server.Start()
			}
			defer server.Close()
			port := server.Listener.Addr().(*net.TCPAddr).Port

			for i := 1; i <= tc.repetitions; i++ {
				if got := requestLanguageServerUserStatus(lsCandidate{CSRFToken: "test-csrf-token"}, port); got != tc.want {
					t.Fatalf("call %d: email = %q, want %q", i, got, tc.want)
				}
				// Observe peer closure before server.Close can mask a leaked idle connection.
				deadline := time.NewTimer(time.Second)
				for {
					mu.Lock()
					remaining, seenIdle, seenRequests, seenAccepted := len(open), idle, requests, accepted
					mu.Unlock()
					if remaining == 0 {
						deadline.Stop()
						if seenRequests != i {
							t.Fatalf("call %d: handled %d requests, want %d", i, seenRequests, i)
						}
						if tc.wantIdle && seenIdle != i {
							t.Fatalf("call %d: idle transitions = %d, want %d (keep-alive must be exercised)", i, seenIdle, i)
						}
						if tc.tls && tc.want != "" && seenAccepted != i {
							t.Fatalf("call %d: accepted %d connections, want %d (HTTPS must succeed without HTTP fallback)", i, seenAccepted, i)
						}
						break
					}
					select {
					case <-changed:
					case <-deadline.C:
						t.Fatalf("call %d: %d connections still open after 1s (idle transitions: %d)", i, remaining, seenIdle)
					}
				}
			}
		})
	}
}
