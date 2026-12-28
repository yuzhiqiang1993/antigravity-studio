package kit

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// 只播放无限循环的数值关键帧。原 SVG 的绘制属性仍由 MyGo 解析。
var (
	wallTimingFunction = regexp.MustCompile(`(?:steps|cubic-bezier)\([^()]*\)`)
	wallBlock          = regexp.MustCompile(`(?s)^([^{}]+)\{((?:[^{}]|\{[^{}]*\})*)\}`)
	wallClass          = regexp.MustCompile(`^\.[a-zA-Z_][a-zA-Z_0-9-]*$`)
	wallNumber         = regexp.MustCompile(`^-?(?:[0-9]*\.)?[0-9]+$`)
	wallTime           = regexp.MustCompile(`^-?(?:[0-9]*\.)?[0-9]+m?s$`)
	wallEasing         = map[string]ui.Easing{
		"linear": ui.Linear, "ease": ui.CubicBezier(.25, .1, .25, 1),
		"ease-in": ui.CubicBezier(.42, 0, 1, 1), "ease-out": ui.CubicBezier(0, 0, .58, 1),
		"ease-in-out": ui.CubicBezier(.42, 0, .58, 1),
	}
)

type wallStyles struct {
	classes map[string]string
	frames  map[string]wallFrames
	preview bool
}

type wallLoop struct {
	wallFrames
	period, delay      float64
	ease               ui.Easing
	alternate, reverse bool
	origin             ui.Point
	restAlpha          float32
}

const (
	moveX = iota
	moveY
	scaleX
	scaleY
	rotation
	preRotation
	skewX
	opacityChannel
)

type wallValues [8]float32

var wallRest = wallValues{scaleX: 1, scaleY: 1, opacityChannel: 1}

type wallKey struct {
	at     float32
	values wallValues
}

type wallFrames struct {
	pose, alpha []wallKey
}

func wallScalar(raw, unit string, limit float32) (float32, bool) {
	raw = strings.TrimSpace(raw)
	if raw != "0" && !strings.HasSuffix(raw, unit) {
		return 0, false
	}
	raw = strings.TrimSuffix(raw, unit)
	if len(raw) > 16 || !wallNumber.MatchString(raw) {
		return 0, false
	}
	v, err := strconv.ParseFloat(raw, 32)
	return float32(v), err == nil && math.Abs(v) <= float64(limit)
}

func wallPair(raw, unit string, limit float32) (float32, float32, bool) {
	parts := strings.Fields(strings.ReplaceAll(raw, ",", " "))
	if len(parts) != 2 {
		return 0, 0, false
	}
	x, xOK := wallScalar(parts[0], unit, limit)
	y, yOK := wallScalar(parts[1], unit, limit)
	return x, y, xOK && yOK
}

// 支持平移、旋转、缩放、水平倾斜；预览模式额外支持 rotate·scale·rotate 等三段复合变换。
func (v *wallValues) transform(raw string, preview bool) bool {
	if preview && raw == "none" {
		return true
	}
	limit := 2
	if preview {
		limit = 3
	}
	var hasScale, hasRot, hasPreRot, hasSkew bool
	for i := 0; i < limit; i++ {
		name, rest, ok := strings.Cut(raw, "(")
		if !ok || i != 0 && strings.HasPrefix(name, "translate") {
			return false
		}
		args, tail, ok := strings.Cut(rest, ")")
		if !ok {
			return false
		}
		switch name {
		case "translate":
			v[moveX], v[moveY], ok = wallPair(args, "px", 8192)
		case "translateX":
			v[moveX], ok = wallScalar(args, "px", 8192)
		case "translateY":
			v[moveY], ok = wallScalar(args, "px", 8192)
		case "rotate":
			if !hasScale && !hasSkew && !hasRot {
				v[rotation], ok = wallScalar(args, "deg", 720)
				hasRot = ok
			} else if preview && !hasPreRot {
				v[preRotation], ok = wallScalar(args, "deg", 720)
				hasPreRot = ok
			} else {
				return false
			}
		case "skewX":
			if hasSkew {
				return false
			}
			v[skewX], ok = wallScalar(args, "deg", 45)
			hasSkew = ok
		case "scaleX":
			if hasScale {
				return false
			}
			v[scaleX], ok = wallScalar(args, "", 4)
			hasScale = ok
		case "scaleY":
			if hasScale {
				return false
			}
			v[scaleY], ok = wallScalar(args, "", 4)
			hasScale = ok
		case "scale":
			if hasScale {
				return false
			}
			v[scaleX], ok = wallScalar(args, "", 4)
			v[scaleY] = v[scaleX]
			if !ok {
				v[scaleX], v[scaleY], ok = wallPair(args, "", 4)
			}
			hasScale = ok
		default:
			return false
		}
		if !ok || v[scaleX] < .05 && !(preview && v[scaleX] == -1) || v[scaleY] < .05 {
			return false
		}
		raw = strings.TrimSpace(tail)
		if raw == "" {
			return true
		}
		if !preview && !strings.HasPrefix(name, "translate") {
			return false
		}
	}
	return false
}

func parseWallStyles(raw string) *wallStyles {
	css := &wallStyles{classes: map[string]string{}, frames: map[string]wallFrames{}}
	for raw = strings.TrimSpace(raw); raw != ""; {
		block := wallBlock.FindStringSubmatch(raw)
		if block == nil || len(css.classes)+len(css.frames) >= 40 {
			return nil
		}
		selector := strings.TrimSpace(block[1])
		switch {
		case strings.HasPrefix(selector, "@keyframes "):
			name := strings.TrimSpace(strings.TrimPrefix(selector, "@keyframes "))
			if !wallClass.MatchString("." + name) {
				return nil
			}
			css.frames[name] = parseWallFrames(block[2], false)
		case wallClass.MatchString(selector):
			if len(block[2]) > 512 {
				return nil
			}
			css.classes[selector[1:]] = block[2]
		case strings.Join(strings.Fields(selector), "") == "@media(prefers-reduced-motion:reduce)":
			// 降低动效时整个壁纸回到静态布局，不运行 CSS。
		default:
			return nil
		}
		raw = strings.TrimSpace(raw[len(block[0]):])
	}
	return css
}

func parseWallFrames(raw string, preview bool) wallFrames {
	var frames wallFrames
	limit := 16
	if preview {
		limit = 64
	}
	for raw = strings.TrimSpace(raw); raw != ""; {
		block := wallBlock.FindStringSubmatch(raw)
		if block == nil {
			return wallFrames{}
		}
		v := wallRest
		var pose, alpha bool
		for declaration := range strings.SplitSeq(block[2], ";") {
			if strings.TrimSpace(declaration) == "" {
				continue
			}
			name, value, _ := strings.Cut(declaration, ":")
			switch strings.TrimSpace(name) {
			case "transform":
				if pose || !v.transform(strings.TrimSpace(value), preview) {
					return wallFrames{}
				}
				pose = true
			case "opacity", "fill-opacity":
				if alpha || strings.TrimSpace(name) == "fill-opacity" && !preview {
					return wallFrames{}
				}
				v[opacityChannel], alpha = wallScalar(value, "", 1)
				if !alpha || v[opacityChannel] < 0 {
					return wallFrames{}
				}
			case "animation-timing-function":
				if !preview {
					return wallFrames{}
				}
			default:
				return wallFrames{}
			}
		}
		for step := range strings.SplitSeq(block[1], ",") {
			step = strings.TrimSpace(step)
			if step == "from" {
				step = "0%"
			}
			if step == "to" {
				step = "100%"
			}
			t, ok := wallScalar(step, "%", 100)
			if !ok || t < 0 || max(len(frames.alpha), len(frames.pose)) >= limit {
				return wallFrames{}
			}
			key := wallKey{t / 100, v}
			if pose {
				frames.pose = append(frames.pose, key)
			}
			if alpha {
				frames.alpha = append(frames.alpha, key)
			}
		}
		raw = strings.TrimSpace(raw[len(block[0]):])
	}
	for _, track := range []*[]wallKey{&frames.pose, &frames.alpha} {
		keys := *track
		if len(keys) == 0 {
			continue
		}
		slices.SortFunc(keys, func(a, b wallKey) int { return cmp.Compare(a.at, b.at) })
		if preview {
			if keys[0].at != 0 {
				keys = append([]wallKey{{0, wallRest}}, keys...)
			}
			if keys[len(keys)-1].at != 1 {
				keys = append(keys, wallKey{1, wallRest})
			}
			*track = keys
		}
		if keys[0].at != 0 || keys[len(keys)-1].at != 1 {
			return wallFrames{}
		}
		for i := 1; i < len(keys); i++ {
			if keys[i].at <= keys[i-1].at {
				return wallFrames{}
			}
		}
	}
	return frames
}

func wallSeconds(raw string) (float64, bool) {
	if len(raw) > 16 || !wallTime.MatchString(raw) {
		return 0, false
	}
	d, err := time.ParseDuration(raw)
	return d.Seconds(), err == nil && d >= -5*time.Minute && d <= 5*time.Minute
}

func (a *wallLoop) shorthand(value string, css *wallStyles) bool {
	if css.preview {
		value = wallTimingFunction.ReplaceAllStringFunc(value, func(fn string) string { return strings.Join(strings.Fields(fn), "") })
	}
	fields := strings.Fields(value)
	if len(fields) < 3 || len(fields) > 6 {
		return false
	}
	if css.preview {
		// CSS 允许动画名位于时长和缓动参数之后，首次时间值为时长，第二个为延迟。
		for i, field := range fields {
			if _, found := css.frames[field]; found {
				copy(fields[1:i+1], fields[:i])
				fields[0] = field
				break
			}
		}
		for i, field := range fields[1:] {
			if wallTime.MatchString(field) {
				copy(fields[2:i+2], fields[1:i+1])
				fields[1] = field
				break
			}
		}
	}
	a.wallFrames = css.frames[fields[0]]
	a.ease = wallEasing["ease"]
	var infinite, ok bool
	a.period, ok = wallSeconds(fields[1])
	if !ok || len(a.alpha)+len(a.pose) == 0 {
		return false
	}
	for _, f := range fields[2:] {
		switch {
		case f == "infinite":
			infinite = true
		case f == "alternate", f == "alternate-reverse", f == "reverse":
			a.alternate, a.reverse = strings.HasPrefix(f, "alternate"), strings.HasSuffix(f, "reverse")
		case wallEasing[f] != nil:
			a.ease = wallEasing[f]
		case css.preview && strings.HasPrefix(f, "steps(") && strings.HasSuffix(f, ")"):
			count, _, _ := strings.Cut(f[6:len(f)-1], ",")
			n, err := strconv.Atoi(count)
			if err != nil || n < 1 || n > 256 {
				return false
			}
			a.ease = func(t float32) float32 { return float32(math.Floor(float64(t)*float64(n))) / float32(n) }
		case css.preview && strings.HasPrefix(f, "cubic-bezier(") && strings.HasSuffix(f, ")"):
			args := strings.Split(f[len("cubic-bezier("):len(f)-1], ",")
			if len(args) != 4 {
				return false
			}
			var points [4]float32
			for i, arg := range args {
				points[i], ok = wallScalar(arg, "", 1)
				if !ok || points[i] < 0 {
					return false
				}
			}
			a.ease = ui.CubicBezier(points[0], points[1], points[2], points[3])
		default:
			a.delay, ok = wallSeconds(f)
			if !ok {
				return false
			}
		}
	}
	return infinite
}

func (css *wallStyles) loop(classes, inline string) *wallLoop {
	a := &wallLoop{restAlpha: 1}
	infinite := false
	for _, class := range append(strings.Fields(classes), "") {
		decls := css.classes[class]
		if class == "" {
			decls = inline
		}
		for part := range strings.SplitSeq(decls, ";") {
			prop, raw, _ := strings.Cut(part, ":")
			raw = strings.TrimSpace(raw)
			ok := true
			switch strings.TrimSpace(prop) {
			case "animation":
				if css.preview {
					*a = wallLoop{restAlpha: a.restAlpha, origin: a.origin}
				}
				infinite = a.ease == nil && a.shorthand(raw, css)
				ok = infinite
			case "animation-name":
				a.wallFrames, ok = css.frames[raw]
				ok = css.preview && ok && len(a.alpha)+len(a.pose) > 0
			case "animation-iteration-count":
				ok = css.preview && raw == "infinite"
				infinite = ok
			case "animation-timing-function":
				a.ease = wallEasing[raw]
				ok = css.preview && a.ease != nil
			case "animation-duration":
				a.period, ok = wallSeconds(raw)
			case "animation-delay":
				a.delay, ok = wallSeconds(raw)
			case "transform-origin":
				a.origin.X, a.origin.Y, ok = wallPair(raw, "px", 8192)
			case "opacity":
				if css.preview {
					a.restAlpha, ok = wallScalar(raw, "", 1)
					ok = ok && a.restAlpha >= 0
				}
			case "", "stroke", "stroke-linecap", "stroke-dasharray":
			default:
				ok = css.preview && !strings.HasPrefix(strings.TrimSpace(prop), "animation-")
			}
			if !ok {
				return nil
			}
		}
	}
	if !infinite || a.period < .5 || len(a.pose)+len(a.alpha) == 0 {
		return nil
	}
	if a.ease == nil {
		a.ease = wallEasing["ease"]
	}
	return a
}

func (a *wallLoop) sample(t float32, keys []wallKey) wallValues {
	for i := 1; i < len(keys); i++ {
		prev, next := keys[i-1], keys[i]
		if t <= next.at {
			u := a.ease((t - prev.at) / (next.at - prev.at))
			v := prev.values
			for j := range v {
				v[j] += (next.values[j] - v[j]) * u
			}
			return v
		}
	}
	return wallRest
}

func (a *wallLoop) at(seconds float64) (ui.Matrix, float32) {
	if seconds < 0 || seconds < a.delay {
		return ui.Identity, a.restAlpha
	}
	cycles, phase := math.Modf((seconds - a.delay) / a.period)
	if a.reverse != (a.alternate && int64(cycles)%2 == 1) {
		phase = 1 - phase
	}
	v := a.sample(float32(phase), a.pose)
	m := ui.Identity
	if v[preRotation] != 0 {
		m = m.Then(ui.Rotation(v[preRotation]))
	}
	if v[scaleX] != 1 || v[scaleY] != 1 {
		m = m.Then(ui.Scaling(v[scaleX], v[scaleY]))
	}
	if v[skewX] != 0 {
		m = m.Then(ui.Skewing(v[skewX], 0))
	}
	if v[rotation] != 0 {
		m = m.Then(ui.Rotation(v[rotation]))
	}
	m = m.Around(a.origin.X, a.origin.Y).Then(ui.Translation(v[moveX], v[moveY]))
	return m, a.sample(float32(phase), a.alpha)[opacityChannel]
}

// WallpaperPose 只输出变换和不透明度，不执行样式或脚本。
type WallpaperPose func(seconds float64) (ui.Matrix, float32)

// PreviewPoses 只供工坊和封面合成器使用。比主窗口允许更多数值关键帧，
// 忽略无法处理的样式规则，保留这些图层的静态绘制。
func PreviewPoses(raw string) func(classes, style string) (WallpaperPose, bool) {
	css := &wallStyles{classes: map[string]string{}, frames: map[string]wallFrames{}, preview: true}
	for raw = strings.TrimSpace(raw); raw != "" && len(css.classes)+len(css.frames) < 1024; {
		if strings.HasPrefix(raw, "/*") {
			_, rest, _ := strings.Cut(raw, "*/")
			raw = strings.TrimSpace(rest)
			continue
		}
		block := wallBlock.FindStringSubmatch(raw)
		if block == nil {
			break
		}
		sel := strings.TrimSpace(block[1])
		if name, ok := strings.CutPrefix(sel, "@keyframes "); ok && wallClass.MatchString("."+strings.TrimSpace(name)) {
			css.frames[strings.TrimSpace(name)] = parseWallFrames(block[2], true)
		} else if !strings.HasPrefix(sel, "@") && len(block[2]) <= 512 {
			// 多个元素常共用同一动画，再由后续单类规则覆盖名称或延迟。
			for selector := range strings.SplitSeq(sel, ",") {
				selector = strings.TrimSpace(selector)
				if len(css.classes)+len(css.frames) >= 1024 {
					break
				}
				name, byID := strings.CutPrefix(selector, "#")
				if byID {
					selector = "." + name
				} else {
					name = strings.TrimPrefix(selector, ".")
				}
				if !wallClass.MatchString(selector) {
					continue
				}
				if byID {
					name = "#" + name
				}
				if len(css.classes[name])+len(block[2]) <= 1024 {
					css.classes[name] += block[2] + ";"
				}
			}
		}
		raw = strings.TrimSpace(raw[len(block[0]):])
	}
	return func(classes, style string) (WallpaperPose, bool) {
		a := css.loop(classes, style)
		if a == nil {
			return nil, false
		}
		return a.at, len(a.alpha) > 0
	}
}
