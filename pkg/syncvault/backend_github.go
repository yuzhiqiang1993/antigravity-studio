package syncvault

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	defaultGitHubAPIBase = "https://api.github.com"
	githubAPIVersion     = "2022-11-28"
)

// GitHubConfig 定义 GitHub 私有仓库同步连接参数。
type GitHubConfig struct {
	APIBase string
	Repo    string // owner/repo 或完整 GitHub 仓库链接
	Branch  string // 留空自动取仓库 default_branch
	Prefix  string // 仓库内子目录前缀（可选）
	Token   string // Fine-grained 或 Classic PAT
}

// GitHubBackend 基于 Go 标准库实现零依赖 GitHub REST & Git Data API 后端。
// 强制要求目标仓库为 Private 且具备写权限，批量同步自动合并为单条原子 Commit。
type GitHubBackend struct {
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

// NormalizeGitHubRepo 将 owner/repo 或完整 GitHub URL 规范化为 owner/repo。
func NormalizeGitHubRepo(raw string) (owner, repo string, ok bool) {
	return normalizeGitRepo(raw, "github.com")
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

// NewGitHubBackend 构造 GitHub 私有仓库后端。
func NewGitHubBackend(cfg GitHubConfig, httpClient *http.Client) (*GitHubBackend, error) {
	owner, repo, ok := NormalizeGitHubRepo(cfg.Repo)
	if !ok {
		return nil, errors.New("请填写有效的 GitHub 仓库名（格式：owner/repo）")
	}
	token := strings.TrimSpace(cfg.Token)
	if token == "" {
		return nil, errors.New("请填写 GitHub Personal Access Token")
	}
	apiBase := strings.TrimRight(strings.TrimSpace(cfg.APIBase), "/")
	if apiBase == "" {
		apiBase = defaultGitHubAPIBase
	}
	parsed, err := url.Parse(apiBase)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("无效的 GitHub API 地址: %q", cfg.APIBase)
	}
	prefix, err := cleanPrefix(cfg.Prefix)
	if err != nil {
		return nil, fmt.Errorf("无效的仓库目录前缀: %w", err)
	}
	if httpClient == nil {
		return nil, fmt.Errorf("未配置同步存储客户端")
	}
	return &GitHubBackend{
		apiBase:  apiBase,
		owner:    owner,
		repo:     repo,
		branch:   strings.TrimSpace(cfg.Branch),
		prefix:   prefix,
		token:    token,
		client:   httpClient,
		shaCache: make(map[string]string),
	}, nil
}

func (b *GitHubBackend) stripPrefix(full string) string {
	trimmed := strings.TrimPrefix(full, "/")
	if b.prefix == "" {
		return trimmed
	}
	return strings.TrimPrefix(trimmed, b.prefix+"/")
}

func (b *GitHubBackend) repoURL(suffix string) string {
	return fmt.Sprintf("%s/repos/%s/%s%s", b.apiBase, url.PathEscape(b.owner), url.PathEscape(b.repo), suffix)
}

func writeGitHubJSON[T map[string]string | githubTreeRequest | githubCommitRequest | githubRefUpdate](b *GitHubBackend, ctx context.Context, method, targetURL string, payload T) (*http.Response, []byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, nil, err
	}
	return b.doAPI(ctx, method, targetURL, "", body)
}

func (b *GitHubBackend) doAPI(ctx context.Context, method, targetURL, accept string, body []byte) (*http.Response, []byte, error) {
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		return nil, nil, err
	}
	if accept == "" {
		accept = "application/vnd.github+json"
	}
	req.Header.Set(model.HeaderAccept, accept)
	req.Header.Set(model.HeaderAuthorization, model.BearerPrefix+b.token)
	req.Header.Set("X-GitHub-Api-Version", githubAPIVersion)
	req.Header.Set(model.HeaderUserAgent, "Antigravity-Studio-Sync")
	if body != nil {
		req.Header.Set(model.HeaderContentType, model.ContentTypeJSONUTF8)
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxRemoteBody))
	return resp, data, readErr
}

type githubRepoMeta struct {
	Private       bool   `json:"private"`
	DefaultBranch string `json:"default_branch"`
	Permissions   *struct {
		Push bool `json:"push"`
	} `json:"permissions,omitempty"`
}

func (b *GitHubBackend) verifyRepo(ctx context.Context, force bool) (string, error) {
	b.mu.Lock()
	if b.verified && !force && b.branch != "" {
		branch := b.branch
		b.mu.Unlock()
		return branch, nil
	}
	b.mu.Unlock()

	resp, data, err := b.doAPI(ctx, http.MethodGet, b.repoURL(""), "", nil)
	if err != nil {
		return "", fmt.Errorf("连接 GitHub 失败: %w", err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return "", errors.New("GitHub Token 无效或已过期，请检查 Personal Access Token")
	}
	if resp.StatusCode == http.StatusForbidden {
		return "", fmt.Errorf("GitHub 拒绝访问（HTTP 403）：%s", extractGitHubError(data))
	}
	if resp.StatusCode == http.StatusNotFound {
		return "", fmt.Errorf("未找到仓库 %s/%s，请检查仓库名或确认 Token 已授权该仓库", b.owner, b.repo)
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("校验 GitHub 仓库失败（HTTP %d）：%s", resp.StatusCode, extractGitHubError(data))
	}
	var meta githubRepoMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return "", fmt.Errorf("解析 GitHub 仓库信息失败: %w", err)
	}
	if !meta.Private {
		return "", fmt.Errorf("出于安全保护，拒绝同步到公开仓库（%s/%s），请先将其改为 Private 私有仓库", b.owner, b.repo)
	}
	if meta.Permissions != nil && !meta.Permissions.Push {
		return "", errors.New("当前 GitHub Token 缺少写入权限，请为该私有仓库勾选 Contents: Read and write")
	}

	b.mu.Lock()
	if b.branch == "" {
		b.branch = strings.TrimSpace(meta.DefaultBranch)
		if b.branch == "" {
			b.branch = "main"
		}
	}
	b.verified = true
	branch := b.branch
	b.mu.Unlock()
	return branch, nil
}

// Check 通过只读仓库接口校验连通性、私有仓库限制与写入权限，不产生任何测试 Commit。
func (b *GitHubBackend) Check(ctx context.Context) error {
	_, err := b.verifyRepo(ctx, true)
	return err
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

// List 通过单次 recursive Git Tree 请求列举目标前缀下的全部加密对象。
func (b *GitHubBackend) List(ctx context.Context, prefix string) ([]RemoteObject, error) {
	branch, err := b.verifyRepo(ctx, false)
	if err != nil {
		return nil, err
	}
	cleanPref, err := cleanPrefix(prefix)
	if err != nil {
		return nil, err
	}
	targetURL := b.repoURL("/git/trees/" + url.PathEscape(branch) + "?recursive=1")
	resp, data, err := b.doAPI(ctx, http.MethodGet, targetURL, "", nil)
	if err != nil {
		return nil, fmt.Errorf("列举 GitHub 仓库文件失败: %w", err)
	}
	// 全新空仓库会返回 404 或 409 (Git Repository is empty)，按空集合处理。
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusConflict {
		return []RemoteObject{}, nil
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("列举 GitHub 文件树失败（HTTP %d）：%s", resp.StatusCode, extractGitHubError(data))
	}
	var tree githubTreeResp
	if err := json.Unmarshal(data, &tree); err != nil {
		return nil, fmt.Errorf("解析 GitHub 文件树失败: %w", err)
	}

	fullPref := b.prefix
	if cleanPref != "" {
		if fullPref != "" {
			fullPref += "/" + cleanPref
		} else {
			fullPref = cleanPref
		}
	}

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
		rel := b.stripPrefix(entry.Path)
		if rel == "" || strings.HasSuffix(rel, ".tmp") {
			continue
		}
		out = append(out, RemoteObject{
			Key:  rel,
			Size: entry.Size,
			ETag: entry.SHA,
		})
	}
	b.mu.Unlock()
	return out, nil
}

type githubContentMeta struct {
	SHA  string `json:"sha"`
	Size int64  `json:"size"`
}

func (b *GitHubBackend) fetchContentMeta(ctx context.Context, fullPath, branch string) (*githubContentMeta, error) {
	targetURL := b.repoURL("/contents/" + encodeGitHubPath(fullPath) + "?ref=" + url.QueryEscape(branch))
	resp, data, err := b.doAPI(ctx, http.MethodGet, targetURL, "", nil)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("读取 GitHub 对象信息失败（HTTP %d）：%s", resp.StatusCode, extractGitHubError(data))
	}
	var meta githubContentMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, err
	}
	b.mu.Lock()
	b.shaCache[fullPath] = meta.SHA
	b.mu.Unlock()
	return &meta, nil
}

// Get 通过 raw media type 直接下载原始密文字节（免 base64 编码开销）。
func (b *GitHubBackend) Get(ctx context.Context, key string) ([]byte, error) {
	branch, err := b.verifyRepo(ctx, false)
	if err != nil {
		return nil, err
	}
	full, err := prefixedObjectKey(b.prefix, key)
	if err != nil {
		return nil, err
	}
	targetURL := b.repoURL("/contents/" + encodeGitHubPath(full) + "?ref=" + url.QueryEscape(branch))
	resp, data, err := b.doAPI(ctx, http.MethodGet, targetURL, "application/vnd.github.raw+json", nil)
	if err != nil {
		return nil, fmt.Errorf("下载 GitHub 对象失败: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("下载 GitHub 对象失败（HTTP %d）：%s", resp.StatusCode, extractGitHubError(data))
	}
	return data, nil
}

// Put 串行写入单个文件（适用于初始化 vault.json 或在线更换加密口令），遇 409 自动刷新 SHA 重试一次。
func (b *GitHubBackend) Put(ctx context.Context, key string, data []byte) error {
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	branch, err := b.verifyRepo(ctx, false)
	if err != nil {
		return err
	}
	full, err := prefixedObjectKey(b.prefix, key)
	if err != nil {
		return err
	}
	return b.putSingleLocked(ctx, full, branch, data, "sync: update "+key)
}

func (b *GitHubBackend) putSingleLocked(ctx context.Context, fullPath, branch string, data []byte, message string) error {
	for attempt := 0; attempt < 2; attempt++ {
		sha := b.cachedOrRemoteSHA(ctx, fullPath, branch, attempt > 0)
		payload := map[string]string{
			"message": message,
			"content": base64.StdEncoding.EncodeToString(data),
			"branch":  branch,
		}
		if sha != "" {
			payload["sha"] = sha
		}
		targetURL := b.repoURL("/contents/" + encodeGitHubPath(fullPath))
		resp, respBody, err := writeGitHubJSON(b, ctx, http.MethodPut, targetURL, payload)
		if err != nil {
			return fmt.Errorf("提交到 GitHub 失败: %w", err)
		}
		if resp.StatusCode == http.StatusConflict && attempt == 0 {
			continue
		}
		if resp.StatusCode >= 400 {
			return fmt.Errorf("写入 GitHub 仓库失败（HTTP %d）：%s", resp.StatusCode, extractGitHubError(respBody))
		}
		var result struct {
			Content struct {
				SHA string `json:"sha"`
			} `json:"content"`
		}
		if json.Unmarshal(respBody, &result) == nil && result.Content.SHA != "" {
			b.mu.Lock()
			b.shaCache[fullPath] = result.Content.SHA
			b.mu.Unlock()
		}
		return nil
	}
	return errors.New("GitHub 分支发生并发写入冲突，请稍后重试")
}

// Delete 删除仓库内指定文件（404 视为成功）。
func (b *GitHubBackend) Delete(ctx context.Context, key string) error {
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	branch, err := b.verifyRepo(ctx, false)
	if err != nil {
		return err
	}
	full, err := prefixedObjectKey(b.prefix, key)
	if err != nil {
		return err
	}
	sha := b.cachedOrRemoteSHA(ctx, full, branch, true)
	if sha == "" {
		return nil
	}
	targetURL := b.repoURL("/contents/" + encodeGitHubPath(full))
	resp, data, err := writeGitHubJSON(b, ctx, http.MethodDelete, targetURL, map[string]string{
		"message": "sync: remove " + key,
		"sha":     sha,
		"branch":  branch,
	})
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		b.mu.Lock()
		delete(b.shaCache, full)
		b.mu.Unlock()
		return nil
	}
	return fmt.Errorf("删除 GitHub 文件失败（HTTP %d）：%s", resp.StatusCode, extractGitHubError(data))
}

func (b *GitHubBackend) cachedOrRemoteSHA(ctx context.Context, fullPath, branch string, refresh bool) string {
	if !refresh {
		b.mu.Lock()
		cached := b.shaCache[fullPath]
		b.mu.Unlock()
		if cached != "" {
			return cached
		}
	}
	meta, err := b.fetchContentMeta(ctx, fullPath, branch)
	if err != nil || meta == nil {
		return ""
	}
	return meta.SHA
}

func encodeGitHubPath(raw string) string {
	segs := strings.Split(strings.TrimPrefix(raw, "/"), "/")
	for i, seg := range segs {
		segs[i] = url.PathEscape(seg)
	}
	return strings.Join(segs, "/")
}

func extractGitHubError(raw []byte) string {
	var ghErr struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &ghErr) == nil && strings.TrimSpace(ghErr.Message) != "" {
		return ghErr.Message
	}
	return strings.TrimSpace(string(raw))
}
