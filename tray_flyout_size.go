package main

import (
	"math"

	"github.com/egoist/mygo"
)

const (
	trayFlyoutKindPanel = "panel"
	trayFlyoutKindMenu  = "menu"

	trayScaleMin           = 0.75
	trayScaleMax           = 2.0
	trayScaleDeadband      = 0.015
	trayViewportMinCSSPx   = 100.0
	trayMenuMaxCSSWidth    = 340.0
	trayMenuMinDIPWidth    = 220
	trayMenuMaxDIPWidth    = 560
	trayMenuMinDIPHeight   = 120
	trayMenuMaxDIPHeight   = 840
	trayPanelMinDIPWidth   = 320
	trayPanelMaxDIPWidth   = 736
	trayPanelMinDIPHeight  = 420
	trayPanelMaxDIPHeight  = 1000
	trayResizeHysteresisPx = 1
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

// resolveTrayFlyoutEffectiveScale 基于当前窗口 DIP 宽与前端 CSS 视口宽推算真实渲染倍率，
// 分子分母同时抵消显示器物理 DPI，从而统一覆盖 Windows TextScaleFactor 与同源 WebView 缩放。
func resolveTrayFlyoutEffectiveScale(actualDIPWidth int, viewportCSSWidth, fallbackTextScale float64) float64 {
	fallback := normalizeTrayTextScale(fallbackTextScale)
	if actualDIPWidth > 0 && !math.IsNaN(viewportCSSWidth) && !math.IsInf(viewportCSSWidth, 0) && viewportCSSWidth >= trayViewportMinCSSPx {
		raw := float64(actualDIPWidth) / viewportCSSWidth
		if fallback <= 1.0 && math.Abs(raw-1.0) < trayScaleDeadband {
			return 1.0
		}
		return normalizeTrayScale(raw)
	}
	return fallback
}

// computeTrayFlyoutTargetSize 根据前端实测内容尺寸与视口宽度计算目标原生窗口 DIP 尺寸。
func computeTrayFlyoutTargetSize(
	kind string,
	actualDIPWidth int,
	contentWidth, contentHeight, viewportWidth, fallbackTextScale float64,
) (int, int, bool) {
	if math.IsNaN(contentWidth) || math.IsInf(contentWidth, 0) || contentWidth <= 0 ||
		math.IsNaN(contentHeight) || math.IsInf(contentHeight, 0) || contentHeight <= 0 ||
		math.IsNaN(viewportWidth) || math.IsInf(viewportWidth, 0) || viewportWidth < trayViewportMinCSSPx {
		return 0, 0, false
	}

	scale := resolveTrayFlyoutEffectiveScale(actualDIPWidth, viewportWidth, fallbackTextScale)
	switch kind {
	case trayFlyoutKindMenu:
		cssW := math.Max(float64(trayContextMenuWidth), math.Min(contentWidth, trayMenuMaxCSSWidth))
		cssH := math.Max(float64(trayContextMenuMinHeight), math.Min(contentHeight, float64(trayContextMenuMaxHeight)))
		w := clampTrayDIP(int(math.Ceil(cssW*scale-1.0/128)), trayMenuMinDIPWidth, trayMenuMaxDIPWidth)
		h := clampTrayDIP(int(math.Ceil(cssH*scale-1.0/128)), trayMenuMinDIPHeight, trayMenuMaxDIPHeight)
		return w, h, true
	case trayFlyoutKindPanel:
		cssW := math.Max(float64(trayFlyoutWidth), contentWidth)
		cssH := math.Max(float64(trayFlyoutHeight), contentHeight)
		w := clampTrayDIP(int(math.Ceil(cssW*scale-1.0/128)), trayPanelMinDIPWidth, trayPanelMaxDIPWidth)
		h := clampTrayDIP(int(math.Ceil(cssH*scale-1.0/128)), trayPanelMinDIPHeight, trayPanelMaxDIPHeight)
		return w, h, true
	default:
		return 0, 0, false
	}
}

// shouldApplyTrayFlyoutResize 使用 1px 单向滞回防抖：绝不因 1px 舍入误差来回震荡，同时保证需要扩大时立即生效。
func shouldApplyTrayFlyoutResize(curW, curH, lastTargetW, lastTargetH, nextW, nextH int) bool {
	if nextW <= 0 || nextH <= 0 {
		return false
	}
	if nextW == lastTargetW && nextH == lastTargetH && (curW <= 0 || curH <= 0 || curW >= nextW) {
		return false
	}
	if curW > 0 && curH > 0 &&
		nextW <= curW && nextH <= curH &&
		curW-nextW <= trayResizeHysteresisPx && curH-nextH <= trayResizeHysteresisPx {
		return false
	}
	return nextW != curW || nextH != curH
}

func (c *trayController) currentTextScale() float64 {
	if !mygo.App.IsReady() {
		return 1
	}
	return normalizeTrayTextScale(mygo.Theme.Preferences().TextScale)
}

func (c *trayController) desiredMainFlyoutSize() (int, int) {
	scale := c.currentTextScale()
	defW, defH := defaultMainFlyoutSize(scale)
	c.flyoutMu.Lock()
	w, h := c.mainFlyoutWidth, c.mainFlyoutHeight
	c.flyoutMu.Unlock()
	if w <= 0 || h <= 0 {
		return defW, defH
	}
	return w, h
}

func (c *trayController) desiredMenuFlyoutSize() (int, int) {
	scale := c.currentTextScale()
	defW, defH := defaultMenuFlyoutSize(scale)
	c.flyoutMu.Lock()
	w, h := c.menuFlyoutWidth, c.menuFlyoutHeight
	c.flyoutMu.Unlock()
	if w <= 0 || h <= 0 {
		return defW, defH
	}
	return w, h
}

func (c *trayController) setStoredFlyoutSize(kind string, w, h int) {
	c.flyoutMu.Lock()
	switch kind {
	case trayFlyoutKindMenu:
		c.menuFlyoutWidth, c.menuFlyoutHeight = w, h
	case trayFlyoutKindPanel:
		c.mainFlyoutWidth, c.mainFlyoutHeight = w, h
	}
	c.flyoutMu.Unlock()
}

// SyncFlyoutSize 接收托盘页面实测尺寸并按真实缩放倍率同步调整对应原生浮窗大小。
func (c *trayController) SyncFlyoutSize(kind string, contentWidth, contentHeight, viewportWidth float64) {
	var target *mygo.Window
	var lastW, lastH int
	c.flyoutMu.Lock()
	switch kind {
	case trayFlyoutKindMenu:
		target = c.menuFlyout
		lastW, lastH = c.menuFlyoutWidth, c.menuFlyoutHeight
	case trayFlyoutKindPanel:
		target = c.flyout
		lastW, lastH = c.mainFlyoutWidth, c.mainFlyoutHeight
	}
	c.flyoutMu.Unlock()

	if target == nil || target.IsDestroyed() {
		return
	}

	curW, curH := target.ContentSize()
	actualW := curW
	if actualW <= 0 {
		actualW = lastW
	}
	nextW, nextH, ok := computeTrayFlyoutTargetSize(
		kind,
		actualW,
		contentWidth,
		contentHeight,
		viewportWidth,
		c.currentTextScale(),
	)
	if !ok {
		return
	}

	c.setStoredFlyoutSize(kind, nextW, nextH)
	if shouldApplyTrayFlyoutResize(curW, curH, lastW, lastH, nextW, nextH) {
		target.SetSize(nextW, nextH)
	}
}

// onThemePreferencesUpdated 在系统无障碍文本大小（TextScale）变化时刷新已创建浮窗的基础尺寸。
func (c *trayController) onThemePreferencesUpdated() {
	scale := c.currentTextScale()
	mainW, mainH := defaultMainFlyoutSize(scale)
	menuW, menuH := defaultMenuFlyoutSize(scale)

	c.flyoutMu.Lock()
	if scale == c.lastTextScale {
		c.flyoutMu.Unlock()
		return
	}
	c.lastTextScale = scale
	f := c.flyout
	mf := c.menuFlyout
	if f != nil && !f.IsDestroyed() {
		c.mainFlyoutWidth, c.mainFlyoutHeight = mainW, mainH
	}
	if mf != nil && !mf.IsDestroyed() {
		c.menuFlyoutWidth, c.menuFlyoutHeight = menuW, menuH
	}
	c.flyoutMu.Unlock()

	if f != nil && !f.IsDestroyed() {
		f.SetSize(mainW, mainH)
	}
	if mf != nil && !mf.IsDestroyed() {
		mf.SetSize(menuW, menuH)
	}
}
