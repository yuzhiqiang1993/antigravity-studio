package com.yuzhiqiang.antigravity.domain.model.account

/** 只用于新建账号；已有账号的 ID 由存储层保留，不能据此迁移。 */
fun newAccountId(email: String): String = "acc_" + Sha256.digest(email.trim().lowercase().encodeToByteArray())
    .take(8)
    .joinToString("") { (it.toInt() and 0xFF).toString(16).padStart(2, '0') }

/**
 * 跨平台纯 Kotlin SHA-256 实现，完全消除 java.security.MessageDigest 平台侵入。
 */
internal object Sha256 {
    private val K = intArrayOf(
        0x428a2f98.toInt(), 0x71374491.toInt(), 0xb5c0fbcf.toInt(), 0xe9b5dba5.toInt(),
        0x3956c25b, 0x59f111f1, 0x923f82a4.toInt(), 0xab1c5ed5.toInt(),
        0xd807aa98.toInt(), 0x12835b01, 0x243185be, 0x550c7dc3,
        0x72be5d74, 0x80deb1fe.toInt(), 0x9bdc06a7.toInt(), 0xc19bf174.toInt(),
        0xe49b69c1.toInt(), 0xefbe4786.toInt(), 0x0fc19dc6, 0x240ca1cc,
        0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
        0x983e5152.toInt(), 0xa831c66d.toInt(), 0xb00327c8.toInt(), 0xbf597fc7.toInt(),
        0xc6e00bf3.toInt(), 0xd5a79147.toInt(), 0x06ca6351, 0x14292967,
        0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13,
        0x650a7354, 0x766a0abb, 0x81c2c92e.toInt(), 0x92722c85.toInt(),
        0xa2bfe8a1.toInt(), 0xa81a664b.toInt(), 0xc24b8b70.toInt(), 0xc76c51a3.toInt(),
        0xd192e819.toInt(), 0xd6990624.toInt(), 0xf40e3585.toInt(), 0x106aa070,
        0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5,
        0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
        0x748f82ee, 0x78a5636f, 0x84c87814.toInt(), 0x8cc70208.toInt(),
        0x90befffa.toInt(), 0xa4506ceb.toInt(), 0xbef9a3f7.toInt(), 0xc67178f2.toInt()
    )

    private fun rotr(x: Int, n: Int): Int = (x ushr n) or (x shl (32 - n))
    private fun ch(x: Int, y: Int, z: Int): Int = (x and y) xor (x.inv() and z)
    private fun maj(x: Int, y: Int, z: Int): Int = (x and y) xor (x and z) xor (y and z)
    private fun sigma0(x: Int): Int = rotr(x, 2) xor rotr(x, 13) xor rotr(x, 22)
    private fun sigma1(x: Int): Int = rotr(x, 6) xor rotr(x, 11) xor rotr(x, 25)
    private fun gamma0(x: Int): Int = rotr(x, 7) xor rotr(x, 18) xor (x ushr 3)
    private fun gamma1(x: Int): Int = rotr(x, 17) xor rotr(x, 19) xor (x ushr 10)

    fun digest(data: ByteArray): ByteArray {
        var h0 = 0x6a09e667
        var h1 = 0xbb67ae85.toInt()
        var h2 = 0x3c6ef372
        var h3 = 0xa54ff53a.toInt()
        var h4 = 0x510e527f
        var h5 = 0x9b05688c.toInt()
        var h6 = 0x1f83d9ab
        var h7 = 0x5be0cd19

        val len = data.size
        val bitLen = len.toLong() * 8L
        val padLen = (55 - (len % 64)).let { if (it < 0) it + 64 else it }
        val totalLen = len + 1 + padLen + 8
        val padded = ByteArray(totalLen)
        data.copyInto(padded)
        padded[len] = 0x80.toByte()

        for (i in 0 until 8) {
            padded[totalLen - 1 - i] = ((bitLen ushr (i * 8)) and 0xFF).toByte()
        }

        val w = IntArray(64)
        for (chunkStart in 0 until totalLen step 64) {
            for (i in 0 until 16) {
                val offset = chunkStart + i * 4
                w[i] = ((padded[offset].toInt() and 0xFF) shl 24) or
                        ((padded[offset + 1].toInt() and 0xFF) shl 16) or
                        ((padded[offset + 2].toInt() and 0xFF) shl 8) or
                        (padded[offset + 3].toInt() and 0xFF)
            }
            for (i in 16 until 64) {
                w[i] = gamma1(w[i - 2]) + w[i - 7] + gamma0(w[i - 15]) + w[i - 16]
            }

            var a = h0
            var b = h1
            var c = h2
            var d = h3
            var e = h4
            var f = h5
            var g = h6
            var h = h7

            for (i in 0 until 64) {
                val t1 = h + sigma1(e) + ch(e, f, g) + K[i] + w[i]
                val t2 = sigma0(a) + maj(a, b, c)
                h = g
                g = f
                f = e
                e = d + t1
                d = c
                c = b
                b = a
                a = t1 + t2
            }

            h0 += a
            h1 += b
            h2 += c
            h3 += d
            h4 += e
            h5 += f
            h6 += g
            h7 += h
        }

        val result = ByteArray(32)
        val state = intArrayOf(h0, h1, h2, h3, h4, h5, h6, h7)
        for (i in 0 until 8) {
            val v = state[i]
            result[i * 4] = ((v ushr 24) and 0xFF).toByte()
            result[i * 4 + 1] = ((v ushr 16) and 0xFF).toByte()
            result[i * 4 + 2] = ((v ushr 8) and 0xFF).toByte()
            result[i * 4 + 3] = (v and 0xFF).toByte()
        }
        return result
    }
}
