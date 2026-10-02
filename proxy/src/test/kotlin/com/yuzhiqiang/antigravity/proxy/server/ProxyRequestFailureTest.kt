package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.domain.model.proxy.StreamErrorSource
import io.ktor.utils.io.ClosedByteChannelException
import kotlinx.coroutines.CancellationException
import java.io.IOException
import java.net.SocketTimeoutException
import kotlin.test.Test
import kotlin.test.assertEquals

class ProxyRequestFailureTest {
    @Test
    fun closedByteChannelIsClassifiedByDirectionRatherThanItsMessage() {
        val closed = ClosedByteChannelException(IOException("Channel was cancelled"))
        val downstream = requestFailure(closed, StreamErrorSource.DOWNSTREAM_TRANSPORT)
        assertEquals(499, downstream.statusCode)
        assertEquals(StreamErrorSource.DOWNSTREAM_TRANSPORT, downstream.source)
        val upstream = requestFailure(closed, StreamErrorSource.UPSTREAM_TRANSPORT)
        assertEquals(502, upstream.statusCode)
        assertEquals(StreamErrorSource.UPSTREAM_TRANSPORT, upstream.source)
    }

    @Test
    fun upstreamTimeoutAndRequestCancellationRemainDistinct() {
        val timeout = requestFailure(SocketTimeoutException("timed out"), StreamErrorSource.UPSTREAM_TRANSPORT)
        assertEquals(504, timeout.statusCode)
        assertEquals(StreamErrorSource.UPSTREAM_TRANSPORT, timeout.source)
        for (stage in listOf(
            StreamErrorSource.UPSTREAM_TRANSPORT,
            StreamErrorSource.DOWNSTREAM_TRANSPORT,
            StreamErrorSource.STUDIO_PROXY
        )) {
            val cancelled = requestFailure(CancellationException("StandaloneCoroutine was cancelled"), stage)
            assertEquals(499, cancelled.statusCode)
            assertEquals(StreamErrorSource.REQUEST_CANCELLED, cancelled.source)
            assertEquals("请求已取消或连接已关闭", cancelled.message)
        }
    }

    @Test
    fun parentShutdownCauseIsKeptWithoutGuessingWhoCancelledOtherRequests() {
        val cancellation =
            CancellationException("parent cancelled").apply { initCause(ProxyStoppingCancellationException()) }
        val failure = requestFailure(cancellation)
        assertEquals(StreamErrorSource.REQUEST_CANCELLED, failure.source)
        assertEquals("代理服务停止或重启，请求已中断", failure.message)
    }
}
