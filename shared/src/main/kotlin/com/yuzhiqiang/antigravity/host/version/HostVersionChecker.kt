package com.yuzhiqiang.antigravity.host.version

import com.yuzhiqiang.antigravity.host.cli.CliHostManager
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.update.engine.SemVer
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import java.net.HttpURLConnection
import java.net.URI
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit

data class HostVersionInfo(
    val hostKey: String,
    val currentVersion: String? = null,
    val latestVersion: String? = null,
    val hasUpdate: Boolean = false,
    val releaseUrl: String? = null,
    val lastCheckedAt: Long = 0L
)

object HostVersionChecker {

    private const val TAG = "HostVersionChecker"
    private const val CACHE_TTL_MS = 6 * 3600 * 1000L

    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
        coerceInputValues = true
    }

    private val cache = ConcurrentHashMap<String, HostVersionInfo>()

    private val _versionUpdates = MutableStateFlow<Map<String, HostVersionInfo>>(emptyMap())
    val versionUpdates: StateFlow<Map<String, HostVersionInfo>> = _versionUpdates.asStateFlow()

    @Serializable
    private data class BrewCaskResponse(
        val version: String? = null,
        val homepage: String? = null,
        val url: String? = null
    )

    fun checkAllAsync(
        scope: CoroutineScope,
        versions: Map<String, String?>,
        force: Boolean = false
    ): kotlinx.coroutines.Job = scope.launch(Dispatchers.IO) {
        val updated = mutableMapOf<String, HostVersionInfo>()
        for ((key, ver) in versions) {
            updated[key] = checkVersion(key, ver, force)
        }
        val current = _versionUpdates.value
        val merged = current + updated
        val hasMeaningfulChange = updated.any { (k, newInfo) ->
            val old = current[k]
            old == null ||
                old.currentVersion != newInfo.currentVersion ||
                old.latestVersion != newInfo.latestVersion ||
                old.hasUpdate != newInfo.hasUpdate ||
                old.releaseUrl != newInfo.releaseUrl
        }
        if (hasMeaningfulChange || current.isEmpty()) {
            _versionUpdates.value = merged
        }
    }

    suspend fun checkSingle(
        hostKey: String,
        currentVersion: String?,
        force: Boolean = true
    ) = withContext(Dispatchers.IO) {
        val info = checkVersion(hostKey, currentVersion, force)
        val current = _versionUpdates.value
        _versionUpdates.value = current + (hostKey to info)
    }

    suspend fun checkVersion(
        hostKey: String,
        currentVersion: String?,
        force: Boolean = false
    ): HostVersionInfo = withContext(Dispatchers.IO) {
        val now = System.currentTimeMillis()
        val cached = cache[hostKey]
        if (!force && cached != null && (now - cached.lastCheckedAt) < CACHE_TTL_MS && cached.currentVersion == currentVersion) {
            return@withContext cached
        }

        val result = runCatching {
            when (hostKey) {
                "ide" -> checkCask("ide", "antigravity-ide", currentVersion, "https://antigravity.google/product/antigravity-ide")
                "app" -> checkCask("app", "antigravity", currentVersion, "https://antigravity.google/product/antigravity-2")
                "cli" -> checkCli(currentVersion)
                else -> HostVersionInfo(hostKey, currentVersion)
            }
        }.getOrElse { e ->
            AppLog.w(TAG, e) { "检查 $hostKey 宿主版本失败: ${e.message}" }
            cached?.copy(currentVersion = currentVersion) ?: HostVersionInfo(hostKey, currentVersion)
        }

       val finalInfo = result.copy(lastCheckedAt = now)
       cache[hostKey] = finalInfo
        val current = _versionUpdates.value
        val old = current[hostKey]
        if (old == null ||
            old.currentVersion != finalInfo.currentVersion ||
            old.latestVersion != finalInfo.latestVersion ||
            old.hasUpdate != finalInfo.hasUpdate ||
            old.releaseUrl != finalInfo.releaseUrl
        ) {
            _versionUpdates.value = current + (hostKey to finalInfo)
        }
       finalInfo
   }

    private fun checkCask(
        hostKey: String,
        caskName: String,
        currentVersion: String?,
        fallbackHomepage: String
    ): HostVersionInfo {
        val apiUrl = "https://formulae.brew.sh/api/cask/$caskName.json"
        val connection = URI(apiUrl).toURL().openConnection() as HttpURLConnection
        connection.connectTimeout = 6000
        connection.readTimeout = 6000
        connection.setRequestProperty("User-Agent", "AntigravityStudio")
        connection.setRequestProperty("Accept", "application/json")

        if (connection.responseCode in 200..299) {
            val body = connection.inputStream.bufferedReader(Charsets.UTF_8).use { it.readText() }
            val resp = json.decodeFromString<BrewCaskResponse>(body)
            val latestRaw = resp.version?.substringBefore(',')?.trim()
            val homepage = resp.homepage?.takeIf { it.isNotBlank() } ?: fallbackHomepage

            if (!latestRaw.isNullOrBlank() && !currentVersion.isNullOrBlank()) {
                val hasUpdate = SemVer.isNewer(latestRaw, currentVersion)
                return HostVersionInfo(
                    hostKey = hostKey,
                    currentVersion = currentVersion,
                    latestVersion = latestRaw,
                    hasUpdate = hasUpdate,
                    releaseUrl = homepage
                )
            }
            return HostVersionInfo(hostKey, currentVersion, latestRaw, false, homepage)
        } else {
            throw IllegalStateException("HTTP ${connection.responseCode}")
        }
    }

    private fun checkCli(currentVersion: String?): HostVersionInfo {
        val candidate = CliHostManager.getCandidateInstallations().firstOrNull { it.isFile && it.canExecute() }
            ?: return HostVersionInfo("cli", currentVersion)

        val process = runCatching {
            ProcessBuilder(candidate.absolutePath, "update")
                .redirectErrorStream(true)
                .start()
        }.getOrNull() ?: return HostVersionInfo("cli", currentVersion)

        val completed = process.waitFor(8, TimeUnit.SECONDS)
        val output = if (completed) {
            process.inputStream.bufferedReader(Charsets.UTF_8).use { it.readText() }
        } else {
            process.destroyForcibly()
            ""
        }

        AppLog.d(TAG) { "checkCli candidate=${candidate.absolutePath}, completed=$completed, output=$output" }

        val latestMatch = Regex("""latest version(?:\s*\(?v?([0-9.]+)\)?)?""", RegexOption.IGNORE_CASE).find(output)
            ?: Regex("""version\s+([0-9.]+)""", RegexOption.IGNORE_CASE).find(output)

        val isAlreadyLatest = output.contains("already on the latest version", ignoreCase = true)
        val candidateLatest = latestMatch?.groupValues?.get(1)
        val latest = if (isAlreadyLatest) currentVersion else (candidateLatest ?: currentVersion)
        val hasUpdate = if (isAlreadyLatest) {
            false
        } else if (!candidateLatest.isNullOrBlank() && !currentVersion.isNullOrBlank()) {
            SemVer.isNewer(candidateLatest, currentVersion)
        } else {
            !isAlreadyLatest && output.contains("update", ignoreCase = true) && !output.contains("failed", ignoreCase = true)
        }

        return HostVersionInfo(
            hostKey = "cli",
            currentVersion = currentVersion,
            latestVersion = latest,
            hasUpdate = hasUpdate,
            releaseUrl = "https://antigravity.google"
        )
    }
}
