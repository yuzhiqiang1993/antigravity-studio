package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestParseLanguageServerUserStatusInfoLocalGeminiKey(t *testing.T) {
	t.Run("camelCase true", func(t *testing.T) {
		info, err := parseLanguageServerUserStatusInfo([]byte(`{"userStatus":{"email":"user@example.com","isUsingLocalGeminiApiKey":true}}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if info.Email != "user@example.com" || !info.IsUsingLocalGeminiAPIKey {
			t.Fatalf("got %+v, want email=user@example.com IsUsingLocalGeminiAPIKey=true", info)
		}
	})

	t.Run("snake_case true without email", func(t *testing.T) {
		info, err := parseLanguageServerUserStatusInfo([]byte(`{"user_status":{"is_using_local_gemini_api_key":true}}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if info.Email != "" || !info.IsUsingLocalGeminiAPIKey {
			t.Fatalf("got %+v, want empty email and IsUsingLocalGeminiAPIKey=true", info)
		}
	})

	t.Run("default false", func(t *testing.T) {
		info, err := parseLanguageServerUserStatusInfo([]byte(`{"userStatus":{"email":"user@example.com"}}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if info.Email != "user@example.com" || info.IsUsingLocalGeminiAPIKey {
			t.Fatalf("got %+v, want IsUsingLocalGeminiAPIKey=false", info)
		}
	})
}

func TestClearCandidateLocalGeminiAPIKeySendsEmptyKey(t *testing.T) {
	var called atomic.Bool
	var gotCSRF, gotPath, gotAPIKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called.Store(true)
		gotCSRF = r.Header.Get("X-Codeium-Csrf-Token")
		gotPath = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		var payload map[string]string
		_ = json.Unmarshal(body, &payload)
		gotAPIKey = payload["apiKey"]
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}

	ok, err := clearCandidateLocalGeminiAPIKeyWithClient(
		context.Background(),
		lsCandidate{PID: 123, CSRFToken: "csrf-secret", Ports: []int{port}},
		server.Client(),
	)
	if err != nil || !ok {
		t.Fatalf("clearCandidateLocalGeminiAPIKeyWithClient = (%v, %v), want (true, nil)", ok, err)
	}
	if !called.Load() {
		t.Fatal("SetGeminiApiKey ConnectRPC was not called")
	}
	if gotCSRF != "csrf-secret" || gotAPIKey != "" || gotPath != "/exa.language_server_pb.LanguageServerService/SetGeminiApiKey" {
		t.Fatalf("unexpected RPC request: path=%q csrf=%q apiKey=%q", gotPath, gotCSRF, gotAPIKey)
	}
}

func TestLocalGeminiAPIKeyCredentialCacheAndMerge(t *testing.T) {
	var existsCalls atomic.Int32
	var credPresent atomic.Bool
	credPresent.Store(true)

	cleanup := SetLocalGeminiAPIKeyCredentialHooksForTest(
		func(context.Context) (bool, error) {
			existsCalls.Add(1)
			return credPresent.Load(), nil
		},
		func(context.Context) error {
			credPresent.Store(false)
			return nil
		},
	)
	defer cleanup()

	ctx := context.Background()
	for range 2 {
		if !hasLocalGeminiAPIKeyCredential(ctx) {
			t.Fatal("expected cached credential check to return true")
		}
	}
	if got := existsCalls.Load(); got != 1 {
		t.Fatalf("exists hook called %d times within cache TTL, want 1", got)
	}

	mgr := NewHostManager(ownership.NewHostOwnershipStore(t.TempDir()))
	mgr.SetProcessScanner(func(context.Context) ([]ProcessSnapshot, error) { return nil, nil })
	scan, err := mgr.scanHostsContext(ctx)
	if err != nil || scan.processes == nil || len(scan.processes) != 0 {
		t.Fatalf("empty scan must remain authoritative: scan=%v err=%v", scan, err)
	}

	if err := mgr.ClearLocalGeminiAPIKeyContext(ctx, model.HostTypeApp); err != nil {
		t.Fatalf("ClearLocalGeminiAPIKeyContext: %v", err)
	}
	if hasLocalGeminiAPIKeyCredential(ctx) {
		t.Fatal("expected credential check to return false immediately after clear")
	}
	if got := existsCalls.Load(); got != 2 {
		t.Fatalf("expected cache invalidation after clear (existsCalls=%d, want 2)", got)
	}

	if err := mgr.ClearLocalGeminiAPIKeyContext(ctx, model.HostTypeIDE); err == nil {
		t.Fatal("expected explicit error for unsupported host IDE")
	}

	for _, tc := range []struct {
		runtime, cred bool
		wantActive    bool
		wantSource    string
	}{
		{false, false, false, ""},
		{true, false, true, "runtime"},
		{false, true, true, "credential"},
		{true, true, true, "both"},
	} {
		active, source := mergeLocalGeminiAPIKeySource(tc.runtime, tc.cred)
		if active != tc.wantActive || source != tc.wantSource {
			t.Fatalf("merge(%v, %v) = (%v, %q), want (%v, %q)", tc.runtime, tc.cred, active, source, tc.wantActive, tc.wantSource)
		}
	}
}

func TestLocalGeminiAPIKeyClearReportsPartialFailure(t *testing.T) {
	mgr := NewHostManager(ownership.NewHostOwnershipStore(t.TempDir()))
	scanErr := errors.New("scan unavailable")
	deleteErr := errors.New("credential store unavailable")
	for _, tc := range []struct {
		name               string
		processes          []ProcessSnapshot
		scanErr, deleteErr error
		wantRuntimeFailure bool
	}{
		{"credential deletion failed", nil, nil, deleteErr, false},
		{"runtime scan failed", nil, scanErr, nil, true},
		{"runtime and credential failed", nil, scanErr, deleteErr, true},
		{"runtime inaccessible", []ProcessSnapshot{{PID: 42, CommandLine: "/opt/antigravity/resources/bin/language_server"}}, nil, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mgr.SetProcessScanner(func(context.Context) ([]ProcessSnapshot, error) { return tc.processes, tc.scanErr })
			var deleted bool
			t.Cleanup(SetLocalGeminiAPIKeyCredentialHooksForTest(nil, func(context.Context) error { deleted = true; return tc.deleteErr }))
			err := mgr.ClearLocalGeminiAPIKeyContext(context.Background(), model.HostTypeApp)
			if !deleted || err == nil || (tc.scanErr != nil && !errors.Is(err, tc.scanErr)) || (tc.deleteErr != nil && !errors.Is(err, tc.deleteErr)) || strings.Contains(err.Error(), "Manage API Key") != tc.wantRuntimeFailure {
				t.Fatalf("deleted=%t, clear error=%v", deleted, err)
			}
		})
	}
}
