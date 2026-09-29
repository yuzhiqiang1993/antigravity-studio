package com.yuzhiqiang.antigravity.domain.model.session

/**
 * 智能体单轮对话（Agent Turn）生命周期状态
 */
enum class SessionTurnStatus {
    /** 本地工具执行中 / 模型准备下一轮推理 (Working 状态) */
    WORKING,

    /** 智能体本轮交互全部完成 (输出了最终面向用户的文本内容，等待用户下一次输入) */
    COMPLETED,

    /** 发生错误或异常中断 */
    ERROR_OR_ABORT,

    /** 未知状态或转录日志不存在 */
    UNKNOWN
}
