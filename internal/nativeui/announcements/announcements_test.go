package announcements

import (
	"bytes"
	"image"
	"image/png"
	"net/netip"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestReader(t *testing.T) {
	items := []model.StudioAnnouncement{
		{ID: "first", Title: "Notice", UpdatedAt: 10, Body: "Release notes", Kind: "release", Pinned: true,
			Payload: &model.StudioAnnouncementPayload{Highlights: []string{"Feature"}, CoverImageURL: "https://images.example.org/cover"}},
		{ID: "second", Title: "Instructions", UpdatedAt: 11, Level: "important", Body: "```sh\nstudioctl status\n```",
			ActionLabel: "Open", ActionURL: "studio://settings"},
		{ID: "third", Title: "Scheduled", UpdatedAt: 12, Kind: "gemini_reset", Body: "Next reset",
			Payload: &model.StudioAnnouncementPayload{EventKind: "scheduled", ShowRefreshQuota: true, AvgIntervalDays: 4.5}},
	}
	var b *inbox
	var route string
	tt := ui.NewTester(func() {
		p := kit.NewPage(nil, nil, "en-US", false, func(id string) { route = id })
		b = newInbox(p)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(b.page)
	}, 1080, 700)
	defer tt.Close()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s: %v (%q)", label, err, tt.Texts())
		}
	}
	b.items.Set(items)
	b.selected.Set(preferredID(items, "", b.prefs.Peek()))
	tt.Frame()
	if b.unread.Peek() != 2 || !tt.HasText("Feature") || tt.HasText(b.p.T("announcementResetRefreshBtn")) {
		t.Fatalf("初次阅读状态异常 %q", tt.Texts())
	}
	click("Instructions")
	click(b.p.T("commonCopy"))
	if tt.Clipboard() != "studioctl status" || b.unread.Peek() != 1 {
		t.Fatalf("正文复制或已读状态异常 %q", tt.Clipboard())
	}
	click("Open →")
	if route != "settings" {
		t.Fatalf("站内导航 %q", route)
	}
	click(b.p.T("announcementMarkAllRead"))
	if b.unread.Peek() != 0 {
		t.Fatal("批量已读未生效")
	}
	changed := slices.Clone(items)
	changed[2].UpdatedAt++
	b.items.Set(changed)
	tt.Frame()
	if b.unread.Peek() != 1 || b.selected.Peek() != "second" {
		t.Fatal("编辑应重新点亮未选中条目并保留当前选中项")
	}
	if err := tt.Focus(b.p.T("announcementDialogTitle")); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyDown)
	if !tt.HasText("Next reset") || !tt.HasText(b.p.T("announcementResetRefreshBtn")) || b.unread.Peek() != 0 {
		t.Fatalf("键盘阅读状态异常 %q", tt.Texts())
	}
	tt.Resize(490, 640)
	tt.Frame()
	if tt.HasText("Next reset") {
		t.Fatal("窄窗未退回列表")
	}
	click("Notice")
	if !tt.HasText("Feature") {
		t.Fatalf("窄窗未打开详情 %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if !tt.HasText("Instructions") || tt.HasText("Feature") {
		t.Fatalf("窄窗返回失败 %q", tt.Texts())
	}
	checkReactive(t, tt)
}

func checkReactive(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if problems := slices.Concat(tt.OwnedWrites(), tt.Untracked(), tt.StaticEffects(), tt.DisposedMemos()); len(problems) > 0 {
		t.Errorf("响应式状态异常 %v", problems)
	}
}

func TestImportantPopup(t *testing.T) {
	var b *inbox
	active := ui.NewSignal(true)
	compact := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		p := kit.NewPage(nil, nil, "en-US", false, nil)
		Sidebar(p, active.Get, compact.Get)
		b = sidebars[ui.Current()]
	}, 900, 680)
	defer tt.Close()
	items := []model.StudioAnnouncement{
		{ID: "a", Title: "System", Body: "Important text", Level: "important", UpdatedAt: 42},
		{ID: "b", Title: "Second", Level: "important", UpdatedAt: 43},
	}
	b.items.Set(items)
	tt.Frame()
	if tt.HasText("Important text") {
		t.Fatal("首次引导期间弹出公告")
	}
	b.onboarded.Set(true)
	tt.Frame()
	if tt.HasText("Important text") {
		t.Fatal("进入公告页不应弹窗")
	}
	tt.SetWindowHidden(true)
	active.Set(false)
	tt.Frame()
	if len(b.prefs.Peek().Popped) != 0 {
		t.Fatal("隐藏窗口不应消耗弹窗记录")
	}
	tt.SetWindowHidden(false)
	tt.Frame()
	if !tt.HasText("Important text") || len(b.prefs.Peek().Popped) != 2 {
		t.Fatalf("应聚焦第一条并记录整批弹窗 %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if b.unread.Peek() != 1 || tt.HasText(b.p.T("commonGotIt")) {
		t.Fatal("关闭弹窗只能将当前公告标为已读，且同批不应连续弹出")
	}
	updated := slices.Clone(items)
	updated[0].UpdatedAt++
	b.items.Set(updated)
	tt.Frame()
	if !tt.HasText("Important text") {
		t.Fatal("重要公告修订后未重新提示")
	}
	b.items.Set(nil)
	tt.Frame()
	if tt.HasText("Important text") {
		t.Fatal("已撤回的公告仍在弹窗显示")
	}
	checkReactive(t, tt)
}

func TestSidebarAndPageShareReadState(t *testing.T) {
	var b *inbox
	active, compact := ui.NewSignal(false), ui.NewSignal(false)
	tt := ui.NewTester(func() {
		open := func(dest string) { active.Set(dest == "announcements") }
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			ui.Column().Style(s.Width(192)).Children(func() {
				Sidebar(kit.NewPage(nil, nil, "en-US", false, open), active.Get, compact.Get)
				b = sidebars[ui.Current()]
			})
			ui.Show(active, func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(12)).Children(func() {
					View(kit.NewPage(nil, nil, "en-US", false, open))
				})
			})
		})
	}, 1200, 700)
	defer tt.Close()
	b.items.Set([]model.StudioAnnouncement{{ID: "a", Title: "News", Body: "Detail"}, {ID: "b", Title: "Next"}})
	tt.Frame()
	if tt.HasText("News") || b.unread.Peek() != 2 {
		t.Fatalf("侧栏应保持简洁单行不展开高亮摘要 %q", tt.Texts())
	}
	if _, ok := tt.Find(b.p.T("announcementUnread")); !ok {
		t.Fatal("侧栏存在未读时未显示红点")
	}
	if err := tt.Click(b.p.T("announcementEntryTitle")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Detail") || b.unread.Peek() != 1 {
		t.Fatalf("公告页与侧栏未共享状态 %q", tt.Texts())
	}
	if _, ok := tt.Find(b.p.T("announcementUnread")); !ok {
		t.Fatal("公告页内仍存在未读时未显示红点")
	}
	// 窗口在后台失焦时收到当前公告修订，不能静默消红点，切回前台后才标记已读。
	tt.SetWindowActive(false)
	b.items.Set([]model.StudioAnnouncement{{ID: "a", Title: "News", Body: "Updated", UpdatedAt: 2}, {ID: "b", Title: "Next"}})
	tt.Frame()
	if b.unread.Peek() != 2 {
		t.Fatalf("后台失焦不应自动消除修订公告未读，实际未读数: %d", b.unread.Peek())
	}
	tt.SetWindowActive(true)
	tt.Frame()
	if b.unread.Peek() != 1 {
		t.Fatalf("切回前台阅读后应标记当前公告已读，实际未读数: %d", b.unread.Peek())
	}
	active.Set(false)
	tt.Frame()
	if tt.HasText("Next") || b.unread.Peek() != 1 {
		t.Fatalf("离开公告页后应保持简洁单行并保留未读 %q", tt.Texts())
	}
	if _, ok := tt.Find(b.p.T("announcementUnread")); !ok {
		t.Fatal("离开公告页后仍存在未读时未显示红点")
	}
	compact.Set(true)
	tt.Frame()
	if tt.HasText("Next") || b.unread.Peek() != 1 {
		t.Fatal("折叠状态不应显示摘要或丢失未读")
	}
	if _, ok := tt.Find(b.p.T("announcementUnread")); !ok {
		t.Fatal("侧栏折叠态存在未读时未显示红点")
	}
	checkReactive(t, tt)
}

func TestPrivateReaderLocales(t *testing.T) {
	for _, lang := range model.StudioLanguages() {
		t.Run(lang, func(t *testing.T) {
			var b *inbox
			tt := ui.NewTester(func() {
				p := kit.NewPage(nil, nil, lang, true, nil)
				b = newInbox(p)
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(b.page)
			}, 740, 620)
			defer tt.Close()
			item := model.StudioAnnouncement{
				ID: "a", Kind: "x_post", Level: "important", UpdatedAt: tt.Now().Unix(),
				Title: strings.Repeat("News", 30), Body: "#Update\n\n> admin@example.org",
				Payload: &model.StudioAnnouncementPayload{
					AuthorName: "HiddenAuthor", AuthorHandle: "@HiddenAuthor", ShowRefreshQuota: true,
					MediaURLs: []string{"https://images.example.org/a", "https://images.example.org/b"},
				},
			}
			b.items.Set([]model.StudioAnnouncement{item, {ID: "b", Title: "Next"}})
			b.choose()
			tt.Frame()
			for _, text := range []string{"admin@example.org", "HiddenAuthor", b.p.T("announcementResetRefreshBtn")} {
				if tt.HasText(text) {
					t.Fatalf("误显非公开字段或其他类别的操作 %q", text)
				}
			}
			if err := tt.Click(b.p.T("commonCopy")); err != nil || tt.Clipboard() != b.p.Mask("admin@example.org") {
				t.Fatalf("复制隐私文本失败 %v", err)
			}
			for _, key := range []string{"announcementMarkAllRead", "commonRefresh"} {
				box, ok := tt.Find(b.p.T(key))
				// 子元素尺寸按 float32 排版，累加到右边界时允许亚像素舍入误差。
				if !ok || box.X < -0.01 || box.X+box.W > 740.01 || box.Y+box.H > 620.01 {
					t.Fatalf("控件 %s 越界或缺失 %+v", key, box)
				}
			}
			tt.Advance(time.Minute)
			if !tt.HasText(b.p.T("announcementTimeMinutesAgo", "n", "1")) {
				t.Fatalf("相对时间未更新 %q", tt.Texts())
			}
			checkReactive(t, tt)
		})
	}
}

func TestHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "announcements.v1.json")
	a := model.StudioAnnouncement{ID: "notice", UpdatedAt: 10, Title: "Announcement"}
	h := history{Read: remember(nil, []model.StudioAnnouncement{a}), Quiet: true}
	if err := saveHistory(path, h); err != nil {
		t.Fatal(err)
	}
	got, err := loadHistory(path)
	if err != nil || !reflect.DeepEqual(h, got) {
		t.Fatalf("读取本地状态 %v, %v", got, err)
	}
	a.Title = "Anuncio"
	if got.unread(a) {
		t.Fatal("切换语言不应改变已读状态")
	}
	a.UpdatedAt++
	if !got.unread(a) {
		t.Fatal("更新后的同一条公告应再次未读")
	}
	old := make([]string, 80)
	old[0] = token(a)
	batch := []model.StudioAnnouncement{a, {ID: "another", UpdatedAt: 20}}
	got.Read = remember(old, batch)
	if len(got.Read) != 80 || got.unread(a) || got.unread(batch[1]) {
		t.Fatal("清理旧记录不应覆盖本批的已读状态")
	}
}

func TestUntrustedContent(t *testing.T) {
	for _, target := range []string{"file:///test", "javascript:alert(1)", "data:text/html,x", "//example.org", "https://user:pass@example.org", "http://", "https://example.org\\test", "https://example.org/\u202egpj", "studio://settings/", "studio://guide", "studio://models?x=1", "studio://bacKup", "https://%E2%80%AEexample.org", "https://example.org:99999/"} {
		if externalURL(target) != nil || deepLink(target) != "" {
			t.Fatalf("不安全目标 %q", target)
		}
	}
	if deepLink(" STUDIO://Models ") != "models" || externalURL("https://example.org/a?q=1#b") == nil {
		t.Fatal("安全链接被拦截")
	}
	for _, addr := range []string{"::1", "::ffff:192.168.1.1", "169.254.1.1", "127.0.0.1", "100.64.0.1", "fd01::1"} {
		if publicImageIP(netip.MustParseAddr(addr)) {
			t.Fatalf("未拦截内部地址 %s", addr)
		}
	}
	for _, target := range []string{"http://example.org/a", "https://studio.local/a", "https://127.0.0.1/a", "https://[::1]/a", "https://example.org:8080/a"} {
		if u := externalURL(target); u != nil && previewable(u) {
			t.Fatalf("不允许内嵌预览 %q", target)
		}
	}
	if _, err := decodeImage([]byte(`<svg onload="alert(1)"/>`)); err == nil {
		t.Fatal("不应解析远端矢量文档")
	}
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	if _, err := decodeImage(data.Bytes()); err != nil {
		t.Fatal(err)
	}
	data.Reset()
	if err := png.Encode(&data, image.NewGray(image.Rect(0, 0, 8193, 1))); err != nil {
		t.Fatal(err)
	}
	if _, err := decodeImage(data.Bytes()); err == nil {
		t.Fatal("不应解码超出像素边长的图片")
	}
	p := &kit.Page{Private: true}
	text := plainText(p, "<b>text</b>\u202e admin@example.org\r\n\r\n> excerpt\n> line\n\n```go\nx := `#raw`\n```")
	blocks := bodyBlocks(text)
	if len(blocks) != 3 || blocks[1].text != "excerpt\nline" || !blocks[1].copyable || !blocks[2].code ||
		blocks[2].text != "x := `#raw`" || strings.Contains(text, "admin@") || strings.Contains(text, "\u202e") {
		t.Fatalf("正文解析异常 %#v", blocks)
	}
	spans := textSpans("`#inline` #TiếngViệt!", true)
	if len(spans) != 4 || spans[0].Text != "#inline" || spans[2].Text != "#TiếngViệt" {
		t.Fatalf("行内代码及话题边界异常 %v", spans)
	}
}

func TestNarrowUnreadJumpAndBack(t *testing.T) {
	var b *inbox
	tt := ui.NewTester(func() {
		b = newInbox(kit.NewPage(nil, nil, "zh-CN", true, nil))
		b.page()
	}, 480, 460)
	defer tt.Close()
	tt.SetReduceMotion(true)
	b.items.Set([]model.StudioAnnouncement{{ID: "a", Title: "第一条", Body: strings.Repeat("示例正文\n\n", 28)}, {ID: "b", Title: "第二条", Body: "第二段正文"}})
	b.selected.Set("a")
	tt.Frame()
	if b.unread.Peek() != 2 {
		t.Fatal("窄屏首次进入列表不能标为已读")
	}
	jump := func(n string) {
		t.Helper()
		if err := tt.Click(b.p.T("announcementUnreadCount", "count", n)); err != nil {
			t.Fatal(err)
		}
	}
	jump("2")
	if b.unread.Peek() != 1 || !tt.HasText("示例正文") {
		t.Fatal("未跳到第一条未读")
	}
	tt.Scroll(ui.Point{X: 220, Y: 320}, 0, 500)
	tt.Frame()
	if err := tt.Click("← " + b.p.T("announcementDialogTitle")); err != nil {
		t.Fatal(err)
	}
	jump("1")
	if b.unread.Peek() != 0 || !tt.HasText("第二段正文") {
		t.Fatal("返回后未继续定位未读")
	}
	checkReactive(t, tt)
}
