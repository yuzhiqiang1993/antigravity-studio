package svgraster

import (
	"math"
	"strconv"
)

type motionPt struct{ x, y float64 }

type motionPathState struct {
	d        string
	i        int
	cur      motionPt
	start    motionPt
	lastCtrl motionPt
	prevCmd  byte
	pts      []motionPt
}

type motionPath struct {
	pts   []motionPt
	lens  []float64
	total float64
}

func parseMotionPath(d string) motionPath {
	m := motionPath{pts: buildMotionPolyline(d)}
	for i := 1; i < len(m.pts); i++ {
		a, b := m.pts[i-1], m.pts[i]
		seg := math.Hypot(b.x-a.x, b.y-a.y)
		m.lens = append(m.lens, seg)
		m.total += seg
	}
	return m
}

func (m motionPath) sample(t float64) (x, y, angleDeg float64, ok bool) {
	if len(m.pts) == 0 {
		return 0, 0, 0, false
	}
	if m.total <= 1e-6 {
		return m.pts[0].x, m.pts[0].y, 0, true
	}
	target := min(1, max(0, t)) * m.total
	acc := 0.0
	for i, seg := range m.lens {
		if acc+seg >= target || i == len(m.lens)-1 {
			frac := 0.0
			if seg > 1e-6 {
				frac = min(1, max(0, (target-acc)/seg))
			}
			dx, dy := m.pts[i+1].x-m.pts[i].x, m.pts[i+1].y-m.pts[i].y
			return m.pts[i].x + dx*frac, m.pts[i].y + dy*frac, math.Atan2(dy, dx) * 180 / math.Pi, true
		}
		acc += seg
	}
	last := m.pts[len(m.pts)-1]
	return last.x, last.y, 0, true
}

func buildMotionPolyline(d string) []motionPt {
	st := motionPathState{d: d}
	var cmd byte
	for st.i < len(st.d) {
		st.skipSep()
		if st.i >= len(st.d) {
			break
		}
		c := st.d[st.i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
			cmd = c
			st.i++
		} else if cmd == 0 {
			break
		}
		nextCmd, ok := st.step(cmd)
		if !ok {
			break
		}
		st.prevCmd = cmd
		cmd = nextCmd
	}
	return st.pts
}

func (st *motionPathState) skipSep() {
	for st.i < len(st.d) {
		switch st.d[st.i] {
		case ' ', ',', '\t', '\n', '\r':
			st.i++
		default:
			return
		}
	}
}

func (st *motionPathState) readNum() (float64, bool) {
	st.skipSep()
	start := st.i
	if st.i < len(st.d) && (st.d[st.i] == '+' || st.d[st.i] == '-') {
		st.i++
	}
	dot := false
	for st.i < len(st.d) {
		c := st.d[st.i]
		if c >= '0' && c <= '9' {
			st.i++
		} else if c == '.' && !dot {
			dot = true
			st.i++
		} else {
			break
		}
	}
	if st.i == start || (st.i == start+1 && (st.d[start] == '+' || st.d[start] == '-' || st.d[start] == '.')) {
		st.i = start
		return 0, false
	}
	v, err := strconv.ParseFloat(st.d[start:st.i], 64)
	return v, err == nil
}

func (st *motionPathState) readPt(rel bool) (motionPt, bool) {
	x, ok1 := st.readNum()
	y, ok2 := st.readNum()
	if !ok1 || !ok2 {
		return motionPt{}, false
	}
	if rel {
		x += st.cur.x
		y += st.cur.y
	}
	return motionPt{x, y}, true
}

func (st *motionPathState) step(cmd byte) (byte, bool) {
	rel := cmd >= 'a' && cmd <= 'z'
	switch cmd {
	case 'M', 'm', 'L', 'l':
		p, ok := st.readPt(rel)
		if !ok {
			return 0, false
		}
		st.cur, st.lastCtrl = p, p
		st.pts = append(st.pts, p)
		if cmd == 'M' || cmd == 'm' {
			st.start = p
			if rel {
				return 'l', true
			}
			return 'L', true
		}
		return cmd, true
	case 'C', 'c':
		p1, ok1 := st.readPt(rel)
		p2, ok2 := st.readPt(rel)
		p3, ok3 := st.readPt(rel)
		if !(ok1 && ok2 && ok3) {
			return 0, false
		}
		st.pts = appendCubic(st.pts, st.cur, p1, p2, p3)
		st.lastCtrl, st.cur = p2, p3
		return cmd, true
	case 'S', 's':
		p2, ok1 := st.readPt(rel)
		p3, ok2 := st.readPt(rel)
		if !(ok1 && ok2) {
			return 0, false
		}
		c1 := st.cur
		if st.prevCmd == 'C' || st.prevCmd == 'c' || st.prevCmd == 'S' || st.prevCmd == 's' {
			c1 = motionPt{2*st.cur.x - st.lastCtrl.x, 2*st.cur.y - st.lastCtrl.y}
		}
		st.pts = appendCubic(st.pts, st.cur, c1, p2, p3)
		st.lastCtrl, st.cur = p2, p3
		return cmd, true
	case 'Q', 'q':
		p1, ok1 := st.readPt(rel)
		p2, ok2 := st.readPt(rel)
		if !(ok1 && ok2) {
			return 0, false
		}
		st.pts = appendQuad(st.pts, st.cur, p1, p2)
		st.lastCtrl, st.cur = p1, p2
		return cmd, true
	case 'Z', 'z':
		st.cur, st.lastCtrl = st.start, st.start
		st.pts = append(st.pts, st.cur)
		return 0, true
	default:
		return 0, false
	}
}

func appendCubic(pts []motionPt, p0, p1, p2, p3 motionPt) []motionPt {
	for step := 1; step <= 8; step++ {
		u := float64(step) / 8
		v := 1 - u
		pts = append(pts, motionPt{
			v*v*v*p0.x + 3*v*v*u*p1.x + 3*v*u*u*p2.x + u*u*u*p3.x,
			v*v*v*p0.y + 3*v*v*u*p1.y + 3*v*u*u*p2.y + u*u*u*p3.y,
		})
	}
	return pts
}

func appendQuad(pts []motionPt, p0, p1, p2 motionPt) []motionPt {
	for step := 1; step <= 8; step++ {
		u := float64(step) / 8
		v := 1 - u
		pts = append(pts, motionPt{
			v*v*p0.x + 2*v*u*p1.x + u*u*p2.x,
			v*v*p0.y + 2*v*u*p1.y + u*u*p2.y,
		})
	}
	return pts
}
