package com.yuzhiqiang.antigravity.services.auth

import com.sun.jna.Library
import com.sun.jna.Memory
import com.sun.jna.Native
import com.sun.jna.Pointer
import com.sun.jna.Structure
import com.sun.jna.WString
import com.sun.jna.ptr.PointerByReference
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonObject
import java.io.ByteArrayOutputStream
import java.io.File
import java.text.SimpleDateFormat
import java.util.Base64
import java.util.Date
import java.util.Locale
import java.util.TimeZone
import java.util.concurrent.TimeUnit
import kotlin.concurrent.thread

internal enum class SystemCredentialBackend {
    MACOS_KEYCHAIN,
    WINDOWS_CREDENTIAL_MANAGER,
    NONE
}

internal sealed interface SystemCredentialSnapshot : AutoCloseable {
    val backend: SystemCredentialBackend

    data object NoOp : SystemCredentialSnapshot {
        override val backend: SystemCredentialBackend = SystemCredentialBackend.NONE
        override fun close() = Unit
    }

    class Absent(
        override val backend: SystemCredentialBackend,
        internal val userName: String = CREDENTIAL_ACCOUNT,
        internal val targetName: String = CREDENTIAL_TARGET_KEYRING
    ) : SystemCredentialSnapshot {
        override fun close() = Unit
        override fun toString(): String = "SystemCredentialSnapshot.Absent(backend=$backend, userName=$userName)"
    }

    class Present(
        override val backend: SystemCredentialBackend,
        internal val secret: ByteArray,
        internal val userName: String = CREDENTIAL_ACCOUNT,
        internal val persist: Int = WINDOWS_PERSIST_LOCAL_MACHINE,
        internal val targetName: String = CREDENTIAL_TARGET_KEYRING
    ) : SystemCredentialSnapshot {
        override fun close() {
            secret.fill(0)
        }

        override fun toString(): String {
            return "SystemCredentialSnapshot.Present(backend=$backend, userName=$userName, secret=<redacted>)"
        }
    }

    class Composite(
        internal val snapshots: List<SystemCredentialSnapshot>
    ) : SystemCredentialSnapshot {
        override val backend: SystemCredentialBackend =
            snapshots.firstOrNull()?.backend ?: SystemCredentialBackend.NONE

        override fun close() {
            snapshots.forEach { it.close() }
        }

        override fun toString(): String {
            return "SystemCredentialSnapshot.Composite(backend=$backend, size=${snapshots.size})"
        }
    }

    companion object {
        internal const val CREDENTIAL_SERVICE = "gemini"
        internal const val CREDENTIAL_ACCOUNT = "antigravity"
        internal const val CREDENTIAL_ACCOUNT_ACP = "antigravity-acp"
        internal const val CREDENTIAL_TARGET_KEYRING = "gemini:antigravity"
        internal const val CREDENTIAL_TARGET_KEYRING_ACP = "gemini:antigravity-acp"
        internal const val WINDOWS_PERSIST_LOCAL_MACHINE = 2
    }
}

internal interface SystemCredentialStore {
    fun capture(): Result<SystemCredentialSnapshot>
    fun inject(account: AccountInfo): Result<Unit>
    fun restore(snapshot: SystemCredentialSnapshot): Result<Unit>
}

internal object NoOpSystemCredentialStore : SystemCredentialStore {
    override fun capture(): Result<SystemCredentialSnapshot> = Result.success(SystemCredentialSnapshot.NoOp)
    override fun inject(account: AccountInfo): Result<Unit> = Result.success(Unit)
    override fun restore(snapshot: SystemCredentialSnapshot): Result<Unit> = Result.success(Unit)
}

/**
 * App language server 使用的系统级安全凭据存储。
 *
 * macOS 对应 Keychain generic password；Windows 对应 Credential Manager generic credential；
 * 其他平台不需要独立系统凭据。所有错误只暴露操作和退出码，不携带 secret 或命令输出。
 */
internal object SystemCredentialInjector : SystemCredentialStore {

    private const val TAG = "Auth/Keychain"
    private const val CREDENTIAL_SERVICE = "gemini"
    private const val CREDENTIAL_ACCOUNT = "antigravity"
    private const val CREDENTIAL_ACCOUNT_ACP = "antigravity-acp"
    private const val CREDENTIAL_TARGET_KEYRING = "gemini:antigravity"
    private const val CREDENTIAL_TARGET_KEYRING_ACP = "gemini:antigravity-acp"
    private const val COMMAND_TIMEOUT_MILLIS = 10_000L
    private const val MAC_ITEM_NOT_FOUND_EXIT_CODE = 44
    private const val WIN32_NOT_FOUND_CODE = 1168

    private val osName = System.getProperty("os.name", "").lowercase()
    private val isMac = osName.contains("mac") || osName.contains("darwin")
    private val isWindows = !isMac && osName.contains("win")

    override fun capture(): Result<SystemCredentialSnapshot> {
        return runCatching {
            when {
                isMac -> {
                    val defaultSnap = captureMacKeychain(CREDENTIAL_ACCOUNT)
                    val acpSnap = captureMacKeychain(CREDENTIAL_ACCOUNT_ACP)
                    SystemCredentialSnapshot.Composite(listOf(defaultSnap, acpSnap))
                }
                isWindows -> {
                    val defaultSnap = captureWindowsCredentialManager(CREDENTIAL_TARGET_KEYRING, CREDENTIAL_ACCOUNT)
                    val acpSnap = captureWindowsCredentialManager(CREDENTIAL_TARGET_KEYRING_ACP, CREDENTIAL_ACCOUNT_ACP)
                    SystemCredentialSnapshot.Composite(listOf(defaultSnap, acpSnap))
                }
                else -> SystemCredentialSnapshot.NoOp
            }
        }
    }

    override fun inject(account: AccountInfo): Result<Unit> {
        return runCatching {
            when {
                isMac -> withCredentialPayload(account) { secret ->
                    writeMacKeychain(secret, CREDENTIAL_ACCOUNT)
                    writeMacKeychain(secret, CREDENTIAL_ACCOUNT_ACP)
                }

                isWindows -> withCredentialPayload(account) { secret ->
                    writeWindowsCredential(
                        secret = secret,
                        userName = CREDENTIAL_ACCOUNT,
                        persist = SystemCredentialSnapshot.WINDOWS_PERSIST_LOCAL_MACHINE,
                        targetName = CREDENTIAL_TARGET_KEYRING
                    )
                    writeWindowsCredential(
                        secret = secret,
                        userName = CREDENTIAL_ACCOUNT_ACP,
                        persist = SystemCredentialSnapshot.WINDOWS_PERSIST_LOCAL_MACHINE,
                        targetName = CREDENTIAL_TARGET_KEYRING_ACP
                    )
                }

                else -> AppLog.d(TAG) { "当前平台无需独立系统凭据注入" }
            }
            AppLog.i(TAG) {
                "已写入系统凭据: backend=${currentBackend()}, account=${AppLog.maskEmail(account.email)}"
            }
        }
    }

    override fun restore(snapshot: SystemCredentialSnapshot): Result<Unit> {
        return runCatching {
            restoreSnapshotInternal(snapshot)
            AppLog.i(TAG) { "已恢复系统凭据: backend=${snapshot.backend}" }
        }
    }

    private fun restoreSnapshotInternal(snapshot: SystemCredentialSnapshot) {
        when (snapshot) {
            SystemCredentialSnapshot.NoOp -> Unit
            is SystemCredentialSnapshot.Composite -> {
                snapshot.snapshots.forEach { restoreSnapshotInternal(it) }
            }
            is SystemCredentialSnapshot.Absent -> {
                requireBackend(snapshot.backend)
                when (snapshot.backend) {
                    SystemCredentialBackend.MACOS_KEYCHAIN -> deleteMacKeychain(snapshot.userName)
                    SystemCredentialBackend.WINDOWS_CREDENTIAL_MANAGER -> deleteWindowsCredential(snapshot.targetName)
                    SystemCredentialBackend.NONE -> Unit
                }
            }

            is SystemCredentialSnapshot.Present -> {
                requireBackend(snapshot.backend)
                when (snapshot.backend) {
                    SystemCredentialBackend.MACOS_KEYCHAIN -> writeMacKeychain(snapshot.secret, snapshot.userName)
                    SystemCredentialBackend.WINDOWS_CREDENTIAL_MANAGER -> writeWindowsCredential(
                        secret = snapshot.secret,
                        userName = snapshot.userName,
                        persist = snapshot.persist,
                        targetName = snapshot.targetName
                    )

                    SystemCredentialBackend.NONE -> Unit
                }
            }
        }
    }

    private fun currentBackend(): SystemCredentialBackend = when {
        isMac -> SystemCredentialBackend.MACOS_KEYCHAIN
        isWindows -> SystemCredentialBackend.WINDOWS_CREDENTIAL_MANAGER
        else -> SystemCredentialBackend.NONE
    }

    private fun requireBackend(snapshotBackend: SystemCredentialBackend) {
        val actualBackend = currentBackend()
        check(snapshotBackend == actualBackend || snapshotBackend == SystemCredentialBackend.NONE) {
            "系统凭据快照平台不匹配: snapshot=$snapshotBackend, actual=$actualBackend"
        }
    }

    private fun captureMacKeychain(accountName: String = CREDENTIAL_ACCOUNT): SystemCredentialSnapshot {
        val result = runCatching {
            runProcess(
                listOf(
                    "/usr/bin/security",
                    "find-generic-password",
                    "-s", CREDENTIAL_SERVICE,
                    "-a", accountName,
                    "-w"
                )
            )
        }.getOrNull() ?: return SystemCredentialSnapshot.Absent(
            backend = SystemCredentialBackend.MACOS_KEYCHAIN,
            userName = accountName
        )
        return when (result.exitCode) {
            0 -> {
                val secret = result.output.removeSingleLineEnding()
                result.output.fill(0)
                SystemCredentialSnapshot.Present(
                    backend = SystemCredentialBackend.MACOS_KEYCHAIN,
                    secret = secret,
                    userName = accountName
                )
            }

            MAC_ITEM_NOT_FOUND_EXIT_CODE -> SystemCredentialSnapshot.Absent(
                backend = SystemCredentialBackend.MACOS_KEYCHAIN,
                userName = accountName
            )

            else -> SystemCredentialSnapshot.Absent(
                backend = SystemCredentialBackend.MACOS_KEYCHAIN,
                userName = accountName
            )
        }
    }

    private fun writeMacKeychain(secret: ByteArray, accountName: String = CREDENTIAL_ACCOUNT) {
        val secretStr = secret.toString(Charsets.UTF_8)
        // 先删除旧条目。macOS 删除 Keychain 条目无需解密，零弹窗；
        // 如果条目不存在，退出码 44 会被自动忽略。
        deleteMacKeychain(accountName)
        // 再带 -A 参数新建条目。
        // 新建条目无需比对旧条目的修改 ACL，绝不会触发系统密码授权弹窗；
        // 且 -A 赋予所有应用免警告访问权限，确保后续宿主（Antigravity 2.0 / CLI / VS Code）读取时也 100% 不弹窗。
        val result = runProcess(
            command = listOf(
                "/usr/bin/security",
                "add-generic-password",
                "-s", CREDENTIAL_SERVICE,
                "-a", accountName,
                "-w", secretStr,
                "-A"
            )
        )
        check(result.exitCode == 0) {
            "macOS Keychain 凭据写入失败 ($accountName): exitCode=${result.exitCode}"
        }
    }

    private fun deleteMacKeychain(accountName: String = CREDENTIAL_ACCOUNT) {
        val result = runProcess(
            listOf(
                "/usr/bin/security",
                "delete-generic-password",
                "-s", CREDENTIAL_SERVICE,
                "-a", accountName
            )
        )
        check(result.exitCode == 0 || result.exitCode == MAC_ITEM_NOT_FOUND_EXIT_CODE) {
            "macOS Keychain 凭据删除失败 ($accountName): exitCode=${result.exitCode}"
        }
    }

    @Structure.FieldOrder(
        "Flags",
        "Type",
        "TargetName",
        "Comment",
        "LastWritten",
        "CredentialBlobSize",
        "CredentialBlob",
        "Persist",
        "AttributeCount",
        "Attributes",
        "TargetAlias",
        "UserName"
    )
    open class CREDENTIAL : Structure {
        @JvmField var Flags: Int = 0
        @JvmField var Type: Int = 1
        @JvmField var TargetName: WString? = null
        @JvmField var Comment: WString? = null
        @JvmField var LastWritten: Long = 0L
        @JvmField var CredentialBlobSize: Int = 0
        @JvmField var CredentialBlob: Pointer? = null
        @JvmField var Persist: Int = 2
        @JvmField var AttributeCount: Int = 0
        @JvmField var Attributes: Pointer? = null
        @JvmField var TargetAlias: WString? = null
        @JvmField var UserName: WString? = null

        constructor() : super()
        constructor(pointer: Pointer) : super(pointer) { read() }
    }

    private interface Advapi32 : Library {
        fun CredReadW(targetName: WString, type: Int, flags: Int, credential: PointerByReference): Boolean
        fun CredWriteW(credential: CREDENTIAL, flags: Int): Boolean
        fun CredDeleteW(targetName: WString, type: Int, flags: Int): Boolean
        fun CredFree(buffer: Pointer)

        companion object {
            val INSTANCE: Advapi32 by lazy {
                Native.load("advapi32", Advapi32::class.java)
            }
        }
    }

    private fun captureWindowsCredentialManager(
        targetName: String = CREDENTIAL_TARGET_KEYRING,
        fallbackUser: String = CREDENTIAL_ACCOUNT
    ): SystemCredentialSnapshot {
        val targets = if (targetName == CREDENTIAL_TARGET_KEYRING) {
            listOf(CREDENTIAL_TARGET_KEYRING, CREDENTIAL_SERVICE)
        } else {
            listOf(targetName)
        }
        var pointer: Pointer? = null
        var matchedTarget: String? = null

        for (target in targets) {
            val ptrRef = PointerByReference()
            if (Advapi32.INSTANCE.CredReadW(WString(target), 1, 0, ptrRef)) {
                pointer = ptrRef.value
                matchedTarget = target
                break
            } else {
                val err = Native.getLastError()
                if (err != WIN32_NOT_FOUND_CODE) {
                    error("Windows Credential Manager 凭据读取失败: Win32Error=$err")
                }
            }
        }

        if (pointer == null) {
            return SystemCredentialSnapshot.Absent(
                backend = SystemCredentialBackend.WINDOWS_CREDENTIAL_MANAGER,
                userName = fallbackUser,
                targetName = targetName
            )
        }

        try {
            val cred = CREDENTIAL(pointer)
            val secret = if (cred.CredentialBlobSize > 0 && cred.CredentialBlob != null) {
                cred.CredentialBlob!!.getByteArray(0, cred.CredentialBlobSize)
            } else {
                ByteArray(0)
            }
            val user = cred.UserName?.toString() ?: fallbackUser
            val persist = cred.Persist
            val target = cred.TargetName?.toString() ?: matchedTarget ?: targetName
            return SystemCredentialSnapshot.Present(
                backend = SystemCredentialBackend.WINDOWS_CREDENTIAL_MANAGER,
                secret = secret,
                userName = user,
                persist = persist,
                targetName = target
            )
        } finally {
            Advapi32.INSTANCE.CredFree(pointer)
        }
    }

    private fun writeWindowsCredential(
        secret: ByteArray,
        userName: String,
        persist: Int,
        targetName: String = CREDENTIAL_TARGET_KEYRING
    ) {
        val cred = CREDENTIAL()
        cred.Type = 1
        cred.TargetName = WString(targetName)
        cred.UserName = WString(userName)
        cred.Persist = persist
        cred.CredentialBlobSize = secret.size
        val memory = Memory(secret.size.toLong().coerceAtLeast(1L))
        if (secret.isNotEmpty()) {
            memory.write(0, secret, 0, secret.size)
        }
        cred.CredentialBlob = memory
        try {
            val ok = Advapi32.INSTANCE.CredWriteW(cred, 0)
            if (!ok) {
                val err = Native.getLastError()
                error("Windows Credential Manager 凭据写入失败 ($targetName): Win32Error=$err")
            }
        } finally {
            memory.clear()
        }
    }

    private fun deleteWindowsCredential(targetName: String = CREDENTIAL_TARGET_KEYRING) {
        if (targetName == CREDENTIAL_TARGET_KEYRING) {
            Advapi32.INSTANCE.CredDeleteW(WString(CREDENTIAL_SERVICE), 1, 0)
        }
        val ok = Advapi32.INSTANCE.CredDeleteW(WString(targetName), 1, 0)
        if (!ok) {
            val err = Native.getLastError()
            if (err != WIN32_NOT_FOUND_CODE) {
                error("Windows Credential Manager 凭据删除失败 ($targetName): Win32Error=$err")
            }
        }
    }

    private inline fun <T> withCredentialPayload(account: AccountInfo, block: (ByteArray) -> T): T {
        val secret = buildCredentialPayload(account).toByteArray(Charsets.UTF_8)
        return try {
            block(secret)
        } finally {
            secret.fill(0)
        }
    }

    private fun buildCredentialPayload(account: AccountInfo): String {
        val expiryIso = SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss.SSS'Z'", Locale.US).apply {
            timeZone = TimeZone.getTimeZone("UTC")
        }.format(Date(account.tokens.expiryTimestamp * 1000L))

        val tokenJson = buildJsonObject {
            putJsonObject("token") {
                put("access_token", account.tokens.accessToken)
                put("token_type", "Bearer")
                put("refresh_token", account.tokens.refreshToken)
                put("expiry", expiryIso)
            }
            put("auth_method", "consumer")
            account.tokens.idToken?.takeIf { it.isNotBlank() }?.let { idToken ->
                put("id_token", idToken)
            }
        }.toString()

        if (isWindows) {
            return tokenJson
        }

        val base64Payload = Base64.getEncoder().encodeToString(tokenJson.toByteArray(Charsets.UTF_8))
        return "go-keyring-base64:$base64Payload"
    }

    private fun runProcess(
        command: List<String>,
        standardInput: ByteArray? = null
    ): ProcessExecutionResult {
        val process = ProcessBuilder(command).redirectErrorStream(true).start()
        val output = ByteArrayOutputStream()
        var outputError: Throwable? = null
        val reader = thread(name = "system-credential-output", isDaemon = true) {
            try {
                process.inputStream.use { input -> input.copyTo(output) }
            } catch (error: Throwable) {
                outputError = error
            }
        }

        try {
            process.outputStream.use { stream ->
                if (standardInput != null) {
                    stream.write(standardInput)
                    stream.flush()
                }
            }
            val exited = process.waitFor(COMMAND_TIMEOUT_MILLIS, TimeUnit.MILLISECONDS)
            if (!exited) {
                process.destroy()
                if (!process.waitFor(250L, TimeUnit.MILLISECONDS)) {
                    process.destroyForcibly()
                    process.waitFor(1_000L, TimeUnit.MILLISECONDS)
                }
                error("系统凭据命令执行超时")
            }
            reader.join(1_000L)
            check(!reader.isAlive) { "系统凭据命令输出读取超时" }
            outputError?.let { throw IllegalStateException("系统凭据命令输出读取失败", it) }
            return ProcessExecutionResult(process.exitValue(), output.toByteArray())
        } finally {
            if (process.isAlive) {
                process.destroyForcibly()
            }
        }
    }

    private fun ByteArray.removeSingleLineEnding(): ByteArray {
        var end = size
        if (end > 0 && this[end - 1] == '\n'.code.toByte()) end--
        if (end > 0 && this[end - 1] == '\r'.code.toByte()) end--
        return copyOf(end)
    }

    private data class ProcessExecutionResult(
        val exitCode: Int,
        val output: ByteArray
    )
}
