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
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	defaultGiteeAPIBase  = "https://gitee.com/api/v5"
	defaultGiteeRetryGap = 400 * time.Millisecond
)

// GiteeConfig 定义 Gitee 私有仓库同步连接参数。
type GiteeConfig struct {
	APIBase string
	Repo    string // owner/repo 或完整 Gitee 仓库链接
	Branch  string // 留空自动取仓库 default_branch（通常为 master）
	Prefix  string // 仓库内子目录前缀（可选）
	Token   string // Gitee 私人令牌（需勾选 projects 权限）
}

// GiteeBackend 基于 Go 标准库实现零依赖 Gitee Open API v5 后端。
// 强制要求目标仓库为私有且具备写权限；因 Gitee v5 不开放 Git Data 写接口，批量写入按序串行提交以避免分支冲突。
type GiteeBackend struct {
	apiBase        string
	owner          string
	repo           string
	prefix         string
	token          string
	client         *http.Client
	retryBaseDelay time.Duration

	mu       sync.Mutex
	writeMu  sync.Mutex
	branch   string
	verified bool
	shaCache map[string]string
}

// NormalizeGiteeRepo 将 owner/repo 或完整 Gitee URL 规范化为 owner/repo。
func NormalizeGiteeRepo(raw string) (owner, repo string, ok bool) {
	return normalizeGitRepo(raw, "gitee.com")
}

// NewGiteeBackend 构造 Gitee 私有仓库后端。
func NewGiteeBackend(cfg GiteeConfig, httpClient *http.Client) (*GiteeBackend, error) {
	owner, repo, ok := NormalizeGiteeRepo(cfg.Repo)
	if !ok {
		return nil, errors.New("请填写有效的 Gitee 仓库名（格式：owner/repo）")
	}
	token := strings.TrimSpace(cfg.Token)
	if token == "" {
		return nil, errors.New("请填写 Gitee 私人令牌（Access Token）")
	}
	apiBase := strings.TrimRight(strings.TrimSpace(cfg.APIBase), "/")
	if apiBase == "" {
		apiBase = defaultGiteeAPIBase
	}
	parsed, err := url.Parse(apiBase)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("无效的 Gitee API 地址: %q", cfg.APIBase)
	}
	prefix, err := cleanPrefix(cfg.Prefix)
	if err != nil {
		return nil, fmt.Errorf("无效的仓库目录前缀: %w", err)
	}
	if httpClient == nil {
		return nil, errors.New("未配置同步存储客户端")
	}
	return &GiteeBackend{
		apiBase:        apiBase,
		owner:          owner,
		repo:           repo,
		branch:         strings.TrimSpace(cfg.Branch),
		prefix:         prefix,
		token:          token,
		client:         httpClient,
		retryBaseDelay: defaultGiteeRetryGap,
		shaCache:       make(map[string]string),
	}, nil
}

func (b *GiteeBackend) stripPrefix(full string) string {
	trimmed := strings.TrimPrefix(full, "/")
	if b.prefix == "" {
		return trimmed
	}
	return strings.TrimPrefix(trimmed, b.prefix+"/")
}

func (b *GiteeBackend) repoURL(suffix string) string {
	return fmt.Sprintf("%s/repos/%s/%s%s", b.apiBase, url.PathEscape(b.owner), url.PathEscape(b.repo), suffix)
}

func (b *GiteeBackend) doAPI(ctx context.Context, method, targetURL string, body []byte) (*http.Response, []byte, error) {
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set(model.HeaderAccept, model.ContentTypeJSON)
	req.Header.Set(model.HeaderAuthorization, model.BearerPrefix+b.token)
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

func (b *GiteeBackend) writeJSON(ctx context.Context, method, targetURL string, payload map[string]string) (*http.Response, []byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, nil, err
	}
	return b.doAPI(ctx, method, targetURL, body)
}

type giteeRepoPermissions struct {
	Push bool `json:"push"`
}

type giteeRepoMeta struct {
	Private       bool                  `json:"private"`
	DefaultBranch string                `json:"default_branch"`
	Permission    *giteeRepoPermissions `json:"permission,omitempty"`
	Permissions   *giteeRepoPermissions `json:"permissions,omitempty"`
}

func (b *GiteeBackend) verifyRepo(ctx context.Context, force bool) (string, error) {
	b.mu.Lock()
	if b.verified && !force && b.branch != "" {
		branch := b.branch
		b.mu.Unlock()
		return branch, nil
	}
	b.mu.Unlock()

	resp, data, err := b.doAPI(ctx, http.MethodGet, b.repoURL(""), nil)
	if err != nil {
		return "", fmt.Errorf("连接 Gitee 失败: %w", err)
	}
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return "", errors.New("Gitee 私人令牌无效或已过期，请检查 Access Token")
	case http.StatusForbidden:
		return "", fmt.Errorf("Gitee 拒绝访问（HTTP 403）：%s", extractGitHubError(data))
	case http.StatusNotFound:
		return "", fmt.Errorf("未找到 Gitee 仓库 %s/%s，请检查仓库名或确认私人令牌已勾选 projects 权限", b.owner, b.repo)
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("校验 Gitee 仓库失败（HTTP %d）：%s", resp.StatusCode, extractGitHubError(data))
	}
	var meta giteeRepoMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return "", fmt.Errorf("解析 Gitee 仓库信息失败: %w", err)
	}
	if !meta.Private {
		return "", fmt.Errorf("出于安全保护，拒绝同步到公开仓库（%s/%s），请先将其改为私有仓库", b.owner, b.repo)
	}
	perm := meta.Permission
	if perm == nil {
		perm = meta.Permissions
	}
	if perm != nil && !perm.Push {
		return "", errors.New("当前 Gitee 私人令牌缺少写入权限，请勾选 projects 权限并确认对该私有仓库具备推送权限")
	}

	b.mu.Lock()
	if b.branch == "" {
		if b.branch = strings.TrimSpace(meta.DefaultBranch); b.branch == "" {
			b.branch = "master"
		}
	}
	b.verified = true
	branch := b.branch
	b.mu.Unlock()
	return branch, nil
}

// Check 通过只读仓库接口校验连通性、私有仓库限制与写入权限，不产生任何测试 Commit。
func (b *GiteeBackend) Check(ctx context.Context) error {
	_, err := b.verifyRepo(ctx, true)
	return err
}

// List 通过只读 recursive Git Tree 接口列举目标前缀下的全部对象并刷新路径 SHA 缓存。
func (b *GiteeBackend) List(ctx context.Context, prefix string) ([]RemoteObject, error) {
	branch, err := b.verifyRepo(ctx, false)
	if err != nil {
		return nil, err
	}
	cleanPref, err := cleanPrefix(prefix)
	if err != nil {
		return nil, err
	}
	targetURL := b.repoURL("/git/trees/" + url.PathEscape(branch) + "?recursive=1")
	resp, data, err := b.doAPI(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, fmt.Errorf("列举 Gitee 仓库文件失败: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusConflict ||
		(resp.StatusCode >= 200 && resp.StatusCode < 300 && isGiteeEmptyJSON(data)) ||
		(resp.StatusCode == http.StatusBadRequest && isGiteeMissingBranchError(extractGitHubError(data))) {
		return []RemoteObject{}, nil
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("列举 Gitee 文件树失败（HTTP %d）：%s", resp.StatusCode, extractGitHubError(data))
	}
	var tree githubTreeResp
	if err := json.Unmarshal(data, &tree); err != nil {
		return nil, fmt.Errorf("解析 Gitee 文件树失败: %w", err)
	}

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
	return out, nil
}

type giteeContentResp struct {
	Type     string `json:"type"`
	Encoding string `json:"encoding"`
	Size     int64  `json:"size"`
	SHA      string `json:"sha"`
	Content  string `json:"content"`
}

func (b *GiteeBackend) fetchContent(ctx context.Context, fullPath, branch string) (*giteeContentResp, error) {
	targetURL := b.repoURL("/contents/" + encodeGitHubPath(fullPath) + "?ref=" + url.QueryEscape(branch))
	resp, data, err := b.doAPI(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300 && isGiteeEmptyJSON(data)) {
		return nil, ErrNotFound
	}
	if resp.StatusCode >= 400 {
		if isGiteeMissingBranchError(extractGitHubError(data)) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("读取 Gitee 对象失败（HTTP %d）：%s", resp.StatusCode, extractGitHubError(data))
	}
	var item giteeContentResp
	if err := json.Unmarshal(data, &item); err != nil {
		return nil, fmt.Errorf("解析 Gitee 对象响应失败: %w", err)
	}
	if item.Type == "" && item.SHA == "" {
		return nil, ErrNotFound
	}
	if item.SHA != "" {
		b.mu.Lock()
		b.shaCache[fullPath] = item.SHA
		b.mu.Unlock()
	}
	return &item, nil
}

// Get 读取远端对象并完成 Base64 解码；对 Gitee 常见的 HTTP 200 空数组响应映射为 ErrNotFound。
func (b *GiteeBackend) Get(ctx context.Context, key string) ([]byte, error) {
	branch, err := b.verifyRepo(ctx, false)
	if err != nil {
		return nil, err
	}
	full, err := prefixedObjectKey(b.prefix, key)
	if err != nil {
		return nil, err
	}
	item, err := b.fetchContent(ctx, full, branch)
	if err != nil {
		return nil, err
	}
	if item.Type == "dir" {
		return nil, ErrNotFound
	}
	return decodeGiteeContent(item.Content, item.Encoding)
}

// Put 串行写入单个文件，按远端是否存在自动区分 POST（新建）与 PUT（更新）。
func (b *GiteeBackend) Put(ctx context.Context, key string, data []byte) error {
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

// PutBatch 按稳定顺序串行提交多个分片，避免并发写同一分支触发冲突。
func (b *GiteeBackend) PutBatch(ctx context.Context, files map[string][]byte, message string) error {
	if len(files) == 0 {
		return nil
	}
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	branch, err := b.verifyRepo(ctx, false)
	if err != nil {
		return err
	}
	baseMsg := strings.TrimSpace(message)
	if baseMsg == "" {
		baseMsg = "sync: Antigravity Studio"
	}
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for i, key := range keys {
		full, err := prefixedObjectKey(b.prefix, key)
		if err != nil {
			return err
		}
		commitMsg := baseMsg
		if len(keys) > 1 {
			commitMsg = fmt.Sprintf("%s [%d/%d] %s", baseMsg, i+1, len(keys), key)
		}
		if err := b.putSingleLocked(ctx, full, branch, files[key], commitMsg); err != nil {
			return fmt.Errorf("上传同步分片 (%s) 失败: %w", key, err)
		}
	}
	return nil
}

func (b *GiteeBackend) putSingleLocked(ctx context.Context, fullPath, branch string, data []byte, message string) error {
	encoded := base64.StdEncoding.EncodeToString(data)
	targetURL := b.repoURL("/contents/" + encodeGitHubPath(fullPath))
	sha := b.cachedOrRemoteSHA(ctx, fullPath, branch, false)

	for attempt := 0; attempt < 3; attempt++ {
		method := http.MethodPost
		payload := map[string]string{"message": message, "content": encoded, "branch": branch}
		if sha != "" {
			method = http.MethodPut
			payload["sha"] = sha
		}
		resp, respBody, err := b.writeJSON(ctx, method, targetURL, payload)
		if err != nil {
			return fmt.Errorf("提交到 Gitee 失败: %w", err)
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			b.cacheCommitSHA(fullPath, respBody)
			return nil
		}

		errText := extractGitHubError(respBody)
		if isGiteeMissingBranchError(errText) {
			return fmt.Errorf("Gitee 仓库分支 %q 不存在或仓库尚未初始化，请先在 Gitee 仓库中初始化 README 后重试", branch)
		}
		if attempt < 2 && (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 502 && resp.StatusCode <= 504) {
			if err := sleepWithContext(ctx, b.retryBaseDelay*time.Duration(attempt+1)); err != nil {
				return err
			}
			continue
		}
		if attempt < 2 && (resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusConflict || resp.StatusCode == http.StatusUnprocessableEntity) {
			if nextSHA := b.cachedOrRemoteSHA(ctx, fullPath, branch, true); nextSHA != sha {
				sha = nextSHA
				continue
			}
		}
		return fmt.Errorf("写入 Gitee 仓库失败（HTTP %d）：%s", resp.StatusCode, errText)
	}
	return errors.New("Gitee 分支发生并发写入冲突，请稍后重试")
}

// Delete 删除仓库内指定文件（文件不存在时视为成功）。
func (b *GiteeBackend) Delete(ctx context.Context, key string) error {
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
	q := url.Values{"sha": {sha}, "message": {"sync: remove " + key}, "branch": {branch}}
	resp, data, err := b.doAPI(ctx, http.MethodDelete, b.repoURL("/contents/"+encodeGitHubPath(full)+"?"+q.Encode()), nil)
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		b.mu.Lock()
		delete(b.shaCache, full)
		b.mu.Unlock()
		return nil
	}
	return fmt.Errorf("删除 Gitee 文件失败（HTTP %d）：%s", resp.StatusCode, extractGitHubError(data))
}

func (b *GiteeBackend) cachedOrRemoteSHA(ctx context.Context, fullPath, branch string, refresh bool) string {
	if !refresh {
		b.mu.Lock()
		cached := b.shaCache[fullPath]
		b.mu.Unlock()
		if cached != "" {
			return cached
		}
	}
	item, err := b.fetchContent(ctx, fullPath, branch)
	if err != nil || item == nil {
		b.mu.Lock()
		delete(b.shaCache, fullPath)
		b.mu.Unlock()
		return ""
	}
	return item.SHA
}

func (b *GiteeBackend) cacheCommitSHA(fullPath string, respBody []byte) {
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
}

func decodeGiteeContent(raw, encoding string) ([]byte, error) {
	if encoding != "" && !strings.EqualFold(encoding, "base64") {
		return []byte(raw), nil
	}
	cleaned := strings.NewReplacer("\n", "", "\r", "", " ", "").Replace(raw)
	if cleaned == "" {
		return []byte{}, nil
	}
	decoded, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(cleaned)
		if err != nil {
			return nil, fmt.Errorf("解码 Gitee 文件内容失败: %w", err)
		}
	}
	return decoded, nil
}

func isGiteeEmptyJSON(data []byte) bool {
	trimmed := strings.TrimSpace(string(data))
	return trimmed == "" || trimmed == "[]" || trimmed == "{}" || trimmed == "null"
}

func isGiteeMissingBranchError(msg string) bool {
	lower := strings.ToLower(strings.TrimSpace(msg))
	if lower == "" {
		return false
	}
	if strings.Contains(lower, "branch") &&
		(strings.Contains(lower, "does not exist") || strings.Contains(lower, "not found")) {
		return true
	}
	for _, needle := range []string{"tree is not found", "repository is empty", "分支不存在", "空仓库", "仓库为空"} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
