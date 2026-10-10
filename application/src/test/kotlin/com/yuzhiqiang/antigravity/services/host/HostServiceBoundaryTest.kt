package com.yuzhiqiang.antigravity.services.host

import com.yuzhiqiang.antigravity.contracts.port.FakeConfigRepository
import com.yuzhiqiang.antigravity.contracts.port.HostOperations
import com.yuzhiqiang.antigravity.domain.model.host.*
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import java.util.Collections
import kotlin.test.*

class HostServiceBoundaryTest {
    private class Operations : HostOperations {
        val calls = Collections.synchronizedList(mutableListOf<String>())
        override val versionUpdates = MutableStateFlow<Map<String, HostVersionInfo>>(emptyMap())
        var active = false
        var running = false
        var integrationResult = Result.success(Unit)
        var endpoint: Result<String?> = Result.success(null)
        val processResults = mutableMapOf<HostProcessAction, Boolean>()
        override fun inspect(hostKey: String, port: Int, proxyRunning: Boolean, paths: Map<String, String?>): HostDetailedStatus {
            calls += "inspect:$hostKey:$port:$proxyRunning:${paths[hostKey]}"
            return HostDetailedStatus(HostType.valueOf(hostKey.uppercase()), true, running,
                if (active) ClientIntegrationState.MANAGED else ClientIntegrationState.OFFICIAL,
                if (active) ClientConfigurationState.MATCHED else ClientConfigurationState.NOT_ENABLED)
        }
        override fun inspectAll(port: Int, proxyRunning: Boolean, paths: Map<String, String?>) = HostInspectionResult(
            inspect("ide", port, proxyRunning, paths), inspect("app", port, proxyRunning, paths),
            inspect("cli", port, proxyRunning, paths), inspect("extension", port, proxyRunning, paths))
        override suspend fun checkVersion(hostKey: String, version: String?, force: Boolean) { calls += "version:$hostKey:$version:$force" }
        override fun isRunning(hostKey: String, path: String?): Boolean { calls += "running:$hostKey:$path"; return running }
        override suspend fun setIntegration(hostKey: String, enabled: Boolean, port: Int, path: String?): Result<Unit> {
            calls += "integration:$hostKey:$enabled:$port:$path"
            return integrationResult
        }
        override suspend fun process(hostKey: String, action: HostProcessAction, port: Int, path: String?): Boolean {
            calls += "process:$hostKey:$action:$port:$path"
            return processResults[action] ?: true
        }
        override fun isIdeActive(port: Int): Boolean { calls += "active:$port"; return active }
        override fun configuredAppLaunchEndpoint(): Result<String?> { calls += "endpoint"; return endpoint }
        override fun migrateSharedEnvironment(): Result<Unit> { calls += "migrate"; return Result.success(Unit) }
        override fun buildCliLaunchCommand(port: Int, path: String?): Result<String> { calls += "command:$port:$path"; return Result.success("test-command") }
        override fun markCliLaunchCommandCopied(port: Int): Boolean { calls += "copied:$port"; return true }
        override fun discoverCandidatePaths(hostKey: String): List<HostPathCandidate> { calls += "discover:$hostKey"; return listOf(HostPathCandidate("/test", true)) }
        override fun pathExists(path: String): Boolean { calls += "exists:$path"; return true }
        override fun isCockpitPluginInstalled(): Boolean { calls += "plugin"; return false }
    }

    private class Fixture(val store: FakeConfigRepository) {
        val operations = Operations()
        val running = MutableStateFlow(false)
        val port = MutableStateFlow(8321)
        var isPrimary = true
        val service = DefaultHostService(store, operations, running, port, isPrimaryInstanceProvider = { isPrimary })
    }

    private fun withFixture(test: suspend (Fixture) -> Unit) = runBlocking {
        withTimeout(5.seconds) { test(Fixture(FakeConfigRepository())) }
    }

    @Test
    fun constructionOnlySharesStateAndDoesNotPerformOperations() = withFixture { f ->
        assertSame(f.store.configState, f.service.config)
        assertSame(f.operations.versionUpdates, f.service.versionUpdates)
        assertSame(f.running, f.service.isProxyRunning)
        assertSame(f.port, f.service.actualProxyPort)
        assertTrue(f.operations.calls.isEmpty())
    }

    @Test
    fun inspectionUsesCurrentPathsProxyStateAndRequestedPort() = withFixture { f ->
        f.service.saveCustomHostPath("ide", " /custom/ide ")
        f.running.value = true
        f.service.inspectHost("ide", 9000)
        assertEquals(listOf("inspect:ide:9000:true:/custom/ide"), f.operations.calls)
    }

    @Test
    fun ideEnableRequiresActiveStatusAndHonorsKnownRunningState() = withFixture { f ->
        val rejected = f.service.setIntegration("ide", true, true, 9000)
        assertFalse(rejected.succeeded)
        assertTrue(rejected.wasRunning)
        assertFalse(f.operations.calls.any { it.startsWith("running:") })
        f.operations.active = true
        assertTrue(f.service.setIntegration("ide", true, false, 9000).succeeded)
    }

    @Test
    fun disableRetainsIdeAndExtensionStatusSemantics() = withFixture { f ->
        f.operations.active = true
        assertFalse(f.service.setIntegration("ide", false, false, 8321).succeeded)
        assertTrue(f.service.setIntegration("extension", false, false, 8321).succeeded)
        assertFalse(f.service.setIntegration("extension", true, false, 8321).status == null)
        f.operations.active = false
        assertTrue(f.service.setIntegration("ide", false, false, 8321).succeeded)
        assertFalse(f.service.setIntegration("extension", true, false, 8321).succeeded)
    }

    @Test
    fun appIntegrationKeepsFailureDetailAndCustomPath() = withFixture { f ->
        f.service.saveCustomHostPath("app", "/custom/app")
        f.operations.integrationResult = Result.failure(IllegalStateException("ownership conflict"))
        val result = f.service.setIntegration("app", true, false, 9000)
        assertFalse(result.succeeded)
        assertEquals("ownership conflict", result.error)
        assertNull(result.status)
        assertEquals(listOf("running:app:/custom/app", "integration:app:true:9000:/custom/app"), f.operations.calls)
    }

    @Test
    fun cliDoesNotProbeProcessesWhenChangingIntegration() = withFixture { f ->
        f.service.setIntegration("cli", true, true, 9000)
        assertEquals(listOf("integration:cli:true:9000:null"), f.operations.calls)
    }

    @Test
    fun cancellationInsideResultDoesNotTriggerFollowupInspection() = withFixture { f ->
        f.operations.integrationResult = Result.failure(CancellationException())
        assertFailsWith<CancellationException> { f.service.setIntegration("ide", true, true, 8321) }
        assertEquals(listOf("integration:ide:true:8321:null"), f.operations.calls)
    }

    @Test
    fun managedIdeCannotLaunchWithoutProxyButUnmanagedIdeCan() = withFixture { f ->
        f.operations.active = true
        assertTrue(f.service.executeProcess("ide", HostProcessAction.LAUNCH, 9000).requiresProxy)
        assertEquals(listOf("active:9000"), f.operations.calls)
        f.operations.active = false
        assertTrue(f.service.executeProcess("ide", HostProcessAction.LAUNCH, 9000).succeeded)
        assertEquals("process:ide:LAUNCH:9000:null", f.operations.calls.last())
    }

    @Test
    fun appLaunchAndRestartRespectEndpointErrorsAndProxyState() = withFixture { f ->
        for (action in listOf(HostProcessAction.LAUNCH, HostProcessAction.RESTART)) {
            f.operations.endpoint = Result.failure(IllegalStateException("conflict"))
            assertEquals("conflict", f.service.executeProcess("app", action, 9000).error)
            f.operations.endpoint = Result.success("http://localhost:9000")
            assertTrue(f.service.executeProcess("app", action, 9000).requiresProxy)
        }
        assertFalse(f.operations.calls.any { it.startsWith("process:") })
        f.running.value = true
        assertTrue(f.service.executeProcess("app", HostProcessAction.LAUNCH, 9000).succeeded)
    }

    @Test
    fun processDispatchKeepsHostActionPathAndPort() = withFixture { f ->
        for (key in listOf("ide", "app", "extension")) {
            f.service.saveCustomHostPath(key, "/custom/$key")
            for (action in listOf(HostProcessAction.LAUNCH, HostProcessAction.RESTART, HostProcessAction.KILL)) {
                assertTrue(f.service.executeProcess(key, action, 9000).succeeded)
                assertEquals("process:$key:$action:9000:/custom/$key", f.operations.calls.last())
            }
        }
    }

    @Test
    fun ideResetOnlyRestartsAnAlreadyRunningHostAndPreservesOrder() = withFixture { f ->
        f.operations.running = true
        f.service.executeProcess("ide", HostProcessAction.RESET, 9000)
        assertEquals(listOf("running:ide:null", "process:ide:RESET:9000:null", "process:ide:RESTART:9000:null"), f.operations.calls)
        f.operations.calls.clear()
        f.operations.running = false
        f.service.executeProcess("ide", HostProcessAction.RESET, 9000)
        assertEquals(listOf("running:ide:null", "process:ide:RESET:9000:null"), f.operations.calls)
    }

    @Test
    fun failedIdeResetDoesNotRestartOrReturnSuccess() = withFixture { f ->
        f.operations.running = true
        f.operations.processResults[HostProcessAction.RESET] = false
        assertFalse(f.service.executeProcess("ide", HostProcessAction.RESET, 9000).succeeded)
        assertEquals(listOf("running:ide:null", "process:ide:RESET:9000:null"), f.operations.calls)
    }

    @Test
    fun failedRestartAfterIdeResetDoesNotReturnSuccess() = withFixture { f ->
        f.operations.running = true
        f.operations.processResults[HostProcessAction.RESTART] = false
        assertFalse(f.service.executeProcess("ide", HostProcessAction.RESET, 9000).succeeded)
        assertEquals("process:ide:RESTART:9000:null", f.operations.calls.last())
    }

    @Test
    fun savingPathPreservesOtherHostsAndPublishesOnlyAfterPersistence() = withFixture { f ->
        f.service.saveCustomHostPath("ide", "/ide")
        f.service.saveCustomHostPath("app", " /app ")
        assertEquals(mapOf("ide" to "/ide", "app" to "/app"), f.service.config.value.customHostPaths)
        assertEquals(f.service.config.value, f.store.currentConfig)
        f.service.saveCustomHostPath("app", "  ")
        assertEquals(mapOf("ide" to "/ide"), f.service.config.value.customHostPaths)
    }

    @Test
    fun cliCommandsAreExplicitAndUseLatestConfiguration() = withFixture { f ->
        f.store.updateConfig { it.copy(proxyPort = 9000) }
        f.service.saveCustomHostPath("cli", "/cli")
        assertEquals("test-command", f.service.buildCliLaunchCommand(9000).getOrThrow())
        assertFalse(f.operations.calls.any { it.startsWith("copied:") })
        assertTrue(f.service.markCliLaunchCommandCopied(9000))
        assertTrue(f.service.migrateSharedEnvironment().isSuccess)
        assertEquals(listOf("command:9000:/cli", "copied:9000", "migrate"), f.operations.calls)
    }

    @Test
    fun versionChecksKeepCurrentVersionsAndForceFlag() = withFixture { f ->
        f.service.checkVersions(mapOf("ide" to "1.0", "app" to null), true)
        assertEquals(setOf("version:ide:1.0:true", "version:app:null:true"), f.operations.calls.toSet())
    }

    @Test
    fun dialogDiscoveryAndPluginQueriesUsePlatformPort() = withFixture { f ->
        assertEquals(listOf(HostPathCandidate("/test", true)), f.service.discoverCandidatePaths("app"))
        assertTrue(f.service.pathExists("/test"))
        assertFalse(f.service.isCockpitPluginInstalled())
        assertEquals(listOf("discover:app", "exists:/test", "plugin"), f.operations.calls)
    }

    @Test
    fun fallbackPortBlocksSetIntegrationAndResetToProtectRunningPrimaryInstance() = withFixture { f ->
        // 模拟当前实例为开发伴随次级实例（未持有主实例锁），端口顺延至 8322，而期望主端口为 8321
        f.isPrimary = false
        f.running.value = true
        f.port.value = 8322
        f.store.updateConfig { it.copy(proxyPort = 8321) }

        // 尝试以顺延端口修改 IDE 接入，必须被坚决拦截以保护生产环境主实例
        val integrationResult = f.service.setIntegration("ide", true, false, 8322)
        assertFalse(integrationResult.succeeded, "次级顺延实例必须被禁止修改宿主配置")
        assertTrue(f.operations.calls.none { it.startsWith("integration:") }, "不得向底层下发 integration 调用")

        // 尝试以顺延端口重置 IDE 接入，也必须被坚决拦截
        val resetResult = f.service.executeProcess("ide", HostProcessAction.RESET, 8322)
        assertFalse(resetResult.succeeded, "次级顺延实例必须被禁止重置宿主配置")
        assertTrue(f.operations.calls.none { it.startsWith("process:ide:RESET") }, "不得向底层下发 RESET 调用")
    }

    @Test
    fun fallbackPortInspectUsesDesiredPortToAvoidMismatch() = withFixture { f ->
        // 模拟当前实例为开发伴随次级实例（未持有主实例锁），端口顺延至 8322，而期望主端口为 8321
        f.isPrimary = false
        f.running.value = true
        f.port.value = 8322
        f.store.updateConfig { it.copy(proxyPort = 8321) }

        // 当次级顺延实例执行宿主探测时，目标端口自动映射为期望主端口 8321，保持与主实例代理一致
        f.service.inspectHost("ide", 8322)
        assertEquals(listOf("inspect:ide:8321:true:null"), f.operations.calls)
    }

    @Test
    fun primaryInstanceCanAlwaysManageHostRegardlessOfPortFallback() = withFixture { f ->
        // 模拟发布后的生产环境唯一实例（持有排他锁 isPrimary = true），即使在罕见端口顺延下依然完全具备合法宿主管理权限
        f.isPrimary = true
        f.running.value = true
        f.port.value = 8322
        f.store.updateConfig { it.copy(proxyPort = 8321) }
        f.operations.active = true

        // 生产环境下主实例正常执行接入，不受次级拦截
        val integrationResult = f.service.setIntegration("ide", true, false, 8322)
        assertTrue(integrationResult.succeeded, "生产环境下主实例应始终具备正常的宿主接入管理能力")
        assertTrue(f.operations.calls.any { it.startsWith("integration:ide:true:8322:") }, "生产环境下正常向底层下发调用")
    }
}
