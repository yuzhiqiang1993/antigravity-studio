package com.yuzhiqiang.antigravity.i18n

import com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase

fun Strings.topologyPhaseLabel(phase: SessionFlowPhase): String {
    val english = this === StringsEn
    return when (phase) {
        SessionFlowPhase.DISPATCHING -> if (english) "Forwarding request" else "转发请求中"
        SessionFlowPhase.THINKING -> if (english) "Waiting for response" else "等待模型回复"
        SessionFlowPhase.STREAMING_BACK -> if (english) "Relaying response" else "正在回传回复"
        SessionFlowPhase.COMPLETED -> if (english) "Response written" else "回复已写出"
        SessionFlowPhase.FINISHED -> if (english) "Request finished" else "请求已结束"
        SessionFlowPhase.FAILED -> if (english) "Request failed" else "请求失败"
        SessionFlowPhase.CANCELLED -> if (english) "Request cancelled" else "请求已取消"
        SessionFlowPhase.INTERRUPTED -> if (english) "Response interrupted" else "回复回传中断"
        SessionFlowPhase.UNKNOWN -> if (english) "Request status unknown" else "请求状态未知"
    }
}
