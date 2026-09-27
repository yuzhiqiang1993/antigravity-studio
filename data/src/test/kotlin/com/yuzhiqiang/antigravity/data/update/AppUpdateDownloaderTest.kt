package com.yuzhiqiang.antigravity.data.update

import com.yuzhiqiang.antigravity.data.update.AppUpdateDownloader
import com.yuzhiqiang.antigravity.domain.model.update.DownloadProgress
import com.yuzhiqiang.antigravity.domain.model.update.DownloadedUpdateArtifact
import com.yuzhiqiang.antigravity.data.update.UpdateArtifactVerifier
import com.yuzhiqiang.antigravity.domain.model.update.UpdateManifest
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseAsset
import java.io.File
import java.io.IOException
import java.security.KeyPairGenerator
import java.security.Signature
import java.util.Base64
import kotlinx.coroutines.CancellationException
import kotlinx.serialization.json.Json
import kotlin.io.path.createTempDirectory
import kotlin.test.*
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.runBlocking

class AppUpdateDownloaderTest {

    private lateinit var tempDir: File

    @BeforeTest
    fun setUp() {
        tempDir = createTempDirectory("downloader_test_").toFile()
    }

    @AfterTest
    fun tearDown() {
        tempDir.deleteRecursively()
    }

    @Test
    fun testIsAllowedAssetUrlWhitelistedDomains() {
        // Official GitHub releases URL
        assertTrue(AppUpdateDownloader.isAllowedAssetUrl("https://github.com/org/repo/releases/download/v1.0.0/app.dmg"))
        // CDN object storage domains
        assertTrue(AppUpdateDownloader.isAllowedAssetUrl("https://objects.githubusercontent.com/github-production-release-asset-2e65be/12345/app.dmg"))
        assertTrue(AppUpdateDownloader.isAllowedAssetUrl("https://release-assets.githubusercontent.com/123456/app-macos-arm64.dmg"))
        assertTrue(AppUpdateDownloader.isAllowedAssetUrl("https://github-releases.githubusercontent.com/123456/app-macos-arm64.dmg"))
        // Default 443 port
        assertTrue(AppUpdateDownloader.isAllowedAssetUrl("https://github.com:443/org/repo/releases/download/v1.0.0/app.dmg"))
    }

    @Test
    fun testIsAllowedAssetUrlRejectsInsecureAndUntrustedDomains() {
        // Plain HTTP must be rejected
        assertFalse(AppUpdateDownloader.isAllowedAssetUrl("http://github.com/org/repo/releases/download/v1.0.0/app.dmg"))
        assertFalse(AppUpdateDownloader.isAllowedAssetUrl("http://objects.githubusercontent.com/asset.dmg"))

        // Untrusted third-party domains
        assertFalse(AppUpdateDownloader.isAllowedAssetUrl("https://evil.com/app.dmg"))
        assertFalse(AppUpdateDownloader.isAllowedAssetUrl("https://malicious.org/github.com/app.dmg"))

        // Subdomain spoofing
        assertFalse(AppUpdateDownloader.isAllowedAssetUrl("https://github.com.evil.com/releases/app.dmg"))
        assertFalse(AppUpdateDownloader.isAllowedAssetUrl("https://objects.githubusercontent.com.attacker.com/app.dmg"))

        // Prefix spoofing
        assertFalse(AppUpdateDownloader.isAllowedAssetUrl("https://fake-github.com/releases/app.dmg"))

        // User info in URI
        assertFalse(AppUpdateDownloader.isAllowedAssetUrl("https://admin:password@github.com/releases/app.dmg"))

        // Non-standard port
        assertFalse(AppUpdateDownloader.isAllowedAssetUrl("https://github.com:8443/releases/app.dmg"))
        assertFalse(AppUpdateDownloader.isAllowedAssetUrl("https://github.com:80/releases/app.dmg"))

        // Invalid URIs / schemes
        assertFalse(AppUpdateDownloader.isAllowedAssetUrl("ftp://github.com/releases/app.dmg"))
        assertFalse(AppUpdateDownloader.isAllowedAssetUrl("file:///tmp/app.dmg"))
        assertFalse(AppUpdateDownloader.isAllowedAssetUrl("javascript:alert(1)"))
        assertFalse(AppUpdateDownloader.isAllowedAssetUrl(""))
        assertFalse(AppUpdateDownloader.isAllowedAssetUrl("   "))
    }

    @Test
    fun testResolveTargetFileSuccessAndSecuritySanitization() {
        val target = AppUpdateDownloader.resolveTargetFile("antigravity-studio-1.2.0-macos-arm64.dmg")
        assertEquals("antigravity-studio-1.2.0-macos-arm64.dmg", target.name)
        assertTrue(target.parentFile.exists())

        // Path traversal attempts must be rejected
        assertFailsWith<IllegalArgumentException> {
            AppUpdateDownloader.resolveTargetFile("../../evil.sh")
        }
        assertFailsWith<IllegalArgumentException> {
            AppUpdateDownloader.resolveTargetFile("/etc/shadow")
        }
        assertFailsWith<IllegalArgumentException> {
            AppUpdateDownloader.resolveTargetFile("subdir/nested.dmg")
        }
        assertFailsWith<IllegalArgumentException> {
            AppUpdateDownloader.resolveTargetFile("")
        }
    }

    @Test
    fun testDownloadRejectsExistingTargetFileWithoutOverwriting() = runBlocking {
        val existingFile = File(tempDir, "app.dmg")
        existingFile.writeText("existing precious user file content")

        val asset = ReleaseAsset(
            name = "app.dmg",
            downloadUrl = "https://github.com/org/repo/releases/download/v1.0.0/app.dmg",
            sizeBytes = 100L
        )

        val flow = AppUpdateDownloader.download(asset, "1.0.0", existingFile)

        val ex = assertFailsWith<IllegalArgumentException> {
            flow.toList()
        }
        assertTrue(ex.message!!.contains("already exists"))

        // Ensure original file was NOT touched or deleted
        assertEquals("existing precious user file content", existingFile.readText())
    }

    @Test
    fun testDownloadRejectsAssetNameMismatch() = runBlocking {
        val targetFile = File(tempDir, "app_different_name.dmg")
        val asset = ReleaseAsset(
            name = "app_original_name.dmg",
            downloadUrl = "https://github.com/org/repo/releases/download/v1.0.0/app_original_name.dmg",
            sizeBytes = 100L
        )

        val flow = AppUpdateDownloader.download(asset, "1.0.0", targetFile)

        val ex = assertFailsWith<IllegalArgumentException> {
            flow.toList()
        }
        assertTrue(ex.message!!.contains("Invalid update asset name"))
    }

    @Test
    fun testDownloadRejectsUntrustedAssetUrl() = runBlocking {
        val targetFile = File(tempDir, "app.dmg")
        val asset = ReleaseAsset(
            name = "app.dmg",
            downloadUrl = "https://untrusted-host.evil.com/app.dmg",
            sizeBytes = 100L
        )

        val flow = AppUpdateDownloader.download(asset, "1.0.0", targetFile)

        val ex = assertFailsWith<IllegalArgumentException> {
            flow.toList()
        }
        assertTrue(ex.message!!.contains("Untrusted update asset URL"))
    }

    private val payload = "installer payload".toByteArray()
    private val asset = ReleaseAsset(
        name = "app.dmg",
        downloadUrl = "https://github.com/org/repo/releases/download/v1.0.0/app.dmg",
        sizeBytes = payload.size.toLong()
    )
    private val keyPair = KeyPairGenerator.getInstance("Ed25519").generateKeyPair()
    private val publicKeyPem = "-----BEGIN PUBLIC KEY-----\n${Base64.getEncoder().encodeToString(keyPair.public.encoded)}\n-----END PUBLIC KEY-----"

    private fun manifest(): UpdateManifest {
        val file = File(tempDir, "hash-input")
        file.writeBytes(payload)
        return UpdateManifest("1.0.0", asset.name, UpdateArtifactVerifier.sha256(file), payload.size.toLong())
    }

    private fun sidecars(manifest: UpdateManifest = manifest(), invalidSignature: Boolean = false): suspend (String) -> ByteArray {
        val bytes = Json.encodeToString(UpdateManifest.serializer(), manifest).toByteArray()
        val signature = Signature.getInstance("Ed25519").run {
            initSign(keyPair.private)
            update(bytes)
            sign()
        }
        if (invalidSignature) signature[0] = (signature[0].toInt() xor 1).toByte()
        return { url -> if (url.endsWith(".sig")) Base64.getEncoder().encode(signature) else bytes }
    }

    private suspend fun download(
        readSidecar: suspend (String) -> ByteArray = { throw IOException("离线模拟侧车缺失") },
        content: ByteArray = payload,
        remoteLength: Long = content.size.toLong(),
        releaseAsset: ReleaseAsset = asset
    ): List<DownloadProgress> = AppUpdateDownloader.download(
        releaseAsset, "1.0.0", File(tempDir, asset.name), readSidecar,
        transfer = { _, file, progress ->
            file.writeBytes(content)
            progress(content.size.toLong(), remoteLength, 0L)
        },
        publicKeyPem = { publicKeyPem }
    ).toList()

    @Test
    fun testUnsignedDownloadRecordsDigest() = runBlocking {
        val artifact = (download().last() as DownloadProgress.Completed).artifact
        assertNull(artifact.manifest)
        assertEquals(payload.toList(), File(artifact.filePath).readBytes().toList())
        assertEquals(UpdateArtifactVerifier.sha256(File(artifact.filePath)), artifact.downloadSha256)
        UpdateArtifactVerifier.verifyDownloadedArtifact(artifact)
    }

    @Test
    fun testSignatureFetchFailureAllowsOrdinaryDownload() = runBlocking {
        val read = sidecars()
        val artifact = (download(readSidecar = { url ->
            if (url.endsWith(".sig")) throw IOException("离线模拟获取失败")
            read(url)
        }).last() as DownloadProgress.Completed).artifact
        assertNull(artifact.manifest)
        UpdateArtifactVerifier.verifyDownloadedArtifact(artifact)
    }

    @Test
    fun testValidSignatureDownloadAndCacheReuse() = runBlocking {
        val read = sidecars()
        val artifact = (download(read).last() as DownloadProgress.Completed).artifact
        assertNotNull(artifact.manifest)
        UpdateArtifactVerifier.verifyDownloadedArtifact(artifact) { publicKeyPem }
        val cached = AppUpdateDownloader.tryValidateExistingArtifact(asset, "1.0.0", File(artifact.filePath), read) { publicKeyPem }
        assertNotNull(cached)
        assertEquals(artifact.downloadSha256, cached.downloadSha256)
    }

    @Test
    fun testOrdinaryCacheNeverReusedByLength() = runBlocking {
        val file = File(tempDir, asset.name).apply { writeBytes(payload) }
        val cached = AppUpdateDownloader.tryValidateExistingArtifact(asset, "1.0.0", file,
            readSidecar = { throw IOException("离线模拟侧车缺失") })
        assertNull(cached)
        assertTrue(file.exists())
    }

    @Test
    fun testInvalidSignatureCannotDowngradeDownloadOrCache() {
        runBlocking {
            val read = sidecars(invalidSignature = true)
            assertFailsWith<IllegalArgumentException> { download(read) }
            val file = File(tempDir, asset.name)
            assertFalse(file.exists())
            file.writeBytes(payload)
            assertFailsWith<IllegalArgumentException> {
                AppUpdateDownloader.tryValidateExistingArtifact(asset, "1.0.0", file, read) { publicKeyPem }
            }
        }
    }

    @Test
    fun testInvalidManifestCannotDowngrade() = runBlocking {
        assertFailsWith<IllegalArgumentException> { download(readSidecar = { "not json".toByteArray() }) }
        assertFalse(File(tempDir, asset.name).exists())
    }

    @Test
    fun testManifestVersionAndNameMismatchRejected() = runBlocking {
        for (invalid in listOf(manifest().copy(version = "2.0.0"), manifest().copy(assetName = "other.dmg"))) {
            assertFailsWith<IllegalArgumentException> { download(sidecars(invalid)) }
            assertFalse(File(tempDir, asset.name).exists())
        }
    }

    @Test
    fun testManifestHashAndSizeMismatchRejectedAndPartialFileRemoved() = runBlocking {
        for (invalid in listOf(manifest().copy(sha256 = "0".repeat(64)), manifest().copy(size = payload.size + 1L))) {
            assertFailsWith<IllegalArgumentException> { download(sidecars(invalid)) }
            assertFalse(File(tempDir, asset.name).exists())
            assertTrue(tempDir.listFiles().orEmpty().none { it.name.endsWith(".part") })
        }
    }

    @Test
    fun testOrdinaryDownloadChecksNonemptyAndAvailableLengths() = runBlocking {
        assertFailsWith<IllegalArgumentException> { download(content = byteArrayOf()) }
        assertFailsWith<IllegalArgumentException> { download(content = "short".toByteArray()) }
        assertFailsWith<IllegalArgumentException> { download(remoteLength = payload.size + 1L) }
        val artifact = (download(remoteLength = -1L, releaseAsset = asset.copy(sizeBytes = 0L)).last() as DownloadProgress.Completed).artifact
        assertTrue(File(artifact.filePath).isFile)
    }

    @Test
    fun testTamperedSignedCacheRequiresRedownload() = runBlocking {
        val file = File(tempDir, asset.name).apply { writeBytes(ByteArray(payload.size) { 1 }) }
        assertNull(AppUpdateDownloader.tryValidateExistingArtifact(asset, "1.0.0", file, sidecars()) { publicKeyPem })
    }

    @Test
    fun testSidecarCancellationPropagatesWithoutDownload() {
        runBlocking {
            assertFailsWith<CancellationException> { download(readSidecar = { throw CancellationException("取消") }) }
            val file = File(tempDir, asset.name).apply { writeBytes(payload) }
            assertFailsWith<CancellationException> {
                AppUpdateDownloader.tryValidateExistingArtifact(asset, "1.0.0", file,
                    readSidecar = { throw CancellationException("取消") })
            }
        }
    }

    @Test
    fun testTransferCancellationRemovesPartialFile() = runBlocking {
        assertFailsWith<CancellationException> {
            AppUpdateDownloader.download(asset, "1.0.0", File(tempDir, asset.name),
                readSidecar = { throw IOException("离线模拟侧车缺失") },
                transfer = { _, file, _ ->
                    file.writeBytes(payload)
                    throw CancellationException("取消传输")
                }).toList()
        }
        assertTrue(tempDir.listFiles().orEmpty().isEmpty())
    }

    @Test
    fun testDownloadArtifactReusesValidatedCache() = runBlocking {
        val target = File(tempDir, asset.name).apply { writeText("cached") }
        val artifact = DownloadedUpdateArtifact(target.absolutePath, "test-digest")
        var validated = false
        var transferred = false
        val progress = AppUpdateDownloader.downloadArtifact(
            asset = asset,
            version = "2.0.0",
            resolveTarget = { target },
            validateCache = { _, _, _ -> validated = true; artifact },
            transfer = { _, _, _ -> transferred = true; flow { error("不应触发传输") } }
        ).toList().single() as DownloadProgress.Completed
        assertTrue(validated)
        assertFalse(transferred)
        assertTrue(progress.fromCache)
        assertSame(artifact, progress.artifact)
        assertEquals("cached", target.readText())
    }

    @Test
    fun testDownloadArtifactRemovesInvalidCacheBeforeTransfer() = runBlocking {
        val target = File(tempDir, asset.name).apply { writeText("stale") }
        val artifact = DownloadedUpdateArtifact(target.absolutePath, "test-digest")
        var validated = false
        var transferred = false
        val progress = AppUpdateDownloader.downloadArtifact(
            asset = asset,
            version = "2.0.0",
            resolveTarget = { target },
            validateCache = { _, _, _ -> validated = true; null },
            transfer = { _, _, file ->
                transferred = true
                assertFalse(file.exists())
                flow { emit(DownloadProgress.Completed(artifact)) }
            }
        ).toList().single() as DownloadProgress.Completed
        assertTrue(validated)
        assertTrue(transferred)
        assertFalse(progress.fromCache)
        assertSame(artifact, progress.artifact)
    }

    @Test
    fun testDownloadArtifactPreservesCacheOnValidationFailureOrCancellation() = runBlocking {
        val target = File(tempDir, asset.name).apply { writeText("original") }
        for (failure in listOf(IllegalArgumentException("bad signature"), CancellationException("cancel"))) {
            assertFailsWith<Exception> {
                AppUpdateDownloader.downloadArtifact(
                    asset = asset,
                    version = "2.0.0",
                    resolveTarget = { target },
                    validateCache = { _, _, _ -> throw failure },
                    transfer = { _, _, _ -> flow { error("不应触发传输") } }
                ).toList()
            }
            assertEquals("original", target.readText())
        }
    }

    @Test
    fun testDownloadArtifactRejectsDirectoryTargetWithoutDeleting() = runBlocking {
        val target = File(tempDir, asset.name).apply { mkdir() }
        assertFailsWith<IllegalArgumentException> {
            AppUpdateDownloader.downloadArtifact(
                asset = asset,
                version = "2.0.0",
                resolveTarget = { target },
                validateCache = { _, _, _ -> null },
                transfer = { _, _, _ -> flow { error("不应触发传输") } }
            ).toList()
        }
        assertTrue(target.isDirectory)
    }
}
