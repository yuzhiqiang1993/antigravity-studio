package overview

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

// 沿目标卡片圆角绘制内裁光学流光，直接使用清澈会话色，不再混黑发脏。
func marquee(p *ui.Painter, r ui.Rect, c s.Color) {
	kit.Marquee(p, r, 12, .34, c, c)
}
