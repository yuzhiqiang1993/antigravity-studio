package sessionrpc

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/statedb"
)

type sessionGitMetadata struct {
	repoName  string
	remoteURL string
	branch    string
}

func buildWorkspaceInfoBytes(workspaceURI string, dir string) []byte {
	codec := &statedb.ProtobufCodec{}
	result := make([]byte, 0, 128)
	result = append(result, codec.EncodeStringField(1, workspaceURI)...)
	result = append(result, codec.EncodeStringField(2, workspaceURI)...)

	git := resolveSessionGitMetadata(dir)
	if git != nil {
		gitBytes := make([]byte, 0, 96)
		if git.repoName != "" {
			gitBytes = append(gitBytes, codec.EncodeStringField(1, git.repoName)...)
		}
		if git.remoteURL != "" {
			gitBytes = append(gitBytes, codec.EncodeStringField(2, git.remoteURL)...)
		}
		if len(gitBytes) > 0 {
			result = append(result, codec.EncodeLengthDelimited(3, gitBytes)...)
		}
		if git.branch != "" {
			result = append(result, codec.EncodeStringField(4, git.branch)...)
		}
	}
	return result
}

func resolveSessionGitMetadata(dir string) *sessionGitMetadata {
	if dir == "" {
		return nil
	}
	gitPath := filepath.Join(dir, ".git")
	fi, err := os.Stat(gitPath)
	if err != nil {
		return nil
	}

	actualGitDir := gitPath
	if fi.Mode().IsRegular() {
		data, err := os.ReadFile(gitPath)
		if err != nil {
			return nil
		}
		line := strings.TrimSpace(string(data))
		if !strings.HasPrefix(strings.ToLower(line), "gitdir:") {
			return nil
		}
		target := strings.TrimSpace(line[len("gitdir:"):])
		if filepath.IsAbs(target) {
			actualGitDir = target
		} else {
			actualGitDir = filepath.Join(dir, target)
		}
	}

	branch := ""
	if data, err := os.ReadFile(filepath.Join(actualGitDir, "HEAD")); err == nil {
		head := strings.TrimSpace(string(data))
		if ref, ok := strings.CutPrefix(head, "ref: refs/heads/"); ok {
			branch = ref
		} else if len(head) > 8 {
			branch = head[:8]
		} else {
			branch = head
		}
	}

	remoteURL := ""
	if data, err := os.ReadFile(filepath.Join(actualGitDir, "config")); err == nil {
		inOrigin := false
		for _, line := range strings.Split(string(data), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
				inOrigin = strings.EqualFold(trimmed, `[remote "origin"]`)
				continue
			}
			if inOrigin && strings.HasPrefix(strings.ToLower(trimmed), "url") && strings.Contains(trimmed, "=") {
				remoteURL = strings.TrimSpace(strings.SplitN(trimmed, "=", 2)[1])
				break
			}
		}
	}

	repoName := ""
	if remoteURL != "" {
		cleaned := strings.TrimSuffix(remoteURL, ".git")
		if strings.Contains(cleaned, ":") {
			repoName = cleaned[strings.LastIndex(cleaned, ":")+1:]
		} else if parts := strings.Split(cleaned, "/"); len(parts) >= 2 {
			repoName = parts[len(parts)-2] + "/" + parts[len(parts)-1]
		} else {
			repoName = cleaned
		}
	}

	return &sessionGitMetadata{repoName: repoName, remoteURL: remoteURL, branch: branch}
}

func sanitizeSessionWorkspacePath(raw string) string {
	path := strings.TrimSpace(raw)
	path = strings.TrimPrefix(path, "file://")
	path = strings.TrimRight(path, "/")
	if path == "/" {
		return ""
	}
	return path
}

func toWorkspaceFileURI(path string) string {
	clean := sanitizeSessionWorkspacePath(path)
	if clean == "" {
		return ""
	}
	slash := filepath.ToSlash(clean)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	return (&url.URL{Scheme: "file", Path: slash}).String()
}

func existingDirectory(path string) string {
	if path == "" {
		return ""
	}
	if fi, err := os.Stat(path); err == nil && fi.IsDir() {
		return path
	}
	return ""
}

func resolveSessionHome(userHome string) string {
	if strings.TrimSpace(userHome) != "" {
		return userHome
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}

func readSessionFile(path string) ([]byte, bool) {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() || fi.Size() == 0 {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	return data, true
}
