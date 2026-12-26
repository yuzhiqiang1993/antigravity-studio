package settings

import (
	"strings"
	"weak"

	"github.com/egoist/mygo/ui"
)

// 父窗口切换语言、隐私模式或主导航时会卸载页面。仅在同一窗口内交接输入，
// 不保留旧 Page、服务、后台回调或完整配置，也不将草稿写入磁盘。
type draft struct {
	tab                      int
	path, pathBase, typeName string
	price                    *priceEditor
	pending                  *change
}

// 仅由 MyGo UI 线程读写。弱引用不延长轻量模式已销毁窗口的生命周期。
var drafts = make(map[weak.Pointer[ui.Context]]draft)

func (e *editor) rememberDrafts() {
	for k := range drafts {
		if k.Value() == nil {
			delete(drafts, k)
		}
	}
	key := weak.Make(ui.Current())
	d, ok := drafts[key]
	delete(drafts, key)
	if ok {
		e.tab = ui.NewSignal(d.tab)
		e.path, e.pathBase = ui.NewSignal(d.path), ui.NewSignal(d.pathBase)
		if !e.Private {
			e.typeName = ui.NewSignal(d.typeName)
			e.pricing = ui.NewSignal(d.price)
			e.restored = d.pending
		}
	}
	ui.OnCleanup(func() {
		d.tab = e.tab.Peek()
		if path, base := e.path.Peek(), e.pathBase.Peek(); strings.TrimSpace(path) != base {
			d.path, d.pathBase = path, base
		} else {
			d.path, d.pathBase = "", ""
		}
		if !e.Private || e.typeName.Peek() != "" {
			d.typeName = e.typeName.Peek()
		}
		if !e.Private || e.pricing.Peek() != nil {
			d.price = e.pricing.Peek()
		}
		if !e.Private {
			d.pending = e.restored
			if pending := e.pending.Peek(); pending != nil {
				// 只持有字段补丁。done 捕获的是旧页面，不允许跨挂载执行。
				d.pending = &change{apply: pending.apply}
			}
		}
		if d.path != d.pathBase || d.typeName != "" || d.price != nil || d.pending != nil {
			drafts[key] = d
		}
	})
}
