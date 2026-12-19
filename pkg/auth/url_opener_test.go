package auth

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

func TestOAuthBrowserFailureKeepsManualFlow(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previous) })

	var openedURL string
	manager := &OAuthFlowManager{clientRegistry: network.NewRegistry(), openURL: func(ctx context.Context, target string) error {
		if ctx.Err() != nil {
			t.Fatal("opener received canceled flow")
		}
		openedURL = target
		return fmt.Errorf("failed to open %s token=private-token", target)
	}}
	t.Cleanup(manager.CancelAuthorization)
	response, err := manager.StartOAuthFlow(true)
	if err != nil {
		t.Fatalf("browser failure must not reject the OAuth response: %v", err)
	}
	if response == nil || response.AuthURL == "" || response.AuthURL != openedURL {
		t.Fatal("manual URL must exactly match the URL passed to the opener")
	}
	parsed, err := url.Parse(response.AuthURL)
	if err != nil {
		t.Fatal(err)
	}
	flow := manager.activeFlow
	query := parsed.Query()
	if query.Get("state") != flow.state || response.State != flow.state ||
		query.Get("code_challenge") != generateCodeChallenge(flow.codeVerifier) ||
		query.Get("code_challenge_method") != "S256" ||
		query.Get("redirect_uri") != response.RedirectURI || response.RedirectURI != flow.redirectURI {
		t.Fatal("state, PKCE or redirect URI changed")
	}
	if flow.ctx.Err() != nil {
		t.Fatal("browser failure canceled the manual authorization flow")
	}
	select {
	case <-flow.errChan:
		t.Fatal("browser failure must not end the OAuth result wait")
	default:
	}
	if !strings.Contains(logs.String(), "browser open failed") || !strings.Contains(logs.String(), "manually") {
		t.Fatal("missing browser failure diagnosis and manual fallback instruction")
	}
	for _, secret := range []string{response.AuthURL, flow.state, flow.codeVerifier, query.Get("code_challenge"), "private-token"} {
		if strings.Contains(logs.String(), secret) {
			t.Fatal("browser diagnostic leaked OAuth data")
		}
	}
}

func TestOAuthManualFlowDoesNotOpenBrowser(t *testing.T) {
	manager := &OAuthFlowManager{clientRegistry: network.NewRegistry(), openURL: func(context.Context, string) error {
		t.Fatal("manual flow invoked the browser")
		return nil
	}}
	t.Cleanup(manager.CancelAuthorization)
	response, err := manager.StartOAuthFlow(false)
	if err != nil || response == nil || response.AuthURL == "" {
		t.Fatalf("manual flow failed: %v", err)
	}
}

func TestOAuthBrowserWaitAllowsCancellation(t *testing.T) {
	started := make(chan struct{})
	finished := make(chan error, 1)
	manager := &OAuthFlowManager{clientRegistry: network.NewRegistry(), openURL: func(ctx context.Context, _ string) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}}
	go func() {
		_, err := manager.StartOAuthFlow(true)
		finished <- err
	}()
	select {
	case <-started:
	case err := <-finished:
		t.Fatalf("OAuth flow failed to start: %v", err)
	case <-time.After(time.Second):
		t.Fatal("opener did not start")
	}
	go manager.CancelAuthorization()
	select {
	case err := <-finished:
		if err != nil {
			t.Fatalf("browser cancellation must preserve the URL response: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("browser opener prevented cancellation from acquiring the flow lock")
	}
}

func TestBrowserOpenFailureReason(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{context.Canceled, "canceled"},
		{context.DeadlineExceeded, "timeout"},
		{browserShellError(31), "shell_execute_31"},
		{errors.New("state=secret"), "open_failed"},
	} {
		if got := browserOpenFailureReason(tc.err); got != tc.want {
			t.Errorf("reason = %q, want %q", got, tc.want)
		}
	}
}
