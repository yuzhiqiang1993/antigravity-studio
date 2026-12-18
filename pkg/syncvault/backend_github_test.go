package syncvault

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestNormalizeGitHubRepo(t *testing.T) {
	cases := []struct {
		in    string
		owner string
		repo  string
		ok    bool
	}{
		{"alice/sync-vault", "alice", "sync-vault", true},
		{"https://github.com/alice/sync-vault.git", "alice", "sync-vault", true},
		{"https://github.com/alice/sync-vault/", "alice", "sync-vault", true},
		{"git@github.com:alice/sync-vault.git", "alice", "sync-vault", true},
		{"invalid-only-one", "", "", false},
	}
	for _, tc := range cases {
		o, r, ok := NormalizeGitHubRepo(tc.in)
		if ok != tc.ok || o != tc.owner || r != tc.repo {
			t.Fatalf("NormalizeGitHubRepo(%q) = (%q,%q,%v), want (%q,%q,%v)", tc.in, o, r, ok, tc.owner, tc.repo, tc.ok)
		}
	}
}

func TestGitHubBackend_RejectsPublicAndReadOnly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/alice/public-repo":
			_ = json.NewEncoder(w).Encode(map[string]any{"private": false, "default_branch": "main", "permissions": map[string]bool{"push": true}})
		case "/repos/alice/ro-repo":
			_ = json.NewEncoder(w).Encode(map[string]any{"private": true, "default_branch": "main", "permissions": map[string]bool{"push": false}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	pub, err := NewGitHubBackend(GitHubConfig{APIBase: srv.URL, Repo: "alice/public-repo", Token: "ghp_test"}, srv.Client())
	if err != nil {
		t.Fatalf("NewGitHubBackend: %v", err)
	}
	if err := pub.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "公开仓库") {
		t.Fatalf("expected public repo rejection, got %v", err)
	}

	ro, err := NewGitHubBackend(GitHubConfig{APIBase: srv.URL, Repo: "alice/ro-repo", Token: "ghp_test"}, srv.Client())
	if err != nil {
		t.Fatalf("NewGitHubBackend ro: %v", err)
	}
	if err := ro.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "写入权限") {
		t.Fatalf("expected read-only rejection, got %v", err)
	}
}

func TestGitHubBackend_EmptyRepoBatchCommitAndCRUD(t *testing.T) {
	var mu sync.Mutex
	files := map[string][]byte{}
	blobs := map[string][]byte{}
	commitCount := 0
	headSHA := ""
	baseTreeSHA := ""

	hashOf := func(data []byte) string {
		sum := sha1.Sum(data)
		return hex.EncodeToString(sum[:])
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ghp_secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		p := r.URL.Path

		switch {
		case r.Method == http.MethodGet && p == "/repos/alice/vault":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"private":        true,
				"default_branch": "main",
				"permissions":    map[string]bool{"push": true},
			})
		case r.Method == http.MethodGet && p == "/repos/alice/vault/git/trees/main":
			if headSHA == "" {
				w.WriteHeader(http.StatusConflict)
				return
			}
			var tree []map[string]any
			for fp, data := range files {
				tree = append(tree, map[string]any{"path": fp, "type": "blob", "sha": hashOf(data), "size": len(data)})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"tree": tree})
		case r.Method == http.MethodGet && strings.HasPrefix(p, "/repos/alice/vault/contents/"):
			fp := strings.TrimPrefix(p, "/repos/alice/vault/contents/")
			data, ok := files[fp]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if strings.Contains(r.Header.Get("Accept"), "raw") {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(data)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"sha": hashOf(data), "size": len(data)})
		case r.Method == http.MethodPut && strings.HasPrefix(p, "/repos/alice/vault/contents/"):
			fp := strings.TrimPrefix(p, "/repos/alice/vault/contents/")
			var body struct {
				Content string `json:"content"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			raw, _ := base64.StdEncoding.DecodeString(body.Content)
			files[fp] = raw
			commitCount++
			headSHA = fmt.Sprintf("commit_%d", commitCount)
			baseTreeSHA = fmt.Sprintf("tree_%d", commitCount)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"content": map[string]string{"sha": hashOf(raw)}})
		case r.Method == http.MethodGet && p == "/repos/alice/vault/git/ref/heads/main":
			if headSHA == "" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": headSHA}})
		case r.Method == http.MethodGet && strings.HasPrefix(p, "/repos/alice/vault/git/commits/"):
			_ = json.NewEncoder(w).Encode(map[string]any{"tree": map[string]string{"sha": baseTreeSHA}})
		case r.Method == http.MethodPost && p == "/repos/alice/vault/git/blobs":
			var body struct {
				Content string `json:"content"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			raw, _ := base64.StdEncoding.DecodeString(body.Content)
			sha := hashOf(raw)
			blobs[sha] = raw
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": sha})
		case r.Method == http.MethodPost && p == "/repos/alice/vault/git/trees":
			var body struct {
				Tree []struct {
					Path string `json:"path"`
					SHA  string `json:"sha"`
				} `json:"tree"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			for _, item := range body.Tree {
				files[item.Path] = blobs[item.SHA]
			}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": fmt.Sprintf("tree_%d", commitCount+1)})
		case r.Method == http.MethodPost && p == "/repos/alice/vault/git/commits":
			commitCount++
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": fmt.Sprintf("commit_%d", commitCount)})
		case r.Method == http.MethodPatch && p == "/repos/alice/vault/git/refs/heads/main":
			var body struct {
				SHA string `json:"sha"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			headSHA = body.SHA
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodDelete && strings.HasPrefix(p, "/repos/alice/vault/contents/"):
			fp := strings.TrimPrefix(p, "/repos/alice/vault/contents/")
			delete(files, fp)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	b, err := NewGitHubBackend(GitHubConfig{
		APIBase: srv.URL,
		Repo:    "https://github.com/alice/vault",
		Prefix:  "antigravity-studio",
		Token:   "ghp_secret",
	}, srv.Client())
	if err != nil {
		t.Fatalf("NewGitHubBackend: %v", err)
	}
	ctx := context.Background()

	// Check 不应产生任何 commit
	if err := b.Check(ctx); err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if commitCount != 0 {
		t.Fatalf("Check must not create commits, got %d", commitCount)
	}

	// 空仓库 List 返回空集
	emptyList, err := b.List(ctx, "accounts")
	if err != nil || len(emptyList) != 0 {
		t.Fatalf("expected empty list on fresh repo, err=%v list=%+v", err, emptyList)
	}

	// 初始化 vault.json (commit 1)
	if err := b.Put(ctx, VaultHeaderKey, []byte(`{"format_version":1}`)); err != nil {
		t.Fatalf("Put vault.json failed: %v", err)
	}

	// 批量提交 3 个文件应只产生 1 条额外 commit (commit 2)
	err = b.PutBatch(ctx, map[string][]byte{
		"accounts/acc_1.enc": []byte("enc-1"),
		"accounts/acc_2.enc": []byte("enc-2"),
		"byok/config.enc":    []byte("enc-byok"),
	}, "sync: test batch")
	if err != nil {
		t.Fatalf("PutBatch failed: %v", err)
	}
	if commitCount != 2 {
		t.Fatalf("expected exactly 2 commits (init + 1 atomic batch), got %d", commitCount)
	}

	objs, err := b.List(ctx, "accounts")
	if err != nil || len(objs) != 2 {
		t.Fatalf("List accounts failed: err=%v objs=%+v", err, objs)
	}
	got, err := b.Get(ctx, "byok/config.enc")
	if err != nil || string(got) != "enc-byok" {
		t.Fatalf("Get byok failed: err=%v got=%q", err, string(got))
	}
	if err := b.Delete(ctx, "accounts/acc_1.enc"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
}
