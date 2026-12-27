package customize

import (
	"bytes"
	"encoding/xml"
	"image"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

// 普通分组按最外层动画合成，带裁剪框的精灵图另行保留嵌套动画。
// 在后台一次性分层、裁剪，播放时只变换位图，不逐帧解析 XML 或解码图片。
type motionGroup struct {
	svgByteSpan
	pose kit.WallpaperPose
}

type motionParser struct {
	depth  int
	lookup func(string, string) kit.WallpaperPose
}

func (m aff2d) matrix() ui.Matrix {
	return ui.Matrix{A: float32(m.a), B: float32(m.b), C: float32(m.c), D: float32(m.d), X: float32(m.e), Y: float32(m.f)}
}

func (p *motionParser) start(t xml.StartElement, start, depth int, parent aff2d, res *svgParseResult) {
	if p.depth != 0 || len(res.groups) >= 32 {
		return
	}
	class, _ := svgAttr(t.Attr, "class")
	if class == "" {
		return
	}
	style, _ := svgAttr(t.Attr, "style")
	local := p.lookup(class, style)
	if local == nil {
		local = offsetPose(class, style, res.motion)
	}
	if local == nil {
		return
	}
	pose := parentPose(parent, local)
	if pose == nil {
		return
	}
	for name := range strings.FieldsSeq(class) {
		delete(res.motion.classOpacity, name)
	}
	res.groups = append(res.groups, motionGroup{svgByteSpan{start, start}, pose})
	p.depth = depth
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

// 带负延迟的鱼群等元素在静态合成时已定位到路径中段，播放时按弧长采样相对位移。
func offsetPose(class, style string, hints cssMotionHints) kit.WallpaperPose {
	period := hints.classDur[class]
	if period < .5 || period > 300 {
		return nil
	}
	path := cssPathFnRe.FindStringSubmatch(style)
	if path == nil || path[1] != "offset-path" || len(path[2]) > 4096 {
		return nil
	}
	track := parseMotionPath(path[2])
	if !(track.total > 0 && track.total < 1e5) {
		return nil
	}
	phase := evalMotionProgress(class, style, hints)
	x0, y0, _, _ := track.sample(phase)
	return func(seconds float64) (ui.Matrix, float32) {
		t := math.Mod(phase+seconds/period, 1)
		x, y, _, _ := track.sample(t)
		return ui.Translation(float32(x-x0), float32(y-y0)), float32(min(1, t*25, (1-t)*25))
	}
}

func previewMotion(raw []byte, maxSide int, pixel bool) *kit.WallpaperMotion {
	if len(raw) > 512<<10 || !bytes.Contains(raw, []byte("@keyframes")) {
		return nil
	}
	if motion := kit.ParseWallpaperMotion(raw, min(480, maxSide), pixel); motion != nil {
		return motion
	}
	if !hasEmbeddedRasterImage(raw) && len(raw) <= 32<<10 {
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
	budget := 4 * maxSide * maxSide
	moving := false
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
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
		clear(dst.Pix)
		drawRasterStages(dst, raw, parsed, part, matrix, cache)
		area := motion.AddLayer(dst, parsed.pixelated, pose)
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
			if size := sprite.add(motion, op, cache[op.def.href]); size > 0 {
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
