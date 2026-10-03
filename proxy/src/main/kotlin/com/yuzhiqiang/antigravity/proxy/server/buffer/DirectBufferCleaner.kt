package com.yuzhiqiang.antigravity.proxy.server.buffer

import java.nio.ByteBuffer

/**
 * 堆外 DirectByteBuffer 显式安全回收器。
 * 避免等待 JVM 漫长的垃圾回收和 PhantomReference 队列，
 * 请求结束后毫秒级将 Native 物理内存显式归还操作系统。
 */
internal object DirectBufferCleaner {
    private val cleanerInvoker: ((ByteBuffer) -> Unit)? by lazy {
        runCatching {
            val unsafeClass = Class.forName("sun.misc.Unsafe")
            val theUnsafeField = unsafeClass.getDeclaredField("theUnsafe")
            theUnsafeField.isAccessible = true
            val unsafe = theUnsafeField.get(null)
            val method = unsafeClass.getMethod("invokeCleaner", ByteBuffer::class.java)
            val invoker: (ByteBuffer) -> Unit = { buf ->
                if (buf.isDirect) {
                    method.invoke(unsafe, buf)
                }
            }
            invoker
        }.getOrNull()
    }

    fun clean(buffer: ByteBuffer) {
        if (!buffer.isDirect) return
        try {
            cleanerInvoker?.invoke(buffer)
        } catch (_: Throwable) {
            // 安全回退，依靠 JVM 弱引用保障
        }
    }
}
