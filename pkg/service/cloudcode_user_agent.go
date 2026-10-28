package service

import (
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

// cloudCodeUserAgentProvider 返回固定的官方宿主 UA。
//
// 不再读取本机宿主安装：版本统一由 network.DefaultCloudCodeHostVersion 维护，
// 配额刷新、模型目录与账号唤醒共用同一取值，避免各调用点各自拼版本号。
func cloudCodeUserAgentProvider() func() string {
	return network.DefaultCloudCodeHostUserAgent
}
