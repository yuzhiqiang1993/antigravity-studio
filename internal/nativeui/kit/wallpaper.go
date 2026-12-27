package kit

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	"image/draw"
	"io"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// WallpaperMotion 保存一次性离屏解析和裁剪后的有序图层。每个视图独立计时，不保留源 XML 或历史帧。
type WallpaperMotion struct {
	width, height float32
	textWidth     float32
	layers        []wallLayer
}

type wallLayer struct {
	image *ui.Bitmap
	box   ui.Rect
	loop  *wallLoop
	pose  WallpaperPose
	frame func(float64) ui.Rect
}

const (
	maxMotionBytes = 32 << 10
	maxWallLayers  = 24
)

type wallNode struct {
	name, classes, opacity string
	start, open, end       int
	split                  bool
	children               []*wallNode
}

type wallSource struct {
	raw           string
	root          *wallNode
	defs, css     string
	width, height float32
}

var localWallURL = regexp.MustCompile(`^url\(#[a-zA-Z0-9_-]+\)$`)

// 激活动画的子集比主题包验证更窄。不接受脚本、外部或嵌入资源、内联样式、实体和复杂选择器。
func (doc *wallSource) element(tag xml.StartElement) *wallNode {
	if tag.Name.Space != "http://www.w3.org/2000/svg" {
		return nil
	}
	n := &wallNode{name: tag.Name.Local, split: tag.Name.Local == "g"}
	switch n.name {
	case "svg":
		if doc.root != nil {
			return nil
		}
	case "defs", "style", "g", "path", "rect", "polygon", "polyline", "line", "circle", "ellipse", "linearGradient", "radialGradient", "stop", "filter", "feGaussianBlur", "pattern", "mask", "use":
	default:
		return nil
	}
	for _, attr := range tag.Attr {
		key, v := attr.Name.Local, attr.Value
		if attr.Name.Space != "" || strings.HasPrefix(strings.ToLower(key), "on") || key == "style" {
			return nil
		}
		if key != "xmlns" && (strings.ContainsAny(v, ":\\") || strings.Contains(v, "//") ||
			strings.Contains(strings.ToLower(v), "url") && !localWallURL.MatchString(v)) {
			return nil
		}
		if n.name == "svg" {
			switch key {
			case "xmlns", "viewBox", "width", "height", "shape-rendering", "preserveAspectRatio":
			default:
				return nil
			}
		}
		if key != "fill" && key != "stroke" {
			n.split = false
		}
		switch key {
		case "viewBox":
			if n.name != "svg" {
				return nil
			}
			parts := strings.Fields(v)
			if len(parts) != 4 || parts[0] != "0" || parts[1] != "0" {
				return nil
			}
			var ok bool
			doc.width, doc.height, ok = wallPair(parts[2]+" "+parts[3], "", 8192)
			if !ok || min(doc.width, doc.height) < 16 || max(doc.width, doc.height) > 8*min(doc.width, doc.height) {
				return nil
			}
		case "href":
			if !strings.HasPrefix(v, "#") {
				return nil
			}
		case "class":
			if len(v) > 128 {
				return nil
			}
			n.classes = v
		case "opacity":
			n.opacity = v
		}
	}
	return n
}

func readWallSource(raw []byte) *wallSource {
	if len(raw) > maxMotionBytes || !bytes.Contains(raw, []byte("@keyframes")) || !utf8.Valid(raw) {
		return nil
	}
	doc := &wallSource{raw: string(raw)}
	d := xml.NewDecoder(bytes.NewReader(raw))
	var stack []*wallNode
	var css strings.Builder
	nodes := 0
	for {
		start := int(d.InputOffset())
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil
		}
		switch value := token.(type) {
		case xml.StartElement:
			nodes++
			n := doc.element(value)
			if n == nil || nodes > 512 || len(stack) > 24 {
				return nil
			}
			n.start, n.open = start, int(d.InputOffset())
			if len(stack) == 0 {
				if n.name != "svg" || doc.width == 0 || doc.root != nil {
					return nil
				}
				doc.root = n
			} else {
				parent := stack[len(stack)-1]
				if parent.name == "style" {
					return nil
				}
				if n.name == "use" && len(stack) > 1 && stack[1].name == "defs" {
					return nil
				}
				parent.children = append(parent.children, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			n := stack[len(stack)-1]
			n.end = int(d.InputOffset())
			stack = stack[:len(stack)-1]
			if len(stack) == 1 && (n.name == "style" || n.name == "defs") {
				doc.defs += doc.raw[n.start:n.end]
			}
		case xml.CharData:
			if len(stack) > 0 && stack[len(stack)-1].name == "style" {
				css.Write(value)
			} else if len(bytes.TrimSpace(value)) > 0 {
				return nil
			}
		case xml.Comment:
		default:
			return nil
		}
	}
	doc.css = css.String()
	lower := strings.ToLower(doc.css)
	if len(stack) != 0 || doc.root == nil || strings.ContainsAny(doc.css, `\<>`) || strings.Contains(lower, "url") || strings.Contains(lower, "@import") {
		return nil
	}
	return doc
}

type wallPart struct {
	body string
	loop *wallLoop
}

// 相邻静态元素合并成一层。只展开无变换、无蒙版的简单分组，嵌套动画保留外层运动。
func (doc *wallSource) parts(css *wallStyles) []wallPart {
	var parts []wallPart
	animated := 0
	add := func(n *wallNode, prefix, suffix string) {
		if len(parts) > maxWallLayers {
			return
		}
		raw := doc.raw[n.start:n.end]
		loop := css.loop(n.classes, "")
		if loop != nil && len(loop.alpha) > 0 && n.opacity != "" {
			// CSS 的 opacity 关键帧覆盖元素自身的 opacity，降低动效时恢复原值。
			a, ok := wallScalar(n.opacity, "", 1)
			if !ok || a < 0 {
				loop = nil
			} else {
				loop.restAlpha = a
				i := 1 + len(n.name)
				raw = raw[:i] + ` style="opacity:1"` + raw[i:]
			}
		}
		if loop != nil {
			animated++
		}
		body := prefix + raw + suffix
		if loop == nil && len(parts) > 0 && parts[len(parts)-1].loop == nil {
			parts[len(parts)-1].body += body
		} else {
			parts = append(parts, wallPart{body, loop})
		}
	}
	for _, n := range doc.root.children {
		switch {
		case n.name == "defs" || n.name == "style":
			continue
		case n.split && n.open-n.start <= 256:
			for _, child := range n.children {
				add(child, doc.raw[n.start:n.open], "</g>")
			}
		default:
			add(n, "", "")
		}
	}
	if animated == 0 || len(parts) > maxWallLayers {
		return nil
	}
	return parts
}

// ParseWallpaperMotion 仅处理经主题服务安全校验的 SVG。在工作线程调用，返回 nil 时按原静态图显示。
func ParseWallpaperMotion(raw []byte, maxSide int, pixel bool) *WallpaperMotion {
	doc := readWallSource(raw)
	if doc == nil || maxSide < 16 {
		return nil
	}
	css := parseWallStyles(doc.css)
	if css == nil {
		return nil
	}
	parts := doc.parts(css)
	if len(parts) == 0 {
		return nil
	}
	// 预留 1/16 出血区，平移中的云雾和雨丝不会在原边界被截断。限制总栅格工作量和常驻像素。
	w, h := doc.width, doc.height
	maxSide = min(2048, maxSide)
	scale := min(float64(maxSide)/float64(max(w, h)), math.Sqrt(float64(24<<20)/float64(len(parts))/float64(w*h)))
	if pixel {
		// 出血区按原始像素扩展，像素画不在预处理时缩放。
		scale = min(scale, 1.125)
	}
	width, height := max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))
	budget := min(8<<20, 2*maxSide*maxSide)
	prefix := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="%g %g %g %g" preserveAspectRatio="none">`, -w/16, -h/16, w*1.125, h*1.125) + doc.defs
	result := &WallpaperMotion{width: w, height: h}
	moving := false
	for _, part := range parts {
		if len(part.body)+len(prefix) > 2*maxMotionBytes {
			return nil
		}
		svg, err := ui.ParseSVG([]byte(prefix + part.body + "</svg>"))
		if err != nil {
			return nil
		}
		img := svg.Image(width, height, nil)
		area := wallBounds(img)
		if area.Empty() {
			continue
		}
		budget -= area.Dx() * area.Dy()
		if budget < 0 {
			return nil
		}
		if area != img.Bounds() {
			trimmed := image.NewRGBA(image.Rect(0, 0, area.Dx(), area.Dy()))
			draw.Draw(trimmed, trimmed.Bounds(), img, area.Min, draw.Src)
			img = trimmed
		}
		bitmap := ui.NewBitmap(img)
		if pixel {
			bitmap.Pixelated()
		}
		sx, sy := w*1.125/float32(width), h*1.125/float32(height)
		r := ui.Rect{X: float32(area.Min.X)*sx - w/16, Y: float32(area.Min.Y)*sy - h/16, W: float32(area.Dx()) * sx, H: float32(area.Dy()) * sy}
		result.layers = append(result.layers, wallLayer{image: bitmap, box: r, loop: part.loop})
		moving = moving || part.loop != nil
	}
	if !moving {
		return nil
	}
	return result
}

func wallBounds(img *image.RGBA) image.Rectangle {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	box := image.Rectangle{Min: image.Pt(w, h)}
	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride : (y+1)*img.Stride]
		for x := 0; x < w; x++ {
			if row[4*x+3] == 0 {
				continue
			}
			box.Min.X, box.Min.Y = min(box.Min.X, x), min(box.Min.Y, y)
			box.Max.X, box.Max.Y = max(box.Max.X, x+1), y+1
		}
	}
	return box
}

// View 在可见区域按 20 帧请求重绘。隐藏、降低动效或卸载时停止续帧，不创建后台计时器。
func (m *WallpaperMotion) View(fit ui.Fit) ui.Element {
	return m.view(fit, 20, .5)
}

// CoverView 与静态封面一样顶端对齐，缩略图使用较低的刷新率。
func (m *WallpaperMotion) CoverView() ui.Element {
	return m.view(ui.Cover, 12, 0)
}

func (m *WallpaperMotion) view(fit ui.Fit, fps, alignY float32) ui.Element {
	c := ui.Current()
	hidden := c.WindowHidden()
	box := ui.Box().IgnoreInput(true).AccessHidden(true)
	var since time.Time
	var elapsed time.Duration
	var playing bool
	ui.Watch(func() bool { return !hidden.Get() && !c.Preferences().ReduceMotion }, func(on, _ bool) {
		now := c.Now()
		if playing {
			elapsed += now.Sub(since)
		}
		playing, since = on, now
		box.Repaint()
	})
	return box.Draw(func(p *ui.Painter, r ui.Rect) {
		seconds := -1.0
		if playing && !p.ReduceMotion() {
			seconds = (elapsed + p.Now().Sub(since)).Seconds()
			p.AnimationFrameRate(fps)
		}
		m.draw(p, r, fit, seconds, alignY)
	})
}

func (m *WallpaperMotion) draw(p *ui.Painter, r ui.Rect, fit ui.Fit, seconds float64, alignY float32) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	x, y := r.W/m.width, r.H/m.height
	switch fit {
	case ui.Cover:
		x, y = max(x, y), max(x, y)
		// 窄预览窗按所有动画文字的共同范围限制裁剪，避免切换台词时画面忽大忽小。
		if m.textWidth > 0 && x*m.textWidth > r.W {
			x, y = r.W/m.textWidth, r.W/m.textWidth
			alignY = 0
		}
	case ui.Contain:
		x, y = min(x, y), min(x, y)
	}
	viewport := ui.Rect{X: r.X + (r.W-m.width*x)/2, Y: r.Y + (r.H-m.height*y)*alignY, W: m.width * x, H: m.height * y}
	clip := r
	if fit == ui.Contain {
		clip = viewport
	}
	canvas := ui.Scaling(x, y).Then(ui.Translation(viewport.X, viewport.Y))
	p.Clip(clip, 0, func() {
		for _, layer := range m.layers {
			pose, alpha := ui.Identity, float32(1)
			if layer.loop != nil {
				pose, alpha = layer.loop.at(seconds)
			} else if layer.pose != nil && seconds >= 0 {
				pose, alpha = layer.pose(seconds)
			}
			if alpha <= 0 {
				continue
			}
			p.Transform(pose.Then(canvas), func() {
				var src ui.Rect
				if layer.frame != nil {
					src = layer.frame(max(0, seconds))
				}
				p.ImageRegion(layer.image, src, layer.box, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, alpha)})
			})
		}
	})
}

// NewWallpaperMotion 以 SVG 的坐标系装配已在后台合成的图层。
func NewWallpaperMotion(width, height float32) *WallpaperMotion {
	return &WallpaperMotion{width: width, height: height}
}

// AddSprite 复用整张精灵图，裁剪框内的位移只切换源帧，外层变换移动整个精灵。
func (m *WallpaperMotion) AddSprite(sheet *ui.Bitmap, box ui.Rect, pose WallpaperPose, frame func(float64) ui.Rect) {
	m.layers = append(m.layers, wallLayer{image: sheet, box: box, pose: pose, frame: frame})
}

// AddLayer 裁去透明边界，返回常驻像素数供调用方控制整张预览的开销。
func (m *WallpaperMotion) AddLayer(img *image.RGBA, pixel bool, pose WallpaperPose, hasText bool) int {
	b := wallBounds(img)
	if b.Empty() {
		return 0
	}
	sx, sy := m.width/float32(img.Bounds().Dx()), m.height/float32(img.Bounds().Dy())
	r := ui.Rect{X: float32(b.Min.X) * sx, Y: float32(b.Min.Y) * sy, W: float32(b.Dx()) * sx, H: float32(b.Dy()) * sy}
	if hasText {
		margin := min(r.X, m.width-r.X-r.W)
		m.textWidth = max(m.textWidth, m.width-2*max(0, margin-m.width*.02))
	}
	// 调用方会清空并复用画布，整幅图层也必须独立持有像素。
	cropped := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(cropped, cropped.Bounds(), img, b.Min, draw.Src)
	bitmap := ui.NewBitmap(cropped)
	if pixel {
		bitmap.Pixelated()
	}
	m.layers = append(m.layers, wallLayer{image: bitmap, box: r, pose: pose})
	return b.Dx() * b.Dy()
}
