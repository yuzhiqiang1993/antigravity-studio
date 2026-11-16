package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

type sessionTitleRoundTripFunc func(*http.Request) (*http.Response, error)

func (f sessionTitleRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestGenerateSessionTitlesPhysicalRootAndFallback(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	appRoot := filepath.Join(home, "app")
	ideRoot := filepath.Join(home, "ide")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", appRoot)
	const id = "11111111-2222-3333-4444-555555555555"
	writeSessionFixture(t, filepath.Join(appRoot, "brain", id, "custom-meta.json"), `{"customTitle":"旧标题"}`)
	writeSessionFixture(t, filepath.Join(ideRoot, "conversations", id+".pb"), "physical session")
	writeSessionFixture(t, filepath.Join(ideRoot, "brain", id, ".system_generated", "logs", "transcript.jsonl"), `{"type":"USER_INPUT","content":"排查代理连接超时"}`+"\n")

	paths := store.NewAppDataPaths(filepath.Join(home, "studio"))
	config, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := config.Update(func(cfg *model.AppConfig) error {
		cfg.Language = "zh-CN"
		cfg.AITitleModel = "gemini-test"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := accounts.SaveAccount(model.AccountInfo{
		ID: "account", Profile: model.AccountProfile{Email: "test@example.invalid"},
		Tokens: model.OAuthTokens{AccessToken: "test-token"},
	}); err != nil {
		t.Fatal(err)
	}

	registry := network.NewRegistry()
	calls := 0
	registry.GetAPIClient(nil).Transport = sessionTitleRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Header.Get("Authorization") != "Bearer test-token" {
			t.Fatal("title request did not use the selected account")
		}
		var envelope struct {
			Model   string `json:"model"`
			Request struct {
				Contents []struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"contents"`
			} `json:"request"`
		}
		if err := json.NewDecoder(req.Body).Decode(&envelope); err != nil {
			t.Fatal(err)
		}
		if envelope.Model != "gemini-test" || len(envelope.Request.Contents) != 1 || len(envelope.Request.Contents[0].Parts) != 1 {
			t.Fatalf("unexpected title envelope: %+v", envelope)
		}
		var sent session.TitleRequest
		if err := json.Unmarshal([]byte(envelope.Request.Contents[0].Parts[0].Text), &sent); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(sent.Conversation, "排查代理连接超时") || sent.CurrentTitle != "旧标题" || len(sent.RejectedTitles) != 1 || sent.RejectedTitles[0] != "被拒绝" {
			t.Fatalf("unexpected title context: %+v", sent)
		}
		response := "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"{\\\"titles\\\":[\\\"排查代理超时原因\\\"]}\"}]}}]}}\n\ndata: [DONE]\n"
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(response)), Request: req}, nil
	})
	svc := &StudioService{
		paths: paths, configStore: config, accountStore: accounts, clientRegistry: registry,
		sessionRootsOverride: []sessionRoot{{sourceType: model.SessionSourceStandaloneApp, rootDir: appRoot}, {sourceType: model.SessionSourceIDE, rootDir: ideRoot}},
	}

	titles, err := svc.GenerateSessionTitles(id, []string{"被拒绝"})
	if err != nil || len(titles) != 1 || titles[0] != "排查代理超时原因" || calls != 1 {
		t.Fatalf("cloud titles = %v, calls = %d, err = %v", titles, calls, err)
	}
	if err := accounts.SaveAccounts([]model.AccountInfo{}); err != nil {
		t.Fatal(err)
	}
	titles, err = svc.GenerateSessionTitles(id, nil)
	if err != nil || len(titles) != 4 || titles[0] != "排查代理连接超时" || calls != 1 {
		t.Fatalf("local titles = %v, calls = %d, err = %v", titles, calls, err)
	}
	if _, err := svc.GenerateSessionTitles("../escape", nil); err == nil || calls != 1 {
		t.Fatalf("invalid session accepted: %v, calls = %d", err, calls)
	}
}

func TestGenerateSessionTitlesRefresh(t *testing.T) {
	for _, tc := range []struct {
		name          string
		accessToken   string
		issuedToken   string
		refreshFail   bool
		persistFail   bool
		expiredIssued bool
		noRefresh     bool
		oversize      bool
	}{
		{name: "refresh-only succeeds"},
		{name: "expired access refresh succeeds", accessToken: "old-token"},
		{name: "oversized title response falls back", oversize: true},
		{name: "refresh-only fails", refreshFail: true},
		{name: "expired access refresh fails", accessToken: "old-token", refreshFail: true},
		{name: "refresh-only persistence fails", persistFail: true},
		{name: "expired access persistence fails", accessToken: "old-token", persistFail: true},
		{name: "expired issued token", expiredIssued: true},
		{name: "blank issued token", issuedToken: "   "},
		{name: "placeholder issued token", issuedToken: "host:placeholder"},
		{name: "expired access without refresh", accessToken: "old-token", noRefresh: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
				t.Setenv(key, home)
			}
			root := filepath.Join(home, "app")
			t.Setenv("ANTIGRAVITY_APP_DATA_DIR", root)
			const id = "refresh-only-session"
			writeSessionFixture(t, filepath.Join(root, "conversations", id+".pb"), "physical session")
			writeSessionFixture(t, filepath.Join(root, "brain", id, ".system_generated", "logs", "transcript.jsonl"), `{"type":"USER_INPUT","content":"排查代理连接超时"}`+"\n")

			paths := store.NewAppDataPaths(filepath.Join(home, "studio"))
			config, err := store.NewConfigStore(paths)
			if err != nil {
				t.Fatal(err)
			}
			if err := config.Update(func(cfg *model.AppConfig) error {
				cfg.Language = "zh-CN"
				cfg.AITitleModel = "gemini-test"
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			accounts, err := store.NewAccountStore(paths)
			if err != nil {
				t.Fatal(err)
			}
			tokens := model.OAuthTokens{AccessToken: tc.accessToken, RefreshToken: "fixture-refresh"}
			if tc.noRefresh {
				tokens.RefreshToken = ""
			}
			if tc.accessToken != "" {
				tokens.ExpiryTimestamp = 1
			}
			if err := accounts.SaveAccount(model.AccountInfo{
				ID: "account", Profile: model.AccountProfile{Email: "refresh@example.invalid"}, Tokens: tokens,
			}); err != nil {
				t.Fatal(err)
			}
			if tc.persistFail {
				if err := os.Remove(paths.AccountsFile()); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(paths.AccountsFile(), 0o700); err != nil {
					t.Fatal(err)
				}
			}

			registry := network.NewRegistry()
			refreshCalls, titleCalls := 0, 0
			registry.GetAPIClient(nil).Transport = sessionTitleRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				status, body := http.StatusOK, ""
				switch {
				case req.URL.String() == auth.GoogleTokenURL:
					refreshCalls++
					if err := req.ParseForm(); err != nil || req.Form.Get("refresh_token") != "fixture-refresh" {
						t.Fatalf("unexpected refresh form: %v", err)
					}
					if tc.refreshFail {
						status, body = http.StatusBadRequest, `{"error":"invalid_grant"}`
					} else if tc.expiredIssued {
						body = `{"access_token":"renewed-token","expires_in":-60}`
					} else if tc.issuedToken != "" {
						body = fmt.Sprintf(`{"access_token":%q,"expires_in":3600}`, tc.issuedToken)
					} else {
						body = `{"access_token":"renewed-token","expires_in":3600}`
					}
				case req.URL.Host == "daily-cloudcode-pa.googleapis.com":
					titleCalls++
					if req.Header.Get("Authorization") != "Bearer renewed-token" || accounts.GetAccounts()[0].Tokens.AccessToken != "renewed-token" {
						t.Fatal("title request used an unexpected or unpersisted token")
					}
					body = "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"{\\\"titles\\\":[\\\"排查代理超时原因\\\"]}\"}]}}]}}\n\ndata: [DONE]\n"
					if tc.oversize {
						body += strings.Repeat(" ", 1<<20)
					}
				default:
					t.Fatalf("unexpected network request: %s", req.URL)
				}
				return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
			})
			svc := &StudioService{paths: paths, configStore: config, accountStore: accounts, clientRegistry: registry,
				sessionRootsOverride: []sessionRoot{{sourceType: model.SessionSourceStandaloneApp, rootDir: root}}}
			titles, err := svc.GenerateSessionTitles(id, nil)
			wantRefreshCalls := 1
			if tc.noRefresh {
				wantRefreshCalls = 0
			}
			if err != nil || refreshCalls != wantRefreshCalls {
				t.Fatalf("titles=%v refresh calls=%d err=%v", titles, refreshCalls, err)
			}
			if tc.refreshFail || tc.persistFail || tc.expiredIssued || tc.issuedToken != "" || tc.noRefresh {
				if titleCalls != 0 || len(titles) != 4 || titles[0] != "排查代理连接超时" || accounts.GetAccounts()[0].Tokens.AccessToken != tc.accessToken {
					t.Fatalf("failure fallback: titles=%v title calls=%d", titles, titleCalls)
				}
				return
			}
			if tc.oversize {
				// 目录未同步时无硬编码备选模型梯队，仅对首选模型 gemini-test 执行单次调用失败后即平滑降级至本地提炼
				if titleCalls != 1 || len(titles) != 4 || titles[0] != "排查代理连接超时" {
					t.Fatalf("oversized fallback: titles=%v title calls=%d", titles, titleCalls)
				}
			} else if titleCalls != 1 || len(titles) != 1 || titles[0] != "排查代理超时原因" {
				t.Fatalf("refreshed titles=%v title calls=%d", titles, titleCalls)
			}
			reloaded, err := store.NewAccountStore(paths)
			if err != nil {
				t.Fatal(err)
			}
			stored := reloaded.GetAccounts()[0].Tokens
			if stored.AccessToken != "renewed-token" || stored.RefreshToken != "fixture-refresh" || stored.ExpiryTimestamp <= 0 {
				t.Fatal("expected credentials were not persisted")
			}
		})
	}
}

func TestGenerateSessionTitlesRejectsStaleRefresh(t *testing.T) {
	for _, access := range []string{"", "expired-access"} {
		for _, action := range []string{"reauthorize", "quota-refresh", "colliding-email-before-id", "access-only-change", "id-token-change", "placeholder", "blank-access", "delete", "replace-same-email", "id-matches-other-email"} {
			t.Run(fmt.Sprintf("access=%t/%s", access != "", action), func(t *testing.T) {
				home := t.TempDir()
				for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
					t.Setenv(key, home)
				}
				root := filepath.Join(home, "app")
				t.Setenv("ANTIGRAVITY_APP_DATA_DIR", root)
				const id = "concurrent-refresh-session"
				writeSessionFixture(t, filepath.Join(root, "conversations", id+".pb"), "physical session")
				writeSessionFixture(t, filepath.Join(root, "brain", id, ".system_generated", "logs", "transcript.jsonl"), `{"type":"USER_INPUT","content":"排查代理连接超时"}`+"\n")
				paths := store.NewAppDataPaths(filepath.Join(home, "studio"))
				config, err := store.NewConfigStore(paths)
				if err != nil {
					t.Fatal(err)
				}
				if err := config.Update(func(cfg *model.AppConfig) error {
					cfg.Language, cfg.AITitleModel = "zh-CN", "gemini-test"
					return nil
				}); err != nil {
					t.Fatal(err)
				}
				accounts, err := store.NewAccountStore(paths)
				if err != nil {
					t.Fatal(err)
				}
				oldIDToken := "old-id-token"
				original := model.AccountInfo{ID: "original@example.invalid", Profile: model.AccountProfile{Email: "same@example.invalid"},
					Tokens: model.OAuthTokens{AccessToken: access, RefreshToken: "old-refresh", ExpiryTimestamp: 1, TokenType: "Bearer", IDToken: &oldIDToken}}
				if err := accounts.SaveAccount(original); err != nil {
					t.Fatal(err)
				}

				started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
				var releaseOnce sync.Once
				var titleCalls atomic.Int32
				type titleCall struct{ route, authorization string }
				calls := make(chan titleCall, 2)
				latestProxy := &model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "proxy.invalid", Port: 8123}
				registry := network.NewRegistry()
				latestClient := registry.GetAPIClient(&model.AccountInfo{ProxyConfig: latestProxy})
				latestClient.Transport = sessionTitleRoundTripFunc(func(req *http.Request) (*http.Response, error) {
					if req.URL.Host != "daily-cloudcode-pa.googleapis.com" {
						return nil, fmt.Errorf("unexpected latest-client request: %s", req.URL)
					}
					titleCalls.Add(1)
					calls <- titleCall{"latest", req.Header.Get("Authorization")}
					body := "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"{\\\"titles\\\":[\\\"排查代理超时原因\\\"]}\"}]}}]}}\n\ndata: [DONE]\n"
					return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
				})
				registry.GetAPIClient(nil).Transport = sessionTitleRoundTripFunc(func(req *http.Request) (*http.Response, error) {
					var body string
					switch {
					case req.URL.String() == auth.GoogleTokenURL:
						close(started)
						<-release
						body = `{"access_token":"stale-refresh-result","expires_in":3600}`
					case req.URL.Host == "daily-cloudcode-pa.googleapis.com":
						titleCalls.Add(1)
						calls <- titleCall{"original", req.Header.Get("Authorization")}
						body = "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"{\\\"titles\\\":[\\\"排查代理超时原因\\\"]}\"}]}}]}}\n\ndata: [DONE]\n"
					default:
						return nil, fmt.Errorf("unexpected network request: %s", req.URL)
					}
					return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
				})
				svc := &StudioService{paths: paths, configStore: config, accountStore: accounts, clientRegistry: registry,
					sessionRootsOverride: []sessionRoot{{sourceType: model.SessionSourceStandaloneApp, rootDir: root}}}
				type result struct {
					titles []string
					err    error
				}
				resultCh := make(chan result, 1)
				go func() {
					defer close(done)
					titles, err := svc.GenerateSessionTitles(id, nil)
					resultCh <- result{titles, err}
				}()
				t.Cleanup(func() { releaseOnce.Do(func() { close(release) }); <-done })
				select {
				case <-started:
				case <-time.After(5 * time.Second):
					t.Fatal("refresh request did not start")
				}

				switch action {
				case "reauthorize":
					newIDToken := "new-id-token"
					err = accounts.ImportAuthenticatedAccount(model.AccountInfo{Profile: original.Profile, ProxyConfig: latestProxy,
						Tokens: model.OAuthTokens{AccessToken: "new-access", RefreshToken: "new-refresh", ExpiryTimestamp: time.Now().Add(time.Hour).UnixMilli(), IDToken: &newIDToken}})
				case "quota-refresh":
					updated := original
					updated.ProxyConfig = latestProxy
					if err = accounts.SaveAccount(updated); err == nil {
						err = accounts.UpdateTokens(original.Profile.Email, model.OAuthTokens{AccessToken: "quota-access", ExpiryTimestamp: time.Now().Add(time.Hour).UnixMilli()}, "", "")
					}
				case "colliding-email-before-id":
					updated := original
					updated.Tokens.AccessToken = "new-access"
					updated.Tokens.ExpiryTimestamp = time.Now().Add(time.Hour).UnixMilli()
					updated.ProxyConfig = latestProxy
					decoy := model.AccountInfo{ID: "decoy", Profile: model.AccountProfile{Email: original.ID}, Tokens: model.OAuthTokens{AccessToken: "decoy-token"}}
					err = accounts.SaveAccounts([]model.AccountInfo{decoy, updated})
				case "access-only-change":
					updated := original
					updated.Tokens.AccessToken = "new-access"
					err = accounts.SaveAccount(updated)
				case "id-token-change":
					updated := original
					newIDToken := "new-id-token"
					updated.Tokens.IDToken = &newIDToken
					err = accounts.SaveAccount(updated)
				case "placeholder", "blank-access":
					updated := original
					updated.Tokens.AccessToken = "host:placeholder"
					if action == "blank-access" {
						updated.Tokens.AccessToken = " "
					}
					updated.Tokens.ExpiryTimestamp = time.Now().Add(time.Hour).UnixMilli()
					err = accounts.SaveAccount(updated)
				case "delete":
					err = accounts.DeleteAccount(original.ID)
				case "replace-same-email", "id-matches-other-email":
					if err = accounts.DeleteAccount(original.ID); err == nil {
						if action == "id-matches-other-email" {
							original.Profile.Email = original.ID
						}
						original.ID = "replacement"
						original.Tokens.AccessToken = "replacement-token"
						original.Tokens.ExpiryTimestamp = time.Now().Add(time.Hour).UnixMilli()
						err = accounts.SaveAccount(original)
					}
				}
				if err != nil {
					t.Fatal(err)
				}
				wantAccounts := accounts.GetAccounts()
				wantBytes, err := os.ReadFile(paths.AccountsFile())
				if err != nil {
					t.Fatal(err)
				}
				releaseOnce.Do(func() { close(release) })
				select {
				case got := <-resultCh:
					if action == "reauthorize" || action == "quota-refresh" || action == "colliding-email-before-id" {
						if got.err != nil || len(got.titles) != 1 || got.titles[0] != "排查代理超时原因" || titleCalls.Load() != 1 {
							t.Fatalf("latest credentials not used: titles=%v title calls=%d err=%v", got.titles, titleCalls.Load(), got.err)
						}
						wantToken := "new-access"
						if action == "quota-refresh" {
							wantToken = "quota-access"
						}
						if call := <-calls; call.route != "latest" || call.authorization != "Bearer "+wantToken {
							t.Fatalf("title request did not use the latest account/client: route=%s", call.route)
						}
					} else if got.err != nil || len(got.titles) != 4 || got.titles[0] != "排查代理连接超时" || titleCalls.Load() != 0 {
						t.Fatalf("stale or invalid refresh was used: titles=%v title calls=%d err=%v", got.titles, titleCalls.Load(), got.err)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("title request did not finish")
				}
				gotBytes, err := os.ReadFile(paths.AccountsFile())
				if err != nil || !bytes.Equal(gotBytes, wantBytes) || !reflect.DeepEqual(accounts.GetAccounts(), wantAccounts) {
					t.Fatal("stale refresh changed account state or disk")
				}
			})
		}
	}
}

func TestGenerateSessionTitlesBYOKWithoutGoogleToken(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	server := proxy.NewServer(nil, nil, nil, nil, nil, nil)
	port, err = server.Start(port)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := server.Stop(); err != nil {
			t.Error(err)
		}
	}()

	for _, tc := range []struct {
		name      string
		tokens    model.OAuthTokens
		noAccount bool
	}{
		{name: "refresh-only", tokens: model.OAuthTokens{RefreshToken: "fixture-refresh"}},
		{name: "expired with refresh", tokens: model.OAuthTokens{AccessToken: "expired", RefreshToken: "fixture-refresh", ExpiryTimestamp: 1}},
		{name: "expired without refresh", tokens: model.OAuthTokens{AccessToken: "expired", ExpiryTimestamp: 1}},
		{name: "host placeholder", tokens: model.OAuthTokens{AccessToken: "host:placeholder"}},
		{name: "no account", noAccount: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
				t.Setenv(key, home)
			}
			root := filepath.Join(home, "app")
			t.Setenv("ANTIGRAVITY_APP_DATA_DIR", root)
			const id = "byok-title-session"
			writeSessionFixture(t, filepath.Join(root, "conversations", id+".pb"), "physical session")
			writeSessionFixture(t, filepath.Join(root, "brain", id, ".system_generated", "logs", "transcript.jsonl"), `{"type":"USER_INPUT","content":"排查代理连接超时"}`+"\n")
			paths := store.NewAppDataPaths(filepath.Join(home, "studio"))
			config, err := store.NewConfigStore(paths)
			if err != nil {
				t.Fatal(err)
			}
			if err := config.Update(func(cfg *model.AppConfig) error {
				cfg.Language, cfg.AITitleModel = "zh-CN", "custom-model"
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			accounts, err := store.NewAccountStore(paths)
			if err != nil {
				t.Fatal(err)
			}
			account := model.AccountInfo{ID: "account", Profile: model.AccountProfile{Email: "test@example.invalid"}, Tokens: tc.tokens,
				ProxyConfig: &model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "proxy.invalid", Port: 8123}}
			if !tc.noAccount {
				if err := accounts.SaveAccount(account); err != nil {
					t.Fatal(err)
				}
			}
			var before []byte
			if !tc.noAccount {
				before, err = os.ReadFile(paths.AccountsFile())
				if err != nil {
					t.Fatal(err)
				}
			}
			registry := network.NewRegistry()
			registry.GetAPIClient(nil).Transport = sessionTitleRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				return nil, fmt.Errorf("unexpected global client request: %s", req.URL)
			})
			oauthCalls, titleCalls := 0, 0
			registry.GetAPIClient(&account).Transport = sessionTitleRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				status, body := http.StatusOK, ""
				switch {
				case req.URL.String() == auth.GoogleTokenURL:
					oauthCalls++
					status, body = http.StatusBadRequest, `{"error":"invalid_grant"}`
				case req.URL.Host == fmt.Sprintf("127.0.0.1:%d", port) && req.URL.Path == "/v1/chat/completions":
					titleCalls++
					if req.Header.Get("Authorization") != "" {
						t.Fatal("Google token must not be sent to the BYOK endpoint")
					}
					var payload struct {
						Model string `json:"model"`
					}
					if err := json.NewDecoder(req.Body).Decode(&payload); err != nil || payload.Model != "custom-model" {
						t.Fatalf("unexpected BYOK request: %+v, %v", payload, err)
					}
					body = `{"choices":[{"message":{"content":"{\"titles\":[\"排查代理超时原因\"]}"}}]}`
				default:
					return nil, fmt.Errorf("unexpected account-client request: %s", req.URL)
				}
				return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
			})
			svc := &StudioService{paths: paths, configStore: config, accountStore: accounts, clientRegistry: registry, proxyServer: server,
				sessionRootsOverride: []sessionRoot{{sourceType: model.SessionSourceStandaloneApp, rootDir: root}}}
			titles, err := svc.GenerateSessionTitles(id, nil)
			if tc.noAccount {
				if err != nil || len(titles) != 4 || titles[0] != "排查代理连接超时" || titleCalls != 0 || oauthCalls != 0 {
					t.Fatalf("no-account fallback: titles=%v title calls=%d oauth calls=%d err=%v", titles, titleCalls, oauthCalls, err)
				}
				return
			}
			if err != nil || len(titles) != 1 || titles[0] != "排查代理超时原因" || titleCalls != 1 || oauthCalls != 0 {
				t.Fatalf("BYOK result: titles=%v title calls=%d oauth calls=%d err=%v", titles, titleCalls, oauthCalls, err)
			}
			after, err := os.ReadFile(paths.AccountsFile())
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("BYOK title request modified account credentials")
			}
		})
	}
}

func TestTitleAccountSelectionKeepsExistingAccessPriority(t *testing.T) {
	accounts, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if err := accounts.SaveAccounts([]model.AccountInfo{
		{ID: "refresh", IsActive: true, Status: model.AccountStatusActive, Tokens: model.OAuthTokens{RefreshToken: "fixture-refresh"}},
		{ID: "access", Status: model.AccountStatusStandby, Tokens: model.OAuthTokens{AccessToken: "fixture-access"}},
	}); err != nil {
		t.Fatal(err)
	}
	svc := &StudioService{accountStore: accounts}
	if account := svc.firstUsableAccount(); account == nil || account.ID != "access" {
		t.Fatalf("access-token priority changed: %+v", account)
	}
	if err := accounts.SaveAccounts([]model.AccountInfo{
		{ID: "standby", Status: model.AccountStatusStandby, Tokens: model.OAuthTokens{RefreshToken: "standby-refresh"}},
		{ID: "active", IsActive: true, Status: model.AccountStatusActive, Tokens: model.OAuthTokens{RefreshToken: "active-refresh"}},
	}); err != nil {
		t.Fatal(err)
	}
	if account := svc.firstUsableAccount(); account == nil || account.ID != "active" {
		t.Fatalf("active refresh-only account not preferred: %+v", account)
	}
}

func TestTitleModelOptionsAndUpdateZeroHardcoding(t *testing.T) {
	tempDir := t.TempDir()
	paths := store.NewAppDataPaths(tempDir)
	reg := store.NewOfficialIdentityRegistry(filepath.Join(tempDir, "model_identity_cache.json"))
	t.Cleanup(store.SetDefaultOfficialIdentityRegistry(reg))

	config, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}

	svc := &StudioService{paths: paths, configStore: config, accountStore: accounts}

	// 1. 冷启动零硬编码：探针/磁盘缓存/配额快照均为空时返回空切片
	if opts := svc.GetAiTitleModelOptions(); len(opts) != 0 {
		t.Fatalf("expected empty title model options on cold start, got %+v", opts)
	}
	if err := svc.UpdateAiTitleModel("gemini-test-flash"); err == nil || !strings.Contains(err.Error(), "尚未同步可用官方模型") {
		t.Fatalf("expected unsynced catalog error, got %v", err)
	}
	if err := svc.UpdateAiTitleModel(""); err != nil {
		t.Fatalf("expected clearing title model to succeed, got %v", err)
	}
	if cfg := config.Get(); cfg.AITitleModel != "" {
		t.Fatalf("expected empty AITitleModel in config, got %q", cfg.AITitleModel)
	}

	// 2. 磁盘缓存回退：探针为空时，由 .official_catalog_cache.json 动态派生选项
	cacheJSON := `{
		"models": {
			"gemini-test-flash-high": {
				"displayName": "Gemini Test Flash (High)",
				"roles": ["agent"],
				"recommended": true
			},
			"gemini-test-flash-low": {
				"displayName": "Gemini Test Flash (Low)",
				"roles": ["agent"],
				"recommended": true
			},
			"gemini-test-image": {
				"displayName": "Gemini Test Image",
				"roles": ["agent"],
				"recommended": true
			},
			"chat_internal": {
				"displayName": "Internal Chat",
				"isInternal": true
			}
		}
	}`
	cacheFile := paths.OfficialCatalogCacheFile()
	if err := os.MkdirAll(filepath.Dir(cacheFile), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cacheFile, []byte(cacheJSON), 0644); err != nil {
		t.Fatal(err)
	}

	if opts := svc.GetAiTitleModelOptions(); len(opts) != 0 {
		t.Fatal("legacy cache without provenance must not supply title models")
	}
	if err := accounts.SaveAccount(model.AccountInfo{ID: "catalog-account", Profile: model.AccountProfile{Email: "catalog@example.com"}, Tokens: model.OAuthTokens{AccessToken: "test-token"}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetOfficialCatalogAccount("catalog-account"); err != nil {
		t.Fatal(err)
	}
	svc.persistOfficialCatalogCache(cacheJSON, svc.officialCatalogSource())

	opts := svc.GetAiTitleModelOptions()
	if len(opts) != 2 {
		t.Fatalf("expected 2 valid text gemini options from disk cache, got %d: %+v", len(opts), opts)
	}
	if opts[0].ID != "gemini-test-flash-high" && opts[1].ID != "gemini-test-flash-high" {
		t.Fatalf("expected gemini-test-flash-high in options: %+v", opts)
	}
	if err := svc.UpdateAiTitleModel("gemini-test-flash-high"); err != nil {
		t.Fatalf("expected update to succeed for valid option, got %v", err)
	}
	if err := svc.UpdateAiTitleModel("gemini-nonexistent"); err == nil || !strings.Contains(err.Error(), "不可用于标题生成") {
		t.Fatalf("expected invalid model rejection, got %v", err)
	}

	// 3. 账号配额快照 + 身份注册表回退
	_ = os.Remove(cacheFile)
	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{{
		CatalogModelID:   "gemini-quota-flash-high",
		CanonicalModelID: "gemini-quota-flash-high",
		RuntimeModelID:   "MODEL_PLACEHOLDER_M99",
		DisplayName:      "Gemini Quota Flash (High)",
	}})
	if err := accounts.SaveQuotaSnapshot("acc-1", model.AccountQuotaSnapshot{
		AccountID: "acc-1",
		Models: []model.ModelQuotaInfo{
			{ID: "MODEL_PLACEHOLDER_M99", DisplayName: "Gemini Quota Flash (High)", RemainingFraction: 1.0},
			{ID: "gemini-argon-model", DisplayName: "Gemini Argon", RemainingFraction: 1.0},
		},
	}); err != nil {
		t.Fatal(err)
	}

	quotaOpts := svc.GetAiTitleModelOptions()
	if len(quotaOpts) != 1 || quotaOpts[0].ID != "gemini-quota-flash" {
		t.Fatalf("expected 1 quota-derived option excluding argon, got %+v", quotaOpts)
	}
}

func TestGenerateSessionTitlesDynamicCandidatesAndColdStart(t *testing.T) {
	tempDir := t.TempDir()
	paths := store.NewAppDataPaths(tempDir)
	reg := store.NewOfficialIdentityRegistry(filepath.Join(tempDir, "model_identity_cache.json"))
	t.Cleanup(store.SetDefaultOfficialIdentityRegistry(reg))

	config, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := accounts.SaveAccounts([]model.AccountInfo{
		{
			ID:       "acc-active",
			IsActive: true,
			Status:   model.AccountStatusActive,
			Tokens:   model.OAuthTokens{AccessToken: "active-access-token"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	root := filepath.Join(tempDir, "ide-session-root")
	id := "11111111-2222-3333-4444-555555555555"
	writeSessionFixture(t, filepath.Join(root, "conversations", id+".pb"), "physical session")
	writeSessionFixture(t, filepath.Join(root, "brain", id, ".system_generated", "logs", "transcript.jsonl"), `{"type":"USER_INPUT","content":"排查网络连接异常"}`+"\n")

	// 动态候选链路：目录中存在 Pro、Flash 高低版本、以及 Argon
	// Flash 优于 Pro，高版本 4.2 优于低版本 2.0，Argon 自动排除
	probe := catalog.NewProbe()
	catalogJSON := `{
		"models": {
			"gemini-1.0-pro": {
				"displayName": "Gemini 1.0 Pro",
				"roles": ["agent"],
				"recommended": true
			},
			"gemini-2.0-flash-low": {
				"displayName": "Gemini 2.0 Flash (Low)",
				"roles": ["agent"],
				"recommended": true
			},
			"gemini-4.2-flash-high": {
				"displayName": "Gemini 4.2 Flash (High)",
				"roles": ["agent"],
				"recommended": true
			},
			"gemini-4.2-flash-medium": {
				"displayName": "Gemini 4.2 Flash (Medium)",
				"roles": ["agent"],
				"recommended": true
			},
			"gemini-9-argon": {
				"displayName": "Gemini 9 Argon",
				"roles": ["agent"],
				"recommended": true
			}
		}
	}`
	if err := probe.SetRawCatalog(catalogJSON, nil); err != nil {
		t.Fatal(err)
	}

	calledModels := make([]string, 0)
	var mu sync.Mutex
	registry := network.NewRegistry()
	registry.GetAPIClient(nil).Transport = sessionTitleRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		var env struct {
			Model string `json:"model"`
		}
		bodyBytes, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(bodyBytes, &env)
		calledModels = append(calledModels, env.Model)

		if env.Model == "gemini-4.2-flash-high" {
			// 模拟首选高优先级候选暂时失败，自动尝试次优候选
			return &http.Response{
				StatusCode: http.StatusTooManyRequests,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"error":{"code":429,"message":"resource exhausted"}}`)),
				Request:    req,
			}, nil
		}
		if env.Model == "gemini-4.2-flash-medium" {
			respJSON := "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"{\\\"titles\\\":[\\\"排查网络异常\\\"]}\"}]}}]}}\n\ndata: [DONE]\n"
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(respJSON)),
				Request:    req,
			}, nil
		}
		return &http.Response{StatusCode: 500, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("unexpected")), Request: req}, nil
	})

	svc := &StudioService{
		paths:                paths,
		configStore:          config,
		accountStore:         accounts,
		clientRegistry:       registry,
		catalogProbe:         probe,
		sessionRootsOverride: []sessionRoot{{sourceType: model.SessionSourceStandaloneApp, rootDir: root}},
	}

	titles, err := svc.GenerateSessionTitles(id, nil)
	if err != nil {
		t.Fatalf("GenerateSessionTitles failed: %v", err)
	}
	if len(titles) != 1 || titles[0] != "排查网络异常" {
		t.Fatalf("expected title '排查网络异常', got %+v", titles)
	}

	mu.Lock()
	if len(calledModels) != 2 || calledModels[0] != "gemini-4.2-flash-high" || calledModels[1] != "gemini-4.2-flash-medium" {
		t.Fatalf("expected dynamic model call order [gemini-4.2-flash-high, gemini-4.2-flash-medium], got %+v", calledModels)
	}
	mu.Unlock()

	// 冷启动空目录且未配置 AITitleModel：不向上游发起任何 HTTP 请求，平滑降级至本地提炼
	emptySvc := &StudioService{
		paths:                paths,
		configStore:          config,
		accountStore:         accounts,
		clientRegistry:       registry,
		sessionRootsOverride: []sessionRoot{{sourceType: model.SessionSourceStandaloneApp, rootDir: root}},
	}
	mu.Lock()
	calledModels = nil
	mu.Unlock()

	coldTitles, err := emptySvc.GenerateSessionTitles(id, nil)
	if err != nil {
		t.Fatalf("GenerateSessionTitles cold start failed: %v", err)
	}
	if len(coldTitles) != 4 || coldTitles[0] != "排查网络连接异常" {
		t.Fatalf("expected local semantic fallback, got %+v", coldTitles)
	}
	mu.Lock()
	if len(calledModels) != 0 {
		t.Fatalf("expected 0 upstream calls on cold start without synced models, got %d", len(calledModels))
	}
	mu.Unlock()
}

func TestExplainNetworkDiagnosisZeroHardcodingAndDynamicSelection(t *testing.T) {
	tempDir := t.TempDir()
	paths := store.NewAppDataPaths(tempDir)
	reg := store.NewOfficialIdentityRegistry(filepath.Join(tempDir, "model_identity_cache.json"))
	t.Cleanup(store.SetDefaultOfficialIdentityRegistry(reg))

	config, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}

	svc := &StudioService{paths: paths, configStore: config}

	// 1. 无任何可用模型配置与目录时，ExplainNetworkDiagnosis 安全返回空，绝不发送空模型或硬编码字符串
	if advice := svc.ExplainNetworkDiagnosis(model.NetworkDiagnosis{}); advice != "" {
		t.Fatalf("expected empty advice on cold start without models, got %q", advice)
	}
	if resolved := svc.resolvePreferredAdviceModelID(""); resolved != "" {
		t.Fatalf("expected empty resolved advice model on cold start, got %q", resolved)
	}

	// 2. 动态加载目录后，自动挑选顶层 Flash 模型
	probe := catalog.NewProbe()
	catalogJSON := `{
		"models": {
			"gemini-1.5-pro": {
				"displayName": "Gemini 1.5 Pro",
				"roles": ["agent"],
				"recommended": true
			},
			"gemini-3.5-flash-high": {
				"displayName": "Gemini 3.5 Flash (High)",
				"roles": ["agent"],
				"recommended": true
			}
		}
	}`
	if err := probe.SetRawCatalog(catalogJSON, nil); err != nil {
		t.Fatal(err)
	}
	svc.catalogProbe = probe

	if resolved := svc.resolvePreferredAdviceModelID(""); resolved != "gemini-3.5-flash-high" {
		t.Fatalf("expected gemini-3.5-flash-high as advice model, got %q", resolved)
	}

	// 3. 用户显式配置覆盖
	if resolved := svc.resolvePreferredAdviceModelID("custom-override-model"); resolved != "custom-override-model" {
		t.Fatalf("expected custom-override-model, got %q", resolved)
	}
}
