package com.yuzhiqiang.antigravity.session

import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.domain.model.account.AccountInfo
import com.yuzhiqiang.antigravity.domain.model.account.AccountProfile
import com.yuzhiqiang.antigravity.domain.model.account.OAuthTokens
import com.yuzhiqiang.antigravity.session.domain.service.title.CloudCodeAiTitleClient
import io.ktor.client.HttpClient
import io.ktor.client.engine.okhttp.OkHttp
import kotlinx.coroutines.runBlocking
import java.nio.file.Files
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class TitleAccountSourceTest {
    @Test
    fun externalSourceIsFallbackAfterLocalAccounts() = runBlocking {
        val root = Files.createTempDirectory("title-account-source-").toFile()
        val http = HttpClient(OkHttp)
        try {
            val accounts = AccountStore(root)
            val external = AccountInfo("external", AccountProfile("external@example.com"), OAuthTokens("access", "", 9999))
            var reads = 0
            val client = CloudCodeAiTitleClient(
                accountStore = accounts, httpClient = http,
                readExternalAccount = { reads++; external }
            )
            assertEquals(external, client.resolveAvailableAccount())
            assertEquals(1, reads)
            val local = external.copy(id = "local", profile = AccountProfile("local@example.com"))
            accounts.upsertAccount(local).getOrThrow()
            assertEquals(local.id, client.resolveAvailableAccount()?.id)
            assertEquals(1, reads)
        } finally {
            http.close()
            root.deleteRecursively()
        }
    }

    @Test
    fun absentOrFailingExternalSourceDoesNotInventAnAccount() {
        val http = HttpClient(OkHttp)
        try {
            assertNull(CloudCodeAiTitleClient(httpClient = http).resolveAvailableAccount())
            assertNull(CloudCodeAiTitleClient(httpClient = http, readExternalAccount = { error("unavailable") })
                .resolveAvailableAccount())
        } finally {
            http.close()
        }
    }
}
