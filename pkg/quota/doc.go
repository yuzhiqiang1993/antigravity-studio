// Package quota 负责账号实时配额与订阅层级抓取（Fetcher）、同号在途去重刷新（Refresher）
// 以及基于到期时间的后台自动轮询调度（QuotaPoller）。
//
// Fetcher 依次查询 loadCodeAssist、retrieveUserQuotaSummary 与 fetchAvailableModels 并处理 401 续签重试；
// Refresher 合并手动刷新与后台轮询对同一账号的并发请求，保证快照先落盘再广播状态更新。
//
// 边界约束：
//   - 自动轮询中的活跃账号依据网关真实在途会话判定，不以主号、置顶或历史粘性绑定代替；
//   - 切页或保存无关配置不应重置既有刷新周期或触发多余上游请求。
package quota
