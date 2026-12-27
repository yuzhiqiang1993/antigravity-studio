package overview

import (
	"math"
	"slices"
	"time"
	"unicode/utf16"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 同一请求在端子、光缆和卡片上使用同一色值，按请求 ID 排序后避开主题近色。
func sessionColors(rows []record, theme *ui.Theme) map[string]s.Color {
	colors := make(map[string]s.Color, len(rows))
	if len(rows) == 0 {
		return colors
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.id
	}
	slices.Sort(ids)
	accent := theme.Resolve(s.Palette.Accent)
	colors[ids[0]] = accent
	palette := [...]string{"#2563EB", "#7C3AED", "#059669", "#D97706", "#DC2626", "#0891B2", "#4F46E5", "#EA580C", "#0D9488", "#C026D3", "#65A30D", "#0284C7"}
	if theme.Dark {
		palette = [...]string{"#60A5FA", "#A855F7", "#34D399", "#FBBF24", "#F87171", "#22D3EE", "#818CF8", "#FB923C", "#2DD4BF", "#E879F9", "#A3E635", "#38BDF8"}
	}
	var candidates []s.Color
	for _, hex := range palette {
		c := s.Hex(hex)
		r, g, b := int(c.R)-int(accent.R), int(c.G)-int(accent.G), int(c.B)-int(accent.B)
		if r*r+g*g+b*b >= 95*95 {
			candidates = append(candidates, c)
		}
	}
	var used [12]bool
	for _, id := range ids[1:] {
		h := uint32(2166136261)
		for _, unit := range utf16.Encode([]rune(id)) {
			h = (h ^ uint32(unit)) * 16777619
		}
		i := int(h % uint32(len(candidates)))
		for probe := 0; probe < len(candidates) && used[i]; probe++ {
			i = (i + 1) % len(candidates)
		}
		used[i] = true
		colors[id] = candidates[i]
	}
	return colors
}

type anchors struct {
	stage, gateway, idle ui.Element
	hosts                [4]ui.Element
	targets              map[targetKey]ui.Element
	tracks               map[string]*track
	hover                string
	initialized          bool
}

type track struct {
	host                             string
	alpha                            float32
	left, right                      curve
	phase                            model.SessionFlowPhase
	color                            s.Color
	entered, retired, forward, reply time.Time
	hover                            float32
	last                             time.Time
	seen                             bool
}

func (a *anchors) connect(d *dashboard, data *ui.Signal[stageModel]) {
	ui.Effect(func() { data.Get(); d.hub.Get(); d.hosts.Get(); d.pulse.Get(); a.stage.Repaint() })
	highlight := func(id string) {
		if a.hover != id {
			a.hover = id
			a.stage.Repaint()
		}
	}
	a.stage.OnHover(func(in bool) {
		if !in {
			highlight("")
		}
	}).OnPointerMove(func(x, y float32) {
		r := a.stage.LayoutBounds()
		for id, line := range a.tracks {
			if !line.seen {
				continue
			}
			for _, pt := range [...]ui.Point{line.left.from, line.left.to, line.right.from, line.right.to} {
				dx, dy := x+r.X-pt.X, y+r.Y-pt.Y
				if dx*dx+dy*dy <= 64 {
					highlight(id)
					return
				}
			}
		}
		highlight("")
	})
	playing := kit.WatchMotion(a.stage)
	a.stage.DrawOver(func(p *ui.Painter, rect ui.Rect) {
		if playing() || p.ReduceMotion() {
			a.paint(p, rect, data.Peek(), d.hosts.Peek(), d.hub.Peek().running, d.pulse.Peek())
		}
	})
}

// 取实际显示位置，再消去页面转场的公共变换，避免位移被叠加两次。
func (a *anchors) bounds(el ui.Element, stage ui.Rect) ui.Rect {
	b := el.Bounds()
	if b.W <= 0 {
		return ui.Rect{}
	}
	x, y, ok := a.stage.WindowToLocal(b.X, b.Y)
	if !ok {
		return ui.Rect{}
	}
	u, v, _ := a.stage.WindowToLocal(b.X+b.W, b.Y+b.H)
	return ui.Rect{X: stage.X + x, Y: stage.Y + y, W: u - x, H: v - y}
}

func atEdge(r ui.Rect, right bool, rank, count int, inset float32) ui.Point {
	x := r.X
	if right {
		x += r.W
	}
	return ui.Point{X: x, Y: r.Y + inset + float32(rank+1)/float32(count+1)*(r.H-2*inset)}
}

func (a *anchors) paint(p *ui.Painter, rect ui.Rect, data stageModel, hosts map[string]model.HostDetailedStatus, running bool, event flight) {
	hub := a.bounds(a.gateway, rect)
	if hub.W <= 0 {
		return
	}
	now := p.Now()
	animate := !p.ReduceMotion()
	for _, line := range a.tracks {
		line.seen = false
	}
	gap := min(float32(22), (hub.H-64)/float32(max(1, data.count-1)))
	y := hub.Y + hub.H/2 - float32(data.count-1)*gap/2
	var next [4]int
	for _, g := range data.groups {
		if g.retired {
			continue
		}
		dest := a.bounds(a.targets[g.key], rect)
		i := slices.Index(hostOrder, g.key.host)
		if i < 0 || dest.W == 0 {
			y += gap * float32(len(g.rows))
			continue
		}
		host := a.bounds(a.hosts[i], rect)
		if host.W <= 0 {
			y += gap * float32(len(g.rows))
			continue
		}
		for rank, r := range g.rows {
			from := atEdge(host, true, next[i], data.byHost[r.host], 8)
			next[i]++
			to := atEdge(dest, false, rank, len(g.rows), 12)
			line := a.tracks[r.id]
			if line == nil {
				line = &track{entered: now}
				a.tracks[r.id] = line
			}
			line.seen = true
			line.retired = time.Time{}
			line.color = data.colors[r.id]
			line.alpha, line.host = r.alpha, r.host
			line.left.set(from, ui.Point{X: hub.X, Y: y})
			line.right.set(ui.Point{X: hub.X + hub.W, Y: y}, to)
			line.update(now, r, event, animate, a.initialized)
			y += gap
		}
	}
	a.initialized = true
	if line := a.tracks[a.hover]; line == nil || !line.seen {
		a.hover = ""
	}
	for id, line := range a.tracks {
		if !line.seen && line.retired.IsZero() {
			line.retired = now
		}
		alpha := min(1, float32(now.Sub(line.entered).Seconds()/.34)) * line.alpha
		if !animate {
			alpha = 1
		}
		if !line.seen {
			alpha *= 1 - float32(now.Sub(line.retired).Seconds()/.26)
			if !animate || alpha <= 0 {
				delete(a.tracks, id)
				continue
			}
		}
		if a.hover != "" && id != a.hover {
			alpha *= .16
		}
		line.paint(p, alpha, a.hover == id)
	}
	if running && data.byHost[""] == 0 {
		a.passive(p, rect, hub, data, hosts)
	}
	if animate && len(a.tracks) > 0 {
		p.AnimationFrameRate(60)
	}
}

func (a *anchors) passive(p *ui.Painter, rect, hub ui.Rect, data stageModel, hosts map[string]model.HostDetailedStatus) {
	active := make([]int, 0, len(a.hosts))
	for i, k := range hostOrder {
		if connected(hosts[k]) || data.byHost[k] > 0 {
			active = append(active, i)
		}
	}
	span := min(hub.H*.6, 165)
	for rank, i := range active {
		k := hostOrder[i]
		h := hosts[k]
		if data.byHost[k] > 0 || h.RestartRequired || h.PassthroughActive || a.retiring(k) {
			continue
		}
		y := hub.Y + hub.H/2
		if len(active) > 1 {
			y += span * (float32(rank)/float32(len(active)-1) - .5)
		}
		passiveCable(p, atEdge(a.bounds(a.hosts[i], rect), true, 0, 1, 0), ui.Point{X: hub.X, Y: y})
	}
	if data.count == 0 && len(a.tracks) == 0 {
		passiveCable(p, atEdge(hub, true, 0, 1, 0), atEdge(a.bounds(a.idle, rect), false, 0, 1, 0))
	}
}

func (a *anchors) retiring(k string) bool {
	for _, l := range a.tracks {
		if l.host == k {
			return true
		}
	}
	return false
}

func passiveCable(p *ui.Painter, from, to ui.Point) {
	if from.X >= to.X {
		return
	}
	color := p.Theme().Accent
	var c curve
	c.set(from, to)
	// 待命虚线仅表示已连接，流动只用于真实请求。
	p.StrokePath(c.path.Dash(0, 5, 4), 1.5, color.Alpha(pair(p.Theme().Dark, .34, .32)))
	pin(p, from, false, color, false, 0)
	pin(p, to, true, color, false, 0)
}

func (t *track) update(now time.Time, r record, event flight, animate, initialized bool) {
	local := model.IsLocalExecutionActionKind(r.kind)
	stream := r.phase == model.PhaseStreamingBack
	if !animate || local {
		t.forward = time.Time{}
		t.reply = time.Time{}
	} else {
		if t.phase == "" && initialized && r.working() && r.alpha == 1 {
			t.forward = now
		}
		if event.id == r.id && event.kind == "request_start" && event.at.After(t.forward) {
			t.forward = event.at
		}
		if r.alpha == 1 && (stream && (t.reply.IsZero() || now.Sub(t.reply) >= 1600*time.Millisecond) || r.phase == model.PhaseCompleted && t.reply.IsZero()) {
			t.reply = now
		}
		if event.id == r.id && event.kind == "token_chunk" && now.Sub(t.reply) >= 1600*time.Millisecond && now.Sub(event.at) < 1600*time.Millisecond {
			t.reply = event.at
		}
	}
	t.phase = r.phase
}

func (t *track) paint(p *ui.Painter, alpha float32, highlight bool) {
	now := p.Now()
	dark := p.Theme().Dark
	step := float32(now.Sub(t.last).Seconds() / .12)
	t.last = now
	if highlight {
		t.hover = min(1, t.hover+step)
	} else {
		t.hover = max(0, t.hover-step)
	}
	if p.ReduceMotion() {
		t.hover = 0
	}
	c := t.color.Alpha(alpha)
	forward, reply := float32(now.Sub(t.forward).Seconds()/1.5), float32(now.Sub(t.reply).Seconds()/1.6)
	width, glowWidth := float32(1.6), pair(dark, 2.8, 3.6)
	stroke, glow, core := c.Alpha(.38), s.Transparent, float32(0)
	if t.phase == model.PhaseStreamingBack {
		width = 1.8
		if dark {
			core = .3
		}
	}
	switch {
	case forward < 1:
		stroke, glow = c.Alpha(pair(dark, .82, .92)), c.Alpha(pair(dark, .28, .4))
	case t.phase == model.PhaseThinking || t.phase == model.PhaseDispatching:
		stroke, glow = c.Alpha(pair(dark, .62, .68)), c.Alpha(pair(dark, .08, .16))
	case t.phase == model.PhaseStreamingBack:
		stroke, glow = t.color.Mix(s.Hex("#fff"), .16).Alpha(alpha*pair(dark, .78, .88)), c.Alpha(pair(dark, .36, .5))
	case t.phase == model.PhaseCompleted:
		stroke, glow = t.color.Mix(s.Hex("#fff"), .1).Alpha(alpha*pair(dark, .6, .7)), c.Alpha(pair(dark, .2, .3))
	}
	if highlight {
		glowWidth = pair(dark, 5, 6)
		core = .55
	}
	base := s.Hex("#fff")
	if dark {
		base = s.Hex("#0b1220")
	}
	for _, path := range []*ui.Path{&t.left.path, &t.right.path} {
		p.StrokePath(path, width+3.4, base.Alpha(alpha*pair(dark, .78, .62)))
		p.StrokePath(path, glowWidth, glow)
		p.StrokePath(path, width, stroke)
		if core > 0 {
			p.StrokePath(path, .6, s.RGBA(255, 255, 255, alpha*core))
		}
	}
	if forward < 1 {
		t.packet(p, forward, true, c)
	}
	if reply < 1 {
		t.packet(p, 1-reply, false, c)
	}
	for _, path := range []*curve{&t.left, &t.right} {
		pin(p, path.from, false, c, true, t.hover)
		pin(p, path.to, true, c, true, t.hover)
	}
}

var rippleEase = ui.CubicBezier(.16, .4, .2, 1)
var hoverEase = ui.CubicBezier(.25, .1, .25, 1)

// 端点和流光粒子直接绘制圆角矩形，避免逐帧创建曲线路径和栅格蒙版。
func circle(x, y, radius float32) ui.Rect {
	return ui.Rect{X: x - radius, Y: y - radius, W: 2 * radius, H: 2 * radius}
}

func pin(p *ui.Painter, pt ui.Point, left bool, color s.Color, active bool, hover float32) {
	x, y := pt.X, pt.Y
	clip := ui.Rect{X: x, Y: y - 14, W: 20, H: 28}
	if !left {
		clip.X -= 20
	}
	p.Clip(clip, 0, func() {
		scale := 1 + .2*hoverEase(hover)
		ring, core := float32(0), float32(0)
		if active && !p.ReduceMotion() {
			ms := p.Now().UnixMilli()
			for _, offset := range [...]int64{0, 1100} {
				q := cycle(ms+offset, 2200)
				radius := 4 * (.72 + 1.13*rippleEase(q)) * scale
				a := .42 - .26*rippleEase(min(1, 2*q))
				if q > .5 {
					a = .16 * (1 - rippleEase(q*2-1))
				}
				p.Border(circle(x, y, radius+.375), color.Alpha(a), .75, radius+.375)
			}
			pulse := func(period int64) float32 {
				q := cycle(ms, period) * 2
				if q < 1 {
					return fastOutSlowIn(q)
				}
				return 1 - fastOutSlowIn(q-1)
			}
			ring, core = pulse(1800), pulse(2200)
		}
		outer, inner := 4*(1+.08*ring)*scale+.6, 2*(1+.06*core)*scale
		p.Border(circle(x, y, outer), color.Alpha(.9*(1-.18*ring)), 1.2, outer)
		p.Fill(circle(x, y, inner), color.Alpha(1-.06*core), inner)
	})
}

// 对贝塞尔曲线按 64 段采样，只在锚点移动时更新弧长表。
type curve struct {
	from, to ui.Point
	dx       float32
	path     ui.Path
	length   [65]float32
}

func (c *curve) set(from, to ui.Point) {
	if c.from == from && c.to == to {
		return
	}
	c.from, c.to = from, to
	w := to.X - from.X
	h := float32(math.Abs(float64(to.Y - from.Y)))
	c.dx = min(w*.5, max(24, min(w*.4+min(h*.06, 16), max(16, w*.45), 116)))
	c.path.Reset().MoveTo(from.X, from.Y).CubeTo(from.X+c.dx, from.Y, to.X-c.dx, to.Y, to.X, to.Y).Cap(ui.RoundCap)
	prev := from
	for i := 1; i <= 64; i++ {
		pt := c.point(float32(i) / 64)
		c.length[i] = c.length[i-1] + float32(math.Hypot(float64(pt.X-prev.X), float64(pt.Y-prev.Y)))
		prev = pt
	}
}
func (c *curve) point(t float32) ui.Point {
	q := t * t * (3 - 2*t)
	return ui.Point{X: c.from.X + (c.to.X-c.from.X)*q + 3*t*(1-t)*(1-2*t)*c.dx, Y: c.from.Y + (c.to.Y-c.from.Y)*q}
}
func (c *curve) at(distance float32) ui.Point {
	i, _ := slices.BinarySearch(c.length[:], distance)
	i = max(1, min(i, 64))
	f := (distance - c.length[i-1]) / max(.001, c.length[i]-c.length[i-1])
	return c.point((float32(i-1) + f) / 64)
}
func (t *track) packet(p *ui.Painter, q float32, forward bool, color s.Color) {
	left := t.left.length[64]
	right := left + t.right.from.X - t.left.to.X
	total := right + t.right.length[64]
	for i, offset := range [...]float32{0, 5, 11, 18, 26, 35, 45} {
		if forward {
			offset = -offset
		}
		d := total*q + offset
		if d < 0 || d > total || d > left && d < right {
			continue
		}
		var at ui.Point
		if d <= left {
			at = t.left.at(d)
		} else {
			at = t.right.at(d - right)
		}
		rad := [...]float32{3.8, 2.8, 2.3, 1.9, 1.5, 1.1, .7}[i]
		a := [...]float32{pair(p.Theme().Dark, .95, .85), .6, .46, .34, .24, .15, .08}[i]
		p.Fill(circle(at.X, at.Y, rad), color.Alpha(a), rad)
		if i == 0 {
			rad = pair(p.Theme().Dark, 1.1, 1.8)
			p.Fill(circle(at.X, at.Y, rad), color.Alpha(pair(p.Theme().Dark, .6, .95)), rad)
		}
	}
}
