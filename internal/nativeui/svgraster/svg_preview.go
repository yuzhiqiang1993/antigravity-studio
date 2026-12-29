package svgraster

import (
	"bytes"
	"encoding/xml"
	"image"
	"math"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

// 预览按文档顺序合成父子变换，裁剪框内的精灵图单独切帧。
// 在后台一次性分层、裁剪，播放时只变换位图，不逐帧解析 XML 或解码图片。
type motionGroup struct {
	svgByteSpan
	pose kit.WallpaperPose
}

type motionParser struct {
	stack  []motionParent
	count  int
	lookup func(string, string) (kit.WallpaperPose, bool)
}

type motionParent struct {
	depth int
	pose  kit.WallpaperPose
}

func (m aff2d) matrix() ui.Matrix {
	return ui.Matrix{A: float32(m.a), B: float32(m.b), C: float32(m.c), D: float32(m.d), X: float32(m.e), Y: float32(m.f)}
}

func (p *motionParser) start(t xml.StartElement, tag []byte, start, depth int, parent aff2d, res *svgParseResult) (kit.WallpaperPose, bool) {
	if t.Name.Local == "use" {
		if href, ok := svgAttr(t.Attr, "href"); ok && strings.HasPrefix(href, "#") {
			if res.references == nil {
				res.references = make(map[int]string)
			}
			res.references[start] = href[1:]
		}
	}
	// 所有预览共用图层上限，嵌套深度另行限制，避免每帧递归过深。
	if p.count >= 256 || len(p.stack) >= 16 {
		return nil, false
	}
	class, _ := svgAttr(t.Attr, "class")
	style, hasStyle := svgAttr(t.Attr, "style")
	selectors := class
	if id, ok := svgAttr(t.Attr, "id"); ok && !strings.ContainsAny(id, " \t\r\n") {
		selectors += " #" + id
	}
	if selectors == "" && !hasStyle {
		return nil, false
	}
	local, alpha := p.lookup(selectors, style)
	if local == nil {
		local = offsetPose(class, style, res.motion)
	}
	if local == nil {
		return nil, false
	}
	pose := parentPose(parent, local)
	if pose == nil {
		return nil, false
	}
	own := pose
	if alpha && t.Name.Local != "image" {
		res.revealElement(tag, start, hasStyle)
	}
	if len(p.stack) > 0 {
		res.groups[len(res.groups)-1].end = start
		outer, inner := p.stack[len(p.stack)-1].pose, pose
		pose = func(seconds float64) (ui.Matrix, float32) {
			a, x := outer(seconds)
			b, y := inner(seconds)
			return b.Then(a), x * y
		}
	}
	p.stack = append(p.stack, motionParent{depth, pose})
	p.count++
	res.groups = append(res.groups, motionGroup{svgByteSpan{start, start}, pose})
	return own, alpha
}

func (p *motionParser) end(frame svgStackFrame, depth, end int, res *svgParseResult) {
	if frame.id != "" {
		if res.targets == nil {
			res.targets = make(map[string]svgByteSpan)
		}
		res.targets[frame.id] = svgByteSpan{frame.startOff, end}
	}
	n := len(p.stack)
	if n == 0 || p.stack[n-1].depth != depth {
		return
	}
	res.groups[len(res.groups)-1].end = end
	p.stack = p.stack[:n-1]
	if n > 1 {
		res.groups = append(res.groups, motionGroup{svgByteSpan{end, end}, p.stack[n-2].pose})
	}
}

// <use> 可能镜像另一帧中的图形。只把本层引用的原始分组放入 defs，
// 避免裁去其他帧时连同被引用的路径一起丢失。
func (p svgParseResult) withVectorRefs(buf, raw []byte, keep []svgByteSpan) []byte {
	var defs []byte
	seen := map[int]bool{}
	for _, sp := range keep {
		ref, ok := p.targets[p.references[sp.start]]
		if !ok || seen[ref.start] {
			continue
		}
		seen[ref.start] = true
		if len(defs)+ref.end-ref.start > len(raw) {
			break
		}
		defs = append(defs, raw[ref.start:ref.end]...)
	}
	if len(defs) == 0 {
		return buf
	}
	defs = append(append([]byte("<defs>"), defs...), "</defs>"...)
	return slices.Insert(buf, p.rootTagEnd, defs...)
}

func parentPose(parent aff2d, local kit.WallpaperPose) kit.WallpaperPose {
	inverse, ok := parent.invert()
	if !ok {
		return nil
	}
	// CSS 变换以当前分组的父坐标系为基准，预栅格化图层以根 viewBox 为基准。
	in, out := inverse.matrix(), parent.matrix()
	return func(seconds float64) (ui.Matrix, float32) {
		m, alpha := local(seconds)
		return in.Then(m).Then(out), alpha
	}
}

// 带负延迟的元素在静态合成时已定位到路径中段，播放时按弧长采样相对位移。
func offsetPose(class, style string, hints cssMotionHints) kit.WallpaperPose {
	path := motionPathData(class, style, hints)
	if path == "" || len(path) > 4096 {
		return nil
	}
	period, phase := evalMotionProgress(class, style, hints)
	if period < .5 || period > 300 {
		return nil
	}
	track := parseMotionPath(path)
	if !(track.total > 0 && track.total < 1e5) {
		return nil
	}
	x0, y0, _, _ := track.sample(phase)
	return func(seconds float64) (ui.Matrix, float32) {
		t := math.Mod(phase+seconds/period, 1)
		x, y, _, _ := track.sample(t)
		return ui.Translation(float32(x-x0), float32(y-y0)), float32(min(1, t*25, (1-t)*25))
	}
}

// PreviewMotion 预处理含 @keyframes 动画的 SVG，将其分层栅格化为可流畅播放的 WallpaperMotion。
func PreviewMotion(raw []byte, maxSide int, pixel bool) *kit.WallpaperMotion {
	if len(raw) > 512<<10 || !bytes.Contains(raw, []byte("@keyframes")) {
		return nil
	}
	parsed := parseSVGRasterScene(raw, pixel, true)
	vb := parsed.rootVB
	if len(parsed.groups) == 0 || vb.x0 != 0 || vb.y0 != 0 || !(vb.x1 >= 16 && vb.y1 >= 16 && vb.x1 <= 8192 && vb.y1 <= 8192) {
		return nil
	}
	w, h := targetRasterSize(vb.x1, vb.y1, maxSide, parsed.pixelated)
	matrix := aff2d{a: float64(w) / vb.x1, d: float64(h) / vb.y1}
	motion := kit.NewWallpaperMotion(float32(vb.x1), float32(vb.y1))
	cache := decodeRasterLayers(parsed.ops)
	ops, vecs := parsed.ops, parsed.vectorSpans
	budget := min(8<<20, 6*maxSide*maxSide)
	moving := false
	var dst *image.RGBA
	flush := func(end int, pose kit.WallpaperPose) {
		if budget <= 0 {
			return
		}
		var part svgParseResult
		for len(ops) > 0 && ops[0].start < end {
			part.ops = append(part.ops, ops[0])
			ops = ops[1:]
		}
		for len(vecs) > 0 && vecs[0].start < end {
			part.vectorSpans = append(part.vectorSpans, vecs[0])
			vecs = vecs[1:]
		}
		if len(part.ops)+len(part.vectorSpans) == 0 {
			return
		}
		var layer *image.RGBA
		animatedText := pose != nil && slices.ContainsFunc(part.vectorSpans, func(sp svgByteSpan) bool { return bytes.HasPrefix(raw[sp.start:sp.end], []byte("<text")) })
		if len(part.ops) == 0 {
			lw, lh := w, h
			// 对话文字单独以更高分辨率栅格化，裁掉留白后再缓存。
			if animatedText {
				lw, lh = targetRasterSize(vb.x1, vb.y1, min(1600, 2*maxSide), false)
			}
			layer = rasterizeVectorSegment(raw, parsed, part.vectorSpans, lw, lh)
			if layer == nil {
				return
			}
		} else {
			if dst == nil {
				dst = image.NewRGBA(image.Rect(0, 0, w, h))
			} else {
				clear(dst.Pix)
			}
			drawRasterStages(dst, raw, parsed, part, matrix, cache)
			layer = dst
		}
		area := motion.AddLayer(layer, parsed.pixelated, pose, animatedText)
		moving = moving || pose != nil && area > 0
		budget -= area
	}
	add := func(end int, pose kit.WallpaperPose) {
		for _, op := range ops {
			if op.start >= end || budget <= 0 {
				break
			}
			sprite, ok := parsed.sprites[op.start]
			if !ok {
				continue
			}
			flush(op.start, pose)
			if budget <= 0 {
				return
			}
			if size := sprite.add(motion, op, cache[op.def.href], matrix.a, matrix.d); size > 0 {
				ops = ops[1:]
				moving = true
				budget -= size
			}
		}
		flush(end, pose)
	}
	for _, group := range parsed.groups {
		add(group.start, nil)
		add(group.end, group.pose)
	}
	add(len(raw), nil)
	if budget <= 0 || !moving {
		return nil
	}
	return motion
}
