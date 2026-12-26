//go:build !studio_webview || mygo_nowebview

package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type mainSurface struct{ preferences store.DesktopPreferences }

func (a *desktopApp) bindUI() {
	// 桌面启动阶段读一次，不让 UI 线程在切换页面、重建窗口时访问文件。
	dir := a.paths.RootDir()
	if err := store.ImportDesktopPreferences(dir); err != nil {
		log.Print("[Native] 旧版界面偏好未迁移，已保留原文件")
	}
	prefs, err := store.LoadDesktopPreferences(dir)
	if err != nil {
		log.Print("[Native] 界面偏好读取失败，本次使用默认值")
	}
	a.preferences = prefs
}

func (a *desktopApp) recoverWindow() {}
func (a *desktopApp) stopRecovery()  {}

func (a *desktopApp) createWindow(opts mygo.WindowOptions) *mygo.Window {
	opts.Content = ui.View(func() {
		nativeui.View(a.studioService, a.eventBus, &a.privacyMode, &a.preferences)
	})
	return mygo.NewWindow(opts)
}
