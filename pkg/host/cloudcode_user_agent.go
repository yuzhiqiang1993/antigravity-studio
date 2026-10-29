package host

import (
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

// CloudCodeUserAgent 返回发往官方 CloudCode 接口的 User-Agent。
//
// 版本来自 network 的进程级缓存：冷启动使用内置下限，后台取得更高的
// App 正式版本后自动前移。请求路径不读取本机安装，也不触发进程扫描或网络请求。
// 保留 HostManager 接收者是为了不改变既有装配点。
func (m *HostManager) CloudCodeUserAgent() string {
	return network.DefaultCloudCodeHostUserAgent()
}
