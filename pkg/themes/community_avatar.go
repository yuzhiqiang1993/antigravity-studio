package themes

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	// MaxAvatarBytes 限制社区作者头像响应大小，避免异常响应占用过多内存或磁盘缓存。
	MaxAvatarBytes = 256 << 10 // 256 KiB

	defaultGitHubAvatarBaseURL = "https://avatars.githubusercontent.com"
	envGitHubAvatarBaseURL     = "ANTIGRAVITY_GITHUB_AVATAR_BASE_URL"
)

// NormalizeGitHubHandle 校验并归一化 GitHub 用户名（小写），非法输入返回空字符串。
func NormalizeGitHubHandle(raw string) string {
	h := strings.TrimPrefix(strings.TrimSpace(raw), "@")
	if !model.ValidGitHubHandle(h) {
		return ""
	}
	return strings.ToLower(h)
}

func githubAvatarBaseURL() (string, *url.URL) {
	if custom := strings.TrimRight(strings.TrimSpace(os.Getenv(envGitHubAvatarBaseURL)), "/"); custom != "" {
		if u, err := url.Parse(custom); err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" {
			return custom, u
		}
	}
	u, _ := url.Parse(defaultGitHubAvatarBaseURL)
	return defaultGitHubAvatarBaseURL, u
}

// DetectAvatarMIME 通过魔数识别常见头像位图格式，拒绝 SVG 或非图片响应。
func DetectAvatarMIME(data []byte) (string, bool) {
	if len(data) == 0 || int64(len(data)) > MaxAvatarBytes {
		return "", false
	}
	switch {
	case validateRasterMagic(".png", data) == nil:
		return "image/png", true
	case validateRasterMagic(".jpg", data) == nil:
		return "image/jpeg", true
	case validateRasterMagic(".webp", data) == nil:
		return "image/webp", true
	case len(data) >= 6 && (bytes.Equal(data[:6], []byte("GIF87a")) || bytes.Equal(data[:6], []byte("GIF89a"))):
		return "image/gif", true
	default:
		return "", false
	}
}

// FetchGitHubAvatar 按白名单域名拉取指定 GitHub 用户的缩略头像，仅允许同源重定向并校验位图文件头。
func FetchGitHubAvatar(ctx context.Context, transport http.RoundTripper, rawHandle string) ([]byte, string, error) {
	handle := NormalizeGitHubHandle(rawHandle)
	if handle == "" {
		return nil, "", fmt.Errorf("无效的 GitHub 用户名 %q", rawHandle)
	}
	base, parsedBase := githubAvatarBaseURL()
	if parsedBase == nil {
		return nil, "", errors.New("无效的头像基础地址")
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	allowedHost := strings.ToLower(parsedBase.Hostname())
	allowedScheme := strings.ToLower(parsedBase.Scheme)
	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("头像重定向次数过多")
			}
			host := strings.ToLower(req.URL.Hostname())
			scheme := strings.ToLower(req.URL.Scheme)
			if host != allowedHost || (allowedScheme == "https" && scheme != "https") {
				return errors.New("拒绝跨站头像重定向")
			}
			return nil
		},
	}

	target := base + "/" + handle + "?s=96"
	data, err := fetchSingleURL(ctx, client, target, MaxAvatarBytes)
	if err != nil {
		return nil, "", err
	}
	mime, ok := DetectAvatarMIME(data)
	if !ok {
		return nil, "", errors.New("头像响应不是受支持的位图格式")
	}
	return data, mime, nil
}
