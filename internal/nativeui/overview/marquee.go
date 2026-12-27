package overview

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

// 用实际尺寸的内缩圆角路径截取弧长。跨越起点时拆开两段，流光宽度和速度与旧版一致。
func marquee(p *ui.Painter, r ui.Rect, c s.Color) {
	head := c
	if !p.Theme().Dark {
		head = c.Mix(s.Hex("#000"), .3)
	}
	kit.Marquee(p, r, 12, .34, head, c.Alpha(pair(p.Theme().Dark, .85, .55)))
}
