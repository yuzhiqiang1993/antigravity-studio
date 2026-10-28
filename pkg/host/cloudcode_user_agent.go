package host

import (
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

// CloudCodeUserAgent 返回发往官方 CloudCode 接口的 User-Agent。
//
// 版本号取自 network.DefaultCloudCodeHostVersion，不再探测本机宿主安装：
//   - Windows 上两条探测路径都不可靠：ASAR 头部解析漏算 4 字节对齐填充，
//     WMI 进程扫描只有 2s 超时（Get-CimInstance 通常需 3~8s），结果常年回落到固定值；
//   - 探测会给配额刷新、模型目录拉取等请求路径挂上 powershell.exe 子进程；
//   - 读到的版本与固定值长期一致，收益为零。
//
// 升级宿主后如需同步 UA，只改 network.DefaultCloudCodeHostVersion 随发版发布。
// 保留 HostManager 接收者是为了不改变既有装配点（service 侧注入的仍是同一 provider）。
func (m *HostManager) CloudCodeUserAgent() string {
	return network.DefaultCloudCodeHostUserAgent()
}
