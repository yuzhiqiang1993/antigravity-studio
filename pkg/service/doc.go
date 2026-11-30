// Package service 提供面向桌面前端的统一应用门面（StudioService）与类型化事件总线（EventBus）。
//
// StudioService 及其结构体注释是 MyGo 自动生成前端 TypeScript 绑定（frontend/src/mygo.ts）的契约来源；
// 内部状态锁与生命周期下沉至各领域子协调器及 internal 子包（如 internal/desktopnotify）。
//
// 边界约束：
//   - 构造仅完成依赖装配，后台任务由 StartStudioService 显式启动并纳入统一取消与 Close 排空流程；
//   - 严禁直接导入 SQLite 驱动（由 arch_boundary_test.go 静态守卫），持久化通过 pkg/store 与 pkg/usage 完成。
package service
