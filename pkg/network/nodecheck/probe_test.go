package nodecheck

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

type probeTransport func(*http.Request) (*http.Response, error)

func (f probeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func fakeProbe(handler probeTransport) *Probe {
	return &Probe{client: &http.Client{Transport: anonymousTransport{next: handler},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func probeResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), ContentLength: -1, Header: make(http.Header)}
}

func TestProbeAnonymousBoundary(t *testing.T) {
	var calls int
	p := fakeProbe(func(r *http.Request) (*http.Response, error) {
		calls++
		for _, key := range []string{"Authorization", "Cookie", "Proxy-Authorization", "X-Goog-Api-Key"} {
			if r.Header.Get(key) != "" {
				t.Errorf("credential header %s forwarded", key)
			}
		}
		if r.URL.Path != "/" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		return probeResponse(404, `{"error":{"code":404}}`), nil
	})
	req, _ := http.NewRequest(http.MethodGet, reachURLs[0], nil)
	for _, key := range []string{"Authorization", "Cookie", "Proxy-Authorization", "X-Goog-Api-Key"} {
		req.Header.Set(key, "secret")
	}
	resp, err := p.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	for _, target := range []string{"https://daily-cloudcode-pa.googleapis.com/v1internal:loadCodeAssist", "https://oauth2.googleapis.com/token", "http://daily-cloudcode-pa.googleapis.com/", "https://api64.ipify.org/?token=secret", "https://user:secret@api64.ipify.org/"} {
		if _, err := p.get(context.Background(), target); err == nil {
			t.Errorf("target accepted %s", target)
		}
	}
	if calls != 1 {
		t.Fatalf("blocked targets reached transport, calls %d", calls)
	}
	if _, failure := p.Reach(context.Background()); failure != "" {
		t.Fatalf("expected service reachable, got %s", failure)
	}
}

func TestProbeResponseAndRedirectHandling(t *testing.T) {
	for _, test := range []struct {
		status        int
		body, failure string
	}{
		{404, `{"error":{"code":404}}`, ""},
		{401, `{"error":{"code":401}}`, ""},
		{204, "", ""},
		{200, `{"status":"ok"}`, ""},
		{404, `<TITLE> 404. That’s an error. </TITLE><a href="https://www.google.com">Google</a>`, ""},
		{404, `<title>Error 404 (Not Found)!!1</title><a href="//www.google.com">Google</a>`, ""},
		{200, `{}`, "unreachable"},
		{204, `unexpected`, "unreachable"},
		{404, `<title>404 Not Found</title><p>proxy portal</p>`, "unreachable"},
		{200, `<html>login</html>`, "unreachable"},
		{403, `<html>blocked</html>`, "unreachable"},
		{429, "", "rate_limited"},
		{302, "", "unreachable"},
		{500, `{"error":{"code":500}}`, "unreachable"},
	} {
		t.Run(strconv.Itoa(test.status), func(t *testing.T) {
			p := fakeProbe(func(*http.Request) (*http.Response, error) {
				resp := probeResponse(test.status, test.body)
				resp.Header.Set("Location", "https://oauth2.googleapis.com/token")
				return resp, nil
			})
			if _, failure := p.Reach(context.Background()); failure != test.failure {
				t.Fatalf("got %s, want %s", failure, test.failure)
			}
		})
	}
}

func TestProbeFixedProxyFailsClosed(t *testing.T) {
	for _, endpoint := range []string{"", "http://192.168.1.1:7890", "http://127.0.0.1:8321", "socks5://u:p@127.0.0.1:7890", "http://127.0.0.1:7890/path", "http://127.0.0.1:0"} {
		if _, err := NewProbe(endpoint, 8321); err == nil {
			t.Errorf("accepted invalid proxy")
		}
	}
	var requests atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodConnect || r.Host != "daily-cloudcode-pa.googleapis.com:443" {
			t.Error("unexpected proxy request")
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	p, err := NewProbe(proxy.URL, 8321)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	_, failure := p.Reach(context.Background())
	if failure != "unreachable" || requests.Load() != 1 {
		t.Fatalf("failure %s, calls %d", failure, requests.Load())
	}
	proxy.Close()
	// The dialer must only attempt the selected local proxy even if the destination is reachable elsewhere.
	var dialed []string
	p.transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		dialed = append(dialed, address)
		return nil, errors.New("secret proxy detail")
	}
	_, failure = p.Reach(context.Background())
	if len(dialed) != 1 || "http://"+dialed[0] != proxy.URL || failure != "unreachable" {
		t.Fatalf("route escaped local proxy, failure %s", failure)
	}
}

func TestProbeTransferRejectsIncomplete200(t *testing.T) {
	for _, test := range []struct {
		name      string
		size      int
		readError bool
		ok        bool
	}{
		{"complete", transferBytes, false, true},
		{"truncated", 1024, false, false},
		{"overlong", transferBytes + 1, false, false},
		{"read_error_after_expected_bytes", transferBytes, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			p := fakeProbe(func(*http.Request) (*http.Response, error) {
				resp := probeResponse(200, strings.Repeat("a", test.size))
				if test.readError {
					resp.Body = io.NopCloser(io.MultiReader(resp.Body, errorReader{}))
				}
				return resp, nil
			})
			if _, failure := p.transfer(context.Background()); (failure == "") != test.ok {
				t.Fatalf("transfer error %q, expected success %v", failure, test.ok)
			}
		})
	}
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestProbeDeepAndExitPrivacy(t *testing.T) {
	var transfers int
	p := fakeProbe(func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case transferURL:
			transfers++
			return probeResponse(200, strings.Repeat("x", transferBytes)), nil
		case exitURL:
			return probeResponse(200, "203.0.113.5"), nil
		default:
			return probeResponse(404, `{"error":{"code":404}}`), nil
		}
	})
	stats, failure := p.Deep(context.Background(), func() bool { return true })
	if failure != "" || stats.Success != probeRounds || stats.Transfers != transferRounds || stats.BytesPerSec <= 0 || transfers != transferRounds {
		t.Fatalf("stats %+v, failure %s", stats, failure)
	}
	key := []byte("0123456789abcdef0123456789abcdef")
	a, b := p.Exit(context.Background(), key), p.Exit(context.Background(), key)
	c := p.Exit(context.Background(), []byte("different-task-salt-0123456789"))
	if len(a) != 64 || a != b || a == c || strings.Contains(a, "203.0.113") {
		t.Error("exit group must be task-local opaque digest")
	}
	stats, failure = p.Deep(context.Background(), func() bool { return false })
	if failure != "busy" || stats.Transfers != 0 || transfers != 2 {
		t.Fatalf("busy transfer started, stats %+v failure %s", stats, failure)
	}
}

func TestProbeRegionRateLimitAndCancellation(t *testing.T) {
	p := fakeProbe(func(r *http.Request) (*http.Response, error) { return probeResponse(429, ""), nil })
	if code, country, limited := p.Region(context.Background()); code != "" || country != "" || !limited {
		t.Error("region limit must stay unknown")
	}
	p = fakeProbe(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, fmt.Errorf("private URL: %w", r.Context().Err())
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, failure := p.Reach(ctx); failure != "unreachable" {
		t.Errorf("unexpected sanitized failure %s", failure)
	}
	if _, failure := p.Deep(ctx, nil); failure != "unstable" {
		t.Errorf("cancellation ignored %s", failure)
	}
}

func TestProbeRuntimeEndpointIsTheOnlyRequirement(t *testing.T) {
	calls := map[string]int{}
	p := fakeProbe(func(r *http.Request) (*http.Response, error) {
		calls[r.URL.String()]++
		switch r.URL.String() {
		case reachURLs[1]:
			return probeResponse(503, "legacy unavailable"), nil
		case transferURL:
			return probeResponse(200, strings.Repeat("a", transferBytes)), nil
		default:
			return probeResponse(404, `{"error":{"code":404}}`), nil
		}
	})
	if _, failure := p.Reach(t.Context()); failure != "" || p.auxiliaryStatus != "unreachable" {
		t.Fatal("legacy endpoint vetoed the runtime route", failure)
	}
	stats, failure := p.Deep(t.Context(), nil)
	if failure != "" || stats.Success != probeRounds || calls[reachURLs[0]] != probeRounds+1 || calls[reachURLs[1]] != 1 {
		t.Fatalf("wrong endpoint requirements: %+v %s %+v", stats, failure, calls)
	}
	p = fakeProbe(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() == reachURLs[1] {
			t.Error("fallback request issued after primary failure")
		}
		return probeResponse(429, ""), nil
	})
	if _, failure = p.Reach(t.Context()); failure != "rate_limited" {
		t.Fatal("primary rate limit ignored", failure)
	}
}

func TestProbeCertificateAndDownloadLimits(t *testing.T) {
	for _, failure := range []error{
		fmt.Errorf("wrapped: %w", errNodeCertificate),
		&tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}},
		x509.HostnameError{}, x509.CertificateInvalidError{},
	} {
		p := fakeProbe(func(*http.Request) (*http.Response, error) { return nil, failure })
		if _, status := p.Reach(t.Context()); status != "certificate" {
			t.Errorf("certificate error lost: %s", status)
		}
		if _, status := p.transfer(t.Context()); status != "certificate" {
			t.Errorf("download certificate error lost: %s", status)
		}
	}
	p := fakeProbe(func(*http.Request) (*http.Response, error) { return probeResponse(429, ""), nil })
	if _, status := p.transfer(t.Context()); status != "rate_limited" {
		t.Fatal("download limit classified as a broken transfer", status)
	}
	for _, header := range []string{"gzip", "br"} {
		p = fakeProbe(func(*http.Request) (*http.Response, error) {
			r := probeResponse(200, strings.Repeat("a", transferBytes))
			r.Header.Set("Content-Encoding", header)
			return r, nil
		})
		if _, failure := p.transfer(t.Context()); failure != "transfer" {
			t.Fatal("compressed response passed exact byte validation")
		}
	}
}
