package com.yuzhiqiang.antigravity.services.auth

import com.yuzhiqiang.antigravity.contracts.port.AccountTokenRefresher
import com.yuzhiqiang.antigravity.contracts.port.FakeAccountSwitchHostOperations
import com.yuzhiqiang.antigravity.contracts.port.NoOpSystemCredentialOperations
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.runBlocking
import java.io.File
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AccountSwitchHostLifecycleTest {

    private lateinit var tempDir: File
    private lateinit var accountStore: AccountStore
    private lateinit var credentialsStore: OfficialCredentialsStore

    @BeforeTest
    fun setUp() {
        tempDir = File.createTempFile("account_switch_lifecycle_", "_dir").apply {
            delete()
            mkdirs()
        }
        accountStore = AccountStore(customRootDir = tempDir)
        credentialsStore = OfficialCredentialsStore(customRootDir = tempDir)
    }

    @AfterTest
    fun tearDown() {
        tempDir.deleteRecursively()
    }

    private fun createTargetAccount(id: String = "acc_target"): AccountInfo {
        val detected = runBlocking {
            com.yuzhiqiang.antigravity.host.credentials.HostAccountDetector.detectAppCliAccountProbes()
                .firstOrNull { it.source == com.yuzhiqiang.antigravity.host.credentials.HostAccountDetector.AccountProbeSource.RUNTIME_API }
                ?.profile?.email
        }
        val email = detected ?: "target@example.com"
        return AccountInfo(
            id = id,
            profile = AccountProfile(email),
            tokens = OAuthTokens(
                accessToken = "access-$id",
                refreshToken = "refresh-$id",
                expiryTimestamp = System.currentTimeMillis() + 3600_000L,
                idToken = "id-token-$id"
            ),
            isActive = false
        )
    }

    private fun createRequest(
        targetAccount: AccountInfo,
        applyToIde: Boolean = true,
        applyToAppCli: Boolean = true,
        restartIde: Boolean = true,
        restartApp: Boolean = true,
        progressCallback: ((phase: String) -> Unit)? = null
    ): AccountSwitchSession.Request {
        return AccountSwitchSession.Request(
            targetAccount = targetAccount,
            applyToIde = applyToIde,
            applyToAppCli = applyToAppCli,
            restartIde = restartIde,
            restartApp = restartApp,
            ideInstallationPath = "/dummy/ide/path",
            appInstallationPath = "/dummy/app/path",
            proxyPort = 8080,
            progressCallback = progressCallback
        )
    }

    private fun createSession(
        hostOperations: FakeAccountSwitchHostOperations,
        tokenRefresher: AccountTokenRefresher = object : AccountTokenRefresher {
            override suspend fun refreshAccessToken(refreshToken: String, account: AccountInfo?): Result<OAuthTokens> {
                return Result.success(OAuthTokens("new-access", refreshToken, 3600_000L))
            }
        }
    ): AccountSwitchSession {
        return AccountSwitchSession(
            accountStore = accountStore,
            officialCredentialsStore = credentialsStore,
            googleAuthService = tokenRefresher,
            systemCredentialStore = NoOpSystemCredentialOperations,
            hostOperations = hostOperations
        )
    }

    @Test
    fun testSuccessfulSwitchTerminatesAndRestartsRunningHostsInOrder() = runBlocking {
        val target = createTargetAccount()
        accountStore.upsertAccount(target).getOrThrow()

        val hostOperations = FakeAccountSwitchHostOperations(
            ideRunning = true,
            appRunning = true,
            vsCodeRunning = true
        )
        val session = createSession(hostOperations)
        val request = createRequest(target, applyToIde = true, applyToAppCli = true, restartIde = true, restartApp = true)

        val result = session.execute(request)
        assertTrue(result.isSuccess, "切号应成功执行: ${result.exceptionOrNull()?.message}")

        // 验证停止阶段先于启动阶段
        val calls = hostOperations.recordedCalls
        val terminateIdeIndex = calls.indexOfFirst { it.startsWith("terminateIde") }
        val terminateAppIndex = calls.indexOfFirst { it.startsWith("terminateApp") }
        val terminateVsCodeIndex = calls.indexOfFirst { it.startsWith("terminateVsCode") }

        val launchIdeIndex = calls.indexOfFirst { it.startsWith("launchIde") }
        val launchAppIndex = calls.indexOfFirst { it.startsWith("launchApp") }
        val launchVsCodeIndex = calls.indexOfFirst { it.startsWith("launchVsCode") }

        assertTrue(terminateIdeIndex >= 0, "应调用 terminateIde")
        assertTrue(terminateAppIndex >= 0, "应调用 terminateApp")
        assertTrue(terminateVsCodeIndex >= 0, "应调用 terminateVsCode")

        assertTrue(launchIdeIndex > terminateIdeIndex, "启动 IDE 应在停止 IDE 之后")
        assertTrue(launchAppIndex > terminateAppIndex, "启动 App 应在停止 App 之后")
        assertTrue(launchVsCodeIndex > terminateVsCodeIndex, "启动 VS Code 应在停止 VS Code 之后")
    }

    @Test
    fun testHostsNotRunningAreNeitherTerminatedNorRestarted() = runBlocking {
        val target = createTargetAccount()
        accountStore.upsertAccount(target).getOrThrow()

        val hostOperations = FakeAccountSwitchHostOperations(
            ideRunning = false,
            appRunning = false,
            vsCodeRunning = false
        )
        val session = createSession(hostOperations)
        val request = createRequest(target, applyToIde = false, applyToAppCli = true, restartApp = true)

        val result = session.execute(request)
        assertTrue(result.isSuccess, "切号应成功执行: ${result.exceptionOrNull()?.message}")

        val calls = hostOperations.recordedCalls
        assertFalse(calls.any { it.startsWith("terminate") }, "未运行的宿主不应被终止")
        assertFalse(calls.any { it.startsWith("launch") }, "未曾运行的宿主不应被重启")
    }

    @Test
    fun testIdeTerminateFailureAbortsSwitchImmediately() = runBlocking {
        val target = createTargetAccount()
        accountStore.upsertAccount(target).getOrThrow()

        val hostOperations = FakeAccountSwitchHostOperations(
            ideRunning = true,
            terminateIdeResult = false
        )
        val session = createSession(hostOperations)
        val request = createRequest(target, applyToIde = true, applyToAppCli = true, restartIde = true)

        val result = session.execute(request)
        assertTrue(result.isFailure, "IDE 停止失败时应中断切号")
        assertTrue(result.exceptionOrNull()?.message?.contains("Antigravity IDE 退出失败，已取消切号") == true)

        val calls = hostOperations.recordedCalls
        assertFalse(calls.any { it.startsWith("launchIde") }, "停止失败不应尝试启动 IDE")
        assertFalse(calls.any { it.startsWith("terminateApp") }, "IDE 停止失败不应继续处理后续宿主")
    }

    @Test
    fun testAppTerminateFailureAbortsSwitchImmediately() = runBlocking {
        val target = createTargetAccount()
        accountStore.upsertAccount(target).getOrThrow()

        val hostOperations = FakeAccountSwitchHostOperations(
            ideRunning = false,
            appRunning = true,
            terminateAppResult = false
        )
        val session = createSession(hostOperations)
        val request = createRequest(target, applyToIde = false, applyToAppCli = true, restartApp = true)

        val result = session.execute(request)
        assertTrue(result.isFailure, "App 停止失败时应中断切号")
        assertTrue(result.exceptionOrNull()?.message?.contains("Antigravity App 退出失败，已取消切号") == true)

        val calls = hostOperations.recordedCalls
        assertFalse(calls.any { it.startsWith("launchApp") }, "App 停止失败不应尝试启动 App")
    }

    @Test
    fun testVsCodeTerminateFailureLogsWarningAndContinuesSwitch() = runBlocking {
        val target = createTargetAccount()
        accountStore.upsertAccount(target).getOrThrow()

        val hostOperations = FakeAccountSwitchHostOperations(
            ideRunning = false,
            appRunning = true,
            vsCodeRunning = true,
            terminateVsCodeResult = false // VS Code 安全停止失败/超时
        )
        val session = createSession(hostOperations)
        val request = createRequest(target, applyToIde = false, applyToAppCli = true, restartApp = true)

        val result = session.execute(request)
        assertTrue(result.isSuccess, "VS Code 停止失败应仅警告并继续执行切号")

        val calls = hostOperations.recordedCalls
        assertTrue(calls.any { it.startsWith("terminateVsCode") }, "应尝试终止 VS Code")
        assertTrue(calls.any { it.startsWith("launchApp") }, "切号继续后应启动 App")
        assertFalse(calls.any { it.startsWith("launchVsCode") }, "未成功停止的 VS Code 不应触发重启")
    }

    @Test
    fun testAppLaunchFailureAbortsAndRollsBack() = runBlocking {
        val initialEmail = "initial@example.com"
        credentialsStore.primaryFile().writeText("""{"email":"$initialEmail"}""")
        val originalSnapshot = credentialsStore.captureSnapshot().getOrThrow()
        originalSnapshot.close()

        val target = createTargetAccount()
        accountStore.upsertAccount(target).getOrThrow()

        val hostOperations = FakeAccountSwitchHostOperations(
            ideRunning = false,
            appRunning = true,
            launchAppResult = false // 模拟拉起 App 失败
        )
        val session = createSession(hostOperations)
        val request = createRequest(target, applyToIde = false, applyToAppCli = true, restartApp = true)

        val result = session.execute(request)
        assertTrue(result.isFailure, "App 启动失败应导致切号失败")
        assertTrue(result.exceptionOrNull()?.message?.contains("Antigravity App 启动请求失败") == true)

        // 验证回滚：原先 appWasRunning = true，回滚中会再次尝试 launchApp 恢复原先运行的宿主
        val launchCalls = hostOperations.recordedCalls.filter { it.startsWith("launchApp") }
        assertTrue(launchCalls.size >= 2, "正向启动失败后，回滚应再次尝试启动原 App 恢复现场")
    }

    @Test
    fun testCancellationTriggersNonCancellableRollback() = runBlocking {
        val initialEmail = "initial@example.com"
        val credentialsFile = credentialsStore.primaryFile()
        credentialsFile.writeText("""{"email":"$initialEmail"}""")

        val target = createTargetAccount()
        accountStore.upsertAccount(target).getOrThrow()

        val hostOperations = FakeAccountSwitchHostOperations(
            ideRunning = true,
            appRunning = true
        )
        var cancelled = false
        val session = createSession(hostOperations)
        val request = createRequest(
            target,
            applyToIde = true,
            applyToAppCli = true,
            restartIde = true,
            restartApp = true,
            progressCallback = { phase ->
                if (phase.contains("正在确认")) {
                    cancelled = true
                    throw CancellationException("手动模拟用户取消切号")
                }
            }
        )

        try {
            session.execute(request)
            kotlin.test.fail("应抛出 CancellationException")
        } catch (e: CancellationException) {
            assertTrue(cancelled)
            assertEquals("手动模拟用户取消切号", e.message)
        }

        // 验证 NonCancellable 回滚恢复了原先运行的宿主
        val calls = hostOperations.recordedCalls
        assertTrue(calls.any { it.startsWith("launchIde") }, "取消后回滚应恢复 IDE 运行")
        assertTrue(calls.any { it.startsWith("launchApp") }, "取消后回滚应恢复 App 运行")
    }
}
