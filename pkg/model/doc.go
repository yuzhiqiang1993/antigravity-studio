// Package model 定义跨包共享的数据结构、应用配置（AppConfig）、账号与额度快照、调度策略常量、
// 服务商预设及前端 RPC/事件契约 DTO。
//
// 边界约束：
//   - 本包为最底层纯模型层，禁止导入任何其他内部业务包（由 arch_boundary_test.go 静态守卫）；
//   - 字段的 JSON tag 与注释直接影响序列化兼容及 MyGo 自动生成的 TypeScript 绑定。
package model
