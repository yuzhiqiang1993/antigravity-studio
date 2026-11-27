package main

import "github.com/egoist/mygo"

// studioWindowPageOptions 统一收口主窗口与托盘浮窗的页面安全策略。
// 非开发态显式关闭内置 DevTools，不依赖可变运行时全局状态。
func studioWindowPageOptions() mygo.PageOptions {
	if !mygo.IsDev() {
		return mygo.PageOptions{
			DevTools: mygo.DevToolsDisabled,
		}
	}
	return mygo.PageOptions{}
}
