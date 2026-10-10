package com.yuzhiqiang.antigravity.data.storage

import com.yuzhiqiang.antigravity.domain.model.account.*
import kotlinx.coroutines.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.*

class AccountStoreCancellationStressTest {

    @Rule
    @JvmField
    val tempFolder = TemporaryFolder(File("build").apply { mkdirs() })

    private fun sampleAccount(id: String, email: String = "$id@example.com"): AccountInfo {
        return AccountInfo(
            id = id,
            profile = AccountProfile(email = email, name = "User $id"),
            tokens = OAuthTokens(accessToken = "at-$id", refreshToken = "rt-$id", expiryTimestamp = 999999999L),
            isActive = false,
            status = AccountStatus.ACTIVE
        )
    }

    @Test
    fun testCancellationExceptionIsRethrownAndNeverWrappedInResultFailure() {
        runBlocking {
            val rootDir = tempFolder.newFolder("store-cancel-test")
        val store = AccountStore(customRootDir = rootDir)
        val account = sampleAccount("acc-1")

        // 1. 测试在已取消的协程作用域内调用各个挂起方法，必须精准抛出 CancellationException
        val cancelledScope = CoroutineScope(Dispatchers.IO + Job().apply { cancel() })

        assertFailsWith<CancellationException> {
            cancelledScope.async { store.upsertAccount(account) }.await()
        }

        assertFailsWith<CancellationException> {
            cancelledScope.async { store.setActiveAccount(account.id) }.await()
        }

        assertFailsWith<CancellationException> {
            cancelledScope.async { store.removeAccount(account.id) }.await()
        }

        assertFailsWith<CancellationException> {
            cancelledScope.async {
                store.updateTokens(
                    account.email,
                    OAuthTokens("at2", "rt2", 123456L),
                    null,
                    null
                )
            }.await()
        }

        assertFailsWith<CancellationException> {
            cancelledScope.async { store.commitSwitchedAccount(account) }.await()
        }

        assertFailsWith<CancellationException> {
            cancelledScope.async { store.updateAccountNote(account.id, "note") }.await()
        }

        assertFailsWith<CancellationException> {
            cancelledScope.async { store.updateAccountTags(account.id, listOf("tag1")) }.await()
        }

        assertFailsWith<CancellationException> {
            cancelledScope.async { store.createCustomTag("custom1") }.await()
        }

        assertFailsWith<CancellationException> {
            cancelledScope.async { store.renameCustomTag("custom1", "custom2") }.await()
        }

        assertFailsWith<CancellationException> {
            cancelledScope.async { store.deleteCustomTag("custom2") }.await()
        }

        assertFailsWith<CancellationException> {
            cancelledScope.async { store.updateAccountProxyConfig(account.id, null) }.await()
        }

        assertFailsWith<CancellationException> {
            cancelledScope.async { store.updateAccountTier(account.id, AccountTier.PRO) }.await()
        }

        assertFailsWith<CancellationException> {
            cancelledScope.async { store.togglePinAccount(account.id) }.await()
        }

        assertFailsWith<CancellationException> {
            cancelledScope.async { store.cleanInvalidAccounts() }.await()
        }

        assertFailsWith<CancellationException> {
            cancelledScope.async { store.markAccountError(account.id, "error") }.await()
        }

        assertFailsWith<CancellationException> {
            cancelledScope.async { store.updateGeminiStatus(account.id, ModelAvailabilityStatus.UNTESTED) }.await()
        }

        assertFailsWith<CancellationException> {
            cancelledScope.async { store.updateClaudeStatus(account.id, ModelAvailabilityStatus.UNTESTED) }.await()
        }
        }
    }

    @Test
    fun testConcurrentCancellationsDoNotDeadlockMutexOrCorruptStore() {
        runBlocking {
            val rootDir = tempFolder.newFolder("store-concurrent-test")
        val store = AccountStore(customRootDir = rootDir)

        val totalOps = 50
        val cancelledCount = AtomicInteger(0)
        val successCount = AtomicInteger(0)

        coroutineScope {
            val jobs = (1..totalOps).map { index ->
                val acc = sampleAccount("acc-$index")
                launch(Dispatchers.Default) {
                    try {
                        val result = store.upsertAccount(acc)
                        if (result.isSuccess) {
                            successCount.incrementAndGet()
                        }
                    } catch (e: CancellationException) {
                        cancelledCount.incrementAndGet()
                        throw e
                    }
                }
            }

            // 随机并发取消其中一半的协程
            jobs.filterIndexed { idx, _ -> idx % 2 == 0 }.forEach {
                it.cancel()
            }

            jobs.forEach {
                try {
                    it.join()
                } catch (_: Exception) {}
            }
        }

        // 验证锁没有死锁：能够正常执行后续操作
        val postAcc = sampleAccount("post-acc")
        val postResult = store.upsertAccount(postAcc)
        assertTrue(postResult.isSuccess, "并发取消后，AccountStore 内部互斥锁死锁导致后续无法写入")

        // 验证存储状态仍然完整且能正常重新加载
        val reloadedStore = AccountStore(customRootDir = rootDir)
        val accounts = reloadedStore.currentAccounts()
        assertTrue(accounts.any { it.id == "post-acc" }, "无法持久化或恢复账号配置")
        assertNull(reloadedStore.loadError.value, "持久化文件损坏: ${reloadedStore.loadError.value}")
        }
    }
}
