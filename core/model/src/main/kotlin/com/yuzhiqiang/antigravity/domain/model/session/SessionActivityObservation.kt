package com.yuzhiqiang.antigravity.domain.model.session

/**
 * 转录尾部观测；读取不可用与暂时无法解析分开表达。
 *
 * [followUpGraceMillis] 只在尾记录属于「下一步应当很快出现」的形态时给出等待上限：
 * 超过这个时长仍没有新记录，就说明这一轮停在那里了（宿主报错退出或用户主动停止），
 * 调用方据此把「执行中」降级为待确认，避免光标一直空转。
 * null 表示已有定论或无法判断，不参与静默判定。
 */
data class SessionActivityObservation(
    val status: SessionTurnStatus = SessionTurnStatus.UNKNOWN,
    val stepIndex: Long? = null,
    val createdAtMillis: Long? = null,
    val sourceAvailable: Boolean = true,
    val followUpGraceMillis: Long? = null
)
