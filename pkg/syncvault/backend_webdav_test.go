package syncvault

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"golang.org/x/net/webdav"
)

type davTransport func(*http.Request) (*http.Response, error)

func (f davTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestWebDAVConcurrentPutCreatesEachDirectoryOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex
		calls := map[string]int{}
		client := &http.Client{Transport: davTransport(func(r *http.Request) (*http.Response, error) {
			if r.Method == "MKCOL" {
				mu.Lock()
				calls[r.URL.Path]++
				mu.Unlock()
				time.Sleep(time.Millisecond) // 让同一批上传在目录创建完成前全部到达。
			}
			return &http.Response{StatusCode: http.StatusCreated, Body: http.NoBody}, nil
		})}
		b, err := NewWebDAVBackend("https://example.invalid/dav/", "", "", client)
		if err != nil {
			t.Fatal(err)
		}
		keys := []string{"accounts/a.enc", "accounts/b.enc", "machines/m.enc"}
		if err := runBounded(t.Context(), 3, keys, func(ctx context.Context, key string) error {
			return b.Put(ctx, key, []byte("test"))
		}); err != nil {
			t.Fatal(err)
		}
		if calls["/dav/"] != 1 || calls["/dav/accounts/"] != 1 || calls["/dav/machines/"] != 1 {
			t.Fatalf("MKCOL 次数异常 %v", calls)
		}
	})
}

func TestWebDAVNASFiveAccountsRoundTrip(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dav := &webdav.Handler{FileSystem: webdav.NewMemFS(), LockSystem: webdav.NewMemLS()}
		var mu sync.Mutex
		var completed time.Time
		client := &http.Client{Transport: davTransport(func(r *http.Request) (*http.Response, error) {
			if !mu.TryLock() {
				return &http.Response{StatusCode: http.StatusUnauthorized, Body: http.NoBody}, nil
			}
			defer mu.Unlock()
			u, p, ok := r.BasicAuth()
			if !ok || u != "alice" || p != "test" || time.Since(completed) < 320*time.Millisecond {
				return &http.Response{StatusCode: http.StatusUnauthorized, Body: http.NoBody}, nil
			}
			time.Sleep(5 * time.Millisecond)
			w := httptest.NewRecorder()
			dav.ServeHTTP(w, r)
			completed = time.Now()
			return w.Result(), nil
		})}
		cfg := model.SyncTargetConfig{Backend: model.SyncBackendWebDAV, Preset: "nas", Username: "alice", Endpoint: "https://example.invalid/vault/"}
		var backends BackendFactory
		open := func() StorageBackend {
			b, err := backends.Open(cfg, "test", client)
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
		ctx, b := t.Context(), open()
		if err := b.Check(ctx); err != nil {
			t.Fatal(err)
		}
		if h, err := LoadVaultHeader(ctx, open()); err != nil || h != nil {
			t.Fatalf("空仓探测失败 %v", err)
		}
		in := SyncPlanInput{Scope: model.DefaultSyncScopeConfig(), Encrypted: true, NowMillis: 1000}
		for i := range 5 {
			in.LocalAccounts = append(in.LocalAccounts, model.AccountInfo{
				Profile: model.AccountProfile{Email: fmt.Sprintf("test%d@example.com", i)},
				Tokens:  model.OAuthTokens{RefreshToken: "test-token"},
			})
		}
		plan := BuildSyncPlan(in)
		if plan.Preview.AccountsPushedRemote != 5 {
			t.Fatal("预览应有 5 个账号待推送")
		}
		header, cipher, err := CreateVault("test-passphrase")
		if err != nil {
			t.Fatal(err)
		}
		b = open()
		if err := SaveVaultHeader(ctx, b, header); err != nil {
			t.Fatal(err)
		}
		if err := PushSyncChanges(ctx, b, cipher, plan, MachineWatermarkShard{MachineID: "m_test", LastSyncAt: in.NowMillis}); err != nil {
			t.Fatal(err)
		}
		remote, _, err := FetchRemoteSnapshot(ctx, open(), "test-passphrase")
		if err != nil {
			t.Fatal(err)
		}
		in.Remote, in.LocalState = *remote, plan.NextLocalState
		in.LocalState.LastSyncAt = in.NowMillis
		if pending := CountLocalPendingChanges(in.LocalState, in.Scope, in.LocalAccounts, in.LocalConfig); pending != 0 {
			t.Errorf("推送后本机仍显示 %d 个待变更", pending)
		}
		if preview := BuildSyncPlan(in).Preview; preview.HasChanges || preview.AccountsUnchanged != 5 || len(remote.Machines) != 1 {
			t.Fatalf("回读不一致，已最新 %d，待变更 %v，设备 %d", preview.AccountsUnchanged, preview.HasChanges, len(remote.Machines))
		}
	})
}

func TestWebDAVUnauthorizedStopsPush(t *testing.T) {
	for _, method := range []string{"MKCOL", "PUT", "MOVE"} {
		t.Run(method, func(t *testing.T) {
			var denied int
			client := &http.Client{Transport: davTransport(func(r *http.Request) (*http.Response, error) {
				if strings.Contains(r.URL.Path, "/machines/") || (r.Method == "PUT" && strings.HasSuffix(r.URL.Path, "/acc_private.json")) {
					t.Errorf("失败后不应写水印或直接覆盖目标 %s", r.URL.Path)
				}
				status := http.StatusCreated
				if r.Method == method && strings.Contains(r.URL.Path, "/accounts/") {
					denied++
					status = http.StatusUnauthorized
				}
				return &http.Response{StatusCode: status, Body: http.NoBody}, nil
			})}
			b, err := NewWebDAVBackend("https://example.invalid/alice/?key=private", "alice", "test", client)
			if err != nil {
				t.Fatal(err)
			}
			_, cipher, err := CreatePlainVault()
			if err != nil {
				t.Fatal(err)
			}
			plan := &SyncPlan{RemoteAccountsPut: []AccountShard{{AccountKey: "acc_private"}}}
			err = PushSyncChanges(t.Context(), b, cipher, plan, MachineWatermarkShard{MachineID: "m_test"})
			if denied != 1 || err == nil || !strings.Contains(err.Error(), method+" accounts/") || !strings.Contains(err.Error(), "401") ||
				strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "alice") {
				t.Fatalf("鉴权错误被重试、掩盖或未脱敏，拒绝次数 %d，错误 %v", denied, err)
			}
		})
	}
}

func TestWebDAVNASConnectionAndCancellation(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Proto != "HTTP/1.1" || !r.Close {
			t.Errorf("连接协议 %s, close=%v", r.Proto, r.Close)
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	client := srv.Client()
	cfg := model.SyncTargetConfig{Backend: model.SyncBackendWebDAV, Preset: "nas", Endpoint: srv.URL}
	b, err := NewBackend(cfg, "", client)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Get(t.Context(), VaultHeaderKey); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := b.Get(ctx, VaultHeaderKey); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("间隔等待没有响应取消 %v", err)
	}
	if client.Transport.(*http.Transport).DisableKeepAlives {
		t.Fatal("共享连接池被修改")
	}
	cfg.WebDAVCompatibility = new(false)
	normal, err := NewBackend(cfg, "", client)
	if err != nil || remoteConcurrency(normal) != 3 || normal.(*WebDAVBackend).client != client {
		t.Fatalf("关闭兼容模式应恢复默认并发和连接池 %v", err)
	}
}
