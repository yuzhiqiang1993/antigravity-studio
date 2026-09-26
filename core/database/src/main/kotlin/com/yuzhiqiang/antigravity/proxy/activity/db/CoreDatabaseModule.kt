package com.yuzhiqiang.antigravity.proxy.activity.db

import org.koin.dsl.module

/**
 * 数据库物理模块 Koin DI 配置：
 * 仅暴露核心持久化服务单例，不产生静态注册副作用。
 */
val coreDatabaseModule = module {
    single { ActivityDatabaseManager }
}
