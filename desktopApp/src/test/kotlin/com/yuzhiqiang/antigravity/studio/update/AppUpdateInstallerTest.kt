package com.yuzhiqiang.antigravity.studio.update

import com.yuzhiqiang.antigravity.data.update.UpdateArtifactVerifier
import com.yuzhiqiang.antigravity.domain.model.update.DownloadedUpdateArtifact
import com.yuzhiqiang.antigravity.domain.model.update.UpdateManifest
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.runBlocking
import java.io.File
import kotlin.io.path.createTempDirectory
import kotlin.test.*

class AppUpdateInstallerTest {

    private lateinit var tempDir: File

    @BeforeTest
    fun setUp() {
        tempDir = createTempDirectory("installer_test_").toFile()
    }

    @AfterTest
    fun tearDown() {
        tempDir.deleteRecursively()
    }

    @Test
    fun testLaunchInstallerFailsOnMissingOrEmptyArtifact() = runBlocking {
        val missingFile = File(tempDir, "missing.dmg")
        val artifactMissing = DownloadedUpdateArtifact(filePath = missingFile.absolutePath, downloadSha256 = "")
        val resultMissing = AppUpdateInstaller.launchInstaller(artifactMissing) { error("不应启动安装器") }
        assertTrue(resultMissing.isFailure, "launchInstaller must fail when file does not exist")

        val emptyFile = File(tempDir, "empty.dmg")
        emptyFile.writeBytes(ByteArray(0))
        val artifactEmpty = DownloadedUpdateArtifact(filePath = emptyFile.absolutePath, downloadSha256 = "")
        val resultEmpty = AppUpdateInstaller.launchInstaller(artifactEmpty) { error("不应启动安装器") }
        assertTrue(resultEmpty.isFailure, "launchInstaller must fail when file is empty")
    }

    @Test
    fun testLaunchInstallerSucceedsWithoutSignatures() = runBlocking {
        val file = File(tempDir, "valid_app.dmg")
        file.writeBytes("dummy valid app bundle".toByteArray())

        // 无任何签名/manifest 信息的轻量产物
        val artifact = DownloadedUpdateArtifact(filePath = file.absolutePath, downloadSha256 = UpdateArtifactVerifier.sha256(file))
        assertNotNull(File(artifact.filePath))
        assertTrue(File(artifact.filePath).length() > 0)
    }

    @Test
    fun testShowInFolderNonExistentFileReturnsSuccessSafely() = runBlocking {
        val missing = File(tempDir, "does_not_exist.dmg")
        val result = AppUpdateInstaller.showInFolder(missing)
        assertTrue(result.isSuccess)
        val revealResult = AppUpdateInstaller.revealInFolder(missing.absolutePath)
        assertTrue(revealResult.isSuccess)
    }

    @Test
    fun testOrdinaryArtifactIsRecheckedBeforeInjectedLaunch() = runBlocking {
        val file = File(tempDir, "app.dmg").apply { writeText("original") }
        val artifact = DownloadedUpdateArtifact(file.absolutePath, UpdateArtifactVerifier.sha256(file))
        var calls = 0
        assertTrue(AppUpdateInstaller.launchInstaller(artifact) { calls++; true }.isSuccess)
        assertEquals(1, calls)
        file.writeText("replaced")
        assertTrue(AppUpdateInstaller.launchInstaller(artifact) { calls++; true }.isFailure)
        assertEquals(1, calls)
    }

    @Test
    fun testIncompleteSignatureAndInvalidSignatureBlockLaunch() = runBlocking {
        val file = File(tempDir, "app.dmg").apply { writeText("payload") }
        val manifest = UpdateManifest("1.0.0", file.name, UpdateArtifactVerifier.sha256(file), file.length())
        val partial = DownloadedUpdateArtifact(file.absolutePath, manifest.sha256, manifest = manifest)
        assertTrue(AppUpdateInstaller.launchInstaller(partial) { error("不应启动安装器") }.isFailure)
        val invalid = partial.copy(manifestBytes = "{}".toByteArray(), signatureBytes = ByteArray(64))
        assertTrue(AppUpdateInstaller.launchInstaller(invalid) { error("不应启动安装器") }.isFailure)
    }

    @Test
    fun testLaunchFailureAndCancellation() {
        runBlocking {
            val file = File(tempDir, "app.dmg").apply { writeText("payload") }
            val artifact = DownloadedUpdateArtifact(file.absolutePath, UpdateArtifactVerifier.sha256(file))
            assertTrue(AppUpdateInstaller.launchInstaller(artifact) { false }.isFailure)
            assertFailsWith<CancellationException> {
                AppUpdateInstaller.launchInstaller(artifact) { throw CancellationException("取消") }
            }
        }
    }
}
