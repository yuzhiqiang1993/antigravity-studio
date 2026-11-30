// Package pool 负责多账号调度池（AccountPool）的准入过滤、策略选号、粘性会话亲和、
// 冷却追踪（CooldownTracker）与熔断器（AccountCircuitBreaker）状态反馈。
//
// 内置策略在 NewAccountPool 通过 selector_registry 装配（故障转移、重置优先、粘性会话、平滑加权轮询），
// 每次选号生成独立的 RelayAttempt 绑定额度作用域、快照版本与半开探针租约。
//
// 边界约束：
//   - 官方配额统一按 gemini 与 claude 双额度池作用域管理，严格门槛以真实剩余比例为准；
//   - 不直接读取宿主本地文件（父子会话解析通过依赖注入传入），关闭调度即退出池管理。
package pool
