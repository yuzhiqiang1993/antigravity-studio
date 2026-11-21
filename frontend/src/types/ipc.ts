/**
 * 后端 MyGo 生成契约类型的唯一隔离出口。
 * 业务层（components / screens / stores / domain / tray / utils）一律从 types/ipc 或 types 导入，
 * 不允许直接依赖 ../mygo。
 */
export type * from '../mygo';
