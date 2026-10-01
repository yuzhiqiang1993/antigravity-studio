package com.yuzhiqiang.antigravity.host.credentials

import com.yuzhiqiang.antigravity.contracts.port.AccountSwitchCredentialOperations
import com.yuzhiqiang.antigravity.contracts.port.SystemCredentialOperations
import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.HostAccountObservation
import kotlinx.serialization.json.*
import java.io.File
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.TimeZone

class DefaultAccountSwitchCredentialOperations(
    private val officialCredentialsStore: OfficialCredentialsStore,
    private val systemCredentialStore: SystemCredentialOperations = SystemCredentialInjector
) : AccountSwitchCredentialOperations {

    internal data class InternalOriginalState(
        val ideSnapshot: StateDbInjector.Snapshot?,
        val appDbSnapshot: StateDbInjector.Snapshot?,
        val sharedCredentialsSnapshot: OfficialCredentialsStore.Snapshot?,
        val jetskiTokenSnapshot: FileSnapshot?,
        val systemCredentialSnapshot: AutoCloseable?
    ) : AutoCloseable {
        override fun close() {
            sharedCredentialsSnapshot?.close()
            jetskiTokenSnapshot?.close()
            systemCredentialSnapshot?.close()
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

        override fun equals(other: Any?): Boolean {
            if (this === other) return true
            if (other !is FileSnapshot) return false
            return file == other.file && existed == other.existed && originalBytes.contentEquals(other.originalBytes)
        }

        override fun hashCode(): Int {
            var result = file.hashCode()
            result = 31 * result + existed.hashCode()
            result = 31 * result + originalBytes.contentHashCode()
            return result
        }
    }

    override fun captureOriginalState(applyToIde: Boolean, applyToAppCli: Boolean): Result<AutoCloseable> {
        return runCatching {
            val ideSnapshot = if (applyToIde && hasIdeStateDb()) {
                StateDbInjector.capture(StateDbInjector.TargetHost.IDE).getOrThrow()
            } else null
            val appDbSnapshot = if (applyToAppCli && hasAppStateDb()) {
                StateDbInjector.capture(StateDbInjector.TargetHost.APP).getOrThrow()
            } else null

            var sharedCredentialsSnapshot: OfficialCredentialsStore.Snapshot? = null
            var jetskiTokenSnapshot: FileSnapshot? = null
            var systemCredentialSnapshot: AutoCloseable? = null
            try {
                if (applyToAppCli) {
                    sharedCredentialsSnapshot = officialCredentialsStore.captureSnapshot().getOrThrow()
                    jetskiTokenSnapshot = captureFileSnapshot(resolveJetskiStandaloneTokenFile())
                    systemCredentialSnapshot = systemCredentialStore.capture().getOrThrow()
                }
                InternalOriginalState(
                    ideSnapshot = ideSnapshot,
                    appDbSnapshot = appDbSnapshot,
                    sharedCredentialsSnapshot = sharedCredentialsSnapshot,
                    jetskiTokenSnapshot = jetskiTokenSnapshot,
                    systemCredentialSnapshot = systemCredentialSnapshot
                )
            } catch (error: Exception) {
                sharedCredentialsSnapshot?.close()
                jetskiTokenSnapshot?.close()
                systemCredentialSnapshot?.close()
                throw error
            }
        }
    }

    override fun hasIdeStateDb(): Boolean {
        return StateDbInjector.resolveCandidateDbFiles(StateDbInjector.TargetHost.IDE).any { it.isFile }
    }

    override fun hasAppStateDb(): Boolean {
        return StateDbInjector.resolveCandidateDbFiles(StateDbInjector.TargetHost.APP).any { it.isFile }
    }

    override fun injectIdeCredentials(account: AccountInfo): Result<Unit> {
        return runCatching {
            if (!StateDbInjector.inject(account, StateDbInjector.TargetHost.IDE)) {
                throw IllegalStateException("IDE 账号数据库写入失败")
            }
        }
    }

    override fun syncSharedCredentials(account: AccountInfo, snapshot: AutoCloseable?): Result<Unit> {
        val internalState = snapshot as? InternalOriginalState
        val sharedSnapshot = internalState?.sharedCredentialsSnapshot
            ?: return Result.failure(IllegalStateException("App & CLI 共享 OAuth 凭据快照缺失"))
        return if (officialCredentialsStore.sync(account, sharedSnapshot)) {
            Result.success(Unit)
        } else {
            Result.failure(IllegalStateException("App & CLI 共享 OAuth 凭据文件写入失败"))
        }
    }

    override fun injectSystemCredentials(account: AccountInfo): Result<Unit> {
        return systemCredentialStore.inject(account)
    }

    override fun injectAppCliCredentials(account: AccountInfo): Result<Unit> {
        return runCatching {
            if (!writeJetskiStandaloneToken(account)) {
                throw IllegalStateException("App 共享凭据兼容投影写入失败")
            }
            if (hasAppStateDb()) {
                if (!StateDbInjector.inject(account, StateDbInjector.TargetHost.APP)) {
                    throw IllegalStateException("App 共享凭据运行态投影写入失败")
                }
            }
        }
    }

    override fun restoreIdeCredentials(snapshot: AutoCloseable): Result<Unit> {
        val state = snapshot as? InternalOriginalState ?: return Result.success(Unit)
        val ideSnap = state.ideSnapshot ?: return Result.success(Unit)
        return if (StateDbInjector.restore(ideSnap)) Result.success(Unit)
        else Result.failure(IllegalStateException("IDE 原账号恢复失败"))
    }

    override fun restoreAppCredentials(
        snapshot: AutoCloseable,
        jetskiAttempted: Boolean,
        appDbAttempted: Boolean
    ): Result<Unit> {
        val state = snapshot as? InternalOriginalState ?: return Result.success(Unit)
        val errors = mutableListOf<String>()
        if (appDbAttempted) {
            val appSnap = state.appDbSnapshot
            if (appSnap != null && !StateDbInjector.restore(appSnap)) {
                errors.add("App 原账号数据库恢复失败")
            }
        }
        if (jetskiAttempted) {
            val jetskiSnap = state.jetskiTokenSnapshot
            if (jetskiSnap != null && !restoreFileSnapshot(jetskiSnap)) {
                errors.add("App 原 jetski 凭据文件恢复失败")
            }
        }
        return if (errors.isEmpty()) Result.success(Unit)
        else Result.failure(IllegalStateException(errors.joinToString("；")))
    }

    override fun restoreSystemCredentials(snapshot: AutoCloseable): Result<Unit> {
        val state = snapshot as? InternalOriginalState ?: return Result.success(Unit)
        val sysSnap = state.systemCredentialSnapshot ?: return Result.success(Unit)
        return systemCredentialStore.restore(sysSnap)
    }

    override fun restoreSharedCredentials(snapshot: AutoCloseable): Result<Unit> {
        val state = snapshot as? InternalOriginalState ?: return Result.success(Unit)
        val sharedSnap = state.sharedCredentialsSnapshot ?: return Result.success(Unit)
        return if (officialCredentialsStore.restoreSnapshot(sharedSnap)) Result.success(Unit)
        else Result.failure(IllegalStateException("App & CLI 共享凭据恢复失败"))
    }

    override fun verifyCredentialTokenMatches(targetAccount: AccountInfo): Boolean {
        if (targetAccount.tokens.refreshToken.isBlank()) return false
        val file = officialCredentialsStore.primaryFile()
        return try {
            val content = file.readText(Charsets.UTF_8)
            val expectedToken = Json.parseToJsonElement(content)
                .jsonObject["refresh_token"]
                ?.jsonPrimitive
                ?.contentOrNull
            expectedToken == targetAccount.tokens.refreshToken
        } catch (_: Exception) {
            false
        }
    }

    override suspend fun detectIdeObservations(ideInstallationPath: String?): HostAccountObservation {
        val probes = HostAccountDetector.detectIdeAccountProbes(ideInstallationPath)
        return HostAccountObservation(
            runtimeEmail = probes.firstOrNull { it.source == HostAccountDetector.AccountProbeSource.RUNTIME_API }?.profile?.email,
            configuredEmail = probes.firstOrNull { it.source == HostAccountDetector.AccountProbeSource.STATE_DB }?.profile?.email
        )
    }

    override suspend fun detectAppCliObservations(appInstallationPath: String?): HostAccountObservation {
        val probes = HostAccountDetector.detectAppCliAccountProbes(
            credentialsFile = officialCredentialsStore.primaryFile(),
            installationPath = appInstallationPath
        )
        return HostAccountObservation(
            runtimeEmail = probes.firstOrNull { it.source == HostAccountDetector.AccountProbeSource.RUNTIME_API }?.profile?.email,
            configuredEmail = probes.firstOrNull { it.source == HostAccountDetector.AccountProbeSource.SHARED_CREDENTIALS }?.profile?.email
        )
    }

    companion object {
        fun resolveJetskiStandaloneTokenFile(): File {
            val customDataDir = System.getenv("ANTIGRAVITY_DATA_DIR")
                ?: System.getenv("GEMINI_DATA_DIR")
            val dataDir = customDataDir
                ?.takeIf { path -> path.isNotBlank() }
                ?.let(::File)
                ?: File(System.getProperty("user.home"), ".gemini")
            return File(dataDir, "jetski-standalone-oauth-token")
        }

        internal fun captureFileSnapshot(file: File): FileSnapshot {
            val existed = file.exists()
            val originalBytes = if (existed) file.readBytes() else byteArrayOf()
            return FileSnapshot(file, existed, originalBytes)
        }

        internal fun restoreFileSnapshot(snapshot: FileSnapshot): Boolean {
            return try {
                if (snapshot.existed) {
                    writeSensitiveBytesAtomically(snapshot.file, snapshot.originalBytes)
                    true
                } else {
                    !snapshot.file.exists() || (snapshot.file.isFile && snapshot.file.delete())
                }
            } catch (_: Exception) {
                false
            }
        }

        fun writeSensitiveTextAtomically(file: File, content: String) {
            writeSensitiveBytesAtomically(file, content.toByteArray(Charsets.UTF_8))
        }

        fun writeSensitiveBytesAtomically(file: File, content: ByteArray) {
            AtomicFileWriter.writeBytes(
                target = file,
                content = content,
                permissionPolicy = AtomicFileWriter.PermissionPolicy.OWNER_ONLY,
                disallowSymlinks = true
            ).getOrThrow()
        }

        fun writeJetskiStandaloneToken(account: AccountInfo): Boolean {
            return try {
                val tokenFile = resolveJetskiStandaloneTokenFile()
                val expiryIso = SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss.SSS'Z'", Locale.US).apply {
                    timeZone = TimeZone.getTimeZone("UTC")
                }.format(Date(account.tokens.expiryTimestamp * 1000L))

                val payload = buildJsonObject {
                    putJsonObject("token") {
                        put("access_token", account.tokens.accessToken)
                        put("token_type", "Bearer")
                        put("refresh_token", account.tokens.refreshToken)
                        put("expiry", expiryIso)
                    }
                    put("auth_method", "consumer")
                }.toString()

                writeSensitiveTextAtomically(tokenFile, payload)
                true
            } catch (_: Exception) {
                false
            }
        }
    }
}
