// Package host 负责受支持宿主的安装探测、代理接管与恢复、进程生命周期控制、端口归属识别及宿主同步协调。
//
// 当前仅适配 Antigravity App、Antigravity CLI、Antigravity IDE 与 VS Code（vscode 为 extension 别名），
// 能力回调集中在 hostAdapters 注册表；子包分别承担账号同步（account）、CDP 通信（cdp）、
// 内嵌 HUD 源码分片（hud）、接管收据（ownership）、会话 RPC（sessionrpc）与状态库读写（statedb）。
// compat_exports.go 维护根包向主程序、服务层及跨包测试提供的稳定类型与辅助导出。
//
// 边界约束：
//   - 进程归属校验依赖精确的可执行文件名与安装路径结构，证据不足或冲突时不作模糊匹配；
//   - 接管、恢复与切号复用文件锁、备份与 ownership 收据机制，不静默忽略不支持的宿主或操作。
package host
