// Package auth 负责 Google OAuth 登录流程、本地回调页、刷新令牌导入、Token 续签自愈及账号唤醒/筛查编排。
//
// 核心入口包括 OAuthFlowManager（OAuth 授权与回调处理）、AccountWakeRunner（账号唤醒并发调度）
// 以及 ClaudeScreeningService（Claude 能力探测与筛查）。
//
// 边界约束：
//   - 所有外部请求复用 pkg/network 的账号出站代理策略并透传 context.Context；
//   - 不直接读取或修改调度池运行态，也不直接落盘应用配置或账号文件。
package auth
