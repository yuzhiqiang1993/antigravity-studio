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
