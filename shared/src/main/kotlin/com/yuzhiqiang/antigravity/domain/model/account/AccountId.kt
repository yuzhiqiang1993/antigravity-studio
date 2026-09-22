package com.yuzhiqiang.antigravity.domain.model.account

import java.security.MessageDigest

/** 只用于新建账号；已有账号的 ID 由存储层保留，不能据此迁移。 */
internal fun newAccountId(email: String): String = "acc_" + MessageDigest.getInstance("SHA-256")
    .digest(email.trim().lowercase().toByteArray(Charsets.UTF_8))
    .take(8)
    .joinToString("") { "%02x".format(it) }
