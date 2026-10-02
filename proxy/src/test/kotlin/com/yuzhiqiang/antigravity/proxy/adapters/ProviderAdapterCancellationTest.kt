package com.yuzhiqiang.antigravity.proxy.adapters

import io.ktor.client.HttpClient
import io.ktor.client.call.HttpClientCall
import io.ktor.client.engine.cio.CIO
import io.ktor.client.request.HttpRequestBuilder
import io.ktor.client.request.HttpResponseData
import io.ktor.client.request.url
import io.ktor.client.statement.HttpResponse
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpProtocolVersion
import io.ktor.http.HttpStatusCode
import io.ktor.http.headersOf
import io.ktor.util.date.GMTDate
import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.InternalAPI
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Job
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.io.Buffer
import java.io.IOException
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertTrue

/** Fake HttpResponse metadata and channels only; the private client never executes a network request. */
@OptIn(InternalAPI::class)
class ProviderAdapterCancellationTest {
    @Test
    fun cancellingSuspendedBodyReadPropagatesInsteadOfReturningFailure() = runBlocking {
        val entered = CompletableDeferred<Unit>()
        val source = FakeReadChannel {
            entered.complete(Unit)
            awaitCancellation()
        }
        withResponse(source) { response ->
            val cancellation = CancellationException("cancel suspended response read")
            var returnedResult = false
            var caught: Throwable? = null
            withTimeout(5.seconds) {
                val reading = launch {
                    try {
                        ProviderAdapter.readResponseBodyBytes(response)
                        returnedResult = true
                    } catch (error: CancellationException) {
                        caught = error
                        throw error
                    }
                }
                entered.await()
                reading.cancel(cancellation)
                reading.join()
            }
            assertCancellationPreserved(cancellation, caught)
            assertFalse(returnedResult)
        }
    }

    @Test
    fun channelCancellationIsRethrownByBytesAndTextReaders() = runBlocking {
        for (name in listOf("bytes", "text", "limited text")) {
            for (closed in listOf(false, true)) {
                val cancellation = CancellationException("channel cancelled: $name closed=$closed")
                val source = FakeReadChannel(closedCause = cancellation.takeIf { closed }) { throw cancellation }
                withResponse(source) { response ->
                    assertCancellationPreserved(
                        cancellation,
                        assertFailsWith<CancellationException> { read(name, response) })
                }
            }
        }
    }

    @Test
    fun ordinaryIoExceptionStillReturnsFailureFromBytesAndTextReaders() = runBlocking {
        for (name in listOf("bytes", "text", "limited text")) {
            for (closed in listOf(false, true)) {
                val failure = IOException("Broken pipe: $name closed=$closed")
                val source = FakeReadChannel(closedCause = failure.takeIf { closed }) { throw failure }
                withResponse(source) { response ->
                    val result = read(name, response)
                    assertTrue(result.isFailure)
                    assertOriginalCause(failure, result.exceptionOrNull())
                }
            }
        }
    }

    private fun assertCancellationPreserved(expected: CancellationException, actual: Throwable?) {
        val cancellation = assertIs<CancellationException>(actual)
        assertEquals(expected::class, cancellation::class)
        assertEquals(expected.message, cancellation.message)
        assertOriginalCause(expected, cancellation)
    }

    private fun assertOriginalCause(expected: Throwable, actual: Throwable?) {
        assertTrue(
            generateSequence(actual) { it.cause }.any { it === expected },
            "Original failure must remain in the cause chain"
        )
    }

    private suspend fun read(name: String, response: HttpResponse): Result<*> = when (name) {
        "bytes" -> ProviderAdapter.readResponseBodyBytes(response)
        "text" -> ProviderAdapter.readResponseBodyText(response)
        "limited text" -> ProviderAdapter.readLimitedResponseText(response)
        else -> error("Unknown reader: $name")
    }

    private suspend fun withResponse(source: ByteReadChannel, block: suspend (HttpResponse) -> Unit) {
        // Test the reader against the supplied channel, not Ktor's separate copy coroutine.
        val client = HttpClient(CIO) { useDefaultTransformers = false }
        val responseJob = Job()
        try {
            val response = HttpClientCall(
                client,
                HttpRequestBuilder().apply { url("http://127.0.0.1/never-contacted") }.build(),
                HttpResponseData(
                    statusCode = HttpStatusCode.OK,
                    requestTime = GMTDate(),
                    headers = headersOf(HttpHeaders.ContentType, ContentType.Application.OctetStream.toString()),
                    version = HttpProtocolVersion.HTTP_1_1,
                    body = source,
                    callContext = responseJob
                )
            ).response
            withTimeout(5.seconds) { block(response) }
        } finally {
            try {
                responseJob.cancel()
                source.cancel(null)
            } finally {
                client.close()
            }
        }
    }

    private class FakeReadChannel(
        override val closedCause: Throwable? = null,
        private val onEmpty: suspend () -> Boolean
    ) : ByteReadChannel {
        override val readBuffer = Buffer()
        override val isClosedForRead: Boolean get() = closedCause != null
        override suspend fun awaitContent(min: Int): Boolean = onEmpty()
        override fun cancel(cause: Throwable?) {
            readBuffer.close()
        }
    }
}
