package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk
import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import com.yuzhiqiang.antigravity.proxy.adapters.ProviderAdapter
import kotlinx.coroutines.CancellationException
import io.ktor.utils.io.ClosedByteChannelException
import java.nio.channels.ClosedChannelException

internal class ProxyStoppingCancellationException : CancellationException("代理服务停止或重启，请求已中断")

/** Only a failure at the downstream write boundary can identify a client connection failure. */
internal fun requestFailure(
    error: Throwable,
    source: StreamErrorSource = StreamErrorSource.STUDIO_PROXY
): NeutralStreamChunk.Error {
    if (error is CancellationException) {
        val stopped = generateSequence<Throwable>(error) { it.cause }
            .any { it is ProxyStoppingCancellationException }
        return NeutralStreamChunk.Error(
            if (stopped) "代理服务停止或重启，请求已中断" else "请求已取消或连接已关闭",
            499,
            source = StreamErrorSource.REQUEST_CANCELLED
        )
    }
    val disconnected = source == StreamErrorSource.DOWNSTREAM_TRANSPORT &&
        generateSequence(error) { it.cause }.any { cause ->
            val message = cause.message.orEmpty()
            cause is ClosedChannelException || cause is ClosedByteChannelException ||
                cause.javaClass.simpleName == "ClosedWriteChannelException" ||
                message.contains("cannot write to channel", ignoreCase = true) ||
                message.contains("connection reset", ignoreCase = true) ||
                message.contains("broken pipe", ignoreCase = true) ||
                message.contains("client closed request", ignoreCase = true)
        }
    return NeutralStreamChunk.Error(
        if (disconnected) "下游连接已关闭，响应交付中断" else error.message ?: "请求处理失败",
        when {
            disconnected -> 499
            source == StreamErrorSource.UPSTREAM_TRANSPORT -> ProviderAdapter.upstreamFailureStatus(error)
            else -> 502
        },
        source = source
    )
}
