package customize

import (
	"image"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

// clipPath 外侧的动画控制位置和朝向，内侧的动画在精灵图上选行、选列。
// 保留各自的时间轴，不依赖主题 ID、CSS 类名或固定帧尺寸。
type spriteMotion struct {
	outer, inner []kit.WallpaperPose
}

func (p *motionParser) sprite(stack []svgStackFrame, frame svgStackFrame, res *svgParseResult) {
	if len(stack) > 32 || len(res.sprites) >= maxRasterLayersPerSVG || !frame.ctm.axisAligned() {
		return
	}
	var sprite spriteMotion
	inside := false
	for i := 1; i < len(stack); i++ {
		node := stack[i]
		if node.clips {
			inside = true
		}
		if node.classes == "" {
			continue
		}
		local := p.lookup(node.classes, "")
		if local == nil {
			continue
		}
		pose := parentPose(stack[i-1].ctm, local)
		if pose == nil {
			return
		}
		if inside {
			sprite.inner = append(sprite.inner, pose)
		} else {
			sprite.outer = append(sprite.outer, pose)
		}
	}
	if len(sprite.inner) == 0 {
		return
	}
	if res.sprites == nil {
		res.sprites = make(map[int]spriteMotion)
	}
	res.sprites[frame.startOff] = sprite
}

func combinePoses(poses []kit.WallpaperPose, seconds float64) (ui.Matrix, float32) {
	transform, opacity := ui.Identity, float32(1)
	for _, pose := range poses {
		m, alpha := pose(seconds)
		transform = m.Then(transform)
		opacity *= alpha
	}
	return transform, opacity
}

func (s spriteMotion) add(motion *kit.WallpaperMotion, op svgRasterOp, img *image.RGBA) int {
	if img == nil || op.clip == nil || op.clip.empty() {
		return 0
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	m := op.ctm
	sw := parseSVGLength(op.def.w, op.vw, float64(w)) * m.a
	sh := parseSVGLength(op.def.h, op.vh, float64(h)) * m.d
	if !(sw > 0 && sh > 0) {
		return 0
	}
	clip := op.clip
	sx, sy := float64(w)/sw, float64(h)/sh
	cw, ch := math.Round((clip.x1-clip.x0)*sx), math.Round((clip.y1-clip.y0)*sy)
	if !(cw >= 1 && ch >= 1 && cw <= float64(w) && ch <= float64(h)) || cw == float64(w) && ch == float64(h) {
		return 0
	}
	x, y := m.apply(parseSVGLength(op.def.x, op.vw, 0), parseSVGLength(op.def.y, op.vh, 0))
	box := ui.Rect{X: float32(clip.x0), Y: float32(clip.y0), W: float32(clip.x1 - clip.x0), H: float32(clip.y1 - clip.y0)}
	sheet := ui.NewBitmap(img)
	if op.pixelated {
		sheet.Pixelated()
	}
	opacity := float32(op.opacity)
	motion.AddSprite(sheet, box, func(seconds float64) (ui.Matrix, float32) {
		pose, alpha := combinePoses(s.outer, seconds)
		return pose, alpha * opacity
	}, func(seconds float64) ui.Rect {
		offset, _ := combinePoses(s.inner, seconds)
		left := min(float64(w)-cw, max(0, math.Round((clip.x0-x-float64(offset.X))*sx)))
		top := min(float64(h)-ch, max(0, math.Round((clip.y0-y-float64(offset.Y))*sy)))
		return ui.Rect{X: float32(left), Y: float32(top), W: float32(cw), H: float32(ch)}
	})
	return w * h
}
