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

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auxiliary"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/catalogmgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/sessionstate"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func newTestTitleCatalogProbe(t *testing.T, raw string) *catalog.Probe {
	t.Helper()
	probe := catalog.NewProbe(network.NewRegistry())
	if err := probe.SetRawCatalog(raw, nil); err != nil {
		t.Fatalf("set raw catalog: %v", err)
	}
	return probe
}

func requireAuxiliaryProjectOnDisk(t *testing.T, paths *store.AppDataPaths, email, project string) {
	t.Helper()
	reloaded, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if account := reloaded.GetAccountByEmail(email); account == nil || account.CloudCodeProjectID != project {
		t.Fatalf("project %q was not persisted for %s", project, email)
	}
}

func TestGenerateSessionTitlesPhysicalRootAndNoLocalFallback(t *testing.T) {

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
	activityStore, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer activityStore.Close()

	probe := newTestTitleCatalogProbe(t, `{"response":{"models":{"gemini-test":{"displayName":"Gemini Test"}},"commitMessageModelIds":["gemini-test"]}}`)
	registry := network.NewRegistry()
	registry.Hosts().SetInstalledCloudCodeHosts([]model.HostDetailedStatus{fixtureInstalledApp()})
	calls, loads := 0, 0
	registry.GetAPIClient(nil).Transport = serviceRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.Contains(req.URL.Path, "loadCodeAssist") {
			loads++
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"cloudaicompanionProject":"test-project"}`)),
				Request:    req,
			}, nil
		}
		calls++
		requireAuxiliaryProjectOnDisk(t, paths, "test@example.invalid", "test-project")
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
		var sent auxiliary.TitleRequest
		if err := json.Unmarshal([]byte(envelope.Request.Contents[0].Parts[0].Text), &sent); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(sent.Conversation, "排查代理连接超时") || sent.CurrentTitle != "旧标题" || len(sent.RejectedTitles) != 1 || sent.RejectedTitles[0] != "被拒绝" {
			t.Fatalf("unexpected title context: %+v", sent)
		}
		response := "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"{\\\"titles\\\":[\\\"排查代理超时原因\\\"]}\"}]}}],\"usageMetadata\":{\"promptTokenCount\":120,\"candidatesTokenCount\":25,\"totalTokenCount\":145}}}\n\ndata: [DONE]\n"
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(response)), Request: req}, nil
	})
	svc := &StudioService{
		paths: paths, configStore: config, accountStore: accounts, clientRegistry: registry,
		catalogProbe: probe, activityStore: activityStore,
		sessionRootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: appRoot}, {SourceType: model.SessionSourceIDE, RootDir: ideRoot}},
	}

	titles, err := svc.GenerateSessionTitles(id, []string{"被拒绝"})
	if err != nil || len(titles) != 1 || titles[0] != "排查代理超时原因" || calls != 1 {
		t.Fatalf("cloud titles = %v, calls = %d, err = %v", titles, calls, err)
	}

	// 无健康账号时对齐提示词优化：直接报错并落盘失败日志，严禁本地降级。
	if err := accounts.SaveAccounts([]model.AccountInfo{}); err != nil {
		t.Fatal(err)
	}
	titles, err = svc.GenerateSessionTitles(id, nil)
	if err == nil || len(titles) != 0 || calls != 1 || loads != 1 {
		t.Fatalf("expected error without new upstream requests when no account is available, got titles=%v calls=%d loads=%d err=%v", titles, calls, loads, err)
	}
	if _, err := svc.GenerateSessionTitles("../escape", nil); err == nil || calls != 1 {
		t.Fatalf("invalid session accepted: %v, calls = %d", err, calls)
	}

	// 验证成功与失败两次调用均同步落入 Studio 活动日志。
	if err := activityStore.Close(); err != nil {
		t.Fatal(err)
	}
	reader, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	page, err := reader.QueryLogsMulti(1, 20, "", "", 0, &model.ActivityLogFilter{OnlyAiChat: true})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("expected 2 studio title logs in OnlyAiChat, got total=%d items=%+v", page.Total, page.Items)
	}
	var okLog, failLog *model.ActivityLog
	for i := range page.Items {
		item := &page.Items[i]
		if item.StatusCode == http.StatusOK {
			okLog = item
		} else {
			failLog = item
		}
	}
	if okLog == nil || failLog == nil {
		t.Fatalf("expected 1 success log and 1 failure log, got %+v", page.Items)
	}
	if okLog.Path != "/studio/session-title" || okLog.CompressionState == nil || *okLog.CompressionState != "title_generation" ||
		okLog.SessionID == nil || *okLog.SessionID != id || okLog.ClientSource == nil || *okLog.ClientSource != "Studio" ||
		okLog.ModelID == nil || *okLog.ModelID != "gemini-test" || !okLog.IsOfficialPassthrough ||
		okLog.InputTokens == nil || *okLog.InputTokens != 120 || okLog.OutputTokens == nil || *okLog.OutputTokens != 25 {
		t.Fatalf("unexpected success title log: %+v", *okLog)
	}
	var meta jsonwire.Object
	if okLog.ExtraMetadataJSON == nil || json.Unmarshal([]byte(*okLog.ExtraMetadataJSON), &meta) != nil {
		t.Fatalf("missing metadata on success title log: %+v", okLog.ExtraMetadataJSON)
	}
	if meta.Text("purpose_subtype") != requestctx.StudioSessionTitlePurposeSubtype || meta.Text("generated_title") != "排查代理超时原因" || meta.Text("title_generation_operation_id") == "" {
		t.Fatalf("unexpected title metadata: %+v", meta)
	}
	if failLog.ErrorSource == nil || *failLog.ErrorSource != "SESSION_TITLE" || failLog.Path != "/studio/session-title" {
		t.Fatalf("unexpected failure title log: %+v", *failLog)
	}
	// Studio 发起的会话标题生成不参与对话性能样本。
	if page.Statistics.DurationSamples != 0 {
		t.Fatalf("studio title generation should not enter duration samples, got %+v", page.Statistics)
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
		{name: "oversized title response returns error", oversize: true},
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

			probe := newTestTitleCatalogProbe(t, `{"response":{"models":{"gemini-test":{"displayName":"Gemini Test"}},"commitMessageModelIds":["gemini-test"]}}`)
			registry := network.NewRegistry()
			registry.Hosts().SetInstalledCloudCodeHosts([]model.HostDetailedStatus{fixtureInstalledApp()})
			refreshCalls, titleCalls := 0, 0
			registry.GetAPIClient(nil).Transport = serviceRoundTripFunc(func(req *http.Request) (*http.Response, error) {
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
				case req.URL.Host == "daily-cloudcode-pa.googleapis.com" && strings.Contains(req.URL.Path, "loadCodeAssist"):
					body = `{"cloudaicompanionProject":"test-project"}`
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
			svc := &StudioService{paths: paths, configStore: config, accountStore: accounts, clientRegistry: registry, oauthManager: auth.NewOAuthFlowManager(registry), catalogProbe: probe,
				sessionRootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: root}}}
			titles, err := svc.GenerateSessionTitles(id, nil)
			wantRefreshCalls := 1
			if tc.noRefresh {
				wantRefreshCalls = 0
			}
			if refreshCalls != wantRefreshCalls {
				t.Fatalf("refresh calls=%d want=%d err=%v", refreshCalls, wantRefreshCalls, err)
			}
			if tc.refreshFail || tc.persistFail || tc.expiredIssued || tc.issuedToken != "" || tc.noRefresh {
				if err == nil || titleCalls != 0 || len(titles) != 0 || accounts.GetAccounts()[0].Tokens.AccessToken != tc.accessToken {
					t.Fatalf("expected error without local fallback: titles=%v title calls=%d err=%v", titles, titleCalls, err)
				}
				return
			}
			if tc.oversize {
				if err == nil || titleCalls != 1 || len(titles) != 0 {
					t.Fatalf("expected oversize error without local fallback: titles=%v title calls=%d err=%v", titles, titleCalls, err)
				}
			} else if err != nil || titleCalls != 1 || len(titles) != 1 || titles[0] != "排查代理超时原因" {
				t.Fatalf("refreshed titles=%v title calls=%d err=%v", titles, titleCalls, err)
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
				// 隔离续签竞态：成功使用最新凭据时也不需要首次写回项目。
				if err := accounts.UpdateCloudCodeProjectID(original, "test-project"); err != nil {
					t.Fatal(err)
				}

				probe := newTestTitleCatalogProbe(t, `{"response":{"models":{"gemini-test":{"displayName":"Gemini Test"}},"commitMessageModelIds":["gemini-test"]}}`)
				started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
				var releaseOnce sync.Once
				var titleCalls atomic.Int32
				type titleCall struct{ route, authorization string }
				calls := make(chan titleCall, 2)
				latestProxy := &model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "proxy.invalid", Port: 8123}
				registry := network.NewRegistry()
				registry.Hosts().SetInstalledCloudCodeHosts([]model.HostDetailedStatus{fixtureInstalledApp()})
				latestClient := registry.GetAPIClient(&model.AccountInfo{ID: original.ID, ProxyConfig: latestProxy})
				latestClient.Transport = serviceRoundTripFunc(func(req *http.Request) (*http.Response, error) {
					if req.URL.Host != "daily-cloudcode-pa.googleapis.com" {
						return nil, fmt.Errorf("unexpected latest-client request: %s", req.URL)
					}
					if strings.Contains(req.URL.Path, "loadCodeAssist") {
						return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"cloudaicompanionProject":"test-project"}`)), Request: req}, nil
					}
					titleCalls.Add(1)
					calls <- titleCall{"latest", req.Header.Get("Authorization")}
					body := "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"{\\\"titles\\\":[\\\"排查代理超时原因\\\"]}\"}]}}]}}\n\ndata: [DONE]\n"
					return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
				})
				registry.GetAPIClient(nil).Transport = serviceRoundTripFunc(func(req *http.Request) (*http.Response, error) {
					var body string
					switch {
					case req.URL.String() == auth.GoogleTokenURL:
						close(started)
						<-release
						body = `{"access_token":"stale-refresh-result","expires_in":3600}`
					case req.URL.Host == "daily-cloudcode-pa.googleapis.com" && strings.Contains(req.URL.Path, "loadCodeAssist"):
						body = `{"cloudaicompanionProject":"test-project"}`
					case req.URL.Host == "daily-cloudcode-pa.googleapis.com":
						titleCalls.Add(1)
						calls <- titleCall{"original", req.Header.Get("Authorization")}
						body = "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"{\\\"titles\\\":[\\\"排查代理超时原因\\\"]}\"}]}}]}}\n\ndata: [DONE]\n"
					default:
						return nil, fmt.Errorf("unexpected network request: %s", req.URL)
					}
					return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
				})
				svc := &StudioService{paths: paths, configStore: config, accountStore: accounts, clientRegistry: registry, oauthManager: auth.NewOAuthFlowManager(registry), catalogProbe: probe,
					sessionRootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: root}}}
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
					} else if got.err == nil || len(got.titles) != 0 || titleCalls.Load() != 0 {
						t.Fatalf("stale or invalid refresh should error without local fallback: titles=%v title calls=%d err=%v", got.titles, titleCalls.Load(), got.err)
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

func startAuxiliaryTestProxy(t *testing.T, server *proxy.Server) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	port, err = server.Start(port)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Stop(); err != nil {
			t.Error(err)
		}
	})
	return port
}

func TestGenerateSessionTitlesBYOKWithoutGoogleToken(t *testing.T) {
	server := proxy.NewServer(nil, nil, nil, nil, nil, nil)
	port := startAuxiliaryTestProxy(t, server)

	provider := newOptimizeTestProvider(t, "byok-p", `{"data":[{"id":"custom-provider-model"}]}`)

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
			bindingID := "bind-custom"
			if err := config.Update(func(cfg *model.AppConfig) error {
				cfg.Language, cfg.AITitleModel = "zh-CN", "custom-model"
				cfg.Providers = []model.Provider{provider}
				cfg.ProviderModelBindings = []model.ProviderModelBinding{{
					BindingID: bindingID, Enabled: true, ProviderConfigID: provider.ID, ProviderModelID: "custom-provider-model",
				}}
				cfg.ModelRouteVariants = []model.ModelRouteVariant{{
					VariantID: "v-custom", CatalogModelID: "custom-model", BindingID: &bindingID, Enabled: true,
				}}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			accounts, err := store.NewAccountStore(paths)
			if err != nil {
				t.Fatal(err)
			}
			account := model.AccountInfo{ID: "account", Profile: model.AccountProfile{Email: "test@example.invalid"}, Tokens: tc.tokens}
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
			oauthCalls, titleCalls := 0, 0
			svc := &StudioService{paths: paths, configStore: config, accountStore: accounts, clientRegistry: registry, proxyServer: server,
				sessionRootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: root}}}
			// 无官方账号时同时覆盖重启后直接用已保存的 BYOK 模型起名。
			if !tc.noAccount {
				if res := svc.FetchProviderModels(provider); res.ErrorMessage != "" {
					t.Fatalf("FetchProviderModels failed: %s", res.ErrorMessage)
				}
			}
			registry.GlobalAPIClient().Transport = serviceRoundTripFunc(func(req *http.Request) (*http.Response, error) {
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
					if req.Header.Get("X-Session-Id") != id ||
						req.Header.Get("X-Client-Source") != "Studio" ||
						req.Header.Get("X-Studio-Request-Purpose") != "title_generation" ||
						strings.TrimSpace(req.Header.Get("X-Studio-Operation-Id")) == "" {
						t.Fatalf("missing Studio title headers: %+v", req.Header)
					}
					var payload struct {
						Model string `json:"model"`
					}
					if err := json.NewDecoder(req.Body).Decode(&payload); err != nil || payload.Model != "custom-model" {
						t.Fatalf("unexpected BYOK request: %+v, %v", payload, err)
					}
					body = `{"choices":[{"message":{"content":"{\"titles\":[\"排查代理超时原因\"]}"}}]}`
				default:
					return nil, fmt.Errorf("unexpected global client request: %s", req.URL)
				}
				return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
			})
			titles, err := svc.GenerateSessionTitles(id, nil)
			if err != nil || len(titles) != 1 || titles[0] != "排查代理超时原因" || titleCalls != 1 || oauthCalls != 0 {
				t.Fatalf("BYOK result: titles=%v title calls=%d oauth calls=%d err=%v", titles, titleCalls, oauthCalls, err)
			}
			if !tc.noAccount {
				after, err := os.ReadFile(paths.AccountsFile())
				if err != nil || !bytes.Equal(before, after) {
					t.Fatal("BYOK title request modified account credentials")
				}
			}
		})
	}
}

func TestTitleModelOptionsMatchPromptOptimizeAndUpdate(t *testing.T) {
	tempDir := t.TempDir()
	paths := store.NewAppDataPaths(tempDir)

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
	if err := svc.UpdateAiTitleModel("gemini-test-flash"); err == nil {
		t.Fatal("expected unavailable model error on cold start")
	}
	if err := svc.UpdateAiTitleModel(""); err != nil {
		t.Fatalf("expected clearing title model to succeed, got %v", err)
	}
	if cfg := config.Get(); cfg.AITitleModel != "" {
		t.Fatalf("expected empty AITitleModel in config, got %q", cfg.AITitleModel)
	}

	// 2. 磁盘缓存回退：与 GetPromptOptimizeModelOptions 返回完全一致的列表与 IsDefault
	cacheJSON := `{
		"models": {
			"claude-opus-4-6-thinking": {"displayName": "Claude Opus 4.6 (Thinking)"},
			"gemini-3.5-flash-lite": {"displayName": "Gemini 3.5 Flash Lite"},
			"gemini-test-image": {"displayName": "Gemini Test Image", "outputModalities": ["IMAGE"]},
			"chat_internal": {"displayName": "Internal Chat", "isInternal": true}
		},
		"commitMessageModelIds": ["gemini-3.5-flash-lite"]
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
	catalogmgr.SaveCache(svc.paths, cacheJSON, svc.catalogResolver().Source())

	titleOpts := svc.GetAiTitleModelOptions()
	optOpts := svc.GetPromptOptimizeModelOptions()
	if !reflect.DeepEqual(titleOpts, optOpts) {
		t.Fatalf("title options diverged from prompt optimize options:\ntitle=%+v\nopt=%+v", titleOpts, optOpts)
	}
	if len(titleOpts) != 2 || titleOpts[0].ID != "claude-opus-4-6-thinking" || titleOpts[1].ID != "gemini-3.5-flash-lite" || !titleOpts[1].IsDefault {
		t.Fatalf("unexpected shared model options: %+v", titleOpts)
	}
	if err := svc.UpdateAiTitleModel("claude-opus-4-6-thinking"); err != nil {
		t.Fatalf("expected non-gemini official model update to succeed, got %v", err)
	}
	if err := svc.UpdateAiTitleModel("gemini-nonexistent"); err == nil {
		t.Fatal("expected invalid model rejection")
	}

	// 3. SaveConfig 仅校验发生变更且非空的 AITitleModel
	cfg := config.Get()
	cfg.AccountPoolRelayConfig.Enabled = false
	cfg.AITitleModel = "gemini-nonexistent"
	if err := svc.SaveConfig(cfg); err == nil {
		t.Fatal("SaveConfig should reject changing AITitleModel to an unavailable model")
	}
	cfg.AITitleModel = ""
	if err := svc.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig should allow clearing AITitleModel: %v", err)
	}
}

func TestGenerateSessionTitlesUsesDefaultModelMultiAccountRetryAndColdStartErrors(t *testing.T) {
	t.Setenv("LC_ALL", "zh_CN.UTF-8")

	tempDir := t.TempDir()
	paths := store.NewAppDataPaths(tempDir)

	config, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := accounts.SaveAccounts([]model.AccountInfo{
		{ID: "acc-1", IsActive: true, Status: model.AccountStatusActive, Profile: model.AccountProfile{Email: "a1@example.com"}, Tokens: model.OAuthTokens{AccessToken: "token-1"}},
		{ID: "acc-2", Status: model.AccountStatusStandby, Profile: model.AccountProfile{Email: "a2@example.com"}, Tokens: model.OAuthTokens{AccessToken: "token-2"}},
	}); err != nil {
		t.Fatal(err)
	}
	activityStore, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer activityStore.Close()

	root := filepath.Join(tempDir, "ide-session-root")
	id := "11111111-2222-3333-4444-555555555555"
	writeSessionFixture(t, filepath.Join(root, "conversations", id+".pb"), "physical session")
	writeSessionFixture(t, filepath.Join(root, "brain", id, ".system_generated", "logs", "transcript.jsonl"), `{"type":"USER_INPUT","content":"排查网络连接异常"}`+"\n")

	// 默认模型与提示词优化一致：按轻量角色 commitMessageModelIds 选中 gemini-3.5-flash-lite，
	// 仅尝试最优单号并解析标题；首选账号 429 时直接报错返回，不跨号扫描也不切向重型模型。
	probe := newTestTitleCatalogProbe(t, `{
		"response": {
			"models": {
				"gemini-3.5-flash-lite": {"displayName": "Gemini 3.5 Flash Lite"},
				"gemini-4-neon-high": {"displayName": "Gemini 4 Neon (High)"}
			},
			"commitMessageModelIds": ["gemini-3.5-flash-lite"]
		}
	}`)

	type callRecord struct {
		token string
		model string
	}
	var calls []callRecord
	var mu sync.Mutex
	var returnRateLimit atomic.Bool
	registry := network.NewRegistry()
	registry.Hosts().SetInstalledCloudCodeHosts([]model.HostDetailedStatus{fixtureInstalledApp()})
	registry.GetAPIClient(nil).Transport = serviceRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.Contains(req.URL.Path, "loadCodeAssist") {
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"cloudaicompanionProject":"test-project"}`)), Request: req}, nil
		}
		mu.Lock()
		defer mu.Unlock()
		var env struct {
			Model string `json:"model"`
		}
		bodyBytes, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(bodyBytes, &env)
		authHeader := req.Header.Get("Authorization")
		calls = append(calls, callRecord{token: authHeader, model: env.Model})

		if returnRateLimit.Load() {
			return &http.Response{
				StatusCode: http.StatusTooManyRequests,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"error":{"code":429,"message":"resource exhausted"}}`)),
				Request:    req,
			}, nil
		}
		respJSON := "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"{\\\"titles\\\":[\\\"排查网络异常\\\"]}\"}]}}]}}\n\ndata: [DONE]\n"
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(respJSON)),
			Request:    req,
		}, nil
	})

	svc := &StudioService{
		paths:                paths,
		configStore:          config,
		accountStore:         accounts,
		clientRegistry:       registry,
		catalogProbe:         probe,
		activityStore:        activityStore,
		sessionRootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: root}},
	}

	titles, err := svc.GenerateSessionTitles(id, nil)
	if err != nil {
		t.Fatalf("GenerateSessionTitles failed: %v", err)
	}
	if len(titles) != 1 || titles[0] != "排查网络异常" {
		t.Fatalf("expected title '排查网络异常', got %+v", titles)
	}
	mu.Lock()
	if len(calls) != 1 || calls[0].model != "gemini-3.5-flash-lite" || calls[0].token != "Bearer token-1" {
		t.Fatalf("expected single optimal account on default lightweight model, got %+v", calls)
	}
	calls = nil
	mu.Unlock()

	returnRateLimit.Store(true)
	if failedTitles, err := svc.GenerateSessionTitles(id, nil); err == nil || len(failedTitles) != 0 {
		t.Fatalf("expected error on primary 429 without multi-account failover, got titles=%v err=%v", failedTitles, err)
	}
	mu.Lock()
	if len(calls) != 1 || calls[0].token != "Bearer token-1" || calls[0].model != "gemini-3.5-flash-lite" {
		t.Fatalf("expected single attempt without switching to token-2 or heavy model, got %+v", calls)
	}
	mu.Unlock()

	// 冷启动空目录且未配置 AITitleModel：不发起上游请求，且直接返回错误（禁止本地降级）。
	emptySvc := &StudioService{
		paths:                paths,
		configStore:          config,
		accountStore:         accounts,
		clientRegistry:       registry,
		sessionRootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: root}},
	}
	mu.Lock()
	calls = nil
	mu.Unlock()

	if coldTitles, err := emptySvc.GenerateSessionTitles(id, nil); err == nil || len(coldTitles) != 0 {
		t.Fatalf("expected error on cold start without available default model, got titles=%v err=%v", coldTitles, err)
	}
	mu.Lock()
	if len(calls) != 0 {
		t.Fatalf("expected 0 upstream calls on cold start without synced models, got %d", len(calls))
	}
	mu.Unlock()
}

func TestExplainNetworkDiagnosisZeroHardcodingAndDynamicSelection(t *testing.T) {
	tempDir := t.TempDir()
	paths := store.NewAppDataPaths(tempDir)

	config, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}

	svc := &StudioService{paths: paths, configStore: config}

	// 1. 无任何可用模型配置与目录时，ExplainNetworkDiagnosis 安全返回空，绝不发送空模型或硬编码字符串
	if advice := svc.ExplainNetworkDiagnosis(model.NetworkDiagnosis{}); advice != "" {
		t.Fatalf("expected empty advice on cold start without models, got %q", advice)
	}
	if resolved := svc.assist().AdviceModelID(""); resolved != "" {
		t.Fatalf("expected empty resolved advice model on cold start, got %q", resolved)
	}

	// 2. 动态加载目录后，优先选用共享辅助模型目录中的默认轻量模型
	svc.catalogProbe = newTestTitleCatalogProbe(t, `{
		"response": {
			"models": {
				"gemini-1.5-pro": {"displayName": "Gemini 1.5 Pro"},
				"gemini-3.5-flash-lite": {"displayName": "Gemini 3.5 Flash Lite"}
			},
			"commitMessageModelIds": ["gemini-3.5-flash-lite"]
		}
	}`)

	if resolved := svc.assist().AdviceModelID(""); resolved != "gemini-3.5-flash-lite" {
		t.Fatalf("expected gemini-3.5-flash-lite as advice model, got %q", resolved)
	}

	// 3. 用户显式配置覆盖
	if resolved := svc.assist().AdviceModelID("custom-override-model"); resolved != "custom-override-model" {
		t.Fatalf("expected custom-override-model, got %q", resolved)
	}
}

func TestSessionCoordinatorCoalescesConcurrentTitleGeneration(t *testing.T) {
	var coord sessionstate.SessionCoordinator
	started := make(chan struct{})
	release := make(chan struct{})
	var runs atomic.Int32

	errCh := make(chan error, 2)
	resCh := make(chan []string, 2)
	for range 2 {
		go func() {
			titles, err := coord.RunTitleGeneration(t.Context(), "sess-dup", "same-key", func() ([]string, error) {
				if runs.Add(1) == 1 {
					close(started)
				}
				<-release
				return []string{"标题 A", "标题 B"}, nil
			})
			errCh <- err
			resCh <- titles
		}()
	}

	<-started
	// 同一会话、不同请求键在途时不立即报错，等待前序完成后按新参数执行
	nextDone := make(chan []string, 1)
	go func() {
		titles, err := coord.RunTitleGeneration(t.Context(), "sess-dup", "next-key", func() ([]string, error) {
			runs.Add(1)
			return []string{"换一批标题"}, nil
		})
		if err != nil {
			t.Errorf("unexpected error on queued title generation: %v", err)
		}
		nextDone <- titles
	}()

	time.Sleep(20 * time.Millisecond)
	close(release)

	for range 2 {
		if err := <-errCh; err != nil {
			t.Fatalf("concurrent same-key generation returned error: %v", err)
		}
		got := <-resCh
		if len(got) != 2 || got[0] != "标题 A" {
			t.Fatalf("unexpected shared titles: %v", got)
		}
		got[0] = "mutated"
	}
	if got := <-nextDone; len(got) != 1 || got[0] != "换一批标题" {
		t.Fatalf("unexpected queued titles: %v", got)
	}
	if got := runs.Load(); got != 2 {
		t.Fatalf("expected 2 underlying runs (1 coalesced + 1 next-key), got %d", got)
	}
}

func writeSessionFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
