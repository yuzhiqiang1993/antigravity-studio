package announcements

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 提醒打开期间收到修订，先将旧版标为已读，点进公告页后再标记新版。
func TestReminderRevisionWhileOpen(t *testing.T) {
	var b *inbox
	var route string
	active := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		p := kit.NewPage(nil, nil, "zh-CN", false, func(id string) { route = id })
		b = newInbox(p)
		b.important(active.Get)
	}, 480, 540)
	defer tt.Close()
	tt.SetReduceMotion(true)
	b.onboarded.Set(true)
	first := model.StudioAnnouncement{ID: "notice", Title: "维护时间", Level: "important", Body: "原定时间", UpdatedAt: 3}
	b.items.Set([]model.StudioAnnouncement{first})
	tt.Frame()
	if !tt.HasText(first.Body) || tt.Animating() {
		t.Fatal("减少动态时应立即显示重要公告")
	}
	next := first
	next.UpdatedAt++
	next.Body = "调整后的时间"
	b.items.Set([]model.StudioAnnouncement{next})
	tt.Frame()
	h := b.prefs.Peek()
	if !tt.HasText(next.Body) || tt.HasText(first.Body) || h.unread(first) || !h.unread(next) {
		t.Fatalf("修订后提醒或阅读状态异常 %q %#v", tt.Texts(), h)
	}
	if err := tt.Click(b.p.T("announcementDialogTitle") + " →"); err != nil {
		t.Fatal(err)
	}
	if route != "announcements" || b.selected.Peek() != next.ID || tt.HasText(next.Body) || b.prefs.Peek().unread(next) {
		t.Fatal("从提醒进入公告页应选中新版本并标记为已读")
	}
	checkReactive(t, tt)
}
