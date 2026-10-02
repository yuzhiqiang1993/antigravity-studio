package com.yuzhiqiang.antigravity.data.quota

import com.yuzhiqiang.antigravity.domain.model.quota.AccountQuotaSnapshot
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Rule
import org.junit.rules.TemporaryFolder
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class FileQuotaSnapshotStoreTest {
    @get:Rule val temporaryFolder = TemporaryFolder()

    @Test
    fun missingOrBlankCacheLoadsEmptySnapshots() {
        val root = temporaryFolder.newFolder()
        val store = FileQuotaSnapshotStore(root)
        assertEquals(emptyMap(), store.load().getOrThrow())
        root.resolve("quotas.v1.json").writeText("  ")
        assertEquals(emptyMap(), store.load().getOrThrow())
    }

    @Test
    fun existingV1CacheAcceptsUnknownFieldsAndSnapshotDefaults() {
        val root = temporaryFolder.newFolder()
        root.resolve("quotas.v1.json").writeText(
            """{"version":1,"future":true,"snapshots":{"one":{"accountId":"one","email":"one@example.com"}}}"""
        )
        val snapshot = FileQuotaSnapshotStore(root).load().getOrThrow().getValue("one")
        assertEquals("one@example.com", snapshot.email)
    }

    @Test
    fun savedSnapshotsKeepV1EnvelopeAndReloadExactly() {
        val root = temporaryFolder.newFolder()
        val snapshots = mapOf("one" to AccountQuotaSnapshot("one", "one@example.com"))
        FileQuotaSnapshotStore(root).save(snapshots).getOrThrow()
        val content = Json.parseToJsonElement(root.resolve("quotas.v1.json").readText()).jsonObject
        assertEquals("1", content.getValue("version").jsonPrimitive.content)
        assertEquals(setOf("one"), content.getValue("snapshots").jsonObject.keys)
        assertEquals(snapshots, FileQuotaSnapshotStore(root).load().getOrThrow())
    }

    @Test
    fun malformedCacheReturnsFailure() {
        val root = temporaryFolder.newFolder()
        root.resolve("quotas.v1.json").writeText("{broken")
        assertTrue(FileQuotaSnapshotStore(root).load().isFailure)
    }

    @Test
    fun failedWriteCanBeRetriedAfterTargetIsRepaired() {
        val root = temporaryFolder.newFolder()
        val target = root.resolve("quotas.v1.json")
        assertTrue(target.mkdir())
        val store = FileQuotaSnapshotStore(root)
        val snapshots = mapOf("one" to AccountQuotaSnapshot("one", "one@example.com"))
        assertTrue(store.save(snapshots).isFailure)
        assertTrue(target.isDirectory)
        assertTrue(target.delete())
        store.save(snapshots).getOrThrow()
        assertEquals(snapshots, store.load().getOrThrow())
    }
}
