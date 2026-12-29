package svgraster

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"fmt"
	"image"
	"io"
	"math"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/wallpaper"
)

const (
	maxRasterLayersPerSVG = 128
	maxVectorSegments     = 6
)

type svgStackFrame struct {
	name      string
	id        string
	pose      wallpaper.Pose
	clips     bool
	ctm       aff2d
	vw, vh    float64
	opacity   float64
	clip      *rectF
	inDefs    bool
	inClip    string
	inStyle   bool
	startOff  int
	vectorHit bool
}

type svgParseResult struct {
	rootVB       rectF
	rootHasVB    bool
	rootTagEnd   int
	pixelated    bool
	motion       cssMotionHints
	ops          []svgRasterOp
	vectorSpans  []svgByteSpan
	imageSpans   []svgByteSpan
	groups       []motionGroup
	references   map[int]string
	targets      map[string]svgByteSpan
	opacityEdits []opacityEdit
	sprites      map[int]spriteMotion
}

// RenderWithRasterImages 将含内嵌位图 <image>（PNG/JPEG/WebP/AVIF）的 SVG 按文档层叠顺序合成为位图。
func RenderWithRasterImages(raw []byte, maxSide int, pixel bool) (*ui.Bitmap, bool) {
	dst, pixelated, ok := CompositeImage(raw, maxSide, pixel)
	if !ok {
		return nil, false
	}
	bm := ui.NewBitmap(dst)
	if pixelated {
		bm.Pixelated()
	}
	return bm, true
}

// CompositeImage 将含内嵌位图 <image> 的 SVG 栅格合成为 RGBA 位图，供预览与测试复用。
func CompositeImage(raw []byte, maxSide int, pixel bool) (*image.RGBA, bool, bool) {
	if !hasEmbeddedRasterImage(raw) || maxSide < 16 {
		return nil, false, false
	}
	parsed := parseSVGRasterScene(raw, pixel, false)
	if len(parsed.ops) == 0 {
		return nil, false, false
	}
	vbW, vbH := parsed.rootVB.x1-parsed.rootVB.x0, parsed.rootVB.y1-parsed.rootVB.y0
	if vbW <= 0 || vbH <= 0 {
		return nil, false, false
	}
	outW, outH := targetRasterSize(vbW, vbH, maxSide, parsed.pixelated)
	dst := image.NewRGBA(image.Rect(0, 0, outW, outH))
	rootToPx := aff2d{
		a: float64(outW) / vbW,
		d: float64(outH) / vbH,
		e: -parsed.rootVB.x0 * float64(outW) / vbW,
		f: -parsed.rootVB.y0 * float64(outH) / vbH,
	}

	drawnAny := drawRasterStages(dst, raw, parsed, parsed, rootToPx, decodeRasterLayers(parsed.ops))
	if !drawnAny {
		return nil, false, false
	}
	return dst, parsed.pixelated, true
}

func drawRasterStages(dst *image.RGBA, raw []byte, parsed, part svgParseResult, rootToPx aff2d, imgCache map[string]*image.RGBA) bool {
	outW, outH := dst.Bounds().Dx(), dst.Bounds().Dy()
	batches := planCompositeStages(part)
	drawnAny := false
	for _, stage := range batches {
		if len(stage.vectors) > 0 {
			if vecImg := rasterizeVectorSegment(raw, parsed, stage.vectors, outW, outH); vecImg != nil {
				blendImageOver(dst, vecImg)
			}
		}
		for _, op := range stage.images {
			src := imgCache[op.def.href]
			if src == nil {
				continue
			}
			drawSVGImageOp(dst, src, op, rootToPx)
			drawnAny = true
		}
	}
	return drawnAny
}

func targetRasterSize(vbW, vbH float64, maxSide int, pixelated bool) (int, int) {
	capSide := min(max(maxSide, 64), 1600)
	scale := float64(capSide) / max(vbW, vbH)
	if pixelated && max(vbW, vbH) <= float64(capSide) {
		scale = max(1, math.Floor(scale))
	}
	w, h := max(1, int(math.Round(vbW*scale))), max(1, int(math.Round(vbH*scale)))
	if int64(w)*int64(h) > 2500000 {
		shrink := math.Sqrt(2500000 / float64(w*h))
		w, h = max(1, int(float64(w)*shrink)), max(1, int(float64(h)*shrink))
	}
	return w, h
}

func parseSVGRasterScene(raw []byte, pixel, animate bool) svgParseResult {
	rootVB, rootHasVB, rootTagEnd := inferRootViewBox(raw)
	res := svgParseResult{rootVB: rootVB, rootHasVB: rootHasVB, rootTagEnd: rootTagEnd, pixelated: pixel}

	cssBuf := extractStyleText(raw)
	classOpacity, cssPixel := parseCSSStyleHints(cssBuf)
	hints := parseCSSMotionHints(cssBuf, classOpacity)
	res.pixelated = res.pixelated || cssPixel
	res.motion = hints
	var motion motionParser
	if animate {
		motion.lookup = wallpaper.PreviewPoses(cssBuf)
	}

	clipBoxes := map[string]rectF{}
	defImages := map[string]svgImageDef{}
	d := xml.NewDecoder(bytes.NewReader(raw))
	var stack []svgStackFrame
	for {
		start := int(d.InputOffset())
		tok, err := d.Token()
		if err == io.EOF || err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			parent := svgStackFrame{ctm: affIdentity, vw: rootVB.x1 - rootVB.x0, vh: rootVB.y1 - rootVB.y0, opacity: 1}
			if len(stack) > 0 {
				parent = stack[len(stack)-1]
			}
			frame := enterSVGElement(t, start, len(stack) == 0, parent, rootVB, clipBoxes, hints)
			if animate && !frame.inDefs && !frame.inStyle && len(stack) > 0 {
				if frame.name != "image" {
					frame.id, _ = svgAttr(t.Attr, "id")
				}
				var alpha bool
				frame.pose, alpha = motion.start(t, raw[start:d.InputOffset()], start, len(stack), parent.ctm, &res)
				if alpha {
					frame.opacity = parent.opacity
				}
				if frame.name == "image" && frame.clip != nil {
					motion.sprite(stack, frame, &res)
				}
			}
			if frame.inClip != "" && !frame.inDefs {
				if b, ok := parseClipPathBox(t.Name.Local, t.Attr); ok {
					clipBoxes[frame.inClip] = b
				}
			} else if parent.inClip != "" {
				if b, ok := parseClipPathBox(t.Name.Local, t.Attr); ok {
					clipBoxes[parent.inClip] = b
				}
			}
			stack = append(stack, frame)
		case xml.EndElement:
			if len(stack) == 0 {
				continue
			}
			frame := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			end := int(d.InputOffset())
			if animate {
				motion.end(frame, len(stack), end, &res)
			}
			handleSVGEndElement(raw, frame, end, clipBoxes, defImages, classOpacity, &res)
		}
	}
	return res
}

func extractStyleText(raw []byte) string {
	d := xml.NewDecoder(bytes.NewReader(raw))
	var b strings.Builder
	inStyle := false
	for {
		tok, err := d.Token()
		if err == io.EOF || err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "style" {
				inStyle = true
			}
		case xml.EndElement:
			if t.Name.Local == "style" {
				inStyle = false
			}
		case xml.CharData:
			if inStyle {
				b.Write(t)
				b.WriteByte('\n')
			}
		}
	}
	return b.String()
}

func enterSVGElement(
	t xml.StartElement,
	start int,
	isRoot bool,
	parent svgStackFrame,
	rootVB rectF,
	clipBoxes map[string]rectF,
	hints cssMotionHints,
) svgStackFrame {
	name := t.Name.Local
	f := svgStackFrame{
		name:     name,
		ctm:      parent.ctm,
		vw:       parent.vw,
		vh:       parent.vh,
		opacity:  parent.opacity,
		clip:     parent.clip,
		inDefs:   parent.inDefs || name == "defs" || name == "symbol" || name == "mask" || name == "pattern",
		inClip:   parent.inClip,
		inStyle:  parent.inStyle || name == "style",
		startOff: start,
	}
	if name == "clipPath" {
		if id, ok := svgAttr(t.Attr, "id"); ok {
			f.inClip = id
		}
		f.inDefs = true
		return f
	}
	cls, _ := svgAttr(t.Attr, "class")
	if st, ok := svgAttr(t.Attr, "style"); ok {
		if m, _, ok := evalMotionTransform(cls, st, hints); ok {
			f.ctm = f.ctm.mul(m)
		}
	}
	if tr, ok := svgAttr(t.Attr, "transform"); ok {
		f.ctm = f.ctm.mul(parseSVGTransform(tr))
	}
	if opStr, ok := svgAttr(t.Attr, "opacity"); ok {
		if op, ok := parseSVGNum(opStr); ok && op >= 0 && op <= 1 {
			f.opacity *= op
		}
	} else if cls != "" {
		for c := range strings.FieldsSeq(cls) {
			if op, ok := hints.classOpacity[c]; ok {
				f.opacity *= op
				break
			}
		}
	}
	if cp, ok := svgAttr(t.Attr, "clip-path"); ok {
		if m := svgClipRefRe.FindStringSubmatch(cp); m != nil {
			if box, ok := clipBoxes[m[1]]; ok {
				mapped := transformBounds(f.ctm, box)
				if f.clip != nil {
					mapped = f.clip.intersect(mapped)
				}
				f.clip = &mapped
				f.clips = true
			}
		}
	}
	if name == "svg" {
		if isRoot {
			f.vw, f.vh = rootVB.x1-rootVB.x0, rootVB.y1-rootVB.y0
			f.ctm = affIdentity
			return f
		}
		xStr, _ := svgAttr(t.Attr, "x")
		yStr, _ := svgAttr(t.Attr, "y")
		wStr, _ := svgAttr(t.Attr, "width")
		hStr, _ := svgAttr(t.Attr, "height")
		x := parseSVGLength(xStr, parent.vw, 0)
		y := parseSVGLength(yStr, parent.vh, 0)
		w := parseSVGLength(wStr, parent.vw, parent.vw)
		h := parseSVGLength(hStr, parent.vh, parent.vh)
		f.ctm = f.ctm.mul(aff2d{a: 1, d: 1, e: x, f: y})
		if ov, _ := svgAttr(t.Attr, "overflow"); ov != "visible" && w > 0 && h > 0 {
			mapped := transformBounds(f.ctm, rectF{x1: w, y1: h})
			if f.clip != nil {
				mapped = f.clip.intersect(mapped)
			}
			f.clip = &mapped
			f.clips = true
		}
		if vbStr, ok := svgAttr(t.Attr, "viewBox"); ok {
			if vb, ok := parseSVGViewBox(vbStr); ok {
				par, _ := svgAttr(t.Attr, "preserveAspectRatio")
				f.ctm = f.ctm.mul(viewBoxMatrix(vb, w, h, par))
				f.vw, f.vh = vb.x1-vb.x0, vb.y1-vb.y0
				return f
			}
		}
		f.vw, f.vh = w, h
	}
	return f
}

func handleSVGEndElement(
	raw []byte,
	frame svgStackFrame,
	end int,
	clipBoxes map[string]rectF,
	defImages map[string]svgImageDef,
	classOpacity map[string]float64,
	res *svgParseResult,
) {
	if frame.inStyle || frame.inClip != "" {
		return
	}
	tagBytes := raw[frame.startOff:end]
	if frame.name == "image" {
		def, id, isRaster := parseImageTag(tagBytes)
		if !isRaster {
			return
		}
		if frame.inDefs {
			if id != "" {
				defImages[id] = def
			}
			return
		}
		res.imageSpans = append(res.imageSpans, svgByteSpan{frame.startOff, end})
		if len(res.ops) < maxRasterLayersPerSVG {
			res.ops = append(res.ops, svgRasterOp{
				def: def, start: frame.startOff, end: end,
				ctm: frame.ctm, vw: frame.vw, vh: frame.vh,
				opacity: frame.opacity, clip: frame.clip,
				pixelated: res.pixelated || strings.Contains(strings.ToLower(def.rendering), "pixelated"),
			})
		}
		return
	}
	if frame.inDefs {
		return
	}
	if frame.name == "use" {
		if op, ok := resolveUseRasterImage(tagBytes, frame, end, defImages, classOpacity, res.pixelated); ok {
			res.imageSpans = append(res.imageSpans, svgByteSpan{frame.startOff, end})
			if len(res.ops) < maxRasterLayersPerSVG {
				res.ops = append(res.ops, op)
			}
			return
		}
		res.vectorSpans = append(res.vectorSpans, svgByteSpan{frame.startOff, end})
		return
	}
	switch frame.name {
	case "rect", "circle", "ellipse", "line", "polyline", "polygon", "path", "text":
		res.vectorSpans = append(res.vectorSpans, svgByteSpan{frame.startOff, end})
	}
}

func parseImageTag(tagBytes []byte) (def svgImageDef, id string, isRaster bool) {
	d := xml.NewDecoder(bytes.NewReader(tagBytes))
	tok, err := d.Token()
	if err != nil {
		return svgImageDef{}, "", false
	}
	se, ok := tok.(xml.StartElement)
	if !ok {
		return svgImageDef{}, "", false
	}
	href, _ := svgAttr(se.Attr, "href")
	lower := strings.ToLower(href)
	if !strings.HasPrefix(lower, "data:image/") || strings.HasPrefix(lower, "data:image/svg+xml") {
		return svgImageDef{}, "", false
	}
	id, _ = svgAttr(se.Attr, "id")
	def.href = href
	def.x, _ = svgAttr(se.Attr, "x")
	def.y, _ = svgAttr(se.Attr, "y")
	def.w, def.hasW = svgAttr(se.Attr, "width")
	def.h, def.hasH = svgAttr(se.Attr, "height")
	def.par, _ = svgAttr(se.Attr, "preserveAspectRatio")
	def.opacity, _ = svgAttr(se.Attr, "opacity")
	def.classAttr, _ = svgAttr(se.Attr, "class")
	def.rendering, _ = svgAttr(se.Attr, "image-rendering")
	return def, id, true
}

func resolveUseRasterImage(
	tagBytes []byte,
	frame svgStackFrame,
	end int,
	defImages map[string]svgImageDef,
	classOpacity map[string]float64,
	pixelated bool,
) (svgRasterOp, bool) {
	d := xml.NewDecoder(bytes.NewReader(tagBytes))
	tok, err := d.Token()
	if err != nil {
		return svgRasterOp{}, false
	}
	se, ok := tok.(xml.StartElement)
	if !ok {
		return svgRasterOp{}, false
	}
	href, ok := svgAttr(se.Attr, "href")
	if !ok || !strings.HasPrefix(href, "#") {
		return svgRasterOp{}, false
	}
	def, ok := defImages[strings.TrimPrefix(href, "#")]
	if !ok {
		return svgRasterOp{}, false
	}
	ctm := frame.ctm
	if xStr, ok := svgAttr(se.Attr, "x"); ok {
		x := parseSVGLength(xStr, frame.vw, 0)
		yStr, _ := svgAttr(se.Attr, "y")
		y := parseSVGLength(yStr, frame.vh, 0)
		ctm = ctm.mul(aff2d{a: 1, d: 1, e: x, f: y})
	} else if yStr, ok := svgAttr(se.Attr, "y"); ok {
		ctm = ctm.mul(aff2d{a: 1, d: 1, f: parseSVGLength(yStr, frame.vh, 0)})
	}
	op := frame.opacity
	if def.opacity != "" {
		if v, ok := parseSVGNum(def.opacity); ok && v >= 0 && v <= 1 {
			op *= v
		}
	} else if def.classAttr != "" {
		for c := range strings.FieldsSeq(def.classAttr) {
			if v, ok := classOpacity[c]; ok {
				op *= v
				break
			}
		}
	}
	return svgRasterOp{
		def: def, start: frame.startOff, end: end,
		ctm: ctm, vw: frame.vw, vh: frame.vh, opacity: op, clip: frame.clip,
		pixelated: pixelated || strings.Contains(strings.ToLower(def.rendering), "pixelated"),
	}, true
}

type compositeStage struct {
	vectors []svgByteSpan
	images  []svgRasterOp
}

func planCompositeStages(parsed svgParseResult) []compositeStage {
	var stages []compositeStage
	vi, ii := 0, 0
	for vi < len(parsed.vectorSpans) || ii < len(parsed.ops) {
		var vecs []svgByteSpan
		for vi < len(parsed.vectorSpans) && (ii >= len(parsed.ops) || parsed.vectorSpans[vi].start < parsed.ops[ii].start) {
			vecs = append(vecs, parsed.vectorSpans[vi])
			vi++
		}
		var imgs []svgRasterOp
		for ii < len(parsed.ops) && (vi >= len(parsed.vectorSpans) || parsed.ops[ii].start < parsed.vectorSpans[vi].start) {
			imgs = append(imgs, parsed.ops[ii])
			ii++
		}
		if len(stages) >= maxVectorSegments && len(stages) > 0 {
			last := &stages[len(stages)-1]
			last.vectors = append(last.vectors, vecs...)
			last.images = append(last.images, imgs...)
			continue
		}
		stages = append(stages, compositeStage{vectors: vecs, images: imgs})
	}
	return stages
}

func rasterizeVectorSegment(raw []byte, parsed svgParseResult, keep []svgByteSpan, outW, outH int) *image.RGBA {
	keepSet := make(map[int]bool, len(keep))
	for _, sp := range keep {
		keepSet[sp.start] = true
	}
	// 不把大段 Base64 复制到每一层，只保留该层矢量及其父级变换。
	skip := slices.Clone(parsed.imageSpans)
	for _, sp := range parsed.vectorSpans {
		if !keepSet[sp.start] {
			skip = append(skip, sp)
		}
	}
	slices.SortFunc(skip, func(a, b svgByteSpan) int { return cmp.Compare(a.start, b.start) })
	buf := parsed.vectorBytes(raw, skip)
	if len(parsed.references) > 0 {
		buf = parsed.withVectorRefs(buf, raw, keep)
	}
	if !parsed.rootHasVB && parsed.rootTagEnd > 1 && parsed.rootTagEnd <= len(buf) {
		inject := fmt.Sprintf(` viewBox="0 0 %g %g"`, parsed.rootVB.x1-parsed.rootVB.x0, parsed.rootVB.y1-parsed.rootVB.y0)
		pos := parsed.rootTagEnd - 1
		patched := make([]byte, 0, len(buf)+len(inject))
		patched = append(patched, buf[:pos]...)
		patched = append(patched, inject...)
		patched = append(patched, buf[pos:]...)
		buf = patched
	}
	buf = materializeStaticCSSMotion(buf, parsed.motion)
	svgDoc, err := ui.ParseSVG(buf)
	if err != nil {
		return nil
	}
	return svgDoc.Image(outW, outH, nil)
}
