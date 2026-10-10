package com.yuzhiqiang.antigravity.proxy.golden

import java.io.File
import kotlin.test.assertEquals

object GoldenSnapshotHelper {
    private val shouldUpdate = System.getProperty("updateGolden")?.toBoolean() == true ||
        System.getenv("UPDATE_GOLDEN")?.toBoolean() == true

    private val uuidRegex = Regex("""\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b""")
    private val chatCmplRegex = Regex("""chatcmpl-[a-zA-Z0-9]+""")
    private val msgIdRegex = Regex("""msg_[a-zA-Z0-9]+""")
    private val respIdRegex = Regex("""resp_[a-zA-Z0-9]+""")
    private val callIdRegex = Regex("""\bcall_(?!arguments\b)[a-zA-Z0-9_]+""")
    private val tooluIdRegex = Regex("""toolu_[a-zA-Z0-9]+""")
    private val createdRegex = Regex(""""created":\s*\d+""")
    private val timestampRegex = Regex(""""timestamp":\s*\d+""")
    private val createdAtRegex = Regex(""""created_at":\s*\d+""")

    fun normalize(input: String): String {
        return input.replace("\r\n", "\n")
            .replace(uuidRegex, "<UUID>")
            .replace(chatCmplRegex, "chatcmpl-<ID>")
            .replace(msgIdRegex, "msg_<ID>")
            .replace(respIdRegex, "resp_<ID>")
            .replace(callIdRegex, "call_<ID>")
            .replace(tooluIdRegex, "toolu_<ID>")
            .replace(createdRegex, """"created": <TIMESTAMP>""")
            .replace(timestampRegex, """"timestamp": <TIMESTAMP>""")
            .replace(createdAtRegex, """"created_at": <TIMESTAMP>""")
            .lines()
            .joinToString("\n") { it.trimEnd() }
            .trim()
    }

    fun getGoldenFile(snapshotName: String): File {
        val candidates = listOf(
            File("src/test/resources/golden/$snapshotName"),
            File("proxy/src/test/resources/golden/$snapshotName"),
            File("../proxy/src/test/resources/golden/$snapshotName")
        )
        val existing = candidates.firstOrNull { it.exists() }
        if (existing != null) return existing
        val parentExisting = candidates.firstOrNull { it.parentFile?.exists() == true }
        if (parentExisting != null) return parentExisting
        val defaultFile = candidates.first()
        defaultFile.parentFile?.mkdirs()
        return defaultFile
    }

    fun assertMatchesGolden(snapshotName: String, actualContent: String) {
        val normalizedActual = normalize(actualContent)
        val file = getGoldenFile(snapshotName)

        if (shouldUpdate || !file.exists()) {
            file.parentFile?.mkdirs()
            file.writeText(normalizedActual + "\n")
            if (shouldUpdate) return
        }

        val expected = file.readText().let(::normalize)
        assertEquals(expected, normalizedActual, "Snapshot mismatch for $snapshotName")
    }
}
