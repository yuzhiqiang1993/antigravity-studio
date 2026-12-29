package syncvault

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
)

type githubTreeRequest struct {
	BaseTree string              `json:"base_tree"`
	Tree     []map[string]string `json:"tree"`
}

type githubCommitRequest struct {
	Message string   `json:"message"`
	Parents []string `json:"parents"`
	Tree    string   `json:"tree"`
}

type githubRefUpdate struct {
	Force bool   `json:"force"`
	SHA   string `json:"sha"`
}

// PutBatch 使用 Git Data API 将多个分片合并为单条原子 Commit，避免高频刷屏与 409 冲突。
func (b *GitHubBackend) PutBatch(ctx context.Context, files map[string][]byte, message string) error {
	if len(files) == 0 {
		return nil
	}
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	branch, err := b.verifyRepo(ctx, false)
	if err != nil {
		return err
	}
	if strings.TrimSpace(message) == "" {
		message = "sync: Antigravity Studio encrypted backup"
	}

	resolved := make(map[string][]byte, len(files))
	keys := make([]string, 0, len(files))
	for k, v := range files {
		full, err := prefixedObjectKey(b.prefix, k)
		if err != nil {
			return err
		}
		resolved[full] = v
		keys = append(keys, full)
	}
	slices.Sort(keys)

	parentSHA, baseTreeSHA, emptyRepo, err := b.resolveBranchHeadLocked(ctx, branch)
	if err != nil {
		return err
	}
	if emptyRepo {
		// 全新空仓库需先用 Contents API 建首个提交，再将剩余文件合为一次提交。
		first := keys[0]
		if err := b.putSingleLocked(ctx, first, branch, resolved[first], message); err != nil {
			return err
		}
		if len(keys) == 1 {
			return nil
		}
		keys = keys[1:]
		parentSHA, baseTreeSHA, _, err = b.resolveBranchHeadLocked(ctx, branch)
		if err != nil {
			return err
		}
	}

	blobSHAs, err := b.createBlobs(ctx, keys, resolved)
	if err != nil {
		return err
	}
	newTreeSHA, err := b.createTree(ctx, baseTreeSHA, keys, blobSHAs)
	if err != nil {
		return err
	}
	newCommitSHA, err := b.createCommit(ctx, message, newTreeSHA, parentSHA)
	if err != nil {
		return err
	}
	if err := b.updateBranchRef(ctx, branch, newCommitSHA); err != nil {
		return err
	}
	b.mu.Lock()
	for full, sha := range blobSHAs {
		b.shaCache[full] = sha
	}
	b.mu.Unlock()
	return nil
}

func (b *GitHubBackend) resolveBranchHeadLocked(ctx context.Context, branch string) (commitSHA, treeSHA string, emptyRepo bool, err error) {
	refURL := b.repoURL("/git/ref/heads/" + encodeGitHubPath(branch))
	resp, data, err := b.doAPI(ctx, http.MethodGet, refURL, "", nil)
	if err != nil {
		return "", "", false, fmt.Errorf("读取 GitHub 分支引用失败: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusConflict {
		return "", "", true, nil
	}
	if resp.StatusCode >= 400 {
		return "", "", false, fmt.Errorf("读取 GitHub 分支失败（HTTP %d）：%s", resp.StatusCode, extractGitHubError(data))
	}
	var refResp struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	if err := json.Unmarshal(data, &refResp); err != nil || refResp.Object.SHA == "" {
		return "", "", false, errors.New("解析 GitHub 分支 HEAD 失败")
	}

	commitURL := b.repoURL("/git/commits/" + url.PathEscape(refResp.Object.SHA))
	cResp, cData, err := b.doAPI(ctx, http.MethodGet, commitURL, "", nil)
	if err != nil {
		return "", "", false, err
	}
	if cResp.StatusCode >= 400 {
		return "", "", false, fmt.Errorf("读取 GitHub 提交失败（HTTP %d）：%s", cResp.StatusCode, extractGitHubError(cData))
	}
	var commitResp struct {
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	}
	if err := json.Unmarshal(cData, &commitResp); err != nil || commitResp.Tree.SHA == "" {
		return "", "", false, errors.New("解析 GitHub 提交树失败")
	}
	return refResp.Object.SHA, commitResp.Tree.SHA, false, nil
}

func (b *GitHubBackend) createBlobs(ctx context.Context, paths []string, files map[string][]byte) (map[string]string, error) {
	out := make(map[string]string, len(paths))
	var mu sync.Mutex
	err := runBounded(ctx, remoteMaxConcurrency, paths, func(ctx context.Context, fullPath string) error {
		resp, data, err := writeGitHubJSON(b, ctx, http.MethodPost, b.repoURL("/git/blobs"), map[string]string{
			"content":  base64.StdEncoding.EncodeToString(files[fullPath]),
			"encoding": "base64",
		})
		sha, err := githubObjectSHA("Blob", resp, data, err)
		if err != nil {
			return err
		}
		mu.Lock()
		out[fullPath] = sha
		mu.Unlock()
		return nil
	})
	return out, err
}

func (b *GitHubBackend) createTree(ctx context.Context, baseTreeSHA string, paths []string, blobSHAs map[string]string) (string, error) {
	entries := make([]map[string]string, 0, len(paths))
	for _, fullPath := range paths {
		entries = append(entries, map[string]string{
			"path": fullPath,
			"mode": "100644",
			"type": "blob",
			"sha":  blobSHAs[fullPath],
		})
	}
	resp, data, err := writeGitHubJSON(b, ctx, http.MethodPost, b.repoURL("/git/trees"), githubTreeRequest{BaseTree: baseTreeSHA, Tree: entries})
	return githubObjectSHA("Tree", resp, data, err)
}

func (b *GitHubBackend) createCommit(ctx context.Context, message, treeSHA, parentSHA string) (string, error) {
	resp, data, err := writeGitHubJSON(b, ctx, http.MethodPost, b.repoURL("/git/commits"), githubCommitRequest{Message: message, Parents: []string{parentSHA}, Tree: treeSHA})
	return githubObjectSHA("Commit", resp, data, err)
}

func githubObjectSHA(kind string, resp *http.Response, data []byte, err error) (string, error) {
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("创建 GitHub %s 失败（HTTP %d）：%s", kind, resp.StatusCode, extractGitHubError(data))
	}
	var result struct {
		SHA string `json:"sha"`
	}
	if json.Unmarshal(data, &result) != nil || result.SHA == "" {
		return "", fmt.Errorf("解析 GitHub %s SHA 失败", kind)
	}
	return result.SHA, nil
}

func (b *GitHubBackend) updateBranchRef(ctx context.Context, branch, commitSHA string) error {
	refURL := b.repoURL("/git/refs/heads/" + encodeGitHubPath(branch))
	resp, data, err := writeGitHubJSON(b, ctx, http.MethodPatch, refURL, githubRefUpdate{SHA: commitSHA})
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("更新 GitHub 分支指针失败（HTTP %d）：%s", resp.StatusCode, extractGitHubError(data))
	}
	return nil
}
