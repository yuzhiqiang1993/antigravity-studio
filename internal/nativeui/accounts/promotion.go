package accounts

import (
	"maps"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	// 请求释放后卡片留在活跃区的热滞留窗口，覆盖多步 Agent 工具调用空档，避免卡片来回跳动。
	activePromotionHold = 10 * time.Second
	reorderTrailing     = 120 * time.Millisecond
	reorderMaxWait      = 300 * time.Millisecond
)

type promotionEntry struct {
	seq        int
	active     bool
	releasedAt time.Time
}

type promotionState struct {
	tab     int
	nextSeq int
	entries map[string]promotionEntry
}

type orderContext struct {
	tab                   int
	query, tag, group, by string
	untagged, desc        bool
}

func newPromotionState(tab int) promotionState {
	return promotionState{tab: tab, nextSeq: 1, entries: map[string]promotionEntry{}}
}

// reconcilePromotion 推进热滞留状态机：
// - 新活跃账号按出现顺序分配单调递增 seq 立即上浮；
// - 滞留中再次活跃保留原 seq，原地复亮流光且零位移；
// - 请求释放后保留 hold 时长；freezeDemotion 开启时暂缓退回。
func reconcilePromotion(prev promotionState, tab int, activeIDs []string, validIDs map[string]bool, now time.Time, hold time.Duration, freezeDemotion bool) (promotionState, bool) {
	if prev.tab != tab || prev.entries == nil {
		prev = newPromotionState(tab)
	}
	activeSet := make(map[string]bool, len(activeIDs))
	for _, id := range activeIDs {
		activeSet[id] = true
	}
	next := promotionState{tab: tab, nextSeq: max(1, prev.nextSeq), entries: make(map[string]promotionEntry, len(prev.entries)+len(activeIDs))}
	changed := false
	for id, item := range prev.entries {
		if !validIDs[id] {
			changed = true
			continue
		}
		if activeSet[id] {
			if item.active && item.releasedAt.IsZero() {
				next.entries[id] = item
			} else {
				changed = true
				next.entries[id] = promotionEntry{seq: item.seq, active: true}
			}
			continue
		}
		released := item.releasedAt
		if item.active || released.IsZero() {
			released = now
		}
		if !freezeDemotion && now.Sub(released) >= hold {
			changed = true
			continue
		}
		if !item.active && item.releasedAt.Equal(released) {
			next.entries[id] = item
		} else {
			changed = true
			next.entries[id] = promotionEntry{seq: item.seq, active: false, releasedAt: released}
		}
	}
	for _, id := range activeIDs {
		if _, exists := next.entries[id]; exists || !validIDs[id] {
			continue
		}
		changed = true
		next.entries[id] = promotionEntry{seq: next.nextSeq, active: true}
		next.nextSeq++
	}
	if !changed && len(next.entries) == len(prev.entries) {
		return prev, false
	}
	return next, true
}

func (s promotionState) nextExpiry(now time.Time, hold time.Duration) (time.Duration, bool) {
	var nearest time.Duration
	found := false
	for _, item := range s.entries {
		if item.active || item.releasedAt.IsZero() {
			continue
		}
		left := max(0, hold-now.Sub(item.releasedAt))
		if !found || left < nearest {
			nearest, found = left, true
		}
	}
	return nearest, found
}

func (s promotionState) orderMap() map[string]int {
	if len(s.entries) == 0 {
		return nil
	}
	out := make(map[string]int, len(s.entries))
	for id, item := range s.entries {
		out[id] = item.seq
	}
	return out
}

// applyActivePromotion 在静态筛选与排序之上叠加运行态稳定分区：
// 1. 当前登录宿主账号置顶；
// 2. 活跃或处于热滞留期的非宿主账号按首次上浮 FIFO 排在宿主之后；
// 3. 其余常规可用账号保持原有顺序；
// 4. 其余不可用/耗尽账号沉底。
func applyActivePromotion(rows []*entry, promoted map[string]int, tab int) []*entry {
	if len(rows) <= 1 || len(promoted) == 0 {
		return rows
	}
	type lifted struct {
		e   *entry
		seq int
	}
	hosts := make([]*entry, 0, 2)
	active := make([]lifted, 0, len(promoted))
	regular := make([]*entry, 0, len(rows))
	bad := make([]*entry, 0, 4)
	for _, e := range rows {
		if e.login != "" {
			hosts = append(hosts, e)
			continue
		}
		if seq, ok := promoted[e.ID]; ok {
			active = append(active, lifted{e: e, seq: seq})
			continue
		}
		if isUnavailable(e, tab) {
			bad = append(bad, e)
		} else {
			regular = append(regular, e)
		}
	}
	if len(active) == 0 {
		return rows
	}
	slices.SortFunc(active, func(a, b lifted) int { return a.seq - b.seq })
	next := make([]*entry, 0, len(rows))
	next = append(next, hosts...)
	for _, item := range active {
		next = append(next, item.e)
	}
	next = append(next, regular...)
	next = append(next, bad...)
	if slices.Equal(next, rows) {
		return rows
	}
	return next
}

func (v *page) activeIDsFor(d *snapshot, tab int, active map[activityKey][]accountSession) ([]string, map[string]bool) {
	if d == nil {
		return nil, nil
	}
	family := []string{gemini, claude}[tab]
	valid := make(map[string]bool, len(d.accounts))
	var ids []string
	for _, e := range d.accounts {
		valid[e.ID] = true
		if len(active[activityKey{e.ID, family}]) > 0 || len(active[activityKey{emailKey(e), family}]) > 0 {
			ids = append(ids, e.ID)
		}
	}
	return ids, valid
}

// trackPromotion 追踪当前模型页签的活跃上浮与 10 秒热滞留，窗口隐藏或卸载时释放定时器。
func (v *page) trackPromotion() {
	ctx := ui.Current()
	hidden := ctx.WindowHidden()
	focused := ctx.WindowActive()
	state := newPromotionState(v.tab.Peek())
	var cancelExpiry func()
	stopTimer := func() {
		if cancelExpiry != nil {
			cancelExpiry()
			cancelExpiry = nil
		}
	}
	ui.Watch(focused.Get, func(on, _ bool) {
		if !on {
			v.gridHovered.Set(false)
		}
	})
	var sync func()
	sync = func() {
		stopTimer()
		if hidden.Peek() {
			return
		}
		d := v.data.Peek()
		tab := v.tab.Peek()
		activeIDs, validIDs := v.activeIDsFor(d, tab, v.active.Peek())
		frozen := v.gridHovered.Peek()
		now := ctx.Now()
		state, _ = reconcilePromotion(state, tab, activeIDs, validIDs, now, activePromotionHold, frozen)
		nextOrder := state.orderMap()
		if !maps.Equal(v.promoted.Peek(), nextOrder) {
			v.promoted.Set(nextOrder)
		}
		if !frozen {
			if delay, ok := state.nextExpiry(now, activePromotionHold); ok {
				cancelExpiry = ctx.After(max(16*time.Millisecond, delay), sync)
			}
		}
	}
	var trackRev uint64
	ui.Watch(func() uint64 {
		v.data.Get()
		v.tab.Get()
		v.active.Get()
		v.gridHovered.Get()
		hidden.Get()
		trackRev++
		return trackRev
	}, func(_, _ uint64) {
		if hidden.Peek() {
			stopTimer()
			v.gridHovered.Set(false)
			return
		}
		sync()
	})
	ui.OnCleanup(stopTimer)
}

func (v *page) orderKey() orderContext {
	return orderContext{
		tab: v.tab.Get(), query: v.query.Get(), tag: v.tag.Get(), group: v.group.Get(),
		by: v.by.Get(), untagged: v.untagged.Get(), desc: v.desc.Get(),
	}
}

func sameOrderIDs(a, b []*entry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID {
			return false
		}
	}
	return true
}

func remapByOrder(items []*entry, ids []string) ([]*entry, bool) {
	if len(items) != len(ids) {
		return nil, false
	}
	byID := make(map[string]*entry, len(items))
	for _, e := range items {
		byID[e.ID] = e
	}
	out := make([]*entry, len(ids))
	for i, id := range ids {
		e, ok := byID[id]
		if !ok {
			return nil, false
		}
		out[i] = e
	}
	return out, true
}

// coalesceOrder 合并短时间内的连续自动重排（120ms 防抖 / 300ms 最长等待），
// 悬停在网格上时冻结自动换位但持续刷新卡片数据；用户切筛选/排序或增删成员时立即生效。
func (v *page) coalesceOrder() {
	ctx := ui.Current()
	var committedIDs []string
	var committedKey orderContext
	var pending []*entry
	var trailing, maximum func()
	clearTimers := func() {
		if trailing != nil {
			trailing()
			trailing = nil
		}
		if maximum != nil {
			maximum()
			maximum = nil
		}
		pending = nil
	}
	commit := func(items []*entry, key orderContext) {
		clearTimers()
		committedKey = key
		committedIDs = make([]string, len(items))
		for i, e := range items {
			committedIDs[i] = e.ID
		}
		v.ordered.Set(items)
	}
	var orderRev uint64
	ui.Watch(func() uint64 {
		v.visible.Get()
		v.orderKey()
		v.gridHovered.Get()
		orderRev++
		return orderRev
	}, func(_, _ uint64) {
		items := v.visible.Peek()
		key := orderContext{
			tab: v.tab.Peek(), query: v.query.Peek(), tag: v.tag.Peek(), group: v.group.Peek(),
			by: v.by.Peek(), untagged: v.untagged.Peek(), desc: v.desc.Peek(),
		}
		frozen := v.gridHovered.Peek()
		reduced := ctx.Preferences().ReduceMotion
		if len(items) == 0 {
			v.gridHovered.Set(false)
			commit(nil, key)
			return
		}
		// 首次加载、用户主动切换筛选/排序、减少动态或成员增删时立即落位。
		mapped, sameMembers := remapByOrder(items, committedIDs)
		if reduced || len(committedIDs) == 0 || key != committedKey || !sameMembers {
			commit(items, key)
			return
		}
		if sameOrderIDs(items, mapped) {
			clearTimers()
			v.ordered.Set(items)
			return
		}
		// 保持旧顺序但同步刷新每张卡片的最新数据（流光、额度、状态）。
		v.ordered.Set(mapped)
		if frozen {
			clearTimers()
			return
		}
		pending = items
		flush := func() {
			if next := pending; next != nil {
				commit(next, key)
			}
		}
		if trailing != nil {
			trailing()
		}
		trailing = ctx.After(reorderTrailing, flush)
		if maximum == nil {
			maximum = ctx.After(reorderMaxWait, flush)
		}
	})
	ui.OnCleanup(clearTimers)
}
