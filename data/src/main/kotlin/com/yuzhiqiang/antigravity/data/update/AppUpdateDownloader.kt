package com.yuzhiqiang.antigravity.data.update

import com.yuzhiqiang.antigravity.contracts.port.UpdateDownloaderPort
import com.yuzhiqiang.antigravity.domain.model.update.DownloadProgress
import com.yuzhiqiang.antigravity.domain.model.update.DownloadedUpdateArtifact
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseAsset
import com.yuzhiqiang.antigravity.domain.model.update.ReleaseInfo
import com.yuzhiqiang.antigravity.domain.model.update.UpdateManifest
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URI
import java.nio.file.AtomicMoveNotSupportedException
import java.nio.file.Files
import java.nio.file.StandardCopyOption
import kotlin.io.encoding.Base64
import kotlin.io.encoding.ExperimentalEncodingApi
import kotlin.uuid.ExperimentalUuidApi
import kotlin.uuid.Uuid
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.emitAll
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.isActive
import kotlinx.coroutines.ensureActive

/** 仅从受信任的 GitHub HTTPS 资产链下载并校验更新。 */
@OptIn(ExperimentalUuidApi::class, ExperimentalEncodingApi::class)
object AppUpdateDownloader : UpdateDownloaderPort {
    override suspend fun checkUpdate(currentVersion: String): Result<ReleaseInfo?> =
        UpdateChecker.checkUpdate(currentVersion)

    override suspend fun findCachedArtifact(asset: ReleaseAsset, version: String): DownloadedUpdateArtifact? =
        tryValidateExistingArtifact(asset, version, resolveTargetFile(asset.name))

    override fun download(asset: ReleaseAsset, version: String): Flow<DownloadProgress> =
        downloadArtifact(asset, version)

    fun downloadArtifact(
        asset: ReleaseAsset,
        version: String,
        resolveTarget: (String) -> File = ::resolveTargetFile,
        validateCache: suspend (ReleaseAsset, String, File) -> DownloadedUpdateArtifact? = ::tryValidateExistingArtifact,
        transfer: (ReleaseAsset, String, File) -> Flow<DownloadProgress> = { a, v, f -> download(a, v, f) }
    ): Flow<DownloadProgress> = flow {
        val target = resolveTarget(asset.name)
        if (target.exists()) {
            val cached = validateCache(asset, version, target)
            currentCoroutineContext().ensureActive()
            if (cached != null) {
                emit(DownloadProgress.Completed(cached, fromCache = true))
                return@flow
            }
            require(target.isFile && target.delete()) { "无法清理已有更新文件：${target.absolutePath}" }
        }
        emitAll(transfer(asset, version, target))
    }.flowOn(Dispatchers.IO)

    private const val BUFFER_SIZE = 8192
    private const val MAX_REDIRECTS = 5
    private val allowedHosts = setOf(
        "github.com",
        "objects.githubusercontent.com",
        "release-assets.githubusercontent.com",
        "github-releases.githubusercontent.com"
    )

    private data class SignedManifest(
        val manifest: UpdateManifest,
        val bytes: ByteArray,
        val signature: ByteArray
    )

    /** 仅复用能通过发布签名与摘要校验的缓存，普通文件即使长度相同也须重新下载。 */
    suspend fun tryValidateExistingArtifact(
        asset: ReleaseAsset,
        version: String,
        targetFile: File,
        readSidecar: suspend (String) -> ByteArray = { downloadBytes(it) },
        publicKeyPem: () -> String = UpdateArtifactVerifier::loadPublicKeyPem
    ): DownloadedUpdateArtifact? = kotlinx.coroutines.withContext(Dispatchers.IO) {
        require(asset.name.isNotBlank() && targetFile.name == asset.name) { "Invalid update asset name" }
        require(isAllowedAssetUrl(asset.downloadUrl)) { "Untrusted update asset URL" }
        if (!targetFile.isFile || targetFile.length() <= 0L) return@withContext null
        val signed = loadSignedManifest(asset, version, readSidecar, publicKeyPem) ?: return@withContext null
        try {
            UpdateArtifactVerifier.verifyArtifact(targetFile, signed.manifest)
        } catch (error: IllegalArgumentException) {
            AppLog.w("Update/Downloader") { "本地更新缓存校验失败，将重新下载：${error.message}" }
            return@withContext null
        }
        DownloadedUpdateArtifact(targetFile.absolutePath, UpdateArtifactVerifier.sha256(targetFile), signed.manifest, signed.bytes, signed.signature)
    }

    fun download(
        asset: ReleaseAsset,
        version: String,
        targetFile: File,
        readSidecar: suspend (String) -> ByteArray = { downloadBytes(it) },
        transfer: suspend (String, File, suspend (Long, Long, Long) -> Unit) -> Unit = ::downloadToPart,
        publicKeyPem: () -> String = UpdateArtifactVerifier::loadPublicKeyPem
    ): Flow<DownloadProgress> = flow {
        require(asset.name.isNotBlank() && targetFile.name == asset.name) { "Invalid update asset name" }
        require(isAllowedAssetUrl(asset.downloadUrl)) { "Untrusted update asset URL" }
        require(!targetFile.exists()) { "Target update file already exists" }
        targetFile.parentFile?.let { require(it.isDirectory || it.mkdirs()) { "Cannot create update directory" } }

        val signed = loadSignedManifest(asset, version, readSidecar, publicKeyPem)
        val manifest = signed?.manifest
        val partFile = File(targetFile.parentFile, ".${targetFile.name}.${Uuid.random()}.part")
        try {
            var remoteLength = -1L
            transfer(asset.downloadUrl, partFile) { downloaded, remoteContentLength, speed ->
                currentCoroutineContext().ensureActive()
                remoteLength = remoteContentLength
                val expectedTotal = manifest?.size ?: asset.sizeBytes.takeIf { it > 0L } ?: remoteLength
                emit(
                    DownloadProgress.Progress(
                        bytesDownloaded = downloaded,
                        totalBytes = if (expectedTotal > 0L) expectedTotal else downloaded,
                        progressRatio = if (expectedTotal > 0L) (downloaded.toFloat() / expectedTotal).coerceIn(0f, 1f) else -1f,
                        speedBytesPerSec = speed
                    )
                )
            }
            currentCoroutineContext().ensureActive()
            require(partFile.isFile && partFile.length() > 0L) { "Downloaded update file is empty" }
            if (asset.sizeBytes > 0L) require(partFile.length() == asset.sizeBytes) { "Downloaded asset size mismatch" }
            if (remoteLength >= 0L) require(partFile.length() == remoteLength) { "Downloaded content length mismatch" }
            if (manifest != null) UpdateArtifactVerifier.verifyArtifact(partFile, manifest, expectedName = asset.name)
            val digest = UpdateArtifactVerifier.sha256(partFile)
            moveAtomically(partFile, targetFile)
            emit(DownloadProgress.Completed(DownloadedUpdateArtifact(targetFile.absolutePath, digest, manifest, signed?.bytes, signed?.signature)))
        } finally {
            if (partFile.exists() && !partFile.delete()) AppLog.w("Update/Downloader") { "无法清理更新临时文件：${partFile.absolutePath}" }
        }
    }.flowOn(Dispatchers.IO)

    private suspend fun loadSignedManifest(
        asset: ReleaseAsset,
        version: String,
        readSidecar: suspend (String) -> ByteArray,
        publicKeyPem: () -> String
    ): SignedManifest? {
        // 仅获取失败可降级；拿到的无效内容、签名或版本绑定错误必须向上传播。
        suspend fun fetch(suffix: String): ByteArray? {
            currentCoroutineContext().ensureActive()
            return try {
                readSidecar(siblingUrl(asset.downloadUrl, asset.name + suffix)).also { currentCoroutineContext().ensureActive() }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: IOException) {
                AppLog.w("Update/Downloader") { "更新签名侧车获取失败，按普通下载处理：${error.message}" }
                null
            }
        }
        val bytes = fetch(UpdateArtifactVerifier.MANIFEST_SUFFIX) ?: return null
        val manifest = UpdateArtifactVerifier.parseManifest(asset, version, bytes)
        val signature = fetch(UpdateArtifactVerifier.SIGNATURE_SUFFIX)?.let(::decodeSignature) ?: return null
        UpdateArtifactVerifier.parseAndVerifyManifest(asset, version, bytes, signature, publicKeyPem())
        return SignedManifest(manifest, bytes, signature)
    }

    fun resolveTargetFile(assetName: String): File {
        require(assetName.isNotBlank() && File(assetName).name == assetName) { "Invalid update asset name" }
        val userHome = System.getProperty("user.home") ?: "."
        val downloadsDir = File(userHome, "Downloads")
        val targetDir = if (downloadsDir.isDirectory && downloadsDir.canWrite()) {
            downloadsDir
        } else {
            File(System.getProperty("java.io.tmpdir"), "antigravity_updates")
        }
        targetDir.mkdirs()
        return File(targetDir, assetName)
    }

    internal fun isAllowedAssetUrl(url: String): Boolean = runCatching {
        val uri = URI(url)
        uri.scheme.equals("https", ignoreCase = true) && uri.userInfo == null && (uri.port == -1 || uri.port == 443) &&
                allowedHosts.any { uri.host?.equals(it, ignoreCase = true) == true }
    }.getOrDefault(false)

    private suspend fun downloadToPart(
        url: String,
        partFile: File,
        onProgress: suspend (Long, Long, Long) -> Unit
    ) {
        var input: InputStream? = null
        var output: FileOutputStream? = null
        var connection: HttpURLConnection? = null
        try {
            connection = openTrustedConnection(url)
            val total = connection.contentLengthLong
            input = connection.inputStream
            output = FileOutputStream(partFile, false)
            val buffer = ByteArray(BUFFER_SIZE)
            var downloaded = 0L
            var intervalBytes = 0L
            var lastTime = System.currentTimeMillis()
            while (true) {
                if (!currentCoroutineContext().isActive) throw CancellationException("Download cancelled")
                val read = input.read(buffer)
                if (read < 0) break
                output.write(buffer, 0, read)
                downloaded += read
                intervalBytes += read
                val now = System.currentTimeMillis()
                if (now - lastTime >= 250) {
                    val delta = now - lastTime
                    onProgress(downloaded, total, if (delta > 0) intervalBytes * 1000 / delta else 0L)
                    intervalBytes = 0L
                    lastTime = now
                }
            }
            output.fd.sync()
            onProgress(downloaded, total, 0L)
        } catch (error: Exception) {
            partFile.delete()
            throw error
        } finally {
            runCatching { output?.close() }
            runCatching { input?.close() }
            connection?.disconnect()
        }
    }

    private fun downloadBytes(url: String): ByteArray {
        val connection = openTrustedConnection(url)
        return try {
            connection.inputStream.use { input ->
                val bytes = input.readNBytes(1024 * 1024 + 1)
                require(bytes.size <= 1024 * 1024) { "Update sidecar is too large" }
                bytes
            }
        } finally {
            connection.disconnect()
        }
    }

    private fun openTrustedConnection(initialUrl: String): HttpURLConnection {
        var currentUrl = initialUrl
        repeat(MAX_REDIRECTS + 1) { hop ->
            require(isAllowedAssetUrl(currentUrl)) { "Untrusted update asset URL" }
            val connection = URI(currentUrl).toURL().openConnection() as HttpURLConnection
            connection.instanceFollowRedirects = false
            connection.connectTimeout = 15_000
            connection.readTimeout = 30_000
            connection.requestMethod = "GET"
            connection.setRequestProperty("User-Agent", "AntigravityStudio/UpdateClient")
            when (val status = connection.responseCode) {
                in 200..299 -> return connection
                HttpURLConnection.HTTP_MOVED_TEMP,
                HttpURLConnection.HTTP_MOVED_PERM,
                HttpURLConnection.HTTP_SEE_OTHER,
                307, 308 -> {
                    require(hop < MAX_REDIRECTS) { "Too many update redirects" }
                    val location = connection.getHeaderField("Location")
                        ?: error("Redirect location missing")
                    currentUrl = URI(currentUrl).resolve(location).toString()
                    connection.disconnect()
                }
                else -> {
                    val message = connection.responseMessage
                    connection.disconnect()
                    throw IOException("HTTP $status: $message")
                }
            }
        }
        error("Too many update redirects")
    }

    private fun siblingUrl(downloadUrl: String, siblingName: String): String {
        require(isAllowedAssetUrl(downloadUrl)) { "Untrusted update asset URL" }
        val uri = URI(downloadUrl)
        return URI(uri.scheme, null, uri.host, -1, uri.path.substringBeforeLast('/') + "/$siblingName", null, null).toString()
    }

    private fun decodeSignature(bytes: ByteArray): ByteArray {
        val text = bytes.toString(Charsets.US_ASCII).trim()
        return if (text.matches(Regex("[A-Za-z0-9+/=\\r\\n]+"))) {
            runCatching { Base64.Mime.decode(text) }.getOrDefault(bytes)
        } else bytes
    }

    private fun moveAtomically(source: File, target: File) {
        require(!target.exists()) { "Target update file already exists" }
        try {
            Files.move(source.toPath(), target.toPath(), StandardCopyOption.ATOMIC_MOVE)
        } catch (_: AtomicMoveNotSupportedException) {
            Files.move(source.toPath(), target.toPath())
        }
    }
}
