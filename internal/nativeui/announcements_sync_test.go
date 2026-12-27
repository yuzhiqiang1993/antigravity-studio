package nativeui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/announcements"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/locale"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestAnnouncementsRefreshOnOpenRestoreFocusAndKeepUnreadDot(t *testing.T) {
	var mu sync.Mutex
	feed := []model.StudioAnnouncement{
		{ID: "a", Title: "First notice", Body: "Body A", UpdatedAt: 10},
	}
	var fail atomic.Bool
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/announcements" {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		if fail.Load() {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		mu.Lock()
		items := append([]model.StudioAnnouncement(nil), feed...)
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(model.StudioAnnouncementFeed{Items: items})
	}))
	defer srv.Close()
	t.Setenv(model.EnvStudioAPIBaseURL, srv.URL)

	svc, bus := windowService(t)
	list := []route{
		{"overview", "navOverview", "layout-grid", "", func(*kit.Page) {}},
		{"announcements", "announcementEntryTitle", "megaphone", "", announcements.View},
	}
	tt := ui.NewTester(func() { mount(svc, bus, &atomic.Bool{}, list, nil) }, 1200, 720)
	defer tt.Close()
	tt.SetReduceMotion(true)

	waitFor := func(desc string, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			tt.Frame()
			if cond() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("等待 %s 超时 (hits=%d, texts=%q)", desc, hits.Load(), tt.Texts())
	}

	// 1. 启动打开窗口立即获取公告并仅在侧栏显示未读红点（不展开高亮摘要卡片）。
	unreadLabel := locale.Text("zh-CN", "announcementUnread")
	waitFor("首次启动拉取并亮红点", func() bool {
		_, ok := tt.Find(unreadLabel)
		return ok && hits.Load() >= 1
	})
	if tt.HasText("First notice") {
		t.Fatal("侧栏不应展开高亮摘要卡片")
	}

	// 2. 服务端新发第二条公告，点开「动态与公告」页时应立刻绕过 5 分钟缓存拉取并保留未读红点。
	mu.Lock()
	feed = append(feed, model.StudioAnnouncement{ID: "b", Title: "Second notice", Body: "Body B", UpdatedAt: 20})
	mu.Unlock()
	beforeOpen := hits.Load()
	if err := tt.Click(locale.Text("zh-CN", "announcementEntryTitle")); err != nil {
		t.Fatal(err)
	}
	waitFor("打开公告页强刷出新公告", func() bool {
		_, dot := tt.Find(unreadLabel)
		return hits.Load() > beforeOpen && tt.HasText("Second notice") && dot
	})

	// 3. 回到概览页，服务端新增第三条公告；窗口从隐藏重新打开时应立即强刷。
	if err := tt.Click(locale.Text("zh-CN", "navOverview")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	mu.Lock()
	feed = append(feed, model.StudioAnnouncement{ID: "c", Title: "Third notice", Body: "Body C", UpdatedAt: 30})
	mu.Unlock()
	beforeRestore := hits.Load()
	tt.SetWindowHidden(true)
	tt.Frame()
	tt.SetWindowHidden(false)
	waitFor("从隐藏恢复窗口强刷", func() bool {
		_, dot := tt.Find(unreadLabel)
		return hits.Load() > beforeRestore && dot
	})

	// 4. 未满 1 小时切回前台不重复请求；满 1 小时自动同步触发，且后台刷新失败时保留现有公告和红点。
	beforeShortFocus := hits.Load()
	tt.SetWindowActive(false)
	tt.Frame()
	tt.Advance(30 * time.Minute)
	tt.SetWindowActive(true)
	tt.Frame()
	if hits.Load() != beforeShortFocus {
		t.Fatalf("未满 1 小时不应重复拉取，hits=%d -> %d", beforeShortFocus, hits.Load())
	}

	fail.Store(true)
	beforeHourly := hits.Load()
	tt.Advance(30 * time.Minute)
	waitFor("满 1 小时定时同步", func() bool {
		return hits.Load() > beforeHourly
	})
	tt.Frame()
	if _, dot := tt.Find(unreadLabel); !dot {
		t.Fatal("后台刷新失败不应清除已有未读红点")
	}
	if tt.HasText(locale.Text("zh-CN", "commonFetchFailed")) {
		t.Fatal("静默自动刷新失败不应弹出错误 Toast")
	}
}
