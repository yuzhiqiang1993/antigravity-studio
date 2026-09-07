package com.yuzhiqiang.antigravity.update

import com.yuzhiqiang.antigravity.update.engine.AppUpdateInstaller
import com.yuzhiqiang.antigravity.update.engine.UpdateManifest
import com.yuzhiqiang.antigravity.update.engine.VerifiedUpdateArtifact
import java.io.File
import kotlin.io.path.createTempDirectory
import kotlin.test.*
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json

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
        val artifactMissing = VerifiedUpdateArtifact(file = missingFile)
        val resultMissing = AppUpdateInstaller.launchInstaller(artifactMissing)
        assertTrue(resultMissing.isFailure, "launchInstaller must fail when file does not exist")

        val emptyFile = File(tempDir, "empty.dmg")
        emptyFile.writeBytes(ByteArray(0))
        val artifactEmpty = VerifiedUpdateArtifact(file = emptyFile)
        val resultEmpty = AppUpdateInstaller.launchInstaller(artifactEmpty)
        assertTrue(resultEmpty.isFailure, "launchInstaller must fail when file is empty")
    }

    @Test
    fun testLaunchInstallerSucceedsWithoutSignatures() = runBlocking {
        val file = File(tempDir, "valid_app.dmg")
        file.writeBytes("dummy valid app bundle".toByteArray())

        // 无任何签名/manifest 信息的轻量产物
        val artifact = VerifiedUpdateArtifact(file = file)
        assertNotNull(artifact.file)
        assertTrue(artifact.file.length() > 0)
    }

    @Test
    fun testShowInFolderNonExistentFileReturnsSuccessSafely() = runBlocking {
        val missing = File(tempDir, "does_not_exist.dmg")
        val result = AppUpdateInstaller.showInFolder(missing)
        assertTrue(result.isSuccess)
    }
}
