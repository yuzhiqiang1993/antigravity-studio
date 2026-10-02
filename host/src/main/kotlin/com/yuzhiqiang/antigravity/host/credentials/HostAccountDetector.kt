package com.yuzhiqiang.antigravity.host.credentials

import com.yuzhiqiang.antigravity.domain.model.account.RefreshTokenParser

import com.yuzhiqiang.antigravity.host.app.AppHostManager
import com.yuzhiqiang.antigravity.host.ide.IdeHostManager
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive
import java.io.File
import java.io.RandomAccessFile
import java.sql.DriverManager
import java.util.Base64
import java.util.regex.Pattern

/**
 * 多端宿主活跃账号探测引擎。
 * 探测 Antigravity 宿主的账号信息。
 * IDE 使用 state.vscdb 中的官方 userStatus；App 与 CLI 共用外部 OAuth 凭据文件，
 * App 在 macOS 仅使用运行中 language_server 的 RPC 做运行态确认。
 * 共享文件凭据和 App 运行态是同一认证链路的不同观察面，不能互相当成两套账号系统。
 *
 * 注：完全基于 Antigravity 官方物理底层数据源，不依赖任何第三方插件或扩展。
 */
object HostAccountDetector {

    data class IdeAccountProfile(
        val email: String,
        val name: String? = null,
        val avatarUrl: String? = null,
        val tierText: String? = null
    )

    data class CliAppAccountProfile(
        val email: String,
        val name: String? = null,
        val expiryTimestamp: Long? = null,
        val tokenType: String? = null
    )

    enum class AccountProbeSource {
        RUNTIME_API,
        STATE_DB,
        SHARED_CREDENTIALS
    }

    data class AccountProbeResult(
        val profile: IdeAccountProfile,
        val source: AccountProbeSource
    )

    fun clearPortCache() {
        RuntimeAccountProbe.clearPortCache()
    }

    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
    }

    private val emailPattern = Pattern.compile("[a-zA-Z0-9_.+-]+@[a-zA-Z0-9-]+\\.[a-zA-Z0-9-.]+")

    /**
     * 探测 App 与 CLI 共用的外部账号 Profile。
     *
     * 外部 OAuth 凭据只有一个共享来源；运行日志仅在共享文件不存在时作为兼容发现信息，
     * 不覆盖共享文件中的账号，也不把 App 的 jetski/运行态状态当成另一套账号凭据。
     * 此方法不代表 macOS App 的运行态；macOS App 的运行态确认必须走 [detectAppActiveProfile]。
     */
    @Volatile
    private var cachedSharedExternalProfile: CliAppAccountProfile? = null
    @Volatile
    private var lastSharedExternalScanTimestamp: Long = 0L
    private const val SHARED_EXTERNAL_SCAN_THROTTLE_MS = 5000L

    fun clearExternalProfileCache() {
        cachedSharedExternalProfile = null
        lastSharedExternalScanTimestamp = 0L
    }

    fun detectSharedExternalProfile(customCredentialsFile: File? = null): CliAppAccountProfile? {
        if (customCredentialsFile != null) {
            return detectSharedExternalProfileInternal(customCredentialsFile)
        }
        val now = System.currentTimeMillis()
        if (now - lastSharedExternalScanTimestamp < SHARED_EXTERNAL_SCAN_THROTTLE_MS && lastSharedExternalScanTimestamp != 0L) {
            return cachedSharedExternalProfile
        }
        val detected = detectSharedExternalProfileInternal(null)
        cachedSharedExternalProfile = detected
        lastSharedExternalScanTimestamp = now
        return detected
    }

    private fun detectSharedExternalProfileInternal(customCredentialsFile: File?): CliAppAccountProfile? {
        val staticProfile = detectStaticCliAppProfile(customCredentialsFile)?.first
        if (staticProfile != null || customCredentialsFile != null) {
            return staticProfile
        }

        // 若官方标准路径不存在，尝试从 App 专属凭据文件补充读取
        val appCredFile = resolvePlatformAppCredentialsFile()
        if (appCredFile.isFile) {
            val appProfile = readCliAppProfile(appCredFile)
            if (appProfile != null) {
                return appProfile
            }
        }

        val runtimeEmail = detectEmailWithTimestampFromRecentLogs().first
        return runtimeEmail?.let { email ->
            CliAppAccountProfile(
                email = email.lowercase(),
                tokenType = "Bearer"
            )
        }
    }

    /**
     * 解析当前操作系统下 Antigravity App 的 OAuth 凭据文件路径。
     */
    fun resolvePlatformAppCredentialsFile(): File {
        val userHome = System.getProperty("user.home")
        val os = System.getProperty("os.name", "").lowercase()
        return when {
            os.contains("mac") -> {
                File(userHome, "Library/Application Support/Antigravity/oauth_credentials.json")
            }

            os.contains("win") -> {
                val appData = System.getenv("APPDATA") ?: "$userHome/AppData/Roaming"
                File(appData, "Antigravity/oauth_credentials.json")
            }

            else -> {
                val configHome = System.getenv("XDG_CONFIG_HOME")
                    ?.takeIf { it.isNotBlank() }
                    ?: "$userHome/.config"
                File(configHome, "antigravity/oauth_credentials.json")
            }
        }
    }


    private fun detectStaticCliAppProfile(customCredentialsFile: File?): Pair<CliAppAccountProfile, Long>? {
        val candidates = resolveCliCredentialFiles(customCredentialsFile)
        for (file in candidates) {
            if (file.isFile) {
                val profile = readCliAppProfile(file)
                if (profile != null && profile.email.isNotBlank()) {
                    return profile to file.lastModified()
                }
            }
        }
        return null
    }

    private fun resolveCliCredentialFiles(customCredentialsFile: File?): List<File> {
        if (customCredentialsFile != null) {
            return listOf(customCredentialsFile)
        }

        val userHome = System.getProperty("user.home")
        val customDataDir = System.getenv("ANTIGRAVITY_DATA_DIR")
            ?: System.getenv("GEMINI_DATA_DIR")
        if (!customDataDir.isNullOrBlank()) {
            return listOf(
                File(customDataDir, "oauth_credentials.json"),
                File(customDataDir, "oauth_creds.json")
            )
        }
        return listOf(
            File(userHome, ".gemini/oauth_creds.json"),
            resolvePlatformAppCredentialsFile(),
            File(userHome, ".gemini/oauth_credentials.json"),
            File(userHome, ".gemini/antigravity/oauth_credentials.json")
        ).distinct()
    }

    private fun readCliAppProfile(file: File): CliAppAccountProfile? {
        return try {
            val root = json.parseToJsonElement(file.readText(Charsets.UTF_8)) as? JsonObject ?: return null
            val tokenObj = root["token"] as? JsonObject
            val directEmail = root["email"]?.jsonPrimitive?.contentOrNull
                ?: root["user_email"]?.jsonPrimitive?.contentOrNull
                ?: root["antigravity_cockpit_active_email"]?.jsonPrimitive?.contentOrNull
            val name = root["name"]?.jsonPrimitive?.contentOrNull
            val expiryTimestamp = resolveExpiryTimestamp(root)
            val tokenType = root["token_type"]?.jsonPrimitive?.contentOrNull
            val email = directEmail?.takeIf { value ->
                value.contains("@") && !value.equals("default-user@antigravity", ignoreCase = true) && value.contains(".")
            }
                ?: parseEmailFromRefreshToken(root)
                ?: tokenObj?.get("id_token")?.jsonPrimitive?.contentOrNull?.let(::parseEmailFromJwt)
                ?: tokenObj?.get("access_token")?.jsonPrimitive?.contentOrNull?.let(::parseEmailFromJwt)
                ?: return null

            CliAppAccountProfile(
                email = email.trim().lowercase(),
                name = name?.trim(),
                expiryTimestamp = expiryTimestamp,
                tokenType = tokenType
            )
        } catch (_: Throwable) {
            null
        }
    }

    private fun parseEmailFromJwt(token: String): String? {
        return try {
            val parts = token.split(".")
            if (parts.size == 3) {
                val payload = parts[1]
                val padded = when (payload.length % 4) {
                    2 -> "$payload=="
                    3 -> "$payload="
                    else -> payload
                }.replace('-', '+').replace('_', '/')
                val decoded = Base64.getDecoder().decode(padded).toString(Charsets.UTF_8)
                val obj = json.parseToJsonElement(decoded) as? JsonObject
                obj?.get("email")?.jsonPrimitive?.contentOrNull?.takeIf {
                    it.contains("@") && !it.equals("default-user@antigravity", ignoreCase = true) && it.contains(".")
                }
            } else null
        } catch (_: Throwable) {
            null
        }
    }

    private fun parseEmailFromRefreshToken(root: JsonObject): String? {
        val tokenObj = root["token"] as? JsonObject
        val refreshToken = root["refresh_token"]?.jsonPrimitive?.contentOrNull
            ?: root["refreshToken"]?.jsonPrimitive?.contentOrNull
            ?: tokenObj?.get("refresh_token")?.jsonPrimitive?.contentOrNull
            ?: tokenObj?.get("refreshToken")?.jsonPrimitive?.contentOrNull
            ?: return null
        return RefreshTokenParser.parse(refreshToken).firstOrNull()?.email
    }

    private fun resolveExpiryTimestamp(root: JsonObject): Long? {
        val rawTimestamp = root["expiry_timestamp"]?.jsonPrimitive?.contentOrNull?.toLongOrNull()
            ?: root["expiry_date"]?.jsonPrimitive?.contentOrNull?.toLongOrNull()
            ?: return null
        return if (rawTimestamp >= EPOCH_MILLIS_THRESHOLD) {
            rawTimestamp / MILLIS_PER_SECOND
        } else {
            rawTimestamp
        }
    }

    /**
     * 从官方日志文件中实时提取最新登录生效的邮箱及其物理时间戳（涵盖 App 与 CLI 运行产物）
     */
    private fun detectEmailWithTimestampFromRecentLogs(): Pair<String?, Long> {
        try {
            val userHome = System.getProperty("user.home")
            val candidateLogs = buildList {
                add(File(userHome, ".gemini/antigravity-cli/cli.log"))
                add(File(userHome, ".gemini/antigravity/app.log"))
                add(File(userHome, ".gemini/antigravity/server.log"))
                // Windows 上日志可能存放在 LOCALAPPDATA 或 APPDATA 下
                val localAppData = System.getenv("LOCALAPPDATA")
                if (!localAppData.isNullOrBlank()) {
                    add(File(localAppData, "antigravity-cli/cli.log"))
                    add(File(localAppData, "antigravity/app.log"))
                    add(File(localAppData, "antigravity/server.log"))
                }
                val appData = System.getenv("APPDATA")
                if (!appData.isNullOrBlank()) {
                    add(File(appData, "antigravity-cli/cli.log"))
                    add(File(appData, "antigravity/app.log"))
                    add(File(appData, "antigravity/server.log"))
                }
            }

            var bestEmail: String? = null
            var latestMtime: Long = 0L

            for (logFile in candidateLogs) {
                if (!logFile.exists() || !logFile.isFile) continue
                val lines = readLastLogLines(logFile, 150)
                for (line in lines.reversed()) {
                    if (line.contains("authenticated successfully as", ignoreCase = true) ||
                        line.contains("applyAuthResult: email=", ignoreCase = true) ||
                        line.contains("OAuth: authenticated successfully as", ignoreCase = true)
                    ) {
                        val matcher = emailPattern.matcher(line)
                        if (matcher.find()) {
                            bestEmail = matcher.group(0).trim().lowercase()
                            latestMtime = logFile.lastModified()
                            return Pair(bestEmail, latestMtime)
                        }
                    }
                }
            }

            // 亦扫描 antigravity-cli/log/ 目录下的最新日志（含 Windows 路径候选）
            val logDirs = buildList {
                add(File(userHome, ".gemini/antigravity-cli/log"))
                val localAppData = System.getenv("LOCALAPPDATA")
                if (!localAppData.isNullOrBlank()) {
                    add(File(localAppData, "antigravity-cli/log"))
                }
                val appData = System.getenv("APPDATA")
                if (!appData.isNullOrBlank()) {
                    add(File(appData, "antigravity-cli/log"))
                }
            }
            for (logDir in logDirs) {
                if (!logDir.exists() || !logDir.isDirectory) continue
                val latestLog = logDir.listFiles { f -> f.name.endsWith(".log") }
                    ?.maxByOrNull { it.lastModified() }
                if (latestLog != null) {
                    val lines = readLastLogLines(latestLog, 100)
                    for (line in lines.reversed()) {
                        if (line.contains("authenticated successfully as", ignoreCase = true) ||
                            line.contains("applyAuthResult: email=", ignoreCase = true)
                        ) {
                            val matcher = emailPattern.matcher(line)
                            if (matcher.find()) {
                                return Pair(matcher.group(0).trim().lowercase(), latestLog.lastModified())
                            }
                        }
                    }
                }
            }
        } catch (_: Throwable) {
        }
        return Pair(null, 0L)
    }

    private fun readLastLogLines(file: File, maxLines: Int): List<String> {
        return RandomAccessFile(file, "r").use { randomAccessFile ->
            val length = randomAccessFile.length()
            val start = (length - MAX_LOG_TAIL_BYTES).coerceAtLeast(0L)
            randomAccessFile.seek(start)
            val bytes = ByteArray((length - start).toInt())
            randomAccessFile.readFully(bytes)
            bytes.toString(Charsets.UTF_8)
                .lineSequence()
                .toList()
                .takeLast(maxLines)
        }
    }

    /**
     * 独立采集 IDE 运行态与数据库配置，不使用 winner fallback 抹平来源。
     */
    suspend fun detectIdeAccountProbes(
        installationPath: String? = null
    ): List<AccountProbeResult> = withContext(Dispatchers.IO) {
        buildList {
            RuntimeIdeAccountProbe.detectProfile().getOrNull()?.let { profile ->
                add(AccountProbeResult(profile, AccountProbeSource.RUNTIME_API))
            }
            detectProfileFromCanonicalStateDb(StateDbInjector.TargetHost.IDE)?.let { profile ->
                add(AccountProbeResult(profile, AccountProbeSource.STATE_DB))
            }
        }
    }

    /**
     * 独立采集 App/CLI 运行态与严格共享凭据文件，不使用日志作为配置证据。
     */
    suspend fun detectAppCliAccountProbes(
        credentialsFile: File? = null,
        installationPath: String? = null
    ): List<AccountProbeResult> = withContext(Dispatchers.IO) {
        buildList {
            RuntimeAppAccountProbe.detectProfile().getOrNull()?.let { profile ->
                add(AccountProbeResult(profile, AccountProbeSource.RUNTIME_API))
            }
            detectStaticCliAppProfile(credentialsFile)?.first?.let { profile ->
                add(
                    AccountProbeResult(
                        profile = IdeAccountProfile(email = profile.email, name = profile.name),
                        source = AccountProbeSource.SHARED_CREDENTIALS
                    )
                )
            }
        }
    }


    /**
     * 仅从与注入器一致的 canonical globalStorage/state.vscdb 提取 Profile。
     */
    private fun detectProfileFromCanonicalStateDb(targetHost: StateDbInjector.TargetHost): IdeAccountProfile? {
        val candidateDbFiles = StateDbInjector.resolveCandidateDbFiles(targetHost)

        for (dbFile in candidateDbFiles) {
            if (!dbFile.exists() || !dbFile.isFile) continue
            val profile = readProfileFromStateDb(dbFile)
            if (profile != null) {
                return profile
            }
        }
        return null
    }

    /**
     * 从单个 state.vscdb 文件中读取并递归解码 Protobuf 提取完整 Profile
     */
    private fun readProfileFromStateDb(dbFile: File): IdeAccountProfile? {
        return try {
            val props = java.util.Properties().apply {
                setProperty("open_mode", "1") // SQLITE_OPEN_READONLY
                setProperty("busy_timeout", "3000")
                setProperty("query_only", "true")
            }
            DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}", props).use { conn ->
                runCatching {
                    conn.createStatement().use { it.execute("PRAGMA busy_timeout = 3000; PRAGMA query_only = true;") }
                }
                conn.prepareStatement(
                    "SELECT value FROM ItemTable WHERE key = ? LIMIT 1"
                ).use { statement ->
                    statement.setString(1, USER_STATUS_STATE_KEY)
                    statement.executeQuery().use { resultSet ->
                        if (resultSet.next()) {
                            resultSet.getString("value")?.let { raw ->
                                parseProfileFromUserStatusRaw(raw)
                            }
                        } else {
                            null
                        }
                    }
                }
            }
        } catch (_: Throwable) {
            null
        }
    }

    /**
     * 精确解析 userStatus raw string (Level 1~4 Protobuf + Base64 嵌套物理结构解码)
     */
    fun parseProfileFromUserStatusRaw(raw: String): IdeAccountProfile? {
        try {
            val topBytes = Base64.getDecoder().decode(raw.trim())
            val l1Fields = ProtobufCodec.readFields(topBytes)

            for (f1 in l1Fields) {
                val b1 = f1.bytesValue ?: continue
                val l2Fields = ProtobufCodec.readFields(b1)

                // 检查 Level 2 的 Field 2 (Length-delimited)
                for (f2 in l2Fields) {
                    val b2 = f2.bytesValue ?: continue
                    val l3Fields = ProtobufCodec.readFields(b2)

                    for (f3 in l3Fields) {
                        val b3 = f3.bytesValue ?: continue

                        // Level 3 的 Field 1 是 Base64 编码的内部 UserStatus Protobuf 字节
                        val innerBytes = try {
                            Base64.getDecoder().decode(b3)
                        } catch (_: Throwable) {
                            null
                        }

                        if (innerBytes != null && innerBytes.isNotEmpty()) {
                            val l4Fields = ProtobufCodec.readFields(innerBytes)
                            var foundEmail: String? = null
                            var foundName: String? = null
                            var foundAvatar: String? = null
                            var foundTier: String? = null

                            for (f4 in l4Fields) {
                                when (f4.fieldNumber) {
                                    7 -> { // Email
                                        val str = f4.bytesValue?.decodeToString()?.trim()?.lowercase()
                                        if (!str.isNullOrBlank() && str.contains("@")) {
                                            foundEmail = str
                                        }
                                    }

                                    3 -> { // Name
                                        foundName = f4.bytesValue?.decodeToString()?.trim()
                                    }

                                    36 -> { // Tier
                                        foundTier = f4.bytesValue?.decodeToString()?.trim()
                                    }

                                    38 -> { // Avatar URL
                                        foundAvatar = f4.bytesValue?.decodeToString()?.trim()
                                    }
                                }
                            }

                            if (!foundEmail.isNullOrBlank()) {
                                return IdeAccountProfile(
                                    email = foundEmail,
                                    name = foundName,
                                    avatarUrl = foundAvatar,
                                    tierText = foundTier
                                )
                            }
                        }

                    }
                }
            }
        } catch (_: Throwable) {
        }
        return null
    }


    /**
     * 根据邮箱查找系统中可用的 RefreshToken
     */
    fun findAvailableRefreshToken(email: String): String? {
        val targetEmail = email.trim().lowercase()
        val candidateFiles = resolveCliCredentialFiles(customCredentialsFile = null)

        for (file in candidateFiles) {
            if (!file.exists() || !file.isFile) continue
            try {
                val content = file.readText(Charsets.UTF_8)
                val root = json.parseToJsonElement(content) as? JsonObject ?: continue

                val fileEmail = root["email"]?.jsonPrimitive?.contentOrNull
                    ?: root["user_email"]?.jsonPrimitive?.contentOrNull
                    ?: root["antigravity_cockpit_active_email"]?.jsonPrimitive?.contentOrNull

                val tokenObj = root["token"] as? JsonObject
                val directRt = root["refresh_token"]?.jsonPrimitive?.contentOrNull
                    ?: tokenObj?.get("refresh_token")?.jsonPrimitive?.contentOrNull

                if (!directRt.isNullOrBlank()) {
                    if (fileEmail?.equals(targetEmail, ignoreCase = true) == true) {
                        return directRt
                    }
                    val parsed = RefreshTokenParser.parse(directRt).firstOrNull()
                    if (parsed?.email?.equals(targetEmail, ignoreCase = true) == true) {
                        return directRt
                    }
                }
            } catch (_: Throwable) {
            }
        }
        return null
    }

    private const val USER_STATUS_STATE_KEY = "antigravityUnifiedStateSync.userStatus"
    private const val MILLIS_PER_SECOND = 1_000L
    private const val EPOCH_MILLIS_THRESHOLD = 10_000_000_000L
    private const val MAX_LOG_TAIL_BYTES = 256 * 1024L
}
