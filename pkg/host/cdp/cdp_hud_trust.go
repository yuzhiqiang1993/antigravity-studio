package cdp

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type cdpRootFrame struct {
	ID             string `json:"id"`
	URL            string `json:"url"`
	LoaderID       string `json:"loaderId"`
	SecurityOrigin string `json:"securityOrigin"`
	UnreachableURL string `json:"unreachableUrl"`
}

func (s *cdpHostSession) rootFrame(ctx context.Context, sessionID string) (cdpRootFrame, error) {
	var tree struct {
		FrameTree struct {
			Frame cdpRootFrame `json:"frame"`
		} `json:"frameTree"`
	}
	err := s.call(ctx, sessionID, "Page.getFrameTree", nil, &tree)
	if err == nil && tree.FrameTree.Frame.ID == "" {
		err = errors.New("缺少根 frame ID")
	}
	return tree.FrameTree.Frame, err
}

func (t *cdpAttachedTarget) revokeWorldLocked() {
	if t.world != nil {
		t.world.cancel()
		t.world = nil
	}
	t.matched.Store(false)
	t.injected.Store(false)
}

// App 和内嵌 extensionView 共用宿主的回环服务；URL 仅作初筛，不能单独授予 Bridge。
func composerLoopbackPort(u *url.URL) int {
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() != "127.0.0.1" || u.User != nil {
		return 0
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil {
		return 0
	}
	return int(port)
}

func (s *cdpHostSession) trustedHUDFrame(ctx context.Context, frame cdpRootFrame) bool {
	if frame.ID == "" || frame.LoaderID == "" || frame.UnreachableURL != "" {
		return false
	}
	u, err := url.Parse(frame.URL)
	if err != nil || frame.SecurityOrigin != u.Scheme+"://"+u.Host {
		return false
	}
	if port := composerLoopbackPort(u); port != 0 {
		return s.manager != nil && s.manager.ownsHUDPort != nil && s.manager.ownsHUDPort(ctx, s.hostType, port)
	}
	packaged := u.Scheme == "file" && u.Host == "" || u.Scheme == "vscode-file" && u.Host == "vscode-app"
	if !packaged || !filepath.IsAbs(s.installRoot) || u.User != nil || u.Opaque != "" || strings.ContainsAny(u.Path, "\x00\\") || !strings.HasSuffix(u.Path, ".html") {
		return false
	}
	// 先按已知安装路径收窄范围，不对页面给出的任意绝对路径做文件探测。
	base := filepath.ToSlash(s.installRoot)
	if !strings.HasPrefix(base, "/") {
		base = "/" + base
	} // Windows 的 file URL 在盘符前有额外的斜杠。
	for _, layout := range []string{"resources", "_/resources", "Contents/Resources"} {
		for _, pkg := range []string{"app", "app.asar"} {
			rel, ok := cutHUDInstallPrefix(u.Path, base+"/"+layout+"/"+pkg+"/")
			if !ok {
				continue
			}
			return trustedHUDResource(s.installRoot, layout, pkg, rel)
		}
	}
	return false
}

func cutHUDInstallPrefix(path, prefix string) (string, bool) {
	if rel, ok := strings.CutPrefix(path, prefix); ok {
		return rel, true
	}
	// Windows 的 file/vscode-file URL 盘符常为小写（/c:/...），EvalSymlinks 返回大写（/C:/...）。
	if len(prefix) >= 3 && prefix[0] == '/' && prefix[2] == ':' && len(path) >= len(prefix) &&
		path[0] == '/' && path[2] == ':' && strings.EqualFold(path[:2], prefix[:2]) &&
		strings.HasPrefix(path[2:], prefix[2:]) {
		return path[len(prefix):], true
	}
	return "", false
}

func trustedHUDResource(installRoot, layout, pkg, rel string) bool {
	local, err := filepath.Localize(rel)
	if err != nil || strings.Contains(rel, ":") {
		return false
	}
	for part := range strings.SplitSeq(rel, "/") {
		if strings.TrimRight(part, " .") != part {
			return false
		}
	}
	physical := filepath.Join(installRoot, layout, pkg)
	if pkg == "app" {
		physical = filepath.Join(physical, local)
	}
	canonical, err := filepath.EvalSymlinks(physical)
	if err != nil || canonical != physical {
		return false
	}
	st, err := os.Stat(physical)
	return err == nil && st.Mode().IsRegular()
}

func isCDPUnsupportedMethodError(err error) bool {
	var rpcErr *cdpRPCError
	if !errors.As(err, &rpcErr) {
		return false
	}
	if rpcErr.Code == -32601 {
		return true
	}
	msg := strings.ToLower(rpcErr.Message)
	return strings.Contains(msg, "wasn't found") ||
		strings.Contains(msg, "unsupported") ||
		strings.Contains(msg, "not supported") ||
		strings.Contains(msg, "not implemented") ||
		strings.Contains(msg, "not allowed")
}

func isCDPDocumentTarget(targetType, rawURL string) bool {
	lowerType := strings.ToLower(strings.TrimSpace(targetType))
	switch lowerType {
	case "", "page", "iframe", "webview":
	default:
		return false
	}
	lowerURL := strings.ToLower(strings.TrimSpace(rawURL))
	if strings.HasPrefix(lowerURL, "devtools://") ||
		strings.HasPrefix(lowerURL, "chrome-devtools://") ||
		strings.HasPrefix(lowerURL, "chrome://") {
		return false
	}
	return true
}
