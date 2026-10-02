package com.yuzhiqiang.antigravity.contracts.port

import com.yuzhiqiang.antigravity.domain.model.host.PortProcessOwner
import com.yuzhiqiang.antigravity.domain.model.host.ProcessCommandInfo

/** 本地端口与进程信息采集。调用可能阻塞，宿主身份分类由消费方负责。 */
interface PortProcessProbe {
    fun connections(proxyPort: Int): Map<Int, PortProcessOwner>

    /** 无需创建子进程的查询；null 表示进程已退出或信息不可读取。 */
    fun processInfo(pid: String): ProcessCommandInfo?

    /** 对仍未识别的进程批量回退查询。空字段表示已查询但无可用信息。 */
    fun commandInfo(pids: List<String>): Map<String, ProcessCommandInfo>

    companion object {
        /** 未装配宿主时不执行 IO，协议来源识别仍可继续工作。 */
        val NO_OP: PortProcessProbe = object : PortProcessProbe {
            override fun connections(proxyPort: Int): Map<Int, PortProcessOwner> = emptyMap()
            override fun processInfo(pid: String): ProcessCommandInfo? = null
            override fun commandInfo(pids: List<String>): Map<String, ProcessCommandInfo> = emptyMap()
        }
    }
}
