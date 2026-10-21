package proxy_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestOfficialTransportFailureFinalizesActivityLog(t *testing.T) {
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", "http://127.0.0.1:1")
	cfgStore, accStore, activityStore, srv := newSandboxServer(t)
	if err := accStore.SaveAccounts([]model.AccountInfo{{
		ID: "transport-account", IsActive: true, Status: model.AccountStatusActive,
		Profile: model.AccountProfile{Email: "transport@example.com"},
		Tokens:  model.OAuthTokens{AccessToken: "test-token"},
	}}); err != nil {
		t.Fatalf("save account: %v", err)
	}
	if err := accStore.SetActiveAccountID("transport-account"); err != nil {
		t.Fatalf("set active account: %v", err)
	}
	cfg := cfgStore.Get()
	cfg.AccountPoolRelayConfig.Enabled = false
	if err := cfgStore.Save(cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	port, err := srv.Start(0)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer srv.Stop()

	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/v1internal/test-project/v1/models/gemini-2.5-pro:streamGenerateContent", port),
		"application/json",
		strings.NewReader(`{"contents":[{"role":"user","parts":[{"text":"test"}]}]}`),
	)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d (body: %s)", resp.StatusCode, http.StatusBadGateway, body)
	}

	var page model.ActivityLogPage
	for attempt := 0; attempt < 30; attempt++ {
		page, err = activityStore.QueryLogs(1, 10, "", "", 0)
		if err == nil && page.Total > 0 && page.Items[0].ErrorSource != nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("query logs: %v", err)
	}
	if page.Total == 0 || page.Items[0].ErrorSource == nil {
		t.Fatal("official transport failure did not finalize its pending activity log")
	}
	if got := *page.Items[0].ErrorSource; got != "UPSTREAM_TRANSPORT" {
		t.Fatalf("error source = %q, want UPSTREAM_TRANSPORT", got)
	}
	if page.Items[0].StatusCode != http.StatusBadGateway {
		t.Fatalf("logged status = %d, want %d", page.Items[0].StatusCode, http.StatusBadGateway)
	}
}
