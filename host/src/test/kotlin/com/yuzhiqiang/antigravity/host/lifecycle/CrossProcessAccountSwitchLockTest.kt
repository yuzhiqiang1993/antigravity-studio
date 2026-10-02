package com.yuzhiqiang.antigravity.host.lifecycle

import com.yuzhiqiang.antigravity.domain.model.account.AccountSwitchLockException

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.launch
import kotlinx.coroutines.async
import kotlinx.coroutines.runBlocking
import org.junit.Rule
import org.junit.rules.TemporaryFolder
import kotlin.test.*

class CrossProcessAccountSwitchLockTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    @Test
    fun testLockAcquireAndRelease() = runBlocking {
        val lockDir = tempFolder.newFolder("lock_test")
        val lock = CrossProcessAccountSwitchLock(lockDirectory = lockDir)

        assertFalse(lock.lockFile.exists())

        var executed = false
        lock.withCrossProcessLock("test-studio") {
            assertTrue(lock.lockFile.exists())
            executed = true
        }

        assertTrue(executed)
        assertFalse(lock.lockFile.exists())
    }

    @Test
    fun testLockMutualExclusion() = runBlocking {
        val lockDir = tempFolder.newFolder("lock_test_mutex")
        val lock1 = CrossProcessAccountSwitchLock(lockDirectory = lockDir, lockTimeoutMs = 10_000L)
        val lock2 = CrossProcessAccountSwitchLock(lockDirectory = lockDir, lockTimeoutMs = 10_000L)

        val acquired = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        val job1 = async {
            lock1.withCrossProcessLock("studio-1") {
                acquired.complete(Unit)
                release.await()
            }
        }
        acquired.await()

        assertFailsWith<AccountSwitchLockException> {
            lock2.withCrossProcessLock("studio-2") {
                // 不应该执行到这里
            }
        }

        release.complete(Unit)
        job1.await()
    }
    @Test
    fun cancellationReleasesLockBeforeCallerCompletes() = runBlocking {
        val lock = CrossProcessAccountSwitchLock(tempFolder.newFolder())
        val acquired = CompletableDeferred<Unit>()
        val job = launch {
            lock.withCrossProcessLock {
                acquired.complete(Unit)
                awaitCancellation()
            }
        }
        acquired.await()
        job.cancelAndJoin()
        assertFalse(lock.lockFile.exists())
        lock.withCrossProcessLock { assertTrue(lock.lockFile.exists()) }
    }

    @Test
    fun failedOperationReleasesLock() = runBlocking {
        val lock = CrossProcessAccountSwitchLock(tempFolder.newFolder())
        assertFailsWith<IllegalStateException> {
            lock.withCrossProcessLock { error("切号失败") }
        }
        assertFalse(lock.lockFile.exists())
    }
}
