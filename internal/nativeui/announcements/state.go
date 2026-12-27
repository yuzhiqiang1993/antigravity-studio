// Package announcements 提供原生公告列表、阅读面板和侧栏通知。
package announcements

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 只保存阅读标识和偏好，不缓存远端正文、图片或跳转地址。
type history struct {
	Read   []string `json:"read"`
	Popped []string `json:"popped"`
	Quiet  bool     `json:"quiet"`
}

func token(item model.StudioAnnouncement) string {
	return item.ID + ":" + strconv.FormatInt(item.UpdatedAt, 10)
}

func (h history) unread(item model.StudioAnnouncement) bool {
	return !slices.Contains(h.Read, token(item))
}

// 只在新快照上追加。正在落盘的旧快照可能仍在后台被序列化。
func remember(old []string, items []model.StudioAnnouncement) []string {
	keys := make([]string, len(items))
	for i, item := range items {
		keys[i] = token(item)
	}
	return mergeTokens(old, keys)
}

func mergeTokens(old, keys []string) []string {
	// 批量标记时先移除旧位置上的重复项，裁剪历史不能重新点亮本批已读条目。
	added := make(map[string]bool, len(keys))
	for _, key := range keys {
		added[key] = true
	}
	next := make([]string, 0, len(old)+len(added))
	for _, key := range old {
		if !added[key] {
			next = append(next, key)
		}
	}
	for _, key := range keys {
		if added[key] {
			next = append(next, key)
			delete(added, key)
		}
	}
	return next[max(0, len(next)-max(80, len(keys))):]
}

func loadHistory(path string) (history, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return history{}, nil
	}
	if err != nil {
		return history{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > 2<<20 {
		return history{}, os.ErrInvalid
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return history{}, err
	}
	var h history
	if err := json.Unmarshal(data, &h); err != nil {
		return history{}, err
	}
	return h, nil
}

func saveHistory(path string, h history) error {
	data, err := json.Marshal(h)
	if err != nil {
		return err
	}
	return store.WriteFileAtomically(path, data, true)
}

const syncInterval = time.Hour

type inbox struct {
	p         *kit.Page
	c         *ui.Context
	items     *ui.Signal[[]model.StudioAnnouncement]
	selected  *ui.Signal[string]
	prefs     *ui.Signal[history]
	loading   *ui.Signal[bool]
	failed    *ui.Signal[bool]
	onboarded *ui.Signal[bool]
	unread    *ui.Memo[int]
	path      string
	dirty     bool
	lastSync  time.Time
	active    func() bool
}

func newInbox(p *kit.Page) *inbox {
	b := &inbox{
		p: p, c: ui.Current(), items: ui.NewSignalFunc([]model.StudioAnnouncement(nil), func(a, b []model.StudioAnnouncement) bool {
			return reflect.DeepEqual(a, b)
		}),
		selected: ui.NewSignal(""), prefs: ui.NewSignalFunc(history{}, nil),
		loading: ui.NewSignal(false), failed: ui.NewSignal(false), onboarded: ui.NewSignal(false),
	}
	b.unread = ui.NewMemo(func() int {
		h, n := b.prefs.Get(), 0
		for _, item := range b.items.Get() {
			if h.unread(item) {
				n++
			}
		}
		return n
	})
	return b
}

func (b *inbox) start(active func() bool) {
	b.active = active
	c := b.c
	hidden, winActive := c.WindowHidden(), c.WindowActive()
	syncNow := func(force bool) {
		if !hidden.Peek() {
			b.load(force, false)
		}
	}
	b.p.On("config_updated", func() {
		if !hidden.Peek() && !b.loading.Peek() {
			b.load(false, false)
		}
	})
	ui.Watch(hidden.Get, func(hide, wasHidden bool) {
		if wasHidden && !hide {
			syncNow(true)
		}
	})
	firstActive := true
	ui.Watch(winActive.Get, func(on, _ bool) {
		if firstActive {
			firstActive = false
			return
		}
		if on && !hidden.Peek() && !b.loading.Peek() && (b.lastSync.IsZero() || c.Now().Sub(b.lastSync) >= syncInterval) {
			syncNow(true)
		}
	})
	if active == nil {
		ui.OnCleanup(c.After(0, func() { syncNow(true) }))
	} else {
		ui.Watch(active, func(on, _ bool) {
			if on {
				b.choose()
				syncNow(true)
			}
		})
		ui.OnCleanup(c.After(0, func() {
			if b.items.Peek() == nil && !b.loading.Peek() {
				syncNow(true)
			}
		}))
	}
	var cancel, tick func()
	tick = func() {
		if !hidden.Peek() && !b.loading.Peek() {
			b.load(true, false)
		}
		cancel = c.After(syncInterval, tick)
	}
	cancel = c.After(syncInterval, tick)
	ui.OnCleanup(func() { cancel() })
	ui.Watch(func() bool { return b.p.Busy(historyKey) }, func(busy, wasBusy bool) {
		if wasBusy && !busy {
			b.flush()
		}
	})
}

// UI 列表的键必须唯一。保留服务端顺序，不从重置摘要合成额外公告。
func feedItems(items []model.StudioAnnouncement) []model.StudioAnnouncement {
	seen := make(map[string]bool, len(items))
	out := make([]model.StudioAnnouncement, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.Title) == "" || seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		out = append(out, item)
	}
	return out
}

func (b *inbox) load(force, notifyError bool) {
	if b.p.Svc == nil {
		return
	}
	svc, initial, sidebar := b.p.Svc, b.path == "", b.active != nil
	var items []model.StudioAnnouncement
	var path string
	var h history
	var historyErr error
	var onboarded bool
	b.loading.Set(true)
	invalid := errors.New(b.p.T("commonFetchFailed"))
	b.p.Load("announcements.feed", func() error {
		if initial {
			if dir := svc.GetAppInfo().DataDir; dir != "" {
				path = filepath.Join(dir, "announcements.v1.json")
				h, historyErr = loadHistory(path)
			}
		}
		feed := svc.GetStudioAnnouncementFeed(force)
		if feed.Items == nil {
			return invalid
		}
		items = feedItems(feed.Items)
		if sidebar && slices.ContainsFunc(items, func(item model.StudioAnnouncement) bool { return item.Level == "important" }) {
			onboarded = svc.GetConfig().HasCompletedOnboarding
		}
		return nil
	}, func(err error) {
		b.loading.Set(false)
		b.failed.Set(err != nil)
		if err != nil {
			if notifyError {
				b.p.Error(err)
			}
			return
		}
		b.lastSync = b.c.Now()
		if initial {
			if historyErr != nil || path == "" {
				b.p.Error(errors.New(b.p.T("hostThemeMarkSaveFailed")))
			} else {
				b.path = path
				if b.dirty {
					// 上次读取本地状态失败后，保留这段时间在页面上完成的操作。
					current := b.prefs.Peek()
					h.Quiet = current.Quiet
					h.Read = mergeTokens(h.Read, current.Read)
					h.Popped = mergeTokens(h.Popped, current.Popped)
				}
				b.prefs.Set(h)
				b.flush()
			}
		}
		b.onboarded.Set(onboarded)
		b.items.Set(items)
		if b.active == nil || b.active() {
			b.choose()
		}
	})
}

func (b *inbox) choose() {
	b.selected.Set(preferredID(b.items.Peek(), b.selected.Peek(), b.prefs.Peek()))
}

func preferredID(items []model.StudioAnnouncement, current string, h history) string {
	firstUnread := ""
	for _, item := range items {
		if item.ID == current {
			return current
		}
		if firstUnread == "" && h.unread(item) {
			firstUnread = item.ID
		}
	}
	if firstUnread == "" && len(items) != 0 {
		return items[0].ID
	}
	return firstUnread
}

func (b *inbox) mark(items ...model.StudioAnnouncement) {
	h := b.prefs.Peek()
	if len(items) == 0 || len(items) == 1 && !h.unread(items[0]) {
		return
	}
	h.Read = remember(h.Read, items)
	b.update(h)
}

func (b *inbox) update(h history) {
	b.prefs.Set(h)
	b.dirty = true
	b.flush()
}

const historyKey = "announcements.history"

// 连续方向键切换时只追加一次最新快照写入，避免旧状态覆盖新状态。
func (b *inbox) flush() {
	if !b.dirty || b.path == "" || b.p.Busy(historyKey) {
		return
	}
	b.dirty = false
	path, h := b.path, b.prefs.Peek()
	failure := errors.New(b.p.T("hostThemeMarkSaveFailed"))
	b.p.Do(historyKey, func() error {
		if err := saveHistory(path, h); err != nil {
			return failure
		}
		return nil
	}, nil)
}
