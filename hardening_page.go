package main

import "github.com/egoist/mygo"

// studioWindowPageOptions 统一收口主窗口与托盘浮窗的页面安全策略。
// 非开发态或正式发布构建显式硬锁死 DevToolsDisabled，不依赖可变运行时全局状态。
func studioWindowPageOptions() mygo.PageOptions {
	if isStudioReleaseBuild || !mygo.IsDev() {
		return mygo.PageOptions{
			DevTools: mygo.DevToolsDisabled,
		}
	}
	return mygo.PageOptions{}
}
