package com.yuzhiqiang.antigravity.domain.model.account

/** 账号切换因跨进程互斥冲突或锁获取失败而无法开始。 */
class AccountSwitchLockException(message: String, cause: Throwable? = null) : Exception(message, cause)
