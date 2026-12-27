package tray

import (
	"math"

	"github.com/egoist/mygo"
)

const (
	trayScaleMin          = 0.75
	trayScaleMax          = 2.0
	trayMenuMaxWidth      = 340.0
	trayMenuMinDIPWidth   = 220
	trayMenuMaxDIPWidth   = 560
	trayMenuMinDIPHeight  = 120
	trayMenuMaxDIPHeight  = 840
	trayPanelMinDIPWidth  = 320
	trayPanelMaxDIPWidth  = 736
	trayPanelMinDIPHeight = 420
	trayPanelMaxDIPHeight = 1000
)

func normalizeTrayScale(raw float64) float64 {
	if math.IsNaN(raw) || math.IsInf(raw, 0) || raw <= 0 {
		return 1
	}
	if raw < trayScaleMin {
		return trayScaleMin
	}
	if raw > trayScaleMax {
		return trayScaleMax
	}
	return raw
}

func normalizeTrayTextScale(raw float64) float64 {
	s := normalizeTrayScale(raw)
	if s < 1 {
		return 1
	}
	return s
}

func scaleTrayDIP(base int, scale float64) int {
	return max(int(math.Ceil(float64(base)*scale-1.0/128)), 1)
}

func clampTrayDIP(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func defaultMainFlyoutSize(scale float64) (int, int) {
	s := normalizeTrayTextScale(scale)
	w := clampTrayDIP(scaleTrayDIP(trayFlyoutWidth, s), trayPanelMinDIPWidth, trayPanelMaxDIPWidth)
	h := clampTrayDIP(scaleTrayDIP(trayFlyoutHeight, s), trayPanelMinDIPHeight, trayPanelMaxDIPHeight)
	return w, h
}

func defaultMenuFlyoutSize(scale float64) (int, int) {
	s := normalizeTrayTextScale(scale)
	w := clampTrayDIP(scaleTrayDIP(trayContextMenuWidth, s), trayMenuMinDIPWidth, trayMenuMaxDIPWidth)
	h := clampTrayDIP(scaleTrayDIP(trayContextMenuHeight, s), trayMenuMinDIPHeight, trayMenuMaxDIPHeight)
	return w, h
}

func (c *Controller) currentTextScale() float64 {
	if !mygo.App.IsReady() {
		return 1
	}
	return normalizeTrayTextScale(mygo.Theme.Preferences().TextScale)
}

// onThemePreferencesUpdated 在系统无障碍文本大小（TextScale）变化时刷新已创建浮窗的基础尺寸。
func (c *Controller) onThemePreferencesUpdated() {
	scale := c.currentTextScale()
	c.flyoutMu.Lock()
	if scale == c.lastTextScale {
		c.flyoutMu.Unlock()
		return
	}
	c.lastTextScale = scale
	f := c.flyout
	c.flyoutMu.Unlock()

	if f != nil && !f.IsDestroyed() {
		f.SetSize(defaultMainFlyoutSize(scale))
	}
}
