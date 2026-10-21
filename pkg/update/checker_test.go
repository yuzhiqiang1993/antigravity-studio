package update

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 验证 SemVer 宽松比较：数值段、缺省段与预发布语义。
func TestIsNewer(t *testing.T) {
	cases := []struct {
		remote, current string
		want            bool
	}{
		{"1.1.0", "1.0.0", true},
		{"1.0.1", "1.0.0", true},
		{"1.0.0", "1.0.0", false},
		{"0.9.9", "1.0.0", false},
		{"2.0", "1.9.9", true},
		{"1.0.0-beta", "1.0.0", false},
		{"1.0.0", "1.0.0-beta", true},
		{"v1.2.3", "1.2.2", true},
		{"V2.0.0", "1.9.9", true},
	}
	for _, tc := range cases {
		if got := IsNewer(tc.remote, tc.current); got != tc.want {
			t.Errorf("IsNewer(%q, %q) = %v, want %v", tc.remote, tc.current, got, tc.want)
		}
	}
}

// 验证平台安装包选择（含 Windows ARM64 回退 x64）。
func TestResolvePlatformAsset(t *testing.T) {
	release := &model.ReleaseInfo{
		TagName: "v1.1.0",
		Assets: []model.ReleaseAsset{
			{Name: "Antigravity-Studio-1.1.0-macos-arm64.dmg", DownloadURL: "https://x/dmg"},
			{Name: "Antigravity-Studio-1.1.0-windows-x64.exe", DownloadURL: "https://x/exe"},
		},
	}
	if asset := ResolvePlatformAsset(release, "darwin", "arm64"); asset == nil || asset.Name != release.Assets[0].Name {
		t.Errorf("macos-arm64 选择错误: %+v", asset)
	}
	if asset := ResolvePlatformAsset(release, "windows", "arm64"); asset == nil || asset.Name != release.Assets[1].Name {
		t.Errorf("windows-arm64 应回退 x64: %+v", asset)
	}
	if asset := ResolvePlatformAsset(release, "linux", "amd64"); asset != nil {
		t.Errorf("无匹配产物时应返回 nil: %+v", asset)
	}
	release.Assets[0].SizeBytes = 123
	macResult := BuildResultResolved(release, "1.0.0", "darwin", "arm64")
	if macResult.AssetName != release.Assets[0].Name || macResult.AssetSize != 123 {
		t.Errorf("BuildResult asset metadata = %q/%d", macResult.AssetName, macResult.AssetSize)
	}
}

// 端到端：真实 HTTP 拉取 latest.json 判定新版本。
func TestCheckUpdateEndToEnd(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("User-Agent"); !strings.HasPrefix(got, "AntigravityStudio/") {
			t.Errorf("User-Agent = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v1.2.0",
			"html_url": "https://github.com/x/y/releases/tag/v1.2.0",
			"assets":   []map[string]any{},
		})
	}))
	defer server.Close()

	checker := NewChecker()
	release, err := checker.Check(context.Background(), "1.0.0", server.URL)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if release == nil {
		t.Fatal("1.2.0 应视为有更新")
	}
	if release.CleanVersion() != "1.2.0" {
		t.Errorf("cleanVersion = %q", release.CleanVersion())
	}

	// 当前版本更高时应返回 nil
	release, err = checker.Check(context.Background(), "2.0.0", server.URL)
	if err != nil || release != nil {
		t.Errorf("已是最新时应返回 (nil, nil)，实际 (%v, %v)", release, err)
	}
}
