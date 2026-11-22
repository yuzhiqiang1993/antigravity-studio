package host

import (
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

// CloudCodeUserAgent 返回发往官方 CloudCode 接口的 User-Agent。
//
// 版本来自本机已安装官方客户端与代理观测构建记录；请求路径不触发进程扫描或外网请求。
// 保留 HostManager 接收者是为了不改变既有装配点。
func (m *HostManager) CloudCodeUserAgent() string {
	return network.DefaultCloudCodeHostUserAgent()
}
