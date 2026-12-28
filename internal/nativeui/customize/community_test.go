package customize

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestGalleryReactionSyncAndRanking(t *testing.T) {
	var posts atomic.Int32
	const uid = "alice/dawn"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/registry.json":
			_, _ = w.Write([]byte(`{"schema_version":2,"themes":[{"id":"dawn","uid":"alice/dawn","display_name":"Dawn","likes":7,"favorites":1,"archive_path":"dawn.agtheme","sha256":"` + strings.Repeat("a", 64) + `"},{"id":"dusk","uid":"bob/dusk","display_name":"Dusk","likes":2,"favorites":4,"archive_path":"dusk.agtheme","sha256":"` + strings.Repeat("b", 64) + `"}]}`))
		case "/api/v1/themes/stats":
			http.Error(w, "offline", http.StatusServiceUnavailable)
		case "/api/v1/themes/reaction":
			var req struct {
				UID     string `json:"uid"`
				Install string `json:"install_id"`
				Kind    string `json:"kind"`
				Active  *bool  `json:"active"`
			}
			n := posts.Add(1)
			kind := "like"
			if n > 2 {
				kind = "favorite"
			}
			if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&req) != nil || req.UID != uid || req.Install == "" || req.Active == nil ||
				req.Kind != kind || *req.Active != (n != 4) {
				t.Errorf("互动提交不符合预期：第 %d 次 %s", n, req.Kind)
			}
			switch n {
			case 1:
				http.Error(w, "offline", http.StatusServiceUnavailable)
			case 2:
				_, _ = w.Write([]byte(`{"uid":"alice/dawn","reactions":{"likes":8,"favorites":1,"revision":10}}`))
			case 3:
				_, _ = w.Write([]byte(`{"uid":"alice/dawn","reactions":{"likes":8,"favorites":5,"revision":11}}`))
			case 4:
				_, _ = w.Write([]byte(`{"uid":"alice/dawn","reactions":{"likes":8,"favorites":4,"revision":12}}`))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("ANTIGRAVITY_THEMES_REGISTRY_BASE_URL", srv.URL)
	t.Setenv("ANTIGRAVITY_STUDIO_API_BASE_URL", srv.URL)
	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	svc := service.NewStudioService(cfg, nil, nil, nil, nil, paths)
	defer service.CloseStudioService(svc)
	var g *gallery
	tt := ui.NewTester(func() {
		g = newGallery(kit.NewPage(svc, nil, "zh-CN", false, nil))
		g.loadLocalState()
		g.reload(false)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(g.view)
	}, 1080, 760)
	defer tt.Close()
	wait := func(ready func() bool) {
		t.Helper()
		for deadline := time.Now().Add(6 * time.Second); time.Now().Before(deadline); {
			tt.Frame()
			if ready() && !g.writingMarks && !g.fetching.Peek() {
				tt.Advance(300 * time.Millisecond)
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatalf("互动状态未更新：提交 %d 次，标记 %v", posts.Load(), *g.marks.Peek())
	}
	click := func(key string) {
		t.Helper()
		if err := tt.Click(g.T(key)); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	wait(func() bool { return g.marksPath != "" && len(g.cloud.Peek().Themes) == 2 })
	click("hostThemeSortFavorites")
	if g.results().shown[0].PackID != "dusk" {
		t.Fatal("收藏排序未使用索引计数")
	}
	click("hostThemeSortLikes")
	if g.results().shown[0].counts().Likes != 7 {
		t.Fatal("点赞排序未使用索引计数")
	}
	click("hostThemeLike")
	wait(func() bool { return posts.Load() == 1 && !g.Busy(markJob+"/"+uid+"/like") })
	if !(*g.marks.Peek())[uid].LikePending {
		t.Fatal("断网时必须保留待同步点赞")
	}
	g.refresh(true)
	wait(func() bool { return posts.Load() == 2 && !(*g.marks.Peek())[uid].LikePending })
	if g.results().shown[0].counts().Likes != 8 {
		t.Fatal("没有合并点赞响应")
	}
	click("hostThemeSave")
	wait(func() bool { return posts.Load() == 3 && !(*g.marks.Peek())[uid].SavePending })
	click("hostThemeSortFavorites")
	if g.results().shown[0].PackID != "dawn" {
		t.Fatal("互动成功后没有重新排序")
	}
	click("hostThemeUnsave")
	wait(func() bool { return posts.Load() == 4 && !(*g.marks.Peek())[uid].SavePending })
	g.refresh(true)
	wait(func() bool { return !g.loading.Peek() })
	if m := (*g.marks.Peek())[uid]; !m.Liked || m.Saved || g.results().shown[0].counts().Revision != 12 {
		t.Fatal("刷新后标记或计数回退")
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Fatalf("响应式异常 %v %v", tt.Untracked(), tt.OwnedWrites())
	}
}

// 与旧版广场保持一致：先按全量数据排名，热门保留榜首并让社区新作优先展示。
func TestCommunityRanking(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	date := func(days int) string { return now.AddDate(0, 0, -days).Format(time.RFC3339) }
	items := []model.CommunityThemeItem{
		{ID: "unknown"},
		{ID: "old", PublishedAt: date(40), UpdatedAt: "invalid", Downloads: 100, Reactions: &model.ThemeReactionCounts{Favorites: 3}},
		{ID: "active", PublishedAt: date(40), UpdatedAt: date(1), Downloads: 40, RecentDownloads: 20, Reactions: &model.ThemeReactionCounts{Likes: 20, Favorites: 1}},
		{ID: "official", IsOfficial: true, PublishedAt: date(0), Reactions: &model.ThemeReactionCounts{}},
		{ID: "first", PublishedAt: date(1), Reactions: &model.ThemeReactionCounts{}},
		{ID: "second", PublishedAt: date(3), Reactions: &model.ThemeReactionCounts{}},
	}
	for _, tc := range []struct {
		sort      string
		spotlight bool
		want      string
	}{
		{"Popular", true, "active first second old official unknown"},
		{"Popular", false, "active old first official second unknown"},
		{"Newest", false, "official first second active old unknown"},
		{"Likes", false, "active old official first second unknown"},
		{"Favorites", false, "old active official first second unknown"},
	} {
		list := cards(discover, nil, items)
		sortCommunity(list, "hostThemeSort"+tc.sort, now, tc.spotlight)
		var order []string
		for _, it := range list {
			order = append(order, it.PackID)
		}
		if got := strings.Join(order, " "); got != tc.want {
			t.Errorf("%s spotlight=%v: got %s, want %s", tc.sort, tc.spotlight, got, tc.want)
		}
	}
}

func TestGalleryAuthorAvatarsAndSecurity(t *testing.T) {
	avatarImg := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			avatarImg.Set(x, y, color.RGBA{R: 230, G: 60, B: 40, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, avatarImg); err != nil {
		t.Fatal(err)
	}
	var avatarHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/registry.json":
			_, _ = w.Write([]byte(`{"schema_version":2,"contributors":[{"rank":1,"community_rank":1,"id":"alice","name":"Alice","github":"alice","url":"https://github.com/alice","theme_count":1,"score":10}],"themes":[{"id":"dawn","uid":"alice/dawn","display_name":"Dawn","author":{"name":"Alice","github":"alice","url":"https://github.com/alice"},"archive_path":"dawn.agtheme","sha256":"` + strings.Repeat("a", 64) + `"}]}`))
		case "/alice":
			avatarHits.Add(1)
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBuf.Bytes())
		case "/evil":
			http.Redirect(w, r, "https://example.invalid/ssrf.png", http.StatusFound)
		case "/svguser":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("ANTIGRAVITY_THEMES_REGISTRY_BASE_URL", srv.URL)
	t.Setenv("ANTIGRAVITY_STUDIO_API_BASE_URL", "")
	t.Setenv("ANTIGRAVITY_GITHUB_AVATAR_BASE_URL", srv.URL)

	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	svc := service.NewStudioService(cfg, nil, nil, nil, nil, paths)
	defer service.CloseStudioService(svc)

	// 校验非法用户名、跨站重定向与非位图响应都会被拒绝。
	if _, err := svc.CommunityAuthorAvatar(t.Context(), "../etc/passwd"); err == nil {
		t.Fatal("非法 GitHub 用户名应被拒绝")
	}
	if _, err := svc.CommunityAuthorAvatar(t.Context(), "evil"); err == nil {
		t.Fatal("跨站重定向应被拒绝")
	}
	if _, err := svc.CommunityAuthorAvatar(t.Context(), "svguser"); err == nil {
		t.Fatal("SVG 响应不应作为头像接受")
	}

	var g *gallery
	tt := ui.NewTester(func() {
		g = newGallery(kit.NewPage(svc, nil, "zh-CN", false, nil))
		g.reload(false)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(g.view)
	}, 1080, 720)
	defer tt.Close()

	for deadline := time.Now().Add(6 * time.Second); time.Now().Before(deadline); {
		tt.Frame()
		if pic := g.avatars["alice"]; pic != nil && pic.Peek() != nil && !g.fetching.Peek() {
			tt.Advance(300 * time.Millisecond)
			break
		}
		time.Sleep(time.Millisecond)
	}
	if pic := g.avatars["alice"]; pic == nil || pic.Peek() == nil {
		t.Fatalf("GitHub 头像未加载完成，hits=%d", avatarHits.Load())
	}
	if hits := avatarHits.Load(); hits != 1 {
		t.Fatalf("创作者榜与卡片同作者头像应去重只拉取一次，实际 %d 次", hits)
	}
	// 再次通过服务读取应命中磁盘缓存，不再触发网络请求。
	if data, err := svc.CommunityAuthorAvatar(t.Context(), "Alice"); err != nil || !strings.HasPrefix(data, "data:image/png;base64,") {
		t.Fatalf("磁盘缓存读取失败: err=%v data=%q", err, data)
	}
	if hits := avatarHits.Load(); hits != 1 {
		t.Fatalf("命中磁盘缓存后不应再次发 HTTP 请求，实际 %d 次", hits)
	}
	// 确认头像像素已渲染到画布上。
	img := tt.Image()
	redPixels := 0
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			c := img.RGBAAt(x, y)
			if c.R > 200 && c.G < 90 && c.B < 70 {
				redPixels++
			}
		}
	}
	if redPixels < 200 {
		t.Fatalf("画布中未检测到渲染出的头像像素: redPixels=%d", redPixels)
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Fatalf("响应式异常 %v %v", tt.Untracked(), tt.OwnedWrites())
	}
}
