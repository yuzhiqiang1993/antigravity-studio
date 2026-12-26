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

// 只识别单类选择器和无限循环的数值关键帧。原 SVG 的绘制属性仍由 MyGo 解析。
var (
	wallBlock  = regexp.MustCompile(`(?s)^([^{}]+)\{((?:[^{}]|\{[^{}]*\})*)\}`)
	wallClass  = regexp.MustCompile(`^\.[a-zA-Z_][a-zA-Z_0-9-]*$`)
	wallNumber = regexp.MustCompile(`^-?(?:[0-9]*\.)?[0-9]+$`)
	wallTime   = regexp.MustCompile(`^-?(?:[0-9]*\.)?[0-9]+m?s$`)
	wallEasing = map[string]ui.Easing{
		"linear": ui.Linear, "ease": ui.CubicBezier(.25, .1, .25, 1),
		"ease-in": ui.CubicBezier(.42, 0, 1, 1), "ease-out": ui.CubicBezier(0, 0, .58, 1),
		"ease-in-out": ui.CubicBezier(.42, 0, .58, 1),
	}
)

type wallStyles struct {
	classes map[string]string
	frames  map[string]wallFrames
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
	skewX
	opacityChannel
)

type wallValues [7]float32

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

// 支持单独的平移、旋转、缩放、水平倾斜，或平移后跟其中一种变换。
func (v *wallValues) transform(raw string) bool {
	for i := 0; i < 2; i++ {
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
			v[rotation], ok = wallScalar(args, "deg", 720)
		case "skewX":
			v[skewX], ok = wallScalar(args, "deg", 45)
		case "scaleX":
			v[scaleX], ok = wallScalar(args, "", 4)
		case "scaleY":
			v[scaleY], ok = wallScalar(args, "", 4)
		case "scale":
			v[scaleX], ok = wallScalar(args, "", 4)
			v[scaleY] = v[scaleX]
			if !ok {
				v[scaleX], v[scaleY], ok = wallPair(args, "", 4)
			}
		default:
			return false
		}
		if !ok || v[scaleX] < .05 || v[scaleY] < .05 {
			return false
		}
		raw = strings.TrimSpace(tail)
		if raw == "" {
			return true
		}
		if !strings.HasPrefix(name, "translate") {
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
			css.frames[name] = parseWallFrames(block[2])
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

func parseWallFrames(raw string) wallFrames {
	var frames wallFrames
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
				if pose || !v.transform(strings.TrimSpace(value)) {
					return wallFrames{}
				}
				pose = true
			case "opacity":
				if alpha {
					return wallFrames{}
				}
				v[opacityChannel], alpha = wallScalar(value, "", 1)
				if !alpha || v[opacityChannel] < 0 {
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
			if !ok || t < 0 || max(len(frames.alpha), len(frames.pose)) >= 16 {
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
	for _, keys := range [][]wallKey{frames.pose, frames.alpha} {
		if len(keys) == 0 {
			continue
		}
		slices.SortFunc(keys, func(a, b wallKey) int { return cmp.Compare(a.at, b.at) })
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
	fields := strings.Fields(value)
	if len(fields) < 3 || len(fields) > 6 {
		return false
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
		default:
			a.delay, ok = wallSeconds(f)
			if !ok {
				return false
			}
		}
	}
	return infinite
}

func (css *wallStyles) loop(classes string) *wallLoop {
	a := &wallLoop{restAlpha: 1}
	for _, class := range strings.Fields(classes) {
		for part := range strings.SplitSeq(css.classes[class], ";") {
			prop, raw, _ := strings.Cut(part, ":")
			raw = strings.TrimSpace(raw)
			ok := true
			switch strings.TrimSpace(prop) {
			case "animation":
				ok = a.ease == nil && a.shorthand(raw, css)
			case "animation-duration":
				a.period, ok = wallSeconds(raw)
			case "animation-delay":
				a.delay, ok = wallSeconds(raw)
			case "transform-origin":
				a.origin.X, a.origin.Y, ok = wallPair(raw, "px", 8192)
			case "", "opacity", "stroke", "stroke-linecap", "stroke-dasharray":
			default:
				return nil
			}
			if !ok {
				return nil
			}
		}
	}
	if a.ease == nil || a.period < .5 {
		return nil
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
	m := ui.Scaling(v[scaleX], v[scaleY])
	if v[rotation] != 0 {
		m = ui.Rotation(v[rotation])
	}
	if v[skewX] != 0 {
		m = ui.Skewing(v[skewX], 0)
	}
	m = m.Around(a.origin.X, a.origin.Y).Then(ui.Translation(v[moveX], v[moveY]))
	return m, a.sample(float32(phase), a.alpha)[opacityChannel]
}
