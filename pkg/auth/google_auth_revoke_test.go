package auth

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

func TestRevokeTokenContext(t *testing.T) {
	const secretToken = "1//fixture-secret-refresh-token"
	var gotMethod, gotQuery, gotContentType, gotBodyToken string
	status := http.StatusOK
	respBody := `{}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotQuery = r.URL.RawQuery
		gotContentType = r.Header.Get("Content-Type")
		raw, _ := io.ReadAll(r.Body)
		vals, _ := url.ParseQuery(string(raw))
		gotBodyToken = vals.Get("token")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, respBody)
	}))
	defer srv.Close()

	clients := network.NewRegistry()
	defer clients.Close()
	mgr := NewOAuthFlowManager(clients, fixtureUserAgent)
	mgr.revokeURL = srv.URL

	outcome, err := mgr.RevokeTokenContext(context.Background(), secretToken, nil, nil)
	if err != nil || outcome != TokenRevokeSuccess {
		t.Fatalf("expected revoke success, got outcome=%v err=%v", outcome, err)
	}
	if gotMethod != http.MethodPost || gotQuery != "" || gotBodyToken != secretToken || !strings.HasPrefix(gotContentType, "application/x-www-form-urlencoded") {
		t.Fatalf("unexpected revoke request: method=%q query=%q ct=%q token=%q", gotMethod, gotQuery, gotContentType, gotBodyToken)
	}

	status = http.StatusBadRequest
	respBody = `{"error":"invalid_token","error_description":"Token expired or revoked"}`
	outcome, err = mgr.RevokeTokenContext(context.Background(), secretToken, nil, nil)
	if err != nil || outcome != TokenRevokeAlreadyInvalid {
		t.Fatalf("expected invalid_token outcome, got outcome=%v err=%v", outcome, err)
	}

	status = http.StatusInternalServerError
	respBody = `{"error":"server_error"}`
	_, err = mgr.RevokeTokenContext(context.Background(), secretToken, nil, nil)
	if err == nil || strings.Contains(err.Error(), secretToken) {
		t.Fatalf("expected safe error without token leak, got err=%v", err)
	}
}
