package com.yuzhiqiang.antigravity.domain.model.account

private val emailPattern = Regex("^[a-zA-Z0-9_.+-]+@[a-zA-Z0-9-]+\\.[a-zA-Z0-9-.]+$")

fun isValidAccountEmail(email: String?): Boolean {
    if (email.isNullOrBlank()) return false
    val trimmed = email.trim()
    if (trimmed.equals("default-user@antigravity", ignoreCase = true)) return false
    return emailPattern.matches(trimmed)
}
