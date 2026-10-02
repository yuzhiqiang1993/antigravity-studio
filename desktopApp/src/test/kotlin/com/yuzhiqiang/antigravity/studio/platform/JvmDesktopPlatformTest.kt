package com.yuzhiqiang.antigravity.studio.platform

import kotlinx.coroutines.runBlocking
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.rules.TemporaryFolder
import java.io.File
import java.nio.file.Files
import java.nio.file.attribute.PosixFilePermission
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue

class JvmDesktopPlatformTest {
    @get:Rule
    val temporaryFolder = TemporaryFolder()

    private val platform = JvmDesktopPlatform()

    @Test
    fun privateExportPreservesTextAndOwnerOnlyPermissions() = runBlocking {
        val target = File(temporaryFolder.root, "accounts.json")
        platform.writePrivateText(target.path, "{\"accounts\": []}")
        assertEquals("{\"accounts\": []}", platform.readText(target.path))
        if (Files.getFileStore(target.toPath()).supportsFileAttributeView("posix")) {
            assertEquals(
                setOf(PosixFilePermission.OWNER_READ, PosixFilePermission.OWNER_WRITE),
                Files.getPosixFilePermissions(target.toPath()),
            )
        }
    }

    @Test
    fun privateExportPropagatesWriteFailure() = runBlocking {
        val target = temporaryFolder.newFolder("directory-target")
        assertFailsWith<Exception> { platform.writePrivateText(target.path, "sensitive") }
        assertTrue(target.isDirectory)
    }

    @Test
    fun privateExportRejectsSymlinkWithoutChangingReferencedFile() = runBlocking {
        assumeTrue(Files.getFileStore(temporaryFolder.root.toPath()).supportsFileAttributeView("posix"))
        val original = temporaryFolder.newFile("original.json").apply { writeText("original") }
        val link = File(temporaryFolder.root, "linked.json").toPath()
        Files.createSymbolicLink(link, original.toPath())
        assertFailsWith<Exception> { platform.writePrivateText(link.toString(), "sensitive") }
        assertEquals("original", original.readText())
        assertTrue(Files.isSymbolicLink(link))
    }

    @Test
    fun transcriptReadingHonorsLimitAndReadFailuresRemainVisible(): Unit = runBlocking {
        val transcript = temporaryFolder.newFile("transcript.jsonl").apply {
            writeText((1..8).joinToString("\n") { "line-$it" })
        }
        assertEquals((1..5).map { "line-$it" }, platform.readFirstLines(transcript.path, 5))
        assertEquals(emptyList(), platform.readFirstLines(transcript.path, 0))
        assertFailsWith<IllegalArgumentException> { platform.readFirstLines(transcript.path, -1) }
        val missing = File(temporaryFolder.root, "missing.jsonl").path
        assertEquals(emptyList(), platform.readFirstLines(missing, 5))
        assertFailsWith<Exception> { platform.readText(missing) }
    }
}
