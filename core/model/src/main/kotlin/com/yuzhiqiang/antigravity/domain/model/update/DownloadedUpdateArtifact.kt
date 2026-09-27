package com.yuzhiqiang.antigravity.domain.model.update

import kotlinx.serialization.Serializable

@Serializable
data class UpdateManifest(
    val version: String,
    val assetName: String,
    val sha256: String,
    val size: Long
)

data class DownloadedUpdateArtifact(
    val filePath: String,
    // 仅保证本次下载完成后的内容一致性，不代表发行者身份认证。
    val downloadSha256: String,
    val manifest: UpdateManifest? = null,
    val manifestBytes: ByteArray? = null,
    val signatureBytes: ByteArray? = null
)
