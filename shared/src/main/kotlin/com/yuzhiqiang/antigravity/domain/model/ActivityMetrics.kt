package com.yuzhiqiang.antigravity.domain.model

internal const val MIN_REASONABLE_STREAM_DURATION_MS = 100L

/**
 * 物理合理自回归解码 TPS 阈值上限：
 * 全球最极速的专用推理芯片（如 Groq LPU）极限解码速度约 500~800 t/s。
 * 超过 2000 t/s 绝不可能为逐字前向解码，纯系上游合并缓冲后的网络排空耗时。
 */
internal const val MAX_PLAUSIBLE_STREAM_TPS = 2_000.0

internal data class SpeedMetrics(
    val generationDurationMs: Long?,
    val tokensPerSecond: Double?,
    val timePerOutputTokenMs: Double?
)

/**
 * 判定当前流式响应是否为“服务端/网关缓冲突发响应 (Buffered Burst Response)”：
 *
 * 权威流式 TPS 计算的前提是数据流如实反映了逐字自回归解码（Autoregressive Decoding）过程。
 * 当发生以下特征时，表明响应实质为云端全量生成后集中冲刷的批响应，流式跨度仅为网络传输耗时：
 * 1. chunkCount <= 1: 仅有单次有效内容交付，不存在流式生成区间；
 * 2. chunkCount == 2 且 outputTokens > 10: 除首包外所有内容在单一尾包中倾泻（如本次 2800 词突发）；
 * 3. chunkCount <= 4 且 outputTokens > 100 且 streamDurationMs < 1500ms: 极少分块内包含海量 Token 且短时灌包。
 */
internal fun isBufferedBurstResponse(
    streamDurationMs: Long,
    outputTokens: Long,
    meaningfulChunkCount: Int?
): Boolean {
    if (meaningfulChunkCount == null) return false
    if (meaningfulChunkCount <= 1) return true
    if (meaningfulChunkCount == 2 && outputTokens > 10L) return true
    if (meaningfulChunkCount <= 4 && outputTokens > 100L && streamDurationMs < 1_500L) return true
    return false
}

/**
 * 严格、健壮且符合直觉的大模型输出速率 (Tokens Per Second, TPS) 计算：
 * 1. 优先使用流式生成区间（遵循 Artificial Analysis / vLLM 官方标准规范）：
 *    当存在真实的流式物理时间跨度且符合逐字解码特征时：
 *    TPS = (Total Output Tokens - First Chunk Tokens) / (t_final - t_first)
 *    首包 Token 作为计时起点锚点从分子中精准扣除。
 *
 * 2. 突发批响应（Single/Multi-Chunk Burst）与非流式响应兜底（遵循 MLPerf / 端到端吞吐权威标准）：
 *    当首尾时间无差、流式跨度 < 100ms、分块事件特征呈突发批交付、或速率违背自回归物理规律时，
 *    以整请求实际总耗时 durationMs 为分母：
 *    TPS = Total Output Tokens / (durationMs / 1000.0)
 *    既杜绝了将断连或十几 KB 数据包瞬时读取的数十毫秒当成生成时间除出上万 t/s 的伪速率，
 *    又保障了任意有效请求均具备真实、可信的有效端到端 TPS。
 */
internal fun calculateSpeedMetrics(
    outputTokens: Long?,
    firstChunkTokens: Long? = null,
    firstTokenMs: Long?,
    lastTokenMs: Long?,
    durationMs: Long? = null,
    meaningfulChunkCount: Int? = null
): SpeedMetrics {
    if (outputTokens == null || outputTokens <= 0L) {
        return SpeedMetrics(null, null, null)
    }

    // 分支 1：具备有效且自洽的流式生成时间区间
    if (firstTokenMs != null && lastTokenMs != null) {
        val streamDurationMs = lastTokenMs - firstTokenMs
        if (streamDurationMs >= MIN_REASONABLE_STREAM_DURATION_MS) {
            val isBurstStream = isBufferedBurstResponse(
                streamDurationMs = streamDurationMs,
                outputTokens = outputTokens,
                meaningfulChunkCount = meaningfulChunkCount
            )
            if (!isBurstStream) {
                val firstTokens = (firstChunkTokens ?: 1L).coerceAtLeast(1L)
                val deltaTokens = outputTokens - firstTokens
                if (deltaTokens > 0L) {
                    val tps = deltaTokens.toDouble() / (streamDurationMs / 1000.0)
                    if (tps.isFinite() && tps > 0.0 && tps <= MAX_PLAUSIBLE_STREAM_TPS) {
                        val tpot = streamDurationMs.toDouble() / deltaTokens.toDouble()
                        return SpeedMetrics(streamDurationMs, tps, tpot)
                    }
                }
            }
        }
    }

    // 分支 2：单包/多包突发响应或非流式响应，以整请求实际耗时 durationMs 计算真实有效 TPS
    if (durationMs != null && durationMs > 0L) {
        val tps = outputTokens.toDouble() / (durationMs / 1000.0)
        if (tps.isFinite() && tps > 0.0) {
            val tpot = durationMs.toDouble() / outputTokens.toDouble()
            return SpeedMetrics(durationMs, tps, tpot)
        }
    }

    return SpeedMetrics(null, null, null)
}
