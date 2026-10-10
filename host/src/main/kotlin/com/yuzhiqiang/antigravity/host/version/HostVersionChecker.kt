package com.yuzhiqiang.antigravity.host.version

import com.yuzhiqiang.antigravity.domain.model.host.HostVersionInfo
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.core.concurrency.runCatchingCancellable
import com.yuzhiqiang.antigravity.domain.model.update.SemVer
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import java.net.HttpURLConnection
import java.net.URI
import java.util.concurrent.ConcurrentHashMap

internal typealias HostHttpFetcher = (url: String, method: String, headers: Map<String, String>, body: String?) -> String

@Serializable
private data class BrewCaskResponse(
    val version: String? = null,
    val homepage: String? = null,
    val url: String? = null
)

@Serializable
private data class CliManifestResponse(
    val version: String? = null,
    val url: String? = null,
    val sha512: String? = null
)

@Serializable
private data class VsMarketplaceResponse(
    val results: List<VsMarketplaceResult>? = null
)

@Serializable
private data class VsMarketplaceResult(
    val extensions: List<VsMarketplaceExtension>? = null
)

@Serializable
private data class VsMarketplaceExtension(
    val extensionName: String? = null,
    val versions: List<VsMarketplaceVersion>? = null
)

@Serializable
private data class VsMarketplaceVersion(
    val version: String? = null
)

object HostVersionChecker {

    private const val TAG = "HostVersionChecker"
    private const val CACHE_TTL_MS = 6 * 3600 * 1000L

    // Google 官方 Cloud Run 自动更新服务集群
    private const val OFFICIAL_CLI_BASE = "https://antigravity-cli-auto-updater-974169037036.us-central1.run.app"
    private const val OFFICIAL_APP_URL = "https://antigravity-hub-auto-updater-974169037036.us-central1.run.app/"
    private const val OFFICIAL_IDE_URL = "https://antigravity-ide-auto-updater-974169037036.us-central1.run.app/"
    private const val VS_MARKETPLACE_URL = "https://marketplace.visualstudio.com/_apis/public/gallery/extensionquery"

    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
        coerceInputValues = true
    }

    private val cache = ConcurrentHashMap<String, HostVersionInfo>()

    private val _versionUpdates = MutableStateFlow<Map<String, HostVersionInfo>>(emptyMap())
    val versionUpdates: StateFlow<Map<String, HostVersionInfo>> = _versionUpdates.asStateFlow()

    /** 单元测试可插拔 Mock 抓取器 */
    internal var httpFetcher: HostHttpFetcher? = null

    fun checkAllAsync(
        scope: CoroutineScope,
        versions: Map<String, String?>,
        force: Boolean = false
    ): kotlinx.coroutines.Job = scope.launch(Dispatchers.IO) {
        coroutineScope {
            versions.map { (key, ver) ->
                async {
                    checkVersion(key, ver, force)
                }
            }.awaitAll()
        }
    }

    suspend fun checkSingle(
        hostKey: String,
        currentVersion: String?,
        force: Boolean = true
    ): HostVersionInfo = withContext(Dispatchers.IO) {
        checkVersion(hostKey, currentVersion, force)
    }

    suspend fun checkVersion(
        hostKey: String,
        currentVersion: String?,
        force: Boolean = false
    ): HostVersionInfo = withContext(Dispatchers.IO) {
        val now = System.currentTimeMillis()
        val cached = cache[hostKey]
        if (!force && cached != null && cached.latestVersion != null && (now - cached.lastCheckedAt) < CACHE_TTL_MS && cached.currentVersion == currentVersion) {
            return@withContext cached
        }

        val result = runCatchingCancellable {
            when (hostKey) {
                "ide" -> checkIde(currentVersion)
                "app" -> checkApp(currentVersion)
                "cli" -> checkCli(currentVersion)
                "extension" -> checkExtension(currentVersion)
                else -> HostVersionInfo(hostKey, currentVersion)
            }
        }.getOrElse { e ->
            AppLog.w(TAG, e) { "检查 $hostKey 宿主版本失败: ${e.message}" }
            cached?.copy(currentVersion = currentVersion) ?: HostVersionInfo(hostKey, currentVersion)
        }

        val finalInfo = result.copy(lastCheckedAt = now)
        // 关键防护：仅对成功获取到最新版本的结果写入缓存；若请求失败/异常则不污染缓存
        if (!finalInfo.latestVersion.isNullOrBlank()) {
            cache[hostKey] = finalInfo
        }

        _versionUpdates.update { current ->
            val old = current[hostKey]
            if (old == null ||
                old.currentVersion != finalInfo.currentVersion ||
                old.latestVersion != finalInfo.latestVersion ||
                old.hasUpdate != finalInfo.hasUpdate ||
                old.releaseUrl != finalInfo.releaseUrl ||
                old.rolloutPercent != finalInfo.rolloutPercent
            ) {
                current + (hostKey to finalInfo)
            } else {
                current
            }
        }
        finalInfo
    }

    private fun checkIde(currentVersion: String?): HostVersionInfo {
        // 1. 优先尝试 Google 官方 Cloud Run 自动更新服务
        val official = runCatchingCancellable {
            checkOfficialUpdaterRoot(
                hostKey = "ide",
                url = OFFICIAL_IDE_URL,
                currentVersion = currentVersion,
                releaseUrl = "https://antigravity.google/download#antigravity-ide"
            )
        }.getOrNull()

        if (official != null && !official.latestVersion.isNullOrBlank()) {
            return official
        }

        // 2. 降级保底：Homebrew Cask
        return checkCask(
            hostKey = "ide",
            caskName = "antigravity-ide",
            currentVersion = currentVersion,
            fallbackHomepage = "https://antigravity.google/download#antigravity-ide"
        )
    }

    private fun checkApp(currentVersion: String?): HostVersionInfo {
        // 1. 优先尝试 Google 官方 Cloud Run 自动更新服务 (秒级捕获灰度与全量最新版)
        val official = runCatchingCancellable {
            checkOfficialUpdaterRoot(
                hostKey = "app",
                url = OFFICIAL_APP_URL,
                currentVersion = currentVersion,
                releaseUrl = "https://antigravity.google/download#antigravity-2"
            )
        }.getOrNull()

        if (official != null && !official.latestVersion.isNullOrBlank()) {
            return official
        }

        // 2. 降级保底：Homebrew Cask
        return checkCask(
            hostKey = "app",
            caskName = "antigravity",
            currentVersion = currentVersion,
            fallbackHomepage = "https://antigravity.google/download#antigravity-2"
        )
    }

    private fun checkCli(currentVersion: String?): HostVersionInfo {
        // 1. 优先从官方 Manifest 纯 JSON API 获取
        val manifestUrl = getCliManifestUrl()
        val fromManifest = runCatchingCancellable {
            val jsonText = defaultHttpFetch(manifestUrl)
            val resp = json.decodeFromString<CliManifestResponse>(jsonText)
            val latest = resp.version?.trim()?.trimEnd('.')
            if (!latest.isNullOrBlank()) {
                val hasUpdate = !currentVersion.isNullOrBlank() && SemVer.isNewer(latest, currentVersion)
                HostVersionInfo(
                    hostKey = "cli",
                    currentVersion = currentVersion,
                    latestVersion = latest,
                    hasUpdate = hasUpdate,
                    releaseUrl = "https://antigravity.google/download#antigravity-cli"
                )
            } else null
        }.getOrNull()

        if (fromManifest != null) {
            return fromManifest
        }

        // 2. 备选：从官方更新服务根端点纯文本提取
        return checkOfficialUpdaterRoot(
            hostKey = "cli",
            url = "$OFFICIAL_CLI_BASE/",
            currentVersion = currentVersion,
            releaseUrl = "https://antigravity.google/download#antigravity-cli"
        )
    }

    private fun checkExtension(currentVersion: String?): HostVersionInfo {
        val releaseUrl = "https://marketplace.visualstudio.com/items?itemName=google.google-antigravity"
        val reqBody = """{"filters":[{"criteria":[{"filterType":7,"value":"google.google-antigravity"}]}],"flags":1}"""
        val headers = mapOf(
            "Content-Type" to "application/json",
            "Accept" to "application/json;api-version=3.0-preview.1"
        )
        val jsonText = defaultHttpFetch(VS_MARKETPLACE_URL, method = "POST", headers = headers, body = reqBody)
        val resp = json.decodeFromString<VsMarketplaceResponse>(jsonText)
        val latest = resp.results?.firstOrNull()?.extensions?.firstOrNull()?.versions?.firstOrNull()?.version?.trim()?.trimEnd('.')
        val hasUpdate = !latest.isNullOrBlank() && !currentVersion.isNullOrBlank() && SemVer.isNewer(latest, currentVersion)
        return HostVersionInfo(
            hostKey = "extension",
            currentVersion = currentVersion,
            latestVersion = latest,
            hasUpdate = hasUpdate,
            releaseUrl = releaseUrl
        )
    }

    private fun checkOfficialUpdaterRoot(
        hostKey: String,
        url: String,
        currentVersion: String?,
        releaseUrl: String
    ): HostVersionInfo {
        val body = defaultHttpFetch(url)
        val match = Regex("""(?:Stable\s+)?Version:\s*([0-9]+(?:\.[0-9]+)*)""", RegexOption.IGNORE_CASE).find(body)
        val latest = match?.groupValues?.get(1)?.trim()?.trimEnd('.')
        val rolloutMatch = Regex("""Rolled\s+out\s+to\s+([0-9]+)%""", RegexOption.IGNORE_CASE).find(body)
        val rolloutPercent = rolloutMatch?.groupValues?.get(1)?.toIntOrNull()
        val hasUpdate = !latest.isNullOrBlank() && !currentVersion.isNullOrBlank() && SemVer.isNewer(latest, currentVersion)
        return HostVersionInfo(
            hostKey = hostKey,
            currentVersion = currentVersion,
            latestVersion = latest,
            hasUpdate = hasUpdate,
            releaseUrl = releaseUrl,
            rolloutPercent = rolloutPercent
        )
    }

    private fun checkCask(
        hostKey: String,
        caskName: String,
        currentVersion: String?,
        fallbackHomepage: String
    ): HostVersionInfo {
        val apiUrl = "https://formulae.brew.sh/api/cask/$caskName.json"
        val body = defaultHttpFetch(apiUrl, headers = mapOf("Accept" to "application/json"))
        val resp = json.decodeFromString<BrewCaskResponse>(body)
        val latestRaw = resp.version?.substringBefore(',')?.trim()?.trimEnd('.')
        val homepage = resp.homepage?.takeIf { it.isNotBlank() } ?: fallbackHomepage

        val hasUpdate = !latestRaw.isNullOrBlank() && !currentVersion.isNullOrBlank() && SemVer.isNewer(latestRaw, currentVersion)
        return HostVersionInfo(
            hostKey = hostKey,
            currentVersion = currentVersion,
            latestVersion = latestRaw,
            hasUpdate = hasUpdate,
            releaseUrl = homepage
        )
    }

    private fun getCliManifestUrl(): String {
        val osName = System.getProperty("os.name", "").lowercase()
        val osArch = System.getProperty("os.arch", "").lowercase()
        val os = when {
            osName.contains("mac") || osName.contains("darwin") -> "darwin"
            osName.contains("win") -> "windows"
            else -> "linux"
        }
        val arch = when {
            osArch.contains("aarch64") || osArch.contains("arm64") -> "arm64"
            else -> "amd64"
        }
        return "$OFFICIAL_CLI_BASE/manifests/${os}_${arch}.json"
    }

    private fun defaultHttpFetch(
        url: String,
        method: String = "GET",
        headers: Map<String, String> = emptyMap(),
        body: String? = null,
        timeoutMs: Int = 8000
    ): String {
        val customFetcher = httpFetcher
        if (customFetcher != null) {
            return customFetcher(url, method, headers, body)
        }
        val connection = URI(url).toURL().openConnection() as HttpURLConnection
        try {
            connection.requestMethod = method
            connection.connectTimeout = timeoutMs
            connection.readTimeout = timeoutMs
            connection.setRequestProperty("User-Agent", "AntigravityStudio")
            headers.forEach { (k, v) -> connection.setRequestProperty(k, v) }
            if (body != null) {
                connection.doOutput = true
                connection.outputStream.bufferedWriter(Charsets.UTF_8).use { it.write(body) }
            }
            val code = connection.responseCode
            if (code in 200..299) {
                return connection.inputStream.bufferedReader(Charsets.UTF_8).use { it.readText() }
            } else {
                throw IllegalStateException("HTTP $code for $url")
            }
        } finally {
            connection.disconnect()
        }
    }

    /** 仅供测试时清理缓存 */
    internal fun clearCache() {
        cache.clear()
        _versionUpdates.value = emptyMap()
    }
}
