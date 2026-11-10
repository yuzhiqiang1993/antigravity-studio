package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// trayVisualState 定义托盘图标的四态视觉枚举。
type trayVisualState uint8

const (
	trayStateIdle trayVisualState = iota
	trayStateActive
	trayStateWarning
	trayStateError
)

type iconCacheKey struct {
	state trayVisualState
	dark  bool
}

// trayIconCache 负责预渲染并缓存托盘四态及深浅主题下的图标 PNG 字节切片。
type trayIconCache struct {
	mu      sync.RWMutex
	basePNG []byte
	cache   map[iconCacheKey][]byte
}

func newTrayIconCache(basePNG ...[]byte) *trayIconCache {
	var base []byte
	if len(basePNG) > 0 && len(basePNG[0]) > 0 {
		base = basePNG[0]
	} else {
		base = trayIconSolidMac
	}
	return &trayIconCache{
		basePNG: base,
		cache:   make(map[iconCacheKey][]byte),
	}
}

// Icon 返回对应视觉状态与深浅模式下的 PNG 字节切片与是否为 Template 图标。
// 当 state == trayStateIdle 时直接返回原生底图以利用 macOS 原生 Template 着色；
// 当 state 为非 Idle 时，返回合成彩色角标与防遮挡镂空环的 PNG 字节，并缓存在内存中以供 O(1) 复用。
func (c *trayIconCache) Icon(state trayVisualState, dark bool) ([]byte, bool) {
	base := c.basePNG
	if len(base) == 0 {
		base = trayIconSolidMac
	}

	if state == trayStateIdle {
		return base, true
	}

	key := iconCacheKey{state: state, dark: dark}

	c.mu.RLock()
	if cached, ok := c.cache[key]; ok {
		c.mu.RUnlock()
		return cached, false
	}
	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()
	if cached, ok := c.cache[key]; ok {
		return cached, false
	}

	rendered, err := renderIconWithBadge(base, state, dark)
	if err != nil {
		return base, true
	}
	c.cache[key] = rendered
	return rendered, false
}

func renderIconWithBadge(base []byte, state trayVisualState, dark bool) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(base))
	if err != nil {
		return nil, err
	}

	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			_, _, _, a := img.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			alpha := float64(a) / 65535.0
			if state == trayStateError {
				alpha *= 0.55
			}
			var r, g, b uint8
			if dark {
				r, g, b = 255, 255, 255
			} else {
				r, g, b = 29, 29, 31
			}
			dst.SetNRGBA(x, y, color.NRGBA{
				R: r,
				G: g,
				B: b,
				A: uint8(math.Round(alpha * 255.0)),
			})
		}
	}

	var badgeColor color.NRGBA
	switch state {
	case trayStateActive:
		badgeColor = color.NRGBA{R: 16, G: 185, B: 129, A: 255} // #10B981 翠绿
	case trayStateWarning:
		badgeColor = color.NRGBA{R: 245, G: 158, B: 11, A: 255} // #F59E0B 琥珀
	case trayStateError:
		badgeColor = color.NRGBA{R: 239, G: 68, B: 68, A: 255} // #EF4444 绯红
	default:
		badgeColor = color.NRGBA{R: 16, G: 185, B: 129, A: 255}
	}

	scale := (float64(w)/64.0 + float64(h)/64.0) / 2.0
	centerX := float64(w) * (52.0 / 64.0)
	centerY := float64(h) * (52.0 / 64.0)
	outerR := 10.5 * scale
	innerR := 7.5 * scale
	feather := 1.2 * scale
	halfFeather := feather / 2.0

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			px := float64(x) + 0.5
			py := float64(y) + 0.5
			dist := math.Hypot(px-centerX, py-centerY)

			var dotCov float64
			if dist <= innerR-halfFeather {
				dotCov = 1.0
			} else if dist >= innerR+halfFeather {
				dotCov = 0.0
			} else {
				dotCov = (innerR + halfFeather - dist) / feather
			}

			var keepFactor float64
			if dist <= outerR-halfFeather {
				keepFactor = 0.0
			} else if dist >= outerR+halfFeather {
				keepFactor = 1.0
			} else {
				keepFactor = (dist - (outerR - halfFeather)) / feather
			}

			if dotCov >= 1.0 {
				dst.SetNRGBA(x, y, badgeColor)
			} else if dotCov > 0.0 {
				dst.SetNRGBA(x, y, color.NRGBA{
					R: badgeColor.R,
					G: badgeColor.G,
					B: badgeColor.B,
					A: uint8(math.Round(float64(badgeColor.A) * dotCov)),
				})
			} else if keepFactor < 1.0 {
				orig := dst.NRGBAAt(x, y)
				dst.SetNRGBA(x, y, color.NRGBA{
					R: orig.R,
					G: orig.G,
					B: orig.B,
					A: uint8(math.Round(float64(orig.A) * keepFactor)),
				})
			}
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// cleanModelDisplayName 提取紧凑精炼的模型展示名称，剥离多余品牌与组织前缀
func cleanModelDisplayName(raw string) string {
	m := strings.TrimSpace(raw)
	if m == "" {
		return ""
	}
	prefixes := []string{
		"gemini-",
		"claude-",
		"anthropic/",
		"openai/",
		"google/",
	}
	lower := strings.ToLower(m)
	for _, p := range prefixes {
		if strings.HasPrefix(lower, p) {
			m = m[len(p):]
			break
		}
	}
	return m
}

// formatDarwinTrayTitle 根据托盘快照与配置策略格式化 macOS 菜单栏标题。
func formatDarwinTrayTitle(snap traySnapshot) string {
	if !snap.ProxyRunning || snap.ProxyPort <= 0 {
		return " !"
	}
	if snap.RateLimitedBlocked {
		return " 429"
	}

	cfg := model.NormalizeTrayTitleConfig(snap.TrayConfig)
	if cfg.ShowOnlyIcon {
		return ""
	}

	var items []string
	isLabeled := cfg.Style == model.TrayTitleStyleLabeled
	isZh := snap.Language == "" || strings.HasPrefix(strings.ToLower(snap.Language), "zh")

	// 1. 活跃会话数 (按用户定稿: 中文用“会话 2”，英文用“SES 2”)
	if cfg.ShowActiveSessions && snap.InFlightCount > 0 {
		if isLabeled {
			if isZh {
				items = append(items, "会话 "+strconv.Itoa(snap.InFlightCount))
			} else {
				items = append(items, "SES "+strconv.Itoa(snap.InFlightCount))
			}
		} else {
			items = append(items, strconv.Itoa(snap.InFlightCount))
		}
	}

	// 2. 今日平均耗时（秒，保留两位小数；中文用“耗时 1.25s”，英文用“LAT 1.25s”）
	if cfg.ShowAvgDuration && snap.AvgLatencySec > 0 {
		if isLabeled {
			if isZh {
				items = append(items, fmt.Sprintf("耗时 %.2fs", snap.AvgLatencySec))
			} else {
				items = append(items, fmt.Sprintf("LAT %.2fs", snap.AvgLatencySec))
			}
		} else {
			items = append(items, fmt.Sprintf("%.2fs", snap.AvgLatencySec))
		}
	}

	// 3. 今日平均 TPS (用户要求: 只有 TPS 可以不动)
	if cfg.ShowTPS && snap.AvgTPS > 0 {
		if isLabeled {
			items = append(items, fmt.Sprintf("TPS %.1f", snap.AvgTPS))
		} else {
			items = append(items, fmt.Sprintf("%.1ft/s", snap.AvgTPS))
		}
	}

	// 4. 最新使用模型
	if cfg.ShowLatestModel && snap.LatestModel != "" {
		cleaned := cleanModelDisplayName(snap.LatestModel)
		if cleaned != "" {
			items = append(items, cleaned)
		}
	}

	if len(items) == 0 {
		return ""
	}
	return " " + strings.Join(items, " · ")
}

// trayMenuIconSet 缓存托盘右键菜单所需的 32x32 Retina 图标实例（进程级单例复用，零重复解码）。
type trayMenuIconSet struct {
	DotOnline   *mygo.MenuIcon
	DotWarning  *mygo.MenuIcon
	DotOffline  *mygo.MenuIcon
	Flyout      *mygo.MenuIcon
	Strategy    *mygo.MenuIcon
	WindowShow  *mygo.MenuIcon
	WindowHide  *mygo.MenuIcon
	Lightweight *mygo.MenuIcon
	Quit        *mygo.MenuIcon
}

var (
	menuIconsOnce sync.Once
	menuIconsInst *trayMenuIconSet
)

func getTrayMenuIcons() *trayMenuIconSet {
	menuIconsOnce.Do(func() {
		makeIcon := func(pngBytes []byte, template bool) *mygo.MenuIcon {
			if len(pngBytes) == 0 {
				return nil
			}
			ic, err := mygo.NewMenuIcon(pngBytes, template)
			if err != nil {
				return nil
			}
			return ic
		}
		menuIconsInst = &trayMenuIconSet{
			DotOnline:   makeIcon(renderMenuStatusDotPNG(color.NRGBA{R: 16, G: 185, B: 129, A: 255}), false),
			DotWarning:  makeIcon(renderMenuStatusDotPNG(color.NRGBA{R: 245, G: 158, B: 11, A: 255}), false),
			DotOffline:  makeIcon(renderMenuStatusDotPNG(color.NRGBA{R: 239, G: 68, B: 68, A: 255}), false),
			Flyout:      makeIcon(renderMenuTemplateIconPNG(drawFlyoutIconSDF), true),
			Strategy:    makeIcon(renderMenuTemplateIconPNG(drawLayersIconSDF), true),
			WindowShow:  makeIcon(renderMenuTemplateIconPNG(drawWindowShowIconSDF), true),
			WindowHide:  makeIcon(renderMenuTemplateIconPNG(drawWindowHideIconSDF), true),
			Lightweight: makeIcon(renderMenuTemplateIconPNG(drawFeatherIconSDF), true),
			Quit:        makeIcon(renderMenuTemplateIconPNG(drawPowerIconSDF), true),
		}
	})
	return menuIconsInst
}

func (s *trayMenuIconSet) StatusDot(state trayVisualState) *mygo.MenuIcon {
	if s == nil {
		return nil
	}
	switch state {
	case trayStateError:
		return s.DotOffline
	case trayStateWarning:
		return s.DotWarning
	default:
		return s.DotOnline
	}
}

// renderMenuStatusDotPNG 渲染 32x32 带柔和同色光晕环的彩色状态圆点 PNG。
func renderMenuStatusDotPNG(c color.NRGBA) []byte {
	const size = 32
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	const cx, cy = 16.0, 16.0
	const coreR = 5.2
	const haloR = 9.6
	const feather = 1.1

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px := float64(x) + 0.5
			py := float64(y) + 0.5
			dist := math.Hypot(px-cx, py-cy)

			coreAlpha := clamp01((coreR + feather*0.5 - dist) / feather)
			haloAlpha := clamp01((haloR+feather*0.5-dist)/feather) * 0.24
			a := math.Max(coreAlpha, haloAlpha)
			if a > 0 {
				dst.SetNRGBA(x, y, color.NRGBA{
					R: c.R,
					G: c.G,
					B: c.B,
					A: uint8(math.Round(a * 255.0)),
				})
			}
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil
	}
	return buf.Bytes()
}

// renderMenuTemplateIconPNG 依据 SDF 距离场函数渲染 32x32 macOS Template 矢量图标 PNG。
func renderMenuTemplateIconPNG(sdf func(px, py float64) float64) []byte {
	const size = 32
	const halfStroke = 1.12
	const feather = 1.05
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px := float64(x) + 0.5
			py := float64(y) + 0.5
			d := sdf(px, py)
			cov := clamp01((halfStroke + feather*0.5 - d) / feather)
			if cov > 0 {
				dst.SetNRGBA(x, y, color.NRGBA{
					R: 0,
					G: 0,
					B: 0,
					A: uint8(math.Round(cov * 255.0)),
				})
			}
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil
	}
	return buf.Bytes()
}

func clamp01(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func sdSegment(px, py, ax, ay, bx, by float64) float64 {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	denom := bax*bax + bay*bay
	h := 0.0
	if denom > 1e-9 {
		h = clamp01((pax*bax + pay*bay) / denom)
	}
	return math.Hypot(pax-bax*h, pay-bay*h)
}

func sdRoundedBoxOutline(px, py, cx, cy, halfW, halfH, r float64) float64 {
	dx := math.Abs(px-cx) - (halfW - r)
	dy := math.Abs(py-cy) - (halfH - r)
	outX := math.Max(dx, 0)
	outY := math.Max(dy, 0)
	signedDist := math.Hypot(outX, outY) + math.Min(math.Max(dx, dy), 0) - r
	return math.Abs(signedDist)
}

// drawFlyoutIconSDF 顶部菜单栏下拉悬浮面板图标。
func drawFlyoutIconSDF(px, py float64) float64 {
	// 顶部状态栏短横条
	dBar := sdSegment(px, py, 10.5, 5.5, 21.5, 5.5)
	// 悬浮面板圆角外框
	dBox := sdRoundedBoxOutline(px, py, 16.0, 18.2, 8.8, 7.6, 3.2)
	// 内部两条信息横线
	dLine1 := sdSegment(px, py, 11.2, 16.0, 20.8, 16.0)
	dLine2 := sdSegment(px, py, 11.2, 20.2, 17.6, 20.2)
	return math.Min(math.Min(dBar, dBox), math.Min(dLine1, dLine2))
}

// drawLayersIconSDF 双层菱形叠放（账号池调度 Layers）图标。
func drawLayersIconSDF(px, py float64) float64 {
	// 上层完整菱形
	d1 := sdSegment(px, py, 16.0, 6.5, 25.5, 12.2)
	d2 := sdSegment(px, py, 25.5, 12.2, 16.0, 17.9)
	d3 := sdSegment(px, py, 16.0, 17.9, 6.5, 12.2)
	d4 := sdSegment(px, py, 6.5, 12.2, 16.0, 6.5)
	topDiamond := math.Min(math.Min(d1, d2), math.Min(d3, d4))

	// 下层承托折线
	d5 := sdSegment(px, py, 6.5, 18.2, 16.0, 24.0)
	d6 := sdSegment(px, py, 16.0, 24.0, 25.5, 18.2)
	bottomChevron := math.Min(d5, d6)

	return math.Min(topDiamond, bottomChevron)
}

// drawWindowShowIconSDF 桌面主窗口图标。
func drawWindowShowIconSDF(px, py float64) float64 {
	dBox := sdRoundedBoxOutline(px, py, 16.0, 16.0, 9.8, 8.2, 3.2)
	dHeader := sdSegment(px, py, 6.5, 12.2, 25.5, 12.2)
	dDot1 := math.Max(0, math.Hypot(px-10.2, py-9.9)-0.3)
	dDot2 := math.Max(0, math.Hypot(px-13.6, py-9.9)-0.3)
	return math.Min(math.Min(dBox, dHeader), math.Min(dDot1, dDot2))
}

// drawWindowHideIconSDF 隐藏主窗口（带向下收起箭头）图标。
func drawWindowHideIconSDF(px, py float64) float64 {
	dBox := sdRoundedBoxOutline(px, py, 16.0, 16.0, 9.8, 8.2, 3.2)
	dHeader := sdSegment(px, py, 6.5, 11.8, 25.5, 11.8)
	dStem := sdSegment(px, py, 16.0, 14.5, 16.0, 20.8)
	dLeft := sdSegment(px, py, 13.2, 18.2, 16.0, 21.0)
	dRight := sdSegment(px, py, 18.8, 18.2, 16.0, 21.0)
	arrow := math.Min(dStem, math.Min(dLeft, dRight))
	return math.Min(math.Min(dBox, dHeader), arrow)
}

// drawFeatherIconSDF 轻量模式羽翼图标。
func drawFeatherIconSDF(px, py float64) float64 {
	// 主羽轴
	dShaft := sdSegment(px, py, 7.5, 24.5, 21.5, 10.5)
	// 上弧叶缘（多段平滑折线）
	u1 := sdSegment(px, py, 10.0, 22.0, 10.5, 14.2)
	u2 := sdSegment(px, py, 10.5, 14.2, 15.8, 8.5)
	u3 := sdSegment(px, py, 15.8, 8.5, 23.8, 8.2)
	// 下弧叶缘
	l1 := sdSegment(px, py, 23.8, 8.2, 23.5, 16.2)
	l2 := sdSegment(px, py, 23.5, 16.2, 17.8, 21.5)
	l3 := sdSegment(px, py, 17.8, 21.5, 10.0, 22.0)

	upper := math.Min(u1, math.Min(u2, u3))
	lower := math.Min(l1, math.Min(l2, l3))
	return math.Min(dShaft, math.Min(upper, lower))
}

// drawPowerIconSDF 退出应用圆形开口电源键图标。
func drawPowerIconSDF(px, py float64) float64 {
	// 顶部电源竖线
	dStem := sdSegment(px, py, 16.0, 6.5, 16.0, 15.5)

	// 底部开口圆环（圆心 (16, 17)，半径 8.5，顶部缺口 ±48°）
	const cx, cy, r = 16.0, 17.0, 8.5
	dx, dy := px-cx, py-cy
	// atan2(dx, -dy) 计算相对正上方的偏角（弧度）
	angle := math.Abs(math.Atan2(dx, -dy))
	const gapAngle = 48.0 * math.Pi / 180.0

	var dArc float64
	if angle >= gapAngle {
		dArc = math.Abs(math.Hypot(dx, dy) - r)
	} else {
		// 落在顶部缺口扇区内时，计算到两侧圆弧端点的距离
		endX := math.Sin(gapAngle) * r
		endY := -math.Cos(gapAngle) * r
		dLeftEnd := math.Hypot(dx+endX, dy-endY)
		dRightEnd := math.Hypot(dx-endX, dy-endY)
		dArc = math.Min(dLeftEnd, dRightEnd)
	}
	return math.Min(dStem, dArc)
}
