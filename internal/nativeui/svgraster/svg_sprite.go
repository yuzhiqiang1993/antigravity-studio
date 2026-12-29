package svgraster

import (
	"image"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

// clipPath 或嵌套 <svg> 外侧的动画控制位置和朝向，内侧（含 <image> 自身）的动画在精灵图上切帧。
// 保留各自的时间轴，不依赖主题 ID、CSS 类名或固定帧尺寸。
type spriteMotion struct {
	outer, inner []kit.WallpaperPose
}

func (p *motionParser) sprite(stack []svgStackFrame, frame svgStackFrame, res *svgParseResult) {
	if len(stack) > 32 || len(res.sprites) >= maxRasterLayersPerSVG || !frame.ctm.axisAligned() {
		return
	}
	clipIdx := -1
	for i := 1; i < len(stack); i++ {
		if stack[i].clips {
			clipIdx = i
		}
	}
	if clipIdx < 0 {
		return
	}
	var sprite spriteMotion
	for i := 1; i < len(stack); i++ {
		pose := stack[i].pose
		if pose == nil {
			continue
		}
		if i <= clipIdx {
			sprite.outer = append(sprite.outer, pose)
		} else {
			sprite.inner = append(sprite.inner, pose)
		}
	}
	if frame.pose != nil {
		sprite.inner = append(sprite.inner, frame.pose)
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

func (s spriteMotion) add(motion *kit.WallpaperMotion, op svgRasterOp, img *image.RGBA, viewScaleX, viewScaleY float64) int {
	if img == nil || op.clip == nil || op.clip.empty() {
		return 0
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	m := op.ctm
	sw := parseSVGLength(op.def.w, op.vw, float64(w)) * math.Abs(m.a)
	sh := parseSVGLength(op.def.h, op.vh, float64(h)) * math.Abs(m.d)
	if !(sw > 0 && sh > 0) {
		return 0
	}
	clip := op.clip
	clipW, clipH := clip.x1-clip.x0, clip.y1-clip.y0
	if !op.pixelated && viewScaleX > 0 && viewScaleY > 0 {
		img = downscaleSpriteSheet(img, clipW*viewScaleX, clipH*viewScaleY, sw/clipW, sh/clipH)
		w, h = img.Bounds().Dx(), img.Bounds().Dy()
	}
	sx, sy := float64(w)/sw, float64(h)/sh
	cw, ch := math.Round(clipW*sx), math.Round(clipH*sy)
	if !(cw >= 1 && ch >= 1 && cw <= float64(w) && ch <= float64(h)) || cw == float64(w) && ch == float64(h) {
		return 0
	}
	x, y := m.apply(parseSVGLength(op.def.x, op.vw, 0), parseSVGLength(op.def.y, op.vh, 0))
	box := ui.Rect{X: float32(clip.x0), Y: float32(clip.y0), W: float32(clipW), H: float32(clipH)}
	flip := ui.Identity
	if m.a < 0 || m.d < 0 {
		fx, fy := float32(1), float32(1)
		if m.a < 0 {
			fx = -1
		}
		if m.d < 0 {
			fy = -1
		}
		flip = ui.Scaling(fx, fy).Around(box.X+box.W/2, box.Y+box.H/2)
	}
	sheet := ui.NewBitmap(img)
	if op.pixelated {
		sheet.Pixelated()
	}
	opacity := float32(op.opacity)
	motion.AddSprite(sheet, box, func(seconds float64) (ui.Matrix, float32) {
		pose, alpha := combinePoses(s.outer, seconds)
		return flip.Then(pose), alpha * opacity
	}, func(seconds float64) ui.Rect {
		offset, _ := combinePoses(s.inner, seconds)
		dx := clip.x0 - x - float64(offset.X)
		if m.a < 0 {
			dx = x + float64(offset.X) - clip.x1
		}
		dy := clip.y0 - y - float64(offset.Y)
		if m.d < 0 {
			dy = y + float64(offset.Y) - clip.y1
		}
		left := min(float64(w)-cw, max(0, math.Round(dx*sx)))
		top := min(float64(h)-ch, max(0, math.Round(dy*sy)))
		return ui.Rect{X: float32(left), Y: float32(top), W: float32(cw), H: float32(ch)}
	})
	return w * h
}

// 非像素风大精灵图按目标预览尺寸做单帧整数对齐缩图，避免封面小预览被原始大图耗尽预算。
func downscaleSpriteSheet(src *image.RGBA, dispW, dispH, cols, rows float64) *image.RGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if !(cols >= 1 && rows >= 1) {
		return src
	}
	frameW, frameH := float64(w)/cols, float64(h)/rows
	ratio := min(1, max(dispW*1.25/frameW, dispH*1.25/frameH))
	if ratio >= 0.85 {
		return src
	}
	newW, newH := max(1, int(math.Round(float64(w)*ratio))), max(1, int(math.Round(float64(h)*ratio)))
	nCols, nRows := math.Round(cols), math.Round(rows)
	if math.Abs(cols-nCols) < 0.05 && math.Abs(rows-nRows) < 0.05 {
		newW = max(1, int(math.Round(frameW*ratio))) * int(nCols)
		newH = max(1, int(math.Round(frameH*ratio))) * int(nRows)
	}
	if newW >= w && newH >= h {
		return src
	}
	dst := image.NewRGBA(image.Rect(0, 0, newW, newH))
	sx, sy := float64(w)/float64(newW), float64(h)/float64(newH)
	for py := 0; py < newH; py++ {
		srcY := (float64(py) + 0.5) * sy
		rowOff := py * dst.Stride
		for px := 0; px < newW; px++ {
			r, g, b, a := sampleRGBA(src, w, h, (float64(px)+0.5)*sx, srcY, false)
			off := rowOff + px*4
			dst.Pix[off], dst.Pix[off+1], dst.Pix[off+2], dst.Pix[off+3] = r, g, b, a
		}
	}
	return dst
}
