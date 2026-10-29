package service

import (
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

// cloudCodeUserAgentProvider 动态读取进程级官方宿主 UA。
// 配额刷新、模型目录与账号唤醒共用内置下限及后台远端版本更新。
func cloudCodeUserAgentProvider() func() string {
	return network.DefaultCloudCodeHostUserAgent
}

// updateCloudCodeHostVersion 使用远端 App 正式版本前移 UA 声明版本。
// 冷启动、网络失败、其他宿主版本及低版本都保持内置下限或当前更高值。
func updateCloudCodeHostVersion(hostKey, latestVersion string) bool {
	return hostKey == "app" && network.AdvanceCloudCodeHostVersion(latestVersion)
}
