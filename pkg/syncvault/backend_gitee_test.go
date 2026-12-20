package syncvault

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestNormalizeGiteeRepo(t *testing.T) {
	cases := []struct {
		in    string
		owner string
		repo  string
		ok    bool
	}{
		{"alice/sync-vault", "alice", "sync-vault", true},
		{"https://gitee.com/alice/sync-vault.git", "alice", "sync-vault", true},
		{"https://gitee.com/alice/sync-vault/", "alice", "sync-vault", true},
		{"https://www.gitee.com/alice/sync-vault/tree/master", "alice", "sync-vault", true},
		{"git@gitee.com:alice/sync-vault.git", "alice", "sync-vault", true},
		{"gitee.com/alice/sync-vault", "alice", "sync-vault", true},
		{"https://github.com/alice/sync-vault", "", "", false},
		{"invalid-only-one", "", "", false},
	}
	for _, tc := range cases {
		o, r, ok := NormalizeGiteeRepo(tc.in)
		if ok != tc.ok || o != tc.owner || r != tc.repo {
			t.Fatalf("NormalizeGiteeRepo(%q) = (%q,%q,%v), want (%q,%q,%v)", tc.in, o, r, ok, tc.owner, tc.repo, tc.ok)
		}
	}
}

func TestGiteeBackend_RejectsPublicAndReadOnly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/alice/public-repo":
			_, _ = io.WriteString(w, `{"private":false,"default_branch":"master","permission":{"push":true}}`)
		case "/repos/alice/ro-repo":
			_, _ = io.WriteString(w, `{"private":true,"default_branch":"master","permission":{"push":false}}`)
		case "/repos/alice/ro-repo-plural":
			_, _ = io.WriteString(w, `{"private":true,"default_branch":"master","permissions":{"push":false}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	pub, err := NewGiteeBackend(GiteeConfig{APIBase: srv.URL, Repo: "alice/public-repo", Token: "gt_test"}, srv.Client())
	if err != nil {
		t.Fatalf("NewGiteeBackend pub: %v", err)
	}
	if err := pub.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "公开仓库") {
		t.Fatalf("expected public repo rejection, got %v", err)
	}

	for _, repo := range []string{"alice/ro-repo", "alice/ro-repo-plural"} {
		ro, err := NewGiteeBackend(GiteeConfig{APIBase: srv.URL, Repo: repo, Token: "gt_test"}, srv.Client())
		if err != nil {
			t.Fatalf("NewGiteeBackend %s: %v", repo, err)
		}
		if err := ro.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "写入权限") {
			t.Fatalf("expected read-only rejection for %s, got %v", repo, err)
		}
	}
}

func TestGiteeBackend_CRUDAndEmptyArrayNotFoundAndRetry(t *testing.T) {
	var mu sync.Mutex
	files := map[string][]byte{}
	postCount := 0
	putCount := 0
	var rateLimitedOnce atomic.Bool

	hashOf := func(data []byte) string {
		sum := sha1.Sum(data)
		return hex.EncodeToString(sum[:])
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gt_secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Query().Get("access_token") != "" {
			t.Errorf("token must not be placed in URL query")
		}
		mu.Lock()
		defer mu.Unlock()
		p := r.URL.Path

		switch {
		case r.Method == http.MethodGet && p == "/repos/alice/vault":
			_, _ = io.WriteString(w, `{"private":true,"default_branch":"master","permission":{"push":true}}`)
		case r.Method == http.MethodGet && p == "/repos/alice/vault/git/trees/master":
			if len(files) == 0 {
				w.WriteHeader(http.StatusNotFound)
				_, _ = io.WriteString(w, `{"message":"Tree is not found"}`)
				return
			}
			var tree []githubTreeEntry
			for fp, data := range files {
				tree = append(tree, githubTreeEntry{Path: fp, Type: "blob", SHA: hashOf(data), Size: int64(len(data))})
			}
			_ = json.NewEncoder(w).Encode(githubTreeResp{Tree: tree})
		case r.Method == http.MethodGet && strings.HasPrefix(p, "/repos/alice/vault/contents/"):
			fp := strings.TrimPrefix(p, "/repos/alice/vault/contents/")
			data, ok := files[fp]
			if !ok {
				// 模拟 Gitee API v5 访问不存在文件时返回 HTTP 200 空数组 [] 的典型行为
				w.WriteHeader(http.StatusOK)
				_, _ = io.WriteString(w, `[]`)
				return
			}
			b64 := base64.StdEncoding.EncodeToString(data)
			if len(b64) > 4 {
				b64 = b64[:4] + "\n" + b64[4:]
			}
			_ = json.NewEncoder(w).Encode(giteeContentResp{
				Type:     "file",
				Encoding: "base64",
				Size:     int64(len(data)),
				SHA:      hashOf(data),
				Content:  b64,
			})
		case r.Method == http.MethodPost && strings.HasPrefix(p, "/repos/alice/vault/contents/"):
			fp := strings.TrimPrefix(p, "/repos/alice/vault/contents/")
			if rateLimitedOnce.CompareAndSwap(false, true) {
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = io.WriteString(w, `{"message":"rate limit"}`)
				return
			}
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["sha"] != "" {
				t.Errorf("POST must not include sha for %s", fp)
			}
			if _, exists := files[fp]; exists {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"message":"A file with this name already exists"}`)
				return
			}
			raw, _ := base64.StdEncoding.DecodeString(body["content"])
			files[fp] = raw
			postCount++
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]map[string]string{"content": {"sha": hashOf(raw)}})
		case r.Method == http.MethodPut && strings.HasPrefix(p, "/repos/alice/vault/contents/"):
			fp := strings.TrimPrefix(p, "/repos/alice/vault/contents/")
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			cur, exists := files[fp]
			if !exists || body["sha"] != hashOf(cur) {
				w.WriteHeader(http.StatusConflict)
				_, _ = io.WriteString(w, `{"message":"sha mismatch"}`)
				return
			}
			raw, _ := base64.StdEncoding.DecodeString(body["content"])
			files[fp] = raw
			putCount++
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]map[string]string{"content": {"sha": hashOf(raw)}})
		case r.Method == http.MethodDelete && strings.HasPrefix(p, "/repos/alice/vault/contents/"):
			fp := strings.TrimPrefix(p, "/repos/alice/vault/contents/")
			cur, exists := files[fp]
			if !exists || r.URL.Query().Get("sha") != hashOf(cur) {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"message":"invalid sha"}`)
				return
			}
			if r.URL.Query().Get("branch") != "master" || r.URL.Query().Get("message") == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			delete(files, fp)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	b, err := NewGiteeBackend(GiteeConfig{
		APIBase: srv.URL,
		Repo:    "https://gitee.com/alice/vault",
		Prefix:  DefaultSyncFolderName,
		Token:   "gt_secret",
	}, srv.Client())
	if err != nil {
		t.Fatalf("NewGiteeBackend: %v", err)
	}
	b.retryBaseDelay = time.Millisecond
	ctx := context.Background()

	if err := b.Check(ctx); err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if postCount != 0 || putCount != 0 {
		t.Fatalf("Check must not write commits")
	}

	if _, err := b.Get(ctx, VaultHeaderKey); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for HTTP 200 [], got %v", err)
	}
	if empty, err := b.List(ctx, "accounts"); err != nil || len(empty) != 0 {
		t.Fatalf("expected empty list on fresh repo, err=%v list=%+v", err, empty)
	}

	// 首次新建走 POST（且经历一次 429 自动退避重试）
	if err := b.Put(ctx, VaultHeaderKey, []byte(`{"format_version":1}`)); err != nil {
		t.Fatalf("Put create failed: %v", err)
	}
	if postCount != 1 || putCount != 0 {
		t.Fatalf("expected 1 POST and 0 PUT, got post=%d put=%d", postCount, putCount)
	}

	// 故意篡改本地 SHA 缓存，验证更新走 PUT 并能在 409 冲突后自动刷新 SHA 重试成功
	b.mu.Lock()
	b.shaCache[DefaultSyncFolderName+"/"+VaultHeaderKey] = "stale-sha"
	b.mu.Unlock()
	if err := b.Put(ctx, VaultHeaderKey, []byte(`{"format_version":2}`)); err != nil {
		t.Fatalf("Put update with stale sha failed: %v", err)
	}
	if putCount != 1 {
		t.Fatalf("expected 1 PUT after retry, got %d", putCount)
	}

	// 串行 PutBatch 写入 3 个文件
	if err := b.PutBatch(ctx, map[string][]byte{
		"accounts/acc_1.json": []byte(`{"email":"a@example.com"}`),
		"accounts/acc_2.json": []byte(`{"email":"b@example.com"}`),
		"byok/config.json":    []byte(`{"providers":[]}`),
	}, "sync: test batch"); err != nil {
		t.Fatalf("PutBatch failed: %v", err)
	}

	objs, err := b.List(ctx, "accounts")
	if err != nil || len(objs) != 2 {
		t.Fatalf("List accounts failed: err=%v objs=%+v", err, objs)
	}
	got, err := b.Get(ctx, "byok/config.json")
	if err != nil || string(got) != `{"providers":[]}` {
		t.Fatalf("Get byok failed: err=%v got=%q", err, string(got))
	}
	if err := b.Delete(ctx, "accounts/acc_1.json"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if err := b.Delete(ctx, "accounts/acc_1.json"); err != nil {
		t.Fatalf("idempotent Delete failed: %v", err)
	}
}

func TestGiteeBackend_EmptyRepoMissingBranchFriendlyError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/alice/empty":
			_, _ = io.WriteString(w, `{"private":true,"default_branch":"master","permission":{"push":true}}`)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/repos/alice/empty/contents/"):
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `[]`)
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/repos/alice/empty/contents/"):
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"message":"Branch master does not exist"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	b, err := NewGiteeBackend(GiteeConfig{APIBase: srv.URL, Repo: "alice/empty", Token: "gt_test"}, srv.Client())
	if err != nil {
		t.Fatalf("NewGiteeBackend: %v", err)
	}
	err = b.Put(context.Background(), VaultHeaderKey, []byte(`{}`))
	if err == nil || !strings.Contains(err.Error(), "初始化 README") {
		t.Fatalf("expected friendly empty-repo error, got %v", err)
	}
}

func TestNormalizeTargetConfig_GiteeAndFactory(t *testing.T) {
	cfg := NormalizeTargetConfig(model.SyncTargetConfig{
		Backend: model.SyncBackendGitee,
		Repo:    "https://gitee.com/alice/my-vault.git",
	})
	if cfg.Repo != "alice/my-vault" {
		t.Fatalf("expected normalized repo alice/my-vault, got %q", cfg.Repo)
	}
	if cfg.Prefix != DefaultSyncFolderName {
		t.Fatalf("expected default prefix %q, got %q", DefaultSyncFolderName, cfg.Prefix)
	}
	if !isTargetConfigured(cfg) {
		t.Fatalf("expected Gitee target to be marked configured")
	}
	backend, err := NewBackend(cfg, "gt_token", &http.Client{})
	if err != nil {
		t.Fatalf("NewBackend gitee failed: %v", err)
	}
	if _, ok := backend.(*GiteeBackend); !ok {
		t.Fatalf("expected *GiteeBackend, got %T", backend)
	}
}
