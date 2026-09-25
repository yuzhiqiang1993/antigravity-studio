package com.yuzhiqiang.antigravity.data.storage

import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.logging.AppLog
import com.yuzhiqiang.antigravity.domain.model.account.newAccountId
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.AccountStatus
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.services.auth.HostAccountDetector
import com.yuzhiqiang.antigravity.services.auth.RefreshTokenParser
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.longOrNull
import java.io.File
import java.util.Base64
import java.util.regex.Pattern

/**
 * 管理 App 与外部宿主共用的官方 OAuth 凭据文件。
 *
 * 该类只负责外部凭据文件，不持有 Studio 账号列表状态；账号状态仍由 [AccountStore] 管理。
 */
internal class OfficialCredentialsStore(
    private val customRootDir: File? = null
) {
    internal data class Snapshot(
        val files: List<FileSnapshot>
    ) : AutoCloseable {
        override fun close() {
            files.forEach(FileSnapshot::close)
        }
    }

    internal data class FileSnapshot(
        val file: File,
        val existed: Boolean,
        val originalBytes: ByteArray
    ) : AutoCloseable {
        override fun close() {
            originalBytes.fill(0)
        }
    }

    private val json = Json {
        prettyPrint = true
        ignoreUnknownKeys = true
        encodeDefaults = true
        isLenient = true
    }

    fun importAccount(): AccountInfo? {
        val file = primaryFile()
        if (!file.exists()) return null
        return try {
            val element = json.parseToJsonElement(file.readText(Charsets.UTF_8)) as? JsonObject
                ?: return null
            val tokenObj = element["token"] as? JsonObject
            val accessToken = (element["access_token"]?.jsonPrimitive?.contentOrNull
                ?: tokenObj?.get("access_token")?.jsonPrimitive?.contentOrNull)?.trim()
            if (accessToken.isNullOrBlank()) {
                AppLog.d("OfficialCredentialsStore") { "凭据文件中未找到有效 access_token，跳过导入" }
                return null
            }
            val refreshToken = (element["refresh_token"]?.jsonPrimitive?.contentOrNull
                ?: tokenObj?.get("refresh_token")?.jsonPrimitive?.contentOrNull)?.trim() ?: ""
            val idToken = (element["id_token"]?.jsonPrimitive?.contentOrNull
                ?: tokenObj?.get("id_token")?.jsonPrimitive?.contentOrNull)?.trim()

            val (email, jwtName) = resolveAccountIdentity(element, tokenObj, idToken, accessToken, refreshToken)
            if (email.isNullOrBlank() || !isValidEmail(email)) {
                AppLog.w("OfficialCredentialsStore") { "官方凭据文件中未包含有效用户邮箱或数据不完整，跳过自动加载" }
                return null
            }

            val directName = element["name"]?.jsonPrimitive?.contentOrNull
                ?: tokenObj?.get("name")?.jsonPrimitive?.contentOrNull
            val name = directName?.trim()?.takeIf { it.isNotBlank() } ?: jwtName?.trim()?.takeIf { it.isNotBlank() }
            val expiryTimestamp = resolveExpiryTimestamp(element)
            val tokenType = element["token_type"]?.jsonPrimitive?.contentOrNull
                ?: tokenObj?.get("token_type")?.jsonPrimitive?.contentOrNull
                ?: "Bearer"

            AccountInfo(
                id = newAccountId(email),
                profile = AccountProfile(
                    email = email,
                    name = name
                ),
                tokens = OAuthTokens(
                    accessToken = accessToken,
                    refreshToken = refreshToken,
                    expiryTimestamp = expiryTimestamp,
                    tokenType = tokenType,
                    idToken = idToken
                ),
                isActive = true,
                status = AccountStatus.ACTIVE
            )
        } catch (error: Exception) {
            AppLog.w("OfficialCredentialsStore", error) { "读取/导入官方凭据失败: ${error.message}" }
            null
        }
    }

    fun sync(account: AccountInfo, snapshot: Snapshot): Boolean {
        return try {
            val fields = readCredentialFields(primaryFile())
            val expiryTimestamp = normalizeEpochSeconds(account.tokens.expiryTimestamp)

            fields["access_token"] = JsonPrimitive(account.tokens.accessToken)
            fields["refresh_token"] = JsonPrimitive(account.tokens.refreshToken)
            fields["email"] = JsonPrimitive(account.email)
            fields["name"] = JsonPrimitive(account.profile.name ?: "")
            fields["expiry_timestamp"] = JsonPrimitive(expiryTimestamp)
            fields["expiry_date"] = JsonPrimitive(expiryTimestamp * MILLIS_PER_SECOND)
            fields["token_type"] = JsonPrimitive(account.tokens.tokenType)
            if ("user_email" in fields) {
                fields["user_email"] = JsonPrimitive(account.email)
            }
            fields["antigravity_cockpit_active_email"] = JsonPrimitive(account.email)

            val idToken = account.tokens.idToken?.takeIf { it.isNotBlank() }
            if (idToken != null) {
                fields["id_token"] = JsonPrimitive(idToken)
            } else {
                fields.remove("id_token")
            }

            val content = json.encodeToString(JsonObject.serializer(), JsonObject(fields))
            snapshot.files.forEach { target ->
                writeSensitiveText(target.file, content)
            }
            true
        } catch (error: Exception) {
            AppLog.w("OfficialCredentialsStore", error) { "同步官方凭据文件失败: ${error.message}" }
            false
        }
    }

    fun captureSnapshot(targetFiles: List<File>? = null): Result<Snapshot> {
        return try {
            val seenPaths = mutableSetOf<String>()
            val plannedFiles = (targetFiles ?: resolveTargetFiles()).filter { file ->
                val canonicalPath = runCatching { file.canonicalPath }.getOrElse { file.absolutePath }
                seenPaths.add(canonicalPath)
            }
            val snapshots = plannedFiles.map { file ->
                val existed = file.exists()
                FileSnapshot(
                    file = file,
                    existed = existed,
                    originalBytes = if (existed) file.readBytes() else byteArrayOf()
                )
            }
            Result.success(Snapshot(snapshots))
        } catch (error: Exception) {
            Result.failure(error)
        }
    }

    fun restoreSnapshot(snapshot: Snapshot): Boolean {
        var restored = true
        snapshot.files.asReversed().forEach { fileSnapshot ->
            val fileRestored = try {
                if (fileSnapshot.existed) {
                    writeSensitiveBytes(fileSnapshot.file, fileSnapshot.originalBytes)
                    true
                } else {
                    !fileSnapshot.file.exists() ||
                            (fileSnapshot.file.isFile && fileSnapshot.file.delete())
                }
            } catch (error: Exception) {
                AppLog.w("OfficialCredentialsStore", error) { "恢复敏感文件失败: ${fileSnapshot.file.absolutePath} - ${error.message}" }
                false
            }
            restored = restored && fileRestored
        }
        return restored
    }

    fun primaryFile(): File {
        if (customRootDir != null) {
            return File(customRootDir, "oauth_credentials.json")
        }
        val customDataDir = System.getenv("ANTIGRAVITY_DATA_DIR")
            ?: System.getenv("GEMINI_DATA_DIR")
        if (!customDataDir.isNullOrBlank()) {
            return File(customDataDir, "oauth_credentials.json")
        }
        return File(System.getProperty("user.home"), ".gemini/oauth_creds.json")
    }

    private fun resolveTargetFiles(): List<File> {
        val officialFile = primaryFile()
        if (customRootDir != null) {
            return listOf(officialFile)
        }

        val userHome = System.getProperty("user.home")
        val candidates = listOf(
            officialFile,
            File(userHome, ".gemini/oauth_creds.json"),
            File(userHome, ".gemini/oauth_credentials.json"),
            File(userHome, ".gemini/antigravity/oauth_credentials.json"),
            HostAccountDetector.resolvePlatformAppCredentialsFile()
        )
        val seenPaths = mutableSetOf<String>()
        return candidates.filter { file ->
            val canonicalPath = runCatching { file.canonicalPath }.getOrElse { file.absolutePath }
            val shouldWrite = file == officialFile || file.exists() || file.parentFile?.exists() == true
            shouldWrite && seenPaths.add(canonicalPath)
        }
    }

    private fun readCredentialFields(file: File): MutableMap<String, JsonElement> {
        if (!file.exists()) {
            return mutableMapOf()
        }
        return try {
            val existing = json.parseToJsonElement(file.readText(Charsets.UTF_8)) as? JsonObject
            existing?.toMutableMap() ?: mutableMapOf()
        } catch (_: Exception) {
            mutableMapOf()
        }
    }

    private fun resolveExpiryTimestamp(element: JsonObject): Long {
        val rawTimestamp = element["expiry_timestamp"]?.jsonPrimitive?.longOrNull
            ?: element["expiry_date"]?.jsonPrimitive?.longOrNull
            ?: (System.currentTimeMillis() / MILLIS_PER_SECOND + DEFAULT_TOKEN_LIFETIME_SECONDS)
        return normalizeEpochSeconds(rawTimestamp)
    }

    private fun normalizeEpochSeconds(timestamp: Long): Long {
        return if (timestamp >= EPOCH_MILLIS_THRESHOLD) {
            timestamp / MILLIS_PER_SECOND
        } else {
            timestamp
        }
    }

    private fun writeSensitiveText(file: File, content: String) {
        writeSensitiveBytes(file, content.toByteArray(Charsets.UTF_8))
    }

    private fun writeSensitiveBytes(file: File, content: ByteArray) {
        AtomicFileWriter.writeBytes(
            target = file,
            content = content,
            permissionPolicy = AtomicFileWriter.PermissionPolicy.OWNER_ONLY,
            disallowSymlinks = true
        ).getOrThrow()
    }

    private fun resolveAccountIdentity(
        root: JsonObject,
        tokenObj: JsonObject?,
        idToken: String?,
        accessToken: String?,
        refreshToken: String
    ): Pair<String?, String?> {
        val directEmail = (root["email"]?.jsonPrimitive?.contentOrNull
            ?: root["user_email"]?.jsonPrimitive?.contentOrNull
            ?: root["antigravity_cockpit_active_email"]?.jsonPrimitive?.contentOrNull
            ?: tokenObj?.get("email")?.jsonPrimitive?.contentOrNull
            ?: tokenObj?.get("user_email")?.jsonPrimitive?.contentOrNull)?.trim()

        if (!directEmail.isNullOrBlank() && isValidEmail(directEmail)) {
            return Pair(directEmail.lowercase(), null)
        }

        if (!idToken.isNullOrBlank()) {
            val profile = parseProfileFromJwt(idToken)
            if (profile?.first != null && isValidEmail(profile.first)) {
                return profile
            }
        }

        if (!accessToken.isNullOrBlank()) {
            val profile = parseProfileFromJwt(accessToken)
            if (profile?.first != null && isValidEmail(profile.first)) {
                return profile
            }
        }

        if (refreshToken.isNotBlank()) {
            val parsedEmail = RefreshTokenParser.parse(refreshToken).firstOrNull()?.email
            if (!parsedEmail.isNullOrBlank() && isValidEmail(parsedEmail)) {
                return Pair(parsedEmail.lowercase(), null)
            }
        }

        return Pair(null, null)
    }

    private fun parseProfileFromJwt(token: String): Pair<String?, String?>? {
        return try {
            val parts = token.split(".")
            if (parts.size != 3) return null
            val payload = parts[1]
            val padded = when (payload.length % 4) {
                2 -> "$payload=="
                3 -> "$payload="
                else -> payload
            }.replace('-', '+').replace('_', '/')
            val decoded = Base64.getDecoder().decode(padded).toString(Charsets.UTF_8)
            val obj = json.parseToJsonElement(decoded) as? JsonObject ?: return null
            val email = obj["email"]?.jsonPrimitive?.contentOrNull?.trim()?.lowercase()
            val name = obj["name"]?.jsonPrimitive?.contentOrNull?.trim()
            if (email != null && isValidEmail(email)) {
                Pair(email, name)
            } else {
                null
            }
        } catch (_: Throwable) {
            null
        }
    }

    internal companion object {
        const val MILLIS_PER_SECOND = 1_000L
        const val EPOCH_MILLIS_THRESHOLD = 10_000_000_000L
        const val DEFAULT_TOKEN_LIFETIME_SECONDS = 3_600L

        private val EMAIL_PATTERN = Pattern.compile("^[a-zA-Z0-9_.+-]+@[a-zA-Z0-9-]+\\.[a-zA-Z0-9-.]+$")

        fun isValidEmail(email: String?): Boolean {
            if (email.isNullOrBlank()) return false
            val trimmed = email.trim()
            if (trimmed.equals("default-user@antigravity", ignoreCase = true)) return false
            return EMAIL_PATTERN.matcher(trimmed).matches()
        }
    }
}
