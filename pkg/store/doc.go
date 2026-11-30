// Package store 负责应用数据路径解析（AppDataPaths）、JSON 状态原子读写（ConfigStore / AccountStore）、
// 纯 Go SQLite 活动日志仓储（ActivityStore，WAL 模式）、官方模型标识注册表与计价目录（PricingCatalog）。
//
// 边界约束：
//   - 持久化严格使用纯 Go 实现（modernc.org/sqlite），禁止引入 CGO 依赖；
//   - ConfigStore 通过 Update 在锁内修改草稿并原子写盘，持久化成功后再更新内存状态，回调中不执行网络请求或广播；
//   - 应用配置与账号目录独立于共享活动日志目录，路径解析统一收口于 AppDataPaths。
package store
