package svgraster

import (
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
)

type aff2d struct{ a, b, c, d, e, f float64 }

var affIdentity = aff2d{a: 1, d: 1}

func (m aff2d) mul(n aff2d) aff2d {
	return aff2d{
		a: m.a*n.a + m.c*n.b,
		b: m.b*n.a + m.d*n.b,
		c: m.a*n.c + m.c*n.d,
		d: m.b*n.c + m.d*n.d,
		e: m.a*n.e + m.c*n.f + m.e,
		f: m.b*n.e + m.d*n.f + m.f,
	}
}

func (m aff2d) apply(x, y float64) (float64, float64) {
	return m.a*x + m.c*y + m.e, m.b*x + m.d*y + m.f
}

func (m aff2d) invert() (aff2d, bool) {
	det := m.a*m.d - m.b*m.c
	if math.Abs(det) < 1e-12 {
		return aff2d{}, false
	}
	return aff2d{
		a: m.d / det, b: -m.b / det,
		c: -m.c / det, d: m.a / det,
		e: (m.c*m.f - m.d*m.e) / det,
		f: (m.b*m.e - m.a*m.f) / det,
	}, true
}

func (m aff2d) axisAligned() bool {
	return math.Abs(m.b) < 1e-6 && math.Abs(m.c) < 1e-6 && math.Abs(m.a) > 1e-6 && math.Abs(m.d) > 1e-6
}

type rectF struct{ x0, y0, x1, y1 float64 }

func (r rectF) empty() bool { return r.x1 <= r.x0 || r.y1 <= r.y0 }

func (r rectF) intersect(o rectF) rectF {
	return rectF{x0: max(r.x0, o.x0), y0: max(r.y0, o.y0), x1: min(r.x1, o.x1), y1: min(r.y1, o.y1)}
}

func transformBounds(m aff2d, r rectF) rectF {
	x1, y1 := m.apply(r.x0, r.y0)
	x2, y2 := m.apply(r.x1, r.y0)
	x3, y3 := m.apply(r.x0, r.y1)
	x4, y4 := m.apply(r.x1, r.y1)
	return rectF{
		x0: min(min(x1, x2), min(x3, x4)),
		y0: min(min(y1, y2), min(y3, y4)),
		x1: max(max(x1, x2), max(x3, x4)),
		y1: max(max(y1, y2), max(y3, y4)),
	}
}

type svgImageDef struct {
	href       string
	x, y, w, h string
	par        string
	opacity    string
	classAttr  string
	rendering  string
	hasW, hasH bool
}

type svgRasterOp struct {
	def       svgImageDef
	start     int
	end       int
	ctm       aff2d
	vw, vh    float64
	opacity   float64
	clip      *rectF
	pixelated bool
}

type svgByteSpan struct{ start, end int }

type svgParsedScene struct {
	rootVB      rectF
	rootHasVB   bool
	rootTagEnd  int
	ops         []svgRasterOp
	vectorSpans []svgByteSpan
	imageSpans  []svgByteSpan
}

var (
	svgTransformRe = regexp.MustCompile(`([a-zA-Z]+)\s*\(([^)]*)\)`)
	svgClipRefRe   = regexp.MustCompile(`url\(\s*#([a-zA-Z0-9_-]+)\s*\)`)
	svgStyleBlkRe  = regexp.MustCompile(`(?s)([^{}]+)\{((?:[^{}]|\{[^{}]*\})*)\}`)
	svgPathNumRe   = regexp.MustCompile(`[+-]?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?`)
)

func hasEmbeddedRasterImage(raw []byte) bool {
	if !bytes.Contains(raw, []byte("<image")) {
		return false
	}
	lower := bytes.ToLower(raw)
	for _, prefix := range [][]byte{
		[]byte("data:image/png"),
		[]byte("data:image/jpeg"),
		[]byte("data:image/jpg"),
		[]byte("data:image/webp"),
		[]byte("data:image/avif"),
		[]byte("data:image/gif"),
	} {
		if bytes.Contains(lower, prefix) {
			return true
		}
	}
	return false
}

func svgAttr(attrs []xml.Attr, names ...string) (string, bool) {
	for _, want := range names {
		for _, a := range attrs {
			if a.Name.Local == want {
				return strings.TrimSpace(a.Value), true
			}
		}
	}
	return "", false
}

func parseSVGNum(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimSuffix(s, "px")
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func parseSVGLength(raw string, base, def float64) float64 {
	s := strings.TrimSpace(raw)
	if s == "" {
		return def
	}
	if strings.HasSuffix(s, "%") {
		if v, ok := parseSVGNum(strings.TrimSuffix(s, "%")); ok {
			return v * base / 100
		}
		return def
	}
	if v, ok := parseSVGNum(s); ok {
		return v
	}
	return def
}

func parseSVGViewBox(raw string) (rectF, bool) {
	fields := strings.Fields(strings.ReplaceAll(raw, ",", " "))
	if len(fields) != 4 {
		return rectF{}, false
	}
	x, ok1 := parseSVGNum(fields[0])
	y, ok2 := parseSVGNum(fields[1])
	w, ok3 := parseSVGNum(fields[2])
	h, ok4 := parseSVGNum(fields[3])
	if !ok1 || !ok2 || !ok3 || !ok4 || w <= 0 || h <= 0 {
		return rectF{}, false
	}
	return rectF{x0: x, y0: y, x1: x + w, y1: y + h}, true
}

func parseSVGTransform(raw string) aff2d {
	m := affIdentity
	for _, sub := range svgTransformRe.FindAllStringSubmatch(raw, -1) {
		fn := strings.ToLower(strings.TrimSpace(sub[1]))
		nums := parseFloatList(sub[2])
		var step aff2d
		switch fn {
		case "translate":
			if len(nums) == 1 {
				step = aff2d{a: 1, d: 1, e: nums[0]}
			} else if len(nums) >= 2 {
				step = aff2d{a: 1, d: 1, e: nums[0], f: nums[1]}
			} else {
				continue
			}
		case "scale":
			if len(nums) == 1 {
				step = aff2d{a: nums[0], d: nums[0]}
			} else if len(nums) >= 2 {
				step = aff2d{a: nums[0], d: nums[1]}
			} else {
				continue
			}
		case "rotate":
			if len(nums) < 1 {
				continue
			}
			rad := nums[0] * math.Pi / 180
			co, si := math.Cos(rad), math.Sin(rad)
			rot := aff2d{a: co, b: si, c: -si, d: co}
			if len(nums) >= 3 {
				cx, cy := nums[1], nums[2]
				step = aff2d{a: 1, d: 1, e: cx, f: cy}.mul(rot).mul(aff2d{a: 1, d: 1, e: -cx, f: -cy})
			} else {
				step = rot
			}
		case "matrix":
			if len(nums) >= 6 {
				step = aff2d{a: nums[0], b: nums[1], c: nums[2], d: nums[3], e: nums[4], f: nums[5]}
			} else {
				continue
			}
		default:
			continue
		}
		m = m.mul(step)
	}
	return m
}

func parseFloatList(raw string) []float64 {
	var out []float64
	for _, tok := range svgPathNumRe.FindAllString(raw, 8) {
		if v, err := strconv.ParseFloat(tok, 64); err == nil {
			out = append(out, v)
		}
	}
	return out
}

func viewBoxMatrix(vb rectF, dstW, dstH float64, par string) aff2d {
	vbW, vbH := vb.x1-vb.x0, vb.y1-vb.y0
	if vbW <= 0 || vbH <= 0 || dstW <= 0 || dstH <= 0 {
		return affIdentity
	}
	sx, sy := dstW/vbW, dstH/vbH
	align, slice := parsePAR(par)
	if align == "none" {
		return aff2d{a: sx, d: sy, e: -vb.x0 * sx, f: -vb.y0 * sy}
	}
	scale := min(sx, sy)
	if slice {
		scale = max(sx, sy)
	}
	tx := alignOffset(dstW, vbW*scale, align, true)
	ty := alignOffset(dstH, vbH*scale, align, false)
	return aff2d{a: scale, d: scale, e: tx - vb.x0*scale, f: ty - vb.y0*scale}
}

func parsePAR(raw string) (align string, slice bool) {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return "xMidYMid", false
	}
	if fields[0] == "defer" && len(fields) > 1 {
		fields = fields[1:]
	}
	align = fields[0]
	if len(fields) > 1 && fields[1] == "slice" {
		slice = true
	}
	return align, slice
}

func alignOffset(dst, content float64, align string, horiz bool) float64 {
	gap := dst - content
	if horiz {
		switch {
		case strings.HasPrefix(align, "xMin"):
			return 0
		case strings.HasPrefix(align, "xMax"):
			return gap
		default:
			return gap / 2
		}
	}
	switch {
	case strings.HasSuffix(align, "YMin"):
		return 0
	case strings.HasSuffix(align, "YMax"):
		return gap
	default:
		return gap / 2
	}
}

func parseClipPathBox(name string, attrs []xml.Attr) (rectF, bool) {
	if name == "rect" {
		x, _ := svgAttr(attrs, "x")
		y, _ := svgAttr(attrs, "y")
		w, okW := svgAttr(attrs, "width")
		h, okH := svgAttr(attrs, "height")
		if !okW || !okH {
			return rectF{}, false
		}
		xv, _ := parseSVGNum(x)
		yv, _ := parseSVGNum(y)
		wv, ok1 := parseSVGNum(w)
		hv, ok2 := parseSVGNum(h)
		if !ok1 || !ok2 || wv <= 0 || hv <= 0 {
			return rectF{}, false
		}
		return rectF{x0: xv, y0: yv, x1: xv + wv, y1: yv + hv}, true
	}
	if name != "path" {
		return rectF{}, false
	}
	d, ok := svgAttr(attrs, "d")
	if !ok {
		return rectF{}, false
	}
	return parsePathBBox(d)
}

func parsePathBBox(d string) (rectF, bool) {
	// 覆盖绝对/相对 M/L/H/V 构成的常见裁切路径（如 M0 0h64v64H0z 与多边形 cutN）。
	var cx, cy float64
	box := rectF{x0: math.Inf(1), y0: math.Inf(1), x1: math.Inf(-1), y1: math.Inf(-1)}
	add := func(x, y float64) {
		box.x0, box.y0 = min(box.x0, x), min(box.y0, y)
		box.x1, box.y1 = max(box.x1, x), max(box.y1, y)
	}
	i, cmd := 0, byte(0)
	nextNum := func() (float64, bool) {
		for i < len(d) && (d[i] == ' ' || d[i] == ',' || d[i] == '\t' || d[i] == '\n' || d[i] == '\r') {
			i++
		}
		loc := svgPathNumRe.FindStringIndex(d[i:])
		if loc == nil || loc[0] != 0 {
			return 0, false
		}
		v, err := strconv.ParseFloat(d[i:i+loc[1]], 64)
		i += loc[1]
		return v, err == nil
	}
	for i < len(d) {
		for i < len(d) && (d[i] == ' ' || d[i] == ',' || d[i] == '\t' || d[i] == '\n' || d[i] == '\r') {
			i++
		}
		if i >= len(d) {
			break
		}
		if (d[i] >= 'a' && d[i] <= 'z') || (d[i] >= 'A' && d[i] <= 'Z') {
			cmd = d[i]
			i++
		}
		switch cmd {
		case 'M', 'L':
			x, ok1 := nextNum()
			y, ok2 := nextNum()
			if !ok1 || !ok2 {
				return rectF{}, false
			}
			cx, cy = x, y
			add(cx, cy)
		case 'm', 'l':
			dx, ok1 := nextNum()
			dy, ok2 := nextNum()
			if !ok1 || !ok2 {
				return rectF{}, false
			}
			cx, cy = cx+dx, cy+dy
			add(cx, cy)
		case 'H':
			x, ok := nextNum()
			if !ok {
				return rectF{}, false
			}
			cx = x
			add(cx, cy)
		case 'h':
			dx, ok := nextNum()
			if !ok {
				return rectF{}, false
			}
			cx += dx
			add(cx, cy)
		case 'V':
			y, ok := nextNum()
			if !ok {
				return rectF{}, false
			}
			cy = y
			add(cx, cy)
		case 'v':
			dy, ok := nextNum()
			if !ok {
				return rectF{}, false
			}
			cy += dy
			add(cx, cy)
		case 'Z', 'z':
		default:
			return rectF{}, false
		}
	}
	if math.IsInf(box.x0, 1) || box.empty() {
		return rectF{}, false
	}
	return box, true
}

func parseCSSStyleHints(css string) (classOpacity map[string]float64, pixelated bool) {
	lower := strings.ToLower(css)
	pixelated = strings.Contains(lower, "image-rendering") && strings.Contains(lower, "pixelated")
	classOpacity = map[string]float64{}
	kfZero := map[string]float64{}
	clsAnim := map[string]string{}

	for _, m := range svgStyleBlkRe.FindAllStringSubmatch(css, -1) {
		sel, body := strings.TrimSpace(m[1]), m[2]
		if strings.HasPrefix(sel, "@keyframes ") {
			name := strings.TrimSpace(strings.TrimPrefix(sel, "@keyframes "))
			if op, ok := extractKeyframeZeroOpacity(body); ok {
				kfZero[name] = op
			}
			continue
		}
		if !strings.HasPrefix(sel, ".") || strings.ContainsAny(sel, " >+~:") {
			continue
		}
		cls := strings.TrimPrefix(sel, ".")
		for decl := range strings.SplitSeq(body, ";") {
			k, v, ok := strings.Cut(decl, ":")
			if !ok {
				continue
			}
			k, v = strings.TrimSpace(strings.ToLower(k)), strings.TrimSpace(v)
			if k == "opacity" {
				if op, ok := parseSVGNum(v); ok && op >= 0 && op <= 1 {
					classOpacity[cls] = op
				}
			} else if k == "animation" {
				if fields := strings.Fields(v); len(fields) > 0 {
					clsAnim[cls] = fields[0]
				}
			}
		}
	}
	for cls, anim := range clsAnim {
		if _, exists := classOpacity[cls]; !exists {
			if op, ok := kfZero[anim]; ok {
				classOpacity[cls] = op
			}
		}
	}
	return classOpacity, pixelated
}

func extractKeyframeZeroOpacity(body string) (float64, bool) {
	for _, m := range svgStyleBlkRe.FindAllStringSubmatch(body, -1) {
		sel, decls := strings.TrimSpace(m[1]), m[2]
		isZero := false
		for part := range strings.SplitSeq(sel, ",") {
			p := strings.TrimSpace(part)
			if p == "0%" || p == "from" {
				isZero = true
				break
			}
		}
		if !isZero {
			continue
		}
		for decl := range strings.SplitSeq(decls, ";") {
			k, v, ok := strings.Cut(decl, ":")
			if ok && strings.TrimSpace(strings.ToLower(k)) == "opacity" {
				if op, ok := parseSVGNum(v); ok && op >= 0 && op <= 1 {
					return op, true
				}
			}
		}
	}
	return 0, false
}

// inferRootViewBox 补全缺失 viewBox 的 100% 根 <svg> 尺寸，避免被 MyGo 回退为 300x150。
func inferRootViewBox(raw []byte) (vb rectF, hasRootVB bool, rootTagEnd int) {
	d := xml.NewDecoder(bytes.NewReader(raw))
	depth := 0
	var fallback rectF
	var hasFallback bool
	for {
		tok, err := d.Token()
		if err == io.EOF || err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if t.Name.Local == "svg" {
				if depth == 1 {
					rootTagEnd = int(d.InputOffset())
					if v, ok := svgAttr(t.Attr, "viewBox"); ok {
						if r, ok := parseSVGViewBox(v); ok {
							return r, true, rootTagEnd
						}
					}
					wStr, hasW := svgAttr(t.Attr, "width")
					hStr, hasH := svgAttr(t.Attr, "height")
					if hasW && hasH && !strings.Contains(wStr, "%") && !strings.Contains(hStr, "%") {
						if w, ok1 := parseSVGNum(wStr); ok1 {
							if h, ok2 := parseSVGNum(hStr); ok2 && w > 0 && h > 0 {
								return rectF{x1: w, y1: h}, true, rootTagEnd
							}
						}
					}
				} else if !hasFallback {
					yAttr, _ := svgAttr(t.Attr, "y")
					if yAttr == "" || yAttr == "0" || yAttr == "0%" {
						if v, ok := svgAttr(t.Attr, "viewBox"); ok {
							if r, ok := parseSVGViewBox(v); ok {
								fallback, hasFallback = rectF{x1: r.x1 - r.x0, y1: r.y1 - r.y0}, true
							}
						}
					}
				}
			}
		case xml.EndElement:
			depth--
		}
	}
	if hasFallback {
		return fallback, false, rootTagEnd
	}
	return rectF{x1: 960, y1: 540}, false, rootTagEnd
}
