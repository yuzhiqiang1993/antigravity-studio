package network

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func projectResponse(project string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"cloudaicompanionProject":"` + project + `"}`))}
}

func TestProjectQuerySharedResult(t *testing.T) {
	for _, mode := range []string{"success", "transport error", "cancel leader", "cancel waiter"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				projects := newCloudCodeProjects()
				release := make(chan struct{})
				upstreamErr := errors.New("fixture transport failed")
				calls := 0
				client := &http.Client{Transport: networkTestTransport(func(r *http.Request) (*http.Response, error) {
					calls++
					select {
					case <-r.Context().Done():
						return nil, r.Context().Err()
					case <-release:
					}
					if mode == "transport error" {
						return nil, upstreamErr
					}
					return projectResponse("verified"), nil
				})}
				var cancel [2]context.CancelFunc
				var result [2]string
				var errs [2]error
				var callbacks [2]int
				for i := range cancel {
					ctx, stop := context.WithCancel(t.Context())
					cancel[i] = stop
					defer stop()
					go func() {
						result[i], errs[i] = projects.ResolveCloudCodeProjectID(ctx, client, "", model.AccountInfo{ID: "id"}, "fixture", func() string { return "fixture" }, func(model.AccountInfo, string) error { callbacks[i]++; return nil })
					}()
					synctest.Wait()
				}
				cancelled := -1
				switch mode {
				case "cancel leader":
					cancelled = 0
				case "cancel waiter":
					cancelled = 1
				}
				if cancelled >= 0 {
					cancel[cancelled]()
					synctest.Wait()
					if errs[cancelled] != context.Canceled {
						t.Fatal("canceled caller waited for upstream")
					}
				}
				close(release)
				synctest.Wait()
				if calls != 1 {
					t.Fatalf("upstream calls = %d", calls)
				}
				for i := range errs {
					switch {
					case i == cancelled:
						if callbacks[i] != 0 || result[i] != "" {
							t.Fatal("canceled caller received project")
						}
					case mode == "transport error":
						if !errors.Is(errs[i], upstreamErr) || callbacks[i] != 0 {
							t.Fatalf("caller %d: %v, callbacks %d", i, errs[i], callbacks[i])
						}
					default:
						if errs[i] != nil || result[i] != "verified" || callbacks[i] != 1 {
							t.Fatalf("caller %d: %q, %v, callbacks %d", i, result[i], errs[i], callbacks[i])
						}
					}
				}
			})
		})
	}
}

func TestProjectHTTPFailureIsNotTransport(t *testing.T) {
	for _, status := range []int{http.StatusBadGateway, http.StatusTemporaryRedirect} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			client := &http.Client{
				CheckRedirect: func(*http.Request, []*http.Request) error { return io.ErrUnexpectedEOF },
				Transport: networkTestTransport(func(*http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: status, Header: http.Header{"Location": {"/other"}}, Body: io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF))}, nil
				}),
			}
			_, err := newCloudCodeProjects().fetchCloudCodeProject(t.Context(), client, "https://fixture.invalid", "token", "fixture")
			if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, ErrCloudCodeProjectTransport) {
				t.Fatalf("misclassified response/redirect error: %v", err)
			}
			var httpErr *CloudCodeProjectHTTPError
			if status == http.StatusBadGateway && (!errors.As(err, &httpErr) || httpErr.StatusCode != status) {
				t.Fatalf("lost upstream status: %v", err)
			}
		})
	}
}

func TestProjectQueryDoesNotReuseRetiredCredential(t *testing.T) {
	projects := newCloudCodeProjects()
	synctest.Test(t, func(t *testing.T) {
		stopOld := make(chan struct{})
		upstreamCanceled := false
		calls := 0
		client := &http.Client{Transport: networkTestTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Header.Get("Authorization") == "Bearer old" {
				<-r.Context().Done()
				upstreamCanceled = true
				<-stopOld // 取消后仍迟到的响应
				return projectResponse("old-project"), nil
			}
			return projectResponse("new-project"), nil
		})}
		resolve := func(ctx context.Context, token, cached string, cb ProjectIDWriter) (string, error) {
			return projects.ResolveCloudCodeProjectID(ctx, client, "", model.AccountInfo{ID: "reused", CloudCodeProjectID: cached}, token, func() string { return "fixture" }, cb)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var oldErr error
		go func() {
			_, oldErr = resolve(ctx, "old", "", func(model.AccountInfo, string) error { t.Error("canceled caller wrote back"); return nil })
		}()
		synctest.Wait()
		if got, err := resolve(t.Context(), "new", "", nil); err != nil || got != "new-project" {
			t.Fatalf("replacement: %q, %v", got, err)
		}
		cancel()
		synctest.Wait()
		if oldErr != context.Canceled || !upstreamCanceled {
			t.Fatalf("abandoned query: %v, upstream canceled: %t", oldErr, upstreamCanceled)
		}
		close(stopOld)
		synctest.Wait()
		var stored string
		if got, err := resolve(t.Context(), "new", " disk ", func(_ model.AccountInfo, p string) error { stored = p; return nil }); got != "disk" || stored != "disk" || err != nil || calls != 2 {
			t.Fatalf("disk result: %q, %q, %v, calls=%d", got, stored, err, calls)
		}
		if got, err := resolve(t.Context(), "new", "", nil); err != nil || got != "new-project" || calls != 3 {
			t.Fatalf("stale process result: %q, %v, calls=%d", got, err, calls)
		}
	})
}

func TestCompletedCloudCodeProbe(t *testing.T) {
	cases := []struct {
		name string
		body string
		want bool
	}{
		{
			name: "intermediate FINISH_REASON_UNSPECIFIED followed by STOP",
			body: "data: {\"response\":{\"candidates\":[{\"finishReason\":\"FINISH_REASON_UNSPECIFIED\",\"content\":{\"parts\":[{\"text\":\"hel\"}]}}]}}\n\n" +
				"data: {\"response\":{\"candidates\":[{\"finishReason\":\"STOP\",\"content\":{\"parts\":[{\"text\":\"lo\"}]}}]}}\n\n",
			want: true,
		},
		{
			name: "only FINISH_REASON_UNSPECIFIED without terminal or DONE",
			body: "data: {\"candidates\":[{\"finishReason\":\"FINISH_REASON_UNSPECIFIED\",\"content\":{\"parts\":[{\"text\":\"hello\"}]}}]}\n\n",
			want: false,
		},
		{
			name: "boolean thought marker with text and STOP",
			body: "data: {\"candidates\":[{\"finishReason\":\"STOP\",\"content\":{\"parts\":[{\"thought\":true,\"text\":\"ok\"}]}}]}\n\n",
			want: true,
		},
		{
			name: "string thought content with STOP",
			body: "data: {\"candidates\":[{\"finishReason\":\"STOP\",\"content\":{\"parts\":[{\"thought\":\"reasoning...\"}]}}]}\n\n",
			want: true,
		},
		{
			name: "safety finish reason rejected",
			body: "data: {\"candidates\":[{\"finishReason\":\"SAFETY\",\"content\":{\"parts\":[{\"text\":\"blocked\"}]}}]}\n\n",
			want: false,
		},
		{
			name: "inline error object rejected",
			body: "data: {\"error\":{\"code\":500,\"message\":\"fail\"}}\n\n",
			want: false,
		},
		{
			name: "truncated trailing frame rejected",
			body: "data: {\"candidates\":[{\"finishReason\":\"STOP\",\"content\":{\"parts\":[{\"text\":\"ok\"}]}}]}",
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CompletedCloudCodeProbe(tc.body); got != tc.want {
				t.Fatalf("CompletedCloudCodeProbe() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBuildOfficialProbeInnerRequestThinkingAndTokenBudget(t *testing.T) {
	for _, fixedTierModel := range []string{"gemini-4-hydrogen-low", "gemini-4-hydrogen-medium", "gemini-4-hydrogen-high", "gemini-helium-high", "gemini-helium-xhigh"} {
		req := BuildOfficialProbeInnerRequest(fixedTierModel, "hi")
		if got := req.MaxOutputTokens; got != 128 {
			t.Fatalf("%s maxOutputTokens = %v, want 128", fixedTierModel, got)
		}
		if req.Thinking != nil {
			t.Fatalf("%s must not inject conflicting thinkingConfig, got %+v", fixedTierModel, req.Thinking)
		}
	}

	heliumReq := BuildOfficialProbeInnerRequest("gemini-helium", "hi")
	if heliumReq.MaxOutputTokens != 128 || heliumReq.Thinking == nil || heliumReq.Thinking.Level != "LOW" {
		t.Fatalf("gemini-helium probe = %+v, want maxOutputTokens=128 thinkingLevel=LOW", heliumReq)
	}

	flashReq := BuildOfficialProbeInnerRequest("gemini-3-flash", "hi")
	if flashReq.Thinking == nil || flashReq.Thinking.Level != "LOW" {
		t.Fatalf("gemini-3-flash thinkingConfig = %+v, want thinkingLevel=LOW", flashReq.Thinking)
	}
	g25Req := BuildOfficialProbeInnerRequest("gemini-2.5-flash", "hi")
	if g25Req.Thinking == nil || g25Req.Thinking.Budget == nil || *g25Req.Thinking.Budget != 0 {
		t.Fatalf("gemini-2.5-flash thinkingConfig = %+v, want thinkingBudget=0", g25Req.Thinking)
	}
}

func TestUpstreamClassificationUsesResponseAndCause(t *testing.T) {
	misleading := errors.New("proxy says HTTP 401 / HTTP 503 timeout x509: invalid_grant")
	if _, ok := ClassifyUpstreamError(misleading); ok || IsAccountAuthOrPermissionError(misleading) {
		t.Fatal("diagnostic text changed node or account status")
	}
	for _, tc := range []struct {
		err  error
		kind model.UpstreamHealthKind
		auth bool
	}{
		{&HTTPStatusError{StatusCode: http.StatusUnauthorized, Cause: misleading}, "", true},
		{&HTTPStatusError{StatusCode: http.StatusTooManyRequests, Cause: misleading}, "", false},
		{&HTTPStatusError{StatusCode: http.StatusBadGateway, Cause: misleading}, model.UpstreamHealthNetworkUnreachable, false},
		{&net.DNSError{Err: "fixture", Name: "fixture.invalid"}, model.UpstreamHealthNetworkUnreachable, false},
		{x509.UnknownAuthorityError{}, model.UpstreamHealthProxyIntercepted, false},
		{context.Canceled, "", false},
	} {
		wrapped := fmt.Errorf("proxy: %w", tc.err)
		kind, ok := ClassifyUpstreamError(wrapped)
		if ok != (tc.kind != "") || kind != tc.kind || IsAccountAuthOrPermissionError(wrapped) != tc.auth {
			t.Errorf("%T classified %q, ok=%v", tc.err, kind, ok)
		}
	}
}
