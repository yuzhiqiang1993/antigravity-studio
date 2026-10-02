package com.yuzhiqiang.antigravity.contracts.port

/** 宿主账号切换的跨进程互斥边界；实现负责持锁、续期及异常或取消后的释放。 */
interface AccountSwitchLock {
    suspend fun <T> withCrossProcessLock(
        owner: String = "antigravity-studio",
        block: suspend () -> T
    ): T
}
