package com.yuzhiqiang.antigravity.host.version

import java.io.File
import java.io.RandomAccessFile
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.nio.file.Files
import kotlin.test.*

class InstalledHostVersionReaderTest {

    private fun createMockAsar(file: File, packageJsonContent: String) {
        file.parentFile?.mkdirs()
        val pkgBytes = packageJsonContent.toByteArray(Charsets.UTF_8)
        val jsonStr = """{"files":{"package.json":{"size":${pkgBytes.size},"offset":"0"}}}"""
        val jsonBytes = jsonStr.toByteArray(Charsets.UTF_8)
        val jsonSize = jsonBytes.size
        val padding = (4 - (jsonSize % 4)) % 4
        val totalHeaderSize = jsonSize + padding + 8

        RandomAccessFile(file, "rw").use { raf ->
            val headerBuf = ByteBuffer.allocate(16).order(ByteOrder.LITTLE_ENDIAN)
            headerBuf.putInt(4)
            headerBuf.putInt(totalHeaderSize)
            headerBuf.putInt(totalHeaderSize - 4)
            headerBuf.putInt(jsonSize)
            raf.write(headerBuf.array())
            raf.write(jsonBytes)
            if (padding > 0) {
                raf.write(ByteArray(padding))
            }
            raf.write(pkgBytes)
        }
    }

    @Test
    fun testReadFromMacInfoPlist() {
        val root = Files.createTempDirectory("test-host-mac-").toFile()
        try {
            val contents = File(root, "Contents").apply { mkdirs() }
            File(contents, "Info.plist").writeText("""
                <?xml version="1.0" encoding="UTF-8"?>
                <plist version="1.0">
                <dict>
                    <key>CFBundleShortVersionString</key>
                    <string>2.23.1</string>
                </dict>
                </plist>
            """.trimIndent())
            assertEquals("2.23.1", readInstalledHostVersion(root))
        } finally {
            root.deleteRecursively()
        }
    }

    @Test
    fun testReadFromUnpackedPackageJson() {
        val root = Files.createTempDirectory("test-host-unpacked-").toFile()
        try {
            val appDir = File(root, "resources/app").apply { mkdirs() }
            File(appDir, "package.json").writeText("""
                {
                  "name": "antigravity",
                  "version": "2.22.0"
                }
            """.trimIndent())
            assertEquals("2.22.0", readInstalledHostVersion(root))
        } finally {
            root.deleteRecursively()
        }
    }

    @Test
    fun testReadFromAppAsar() {
        val root = Files.createTempDirectory("test-host-asar-").toFile()
        try {
            val asarFile = File(root, "resources/app.asar")
            createMockAsar(asarFile, """{"name": "antigravity", "version": "2.23.1"}""")
            assertEquals("2.23.1", readInstalledHostVersion(root))
        } finally {
            root.deleteRecursively()
        }
    }

    @Test
    fun testNonExistentReturnsNull() {
        assertNull(readInstalledHostVersion(File("/non/existent/path/12345")))
    }
}
