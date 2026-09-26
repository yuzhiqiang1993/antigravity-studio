package com.yuzhiqiang.antigravity.domain.model

import com.yuzhiqiang.antigravity.domain.model.account.isValidAccountEmail
import kotlin.test.Test
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AccountValidationTest {
    @Test
    fun preservesExistingEmailRules() {
        listOf("user@example.com", " User+tag@sub.example.com ").forEach { assertTrue(isValidAccountEmail(it)) }
        listOf(null, "", " ", "default-user@antigravity", "user@localhost", "user name@example.com")
            .forEach { assertFalse(isValidAccountEmail(it)) }
    }
}
