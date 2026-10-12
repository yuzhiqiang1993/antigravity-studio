package com.yuzhiqiang.antigravity.domain.model.host

/** 本地 TCP 客户端端口对应的进程归属；仅携带系统采集得到的值。 */
data class PortProcessOwner(
    val pid: String,
    val commandName: String
)

/** 进程命令信息；不可读取的字段保持空值，由消费方决定是否回退探测。 */
data class ProcessCommandInfo(
    val commandLine: String? = null,
    val commandName: String? = null,
    val arguments: List<String>? = null,
    val parentCommandName: String? = null
)
