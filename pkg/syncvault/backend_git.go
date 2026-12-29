package syncvault

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// Git 仓库的请求、路径和状态管理相同。权限、分支回退、写入及重试语义由各后端决定。
type gitRepository struct {
	apiBase string
	owner   string
	repo    string
	prefix  string
	token   string
	client  *http.Client

	mu       sync.Mutex
	writeMu  sync.Mutex
	branch   string
	verified bool
	shaCache map[string]string
}

func normalizeGitRepo(raw, host string) (owner, repo string, ok bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimSuffix(s, "/")
	s = strings.TrimSuffix(s, ".git")
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		parsed, err := url.Parse(s)
		if err != nil {
			return "", "", false
		}
		h := strings.ToLower(parsed.Hostname())
		if h != "" && host != "" && h != host && h != "www."+host {
			return "", "", false
		}
		s = strings.Trim(parsed.Path, "/")
	} else if strings.HasPrefix(s, "git@"+host+":") {
		s = strings.TrimPrefix(s, "git@"+host+":")
	} else {
		s = strings.TrimPrefix(s, "www."+host+"/")
		s = strings.TrimPrefix(s, host+"/")
	}
	parts := strings.Split(strings.Trim(s, "/"), "/")
	if len(parts) < 2 {
		return "", "", false
	}
	owner = strings.TrimSpace(parts[0])
	repo = strings.TrimSpace(parts[1])
	if owner == "" || repo == "" || strings.ContainsAny(owner+repo, " \t\r\n?#") {
		return "", "", false
	}
	return owner, repo, true
}

func (b *gitRepository) stripPrefix(full string) string {
	trimmed := strings.TrimPrefix(full, "/")
	if b.prefix == "" {
		return trimmed
	}
	return strings.TrimPrefix(trimmed, b.prefix+"/")
}

func (b *gitRepository) repoURL(suffix string) string {
	return fmt.Sprintf("%s/repos/%s/%s%s", b.apiBase, url.PathEscape(b.owner), url.PathEscape(b.repo), suffix)
}

func (b *gitRepository) request(ctx context.Context, method, targetURL, accept, apiVersion string, body []byte) (*http.Response, []byte, error) {
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set(model.HeaderAccept, accept)
	req.Header.Set(model.HeaderAuthorization, model.BearerPrefix+b.token)
	if apiVersion != "" {
		req.Header.Set("X-GitHub-Api-Version", apiVersion)
	}
	req.Header.Set(model.HeaderUserAgent, "Antigravity-Studio-Sync")
	if body != nil {
		req.Header.Set(model.HeaderContentType, model.ContentTypeJSONUTF8)
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	data, readErr := readBoundedBody(resp.Body, maxRemoteBody, "Git 远端响应")
	return resp, data, readErr
}

func (b *gitRepository) cachedSHA(fullPath string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.shaCache[fullPath]
}

type githubTreeEntry struct {
	Path string `json:"path"`
	Type string `json:"type"`
	SHA  string `json:"sha"`
	Size int64  `json:"size"`
}
type githubTreeResp struct {
	Tree []githubTreeEntry `json:"tree"`
}

func (b *gitRepository) listTree(tree githubTreeResp, cleanPref string) []RemoteObject {
	fullPref := strings.Trim(b.prefix+"/"+cleanPref, "/")
	var out []RemoteObject
	b.mu.Lock()
	for _, entry := range tree.Tree {
		if entry.Type != "blob" {
			continue
		}
		b.shaCache[entry.Path] = entry.SHA
		if fullPref != "" && !strings.HasPrefix(entry.Path, fullPref+"/") {
			continue
		}
		if rel := b.stripPrefix(entry.Path); rel != "" && !strings.HasSuffix(rel, ".tmp") {
			out = append(out, RemoteObject{Key: rel, Size: entry.Size, ETag: entry.SHA})
		}
	}
	b.mu.Unlock()
	return out
}
